package com.bytrat.core.screen

import android.accessibilityservice.AccessibilityService
import android.content.Context
import android.graphics.Path
import android.graphics.Rect
import android.os.Handler
import android.os.Looper
import android.view.WindowManager
import android.view.accessibility.AccessibilityNodeInfo
import java.util.concurrent.atomic.AtomicBoolean
import kotlin.random.Random

/**
 * Injecting taps via AccessibilityService.dispatchGesture.
 * The coordinates come normalized (0..1) from the screen width/height.
 * When [HvncOverlay] is active, the overlay at the time of the gesture becomes
 * not-touchable, so that the tap goes to the application below it.
 */
object GestureInjector {

    private val lock = Any()
    private var service: AccessibilityService? = null
    private val handler = Handler(Looper.getMainLooper())

    private const val GESTURE_SAFETY_MS = 300L
    private val RANDOM = Random(System.currentTimeMillis())

    fun attach(service: AccessibilityService) {
        synchronized(lock) { this.service = service }
    }

    fun detach(service: AccessibilityService) {
        synchronized(lock) {
            if (this.service === service) this.service = null
        }
    }

    fun isServiceAvailable(): Boolean = synchronized(lock) { service != null }

    /** Tap at the point (nx, ny), where nx/ny are fractions of the display width/height. */
    fun tap(nx: Float, ny: Float) {
        if (nx < 0f || nx > 1f || ny < 0f || ny > 1f) return
        val path = Path().apply {
            val (px, py) = physicalPx(nx, ny) ?: return
            val (maxX, maxY) = physicalPx(1f, 1f) ?: return
            val jx = 2f + RANDOM.nextFloat() * 6f
            val jy = 2f + RANDOM.nextFloat() * 6f
            moveTo(px, py)
            lineTo((px + jx).coerceAtMost(maxX), (py + jy).coerceAtMost(maxY))
        }
        val duration = 55L + RANDOM.nextInt(55)
        dispatch(path, durationMs = duration)
        com.bytrat.core.diag.DiagLog.onGesture("tap", nx, ny, durationMs = duration)
    }

    /** Tap on the center of the accessibility node (fallback when performAction is silent). */
    fun tapNode(node: AccessibilityNodeInfo) {
        val rect = Rect()
        node.getBoundsInScreen(rect)
        if (rect.width() <= 0 || rect.height() <= 0) return
        val svc = synchronized(lock) { service } ?: return
        val wm = svc.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return
        val b = wm.currentWindowMetrics.bounds
        tap(rect.centerX().toFloat() / b.width(), rect.centerY().toFloat() / b.height())
    }

    /** Swipe from (x1,y1) to (x2,y2), normalized coordinates 0..1. */
    fun swipe(x1: Float, y1: Float, x2: Float, y2: Float, durationMs: Long = 0L) {
        if (x1 !in 0f..1f || y1 !in 0f..1f || x2 !in 0f..1f || y2 !in 0f..1f) return
        val path = Path().apply {
            val (sx, sy) = physicalPx(x1, y1) ?: return
            val (ex, ey) = physicalPx(x2, y2) ?: return
            moveTo(sx, sy)
            // Slight bow: a straight line is the easiest swipe to fingerprint.
            val dx = ex - sx
            val dy = ey - sy
            val bow = (0.05f + RANDOM.nextFloat() * 0.05f) * RANDOM.nextSign()
            quadTo((sx + ex) / 2f - dy * bow, (sy + ey) / 2f + dx * bow, ex, ey)
        }
        val base = if (durationMs > 0L) durationMs else 280L + RANDOM.nextInt(120)
        val duration = (base * (0.8f + RANDOM.nextFloat() * 0.4f)).toLong().coerceIn(50L, 3000L)
        dispatch(path, durationMs = duration)
        com.bytrat.core.diag.DiagLog.onGesture("swipe", x1, y1, x2, y2, durationMs = duration)
    }

    /** Long press (~700 ms) at point (nx, ny). */
    fun longPress(nx: Float, ny: Float) {
        if (nx < 0f || nx > 1f || ny < 0f || ny > 1f) return
        val path = Path().apply {
            val (px, py) = physicalPx(nx, ny) ?: return
            val jx = 2f + RANDOM.nextFloat() * 5f
            val jy = 2f + RANDOM.nextFloat() * 5f
            moveTo(px, py)
            lineTo(px + jx, py + jy)
        }
        val duration = 620L + RANDOM.nextInt(260)
        dispatch(path, durationMs = duration)
        com.bytrat.core.diag.DiagLog.onGesture("long_press", nx, ny, durationMs = duration)
    }

    private fun Random.nextSign(): Float = if (nextBoolean()) 1f else -1f

    // ------------------------------------------------------------------ helpers

    private fun physicalPx(nx: Float, ny: Float): Pair<Float, Float>? {
        val svc = synchronized(lock) { service } ?: return null
        val wm = svc.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return null
        val b = wm.currentWindowMetrics.bounds
        val w = b.width().toFloat()
        val h = b.height().toFloat()
        if (w <= 0f || h <= 0f) return null
        return (nx * w).coerceIn(0f, w - 1f) to (ny * h).coerceIn(0f, h - 1f)
    }

    private fun dispatch(path: Path, durationMs: Long) {
        val svc = synchronized(lock) { service } ?: return
        val stroke = android.accessibilityservice.GestureDescription
            .StrokeDescription(path, 0L, durationMs)
        val gesture = android.accessibilityservice.GestureDescription.Builder()
            .addStroke(stroke)
            .build()
        val hvncActive = HvncOverlay.isActive
        val run = Runnable {
            val dispatched = svc.dispatchGesture(
                gesture,
                object : AccessibilityService.GestureResultCallback() {
                    override fun onCompleted(g: android.accessibilityservice.GestureDescription?) {
                        if (hvncActive) HvncOverlay.setTouchable(true)
                    }
                    override fun onCancelled(g: android.accessibilityservice.GestureDescription?) {
                        if (hvncActive) HvncOverlay.setTouchable(true)
                    }
                },
                handler,
            )
            if (hvncActive) {
                if (!dispatched) {
                    // Gesture rejected synchronously — callback will never fire.
                    HvncOverlay.setTouchable(true)
                } else {
                    // Safety-net: restore touchable if callback never fires (OEM bug).
                    handler.postDelayed({ HvncOverlay.setTouchable(true) }, GESTURE_SAFETY_MS)
                }
            }
        }
        if (hvncActive) {
            HvncOverlay.setTouchable(false)
            handler.postDelayed(run, 200)
        } else {
            run.run()
        }
    }
}
