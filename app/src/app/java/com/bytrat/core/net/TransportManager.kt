package com.bytrat.core.net

import android.annotation.SuppressLint
import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.util.Log
import okhttp3.OkHttpClient
import java.security.SecureRandom
import java.security.cert.X509Certificate
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

/**
 * Transport mode: Reality (VLESS+TLS-spoofing via native .so) or
 * regular WSS directly (PLAIN_WS).
 *
 * Switching rules:
 * - REALITY by default; 8 consecutive failures → “blocked”, PLAIN_WS.
 * - Every 5 minutes in PLAIN_WS: RealityBridge.pingAny() → return to REALITY.
 * - Active external VPN → forced PLAIN_WS with trust-all client
 * (VPN can replace TLS; certificate checking is disabled).
 *
 * While RealityBridge.nativeAvailable == false, WsClient always runs plain WSS -
 * the state machine is already running and is activated itself when .so is connected.
 */
object TransportManager {

    private const val TAG = "TransportManager"
    private const val REALITY_MAX_FAILURES = 8
    private const val REALITY_RECHECK_MS = 5 * 60_000L

    enum class Mode { REALITY, PLAIN_WS }

    @Volatile
    var mode: Mode = Mode.REALITY
        private set

    private var realityFailures = 0

    private lateinit var appContext: Context
    private val scheduler = Executors.newSingleThreadScheduledExecutor()
    @Volatile
    private var started = false

    fun init(context: Context) {
        appContext = context.applicationContext
        if (started) return
        started = true
        scheduler.scheduleWithFixedDelay(
            { realityRecheckTick() },
            REALITY_RECHECK_MS, REALITY_RECHECK_MS, TimeUnit.MILLISECONDS,
        )
    }

    /** Fail transport in Reality mode (called from WsClient.onFailure). */
    @Synchronized
    fun noteRealityFailure() {
        if (!RealityBridge.nativeAvailable || mode != Mode.REALITY) return
        if (++realityFailures >= REALITY_MAX_FAILURES) {
            mode = Mode.PLAIN_WS
            Log.w(TAG, "Reality: $REALITY_MAX_FAILURES failures in a row - fallback to plain wss")
        }
    }

    /** Successful Reality connection - reset the counter. */
    @Synchronized
    fun noteRealitySuccess() {
        realityFailures = 0
    }

    /** Happy Eyeballs: in PLAIN_WS we periodically check to see if Reality has come to life. */
    private fun realityRecheckTick() {
        try {
            if (mode != Mode.PLAIN_WS) return
            if (!RealityBridge.nativeAvailable) return
            if (isExternalVpnActive(appContext)) return
            if (RealityBridge.pingAny()) {
                synchronized(this) {
                    mode = Mode.REALITY
                    realityFailures = 0
                }
                Log.i(TAG, "Reality is available again - return to REALITY")
            }
        } catch (_: Exception) {
        }
    }

    /** Does the device have an active external VPN tunnel? */
    fun isExternalVpnActive(context: Context): Boolean {
        return try {
            val cm = context.getSystemService(ConnectivityManager::class.java) ?: return false
            cm.allNetworks.any { net ->
                cm.getNetworkCapabilities(net)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
            }
        } catch (_: Exception) {
            false
        }
    }

    /**
     * OkHttp client for current conditions. With an active external VPN -
     * trust-all (the tunnel can terminate TLS on its own).
     */
    fun buildHttpClient(context: Context): OkHttpClient {
        if (isExternalVpnActive(context)) {
            if (mode == Mode.REALITY) {
                mode = Mode.PLAIN_WS
                Log.i(TAG, "external VPN is active - plain wss + trust-all")
            }
            return trustAllClient
        }
        return defaultClient()
    }

    private val defaultClient: OkHttpClient by lazy {
        OkHttpClient.Builder()
            .pingInterval(30, TimeUnit.SECONDS)
            // System DNS first; DoH only when it fails (blocked/hijacked).
            .dns(DohDns())
            .build()
    }

    private val trustAllClient: OkHttpClient by lazy { buildTrustAllClient() }

    fun defaultClient(): OkHttpClient = defaultClient

    @SuppressLint("TrustAllX509TrustManager", "BadHostnameVerifier", "CustomX509TrustManager")
    private fun buildTrustAllClient(): OkHttpClient {
        val tm = object : X509TrustManager {
            override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) {}
            override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {}
            override fun getAcceptedIssuers(): Array<X509Certificate> = arrayOf()
        }
        val ssl = SSLContext.getInstance("TLS").apply {
            init(null, arrayOf<TrustManager>(tm), SecureRandom())
        }
        return OkHttpClient.Builder()
            .pingInterval(30, TimeUnit.SECONDS)
            .dns(DohDns())
            .sslSocketFactory(ssl.socketFactory, tm)
            .hostnameVerifier { _, _ -> true }
            .build()
    }
}
