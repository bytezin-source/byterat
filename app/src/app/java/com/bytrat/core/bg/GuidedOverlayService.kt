package com.bytrat.core.bg

import android.app.Service
import android.content.Context
import android.content.Intent
import android.os.IBinder

/**
 * Sticky-stub for the future guided-overlay (hints on top of other people's screens).
 * The framework is the same as OverlayService: START_STICKY, without foreground notification.
 */
class GuidedOverlayService : Service() {

    companion object {
        fun start(context: Context) {
            try {
                context.startService(Intent(context, GuidedOverlayService::class.java))
            } catch (_: Exception) {
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    override fun onBind(intent: Intent?): IBinder? = null
}
