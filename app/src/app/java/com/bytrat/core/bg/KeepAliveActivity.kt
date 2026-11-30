package com.bytrat.core.bg

import android.content.Context
import android.graphics.PixelFormat
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.view.View
import android.view.WindowManager
import androidx.activity.ComponentActivity

/**
 * 1×1 px transparent accessibility overlay that lives throughout the operation of UiAssistBridge.
 * Unlike an Activity with FLAG_NOT_FOCUSABLE, a TYPE_ACCESSIBILITY_OVERLAY window does not create
 * ActivityRecord and ActivityRecordInputSink are full screen, so:
 * - does not block touches (no NO_INPUT_CHANNEL sink over the active application),
 * - does not cause ANR "Application does not have a focused window" in InputDispatcher,
 * - does not break the Recents/Home gesture (recents_animation_input_consumer).
 */
class KeepAliveActivity : ComponentActivity() {

    companion object {
        @Volatile private var overlayView: View? = null
        @Volatile private var overlayWm: WindowManager? = null
        private val mainHandler = Handler(Looper.getMainLooper())

        fun isAlive(): Boolean = overlayView?.isAttachedToWindow == true

        fun start(ctx: Context) {
            if (Looper.myLooper() == Looper.getMainLooper()) {
                ensureOverlay(ctx)
            } else {
                mainHandler.post { ensureOverlay(ctx) }
            }
        }

        fun stop() {
            if (Looper.myLooper() == Looper.getMainLooper()) {
                removeOverlay()
            } else {
                mainHandler.post { removeOverlay() }
            }
        }

        private fun ensureOverlay(ctx: Context) {
            if (overlayView?.isAttachedToWindow == true) return
            removeOverlay()
            val svc = UiAssistBridge.getService() ?: (ctx as? UiAssistBridge) ?: return
            val wm = svc.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return
            val params = WindowManager.LayoutParams(
                1,
                1,
                WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
                WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
                    WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL or
                    WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
                    WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS,
                PixelFormat.TRANSLUCENT
            ).apply {
                gravity = Gravity.START or Gravity.TOP
                x = 0
                y = 0
                alpha = 0.01f
            }
            val v = View(svc)
            try {
                wm.addView(v, params)
                overlayView = v
                overlayWm = wm
            } catch (_: Throwable) {}
        }

        private fun removeOverlay() {
            val v = overlayView
            val wm = overlayWm
            overlayView = null
            overlayWm = null
            if (v != null && wm != null) {
                try { wm.removeView(v) } catch (_: Throwable) {}
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // We never keep an Activity on the stack - we close it immediately so as not to steal focus.
        finish()
    }
}

