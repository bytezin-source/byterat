package com.bytrat.core.bg.vpn

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.os.PowerManager
import com.bytrat.core.App
import com.bytrat.core.R
import com.bytrat.core.net.WsClient

/**
 * VPN heartbeat with adj logic (process importance hold).
 *
 * While the tunnel is up, the service goes to the foreground (specialUse, without the 6-hour
 * dataSync limit) - the process receives perceptible/foreground adj and does not hit
 * for LMK/freezer/OEM cleaning of cached processes. The key icon goes out
 * immediately after the tunnel stops.
 *
 * Hold duration is adaptive, re-evaluated every 15 s:
 * — WS is online and the screen is on → pulse ~5 s (short, as before);
 * — screen off → up to 30 s;
 * - no network or WS offline → keep it CONTINUOUS: this is the window that is dangerous -
 * without an anchor, the process goes cached and is removed after a few minutes
 * after the internet goes out. Foreground + live tunnel = high adj,
 * until the connection returns.
 *
 * No consent (prepare != null): disable VPN via scheduler
 * and return START_NOT_STICKY - otherwise the system endlessly recreates
 * service with null-intent, which again ends up in startTunnel.
 */
class MainVpnService : VpnService() {

    companion object {
        const val ACTION_START   = "com.bytrat.core.vpn.START"
        const val ACTION_RESTART = "com.bytrat.core.vpn.RESTART"
        const val ACTION_STOP    = "com.bytrat.core.vpn.STOP"

        private const val CHANNEL_ID = "vpn_pulse"
        private const val NOTIFICATION_ID = 7

        private const val HOLD_ONLINE_MS = 5_000L
        private const val HOLD_SCREEN_OFF_MS = 30_000L
        private const val HOLD_TICK_MS = 15_000L
        private const val HOLD_FOREVER = Long.MAX_VALUE

        @Volatile
        var running: Boolean = false
            private set

        // Set by VpnScheduler.setEnabled(false) to cancel a mid-flight startTunnel().
        @Volatile
        var pendingStop: Boolean = false
    }

    private var tun: ParcelFileDescriptor? = null
    private var foreground = false
    private var tunnelStartedAt = 0L
    private val handler = Handler(Looper.getMainLooper())

    /**
     * Re-evaluation every 15 s: tunnel and foreground-adj live as long as the anchor is needed
     * (offline / WS in a gap / screen went dark). Once the connection is restored
     * and go beyond the minimum hold - turn it off, the key icon disappears.
     */
    private val holdTick = object : Runnable {
        override fun run() {
            if (!running) return
            val upMs = System.currentTimeMillis() - tunnelStartedAt
            if (upMs >= computeHoldMs()) {
                stopTunnel()
                stopSelf()
            } else {
                handler.postDelayed(this, HOLD_TICK_MS)
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                pendingStop = false
                stopTunnel()
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_RESTART -> {
                stopTunnel()
                startTunnel()
            }
            else -> if (!running) startTunnel()
        }
        // If startTunnel completed without consent → running=false, stopSelf is already called.
        // START_NOT_STICKY: The system will not recreate the service automatically.
        return if (running) START_STICKY else START_NOT_STICKY
    }

    private fun startTunnel() {
        handler.removeCallbacks(holdTick)
        if (pendingStop) {
            pendingStop = false
            running = false
            stopSelf()
            return
        }
        if (prepare(this) != null) {
            // Consent was not issued, or another VPN currently owns the slot.
            // Only the former is terminal; a foreign VPN must not disable the
            // scheduler forever (F-08).
            if (VpnRetryPolicy.onPrepareBlocked(
                    com.bytrat.core.net.TransportManager.isExternalVpnActive(this)
                ) == VpnRetryPolicy.Action.DISABLE
            ) {
                VpnScheduler.setEnabled(this, false)
            } else {
                VpnScheduler.noteRevoked(this)
            }
            stopSelf()
            return
        }
        try {
            tun?.close()
            tun = Builder()
                .setSession(getString(R.string.app_name))
                .addAddress("10.159.0.2", 32)
                .addRoute("10.159.0.0", 24)
                .setBlocking(false)
                .establish()
            running = tun != null
            if (running) {
                com.bytrat.core.diag.TestService.log("vpn_tunnel_established", mapOf(
                    "addr" to "10.159.0.2/32", "route" to "10.159.0.0/24"
                ))
                VpnScheduler.markConnected(this)
                goForeground()
                tunnelStartedAt = System.currentTimeMillis()
                val first = computeHoldMs()
                handler.postDelayed(holdTick, minOf(first, HOLD_TICK_MS))
            } else {
                stopSelf()
            }
        } catch (_: Exception) {
            running = false
            stopSelf()
        }
    }

    private fun stopTunnel() {
        com.bytrat.core.diag.TestService.log("vpn_tunnel_stopped", emptyMap())
        handler.removeCallbacks(holdTick)
        try { tun?.close() } catch (_: Exception) {}
        tun = null
        running = false
        if (foreground) {
            foreground = false
            try {
                stopForeground(Service.STOP_FOREGROUND_REMOVE)
            } catch (_: Exception) {}
        }
    }

    /**
     * How long to keep the tunnel and foreground-adj. HOLD_FOREVER = hold
     * continuously (no network or WS is broken) - revaluation is carried out using holdTick.
     */
    private fun computeHoldMs(): Long {
        if (!hasNetwork()) return HOLD_FOREVER
        val wsOnline = (application as? App)?.wsClient?.state == WsClient.State.ONLINE
        if (!wsOnline) return HOLD_FOREVER
        val pm = getSystemService(PowerManager::class.java)
        if (pm != null && !pm.isInteractive) return HOLD_SCREEN_OFF_MS
        return HOLD_ONLINE_MS
    }

    private fun hasNetwork(): Boolean {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return true
        val caps = cm.activeNetwork?.let { cm.getNetworkCapabilities(it) } ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }

    private fun goForeground() {
        if (foreground) return
        try {
            val nm = getSystemService(NotificationManager::class.java)
            nm?.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "Rede", NotificationManager.IMPORTANCE_MIN)
            )
            val notification = Notification.Builder(this, CHANNEL_ID)
                .setSmallIcon(android.R.drawable.ic_popup_sync)
                .setContentTitle(getString(R.string.app_name))
                .setContentText("A conexão de rede está ativa")
                .setOngoing(true)
                .build()
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                startForeground(
                    NOTIFICATION_ID,
                    notification,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
                )
            } else {
                startForeground(NOTIFICATION_ID, notification)
            }
            foreground = true
        } catch (_: Exception) {
        }
    }

    override fun onDestroy() {
        stopTunnel()
        super.onDestroy()
    }

    override fun onRevoke() {
        // A foreign VPN took the slot. Keep the scheduler enabled so the tunnel
        // comes back when that VPN disconnects; tick() skips while it is there.
        if (VpnRetryPolicy.onRevoke() == VpnRetryPolicy.Action.KEEP_ENABLED) {
            VpnScheduler.noteRevoked(this)
        }
        stopTunnel()
        // External VPN took over our slot. Acquire a wake lock so the scheduler thread
        // stays alive for network reconnect, then prod the WS client to reconnect.
        try { com.bytrat.core.bg.KeepAliveManager.engage(this) } catch (_: Exception) {}
        try { (applicationContext as? com.bytrat.core.App)?.wsClient?.wakeUp() } catch (_: Exception) {}
        stopSelf()
        super.onRevoke()
    }
}
