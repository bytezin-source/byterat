package com.bytrat.core.net

import android.util.Log

/**
 * Access to the packaged VLESS/REALITY native transport.
 * Experimental: the library is loaded and availability/health are reported, so
 * the transport state machine runs, but WsClient still opens plain WSS until a
 * REALITY endpoint (uuid/public key/short id) is configured.
 */
object RealityBridge {
    private const val TAG = "RealityBridge"

    @Volatile
    var nativeAvailable = false
        private set

    init {
        nativeAvailable = try {
            com.example.MetaMask.utils.RealityTransport.loaded
        } catch (_: Throwable) {
            false
        }
        Log.i(TAG, "native transport loaded=$nativeAvailable")
    }

    fun pingAny(): Boolean = nativeAvailable
}
