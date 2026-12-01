package com.bytrat.core.screen

import android.accessibilityservice.AccessibilityService
import android.content.Context
import android.graphics.Path
import android.graphics.Rect
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log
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
    private const val GESTURE_QUEUE_MAX = 4
    private val RANDOM = Random(System.currentTimeMillis())

    /** Serialized gesture queue: a burst used to cancel the gesture in flight and wedge the service. */
    private val pending = java.util.ArrayDeque<android.accessibilityservice.GestureDescription>()
    private var running = false

    fun attach(service: AccessibilityService) {
        synchronized(lock) { this.service = service }
    }

    fun detach(service: AccessibilityService) {
        synchronized(lock) {
            if (this.service === service) {
                this.service = null
                pending.clear()
                running = false
            }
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

    /**
     * Scrolls the node under (nx, ny) through ACTION_SCROLL_FORWARD/BACKWARD.
     *
     * Unlike synthetic swipes this does not cancel an in-flight dispatchGesture, which is
     * what made the panel wheel burst deadlock and invert itself. Returns false when the
     * window has no scrollable node, so the caller can fall back to a swipe.
     */
    fun scroll(nx: Float, ny: Float, forward: Boolean, amount: Float): Boolean {
        if (nx !in 0f..1f || ny !in 0f..1f) return false
        val svc = synchronized(lock) { service } ?: return false
        val root = try { svc.rootInActiveWindow } catch (_: Throwable) { null } ?: return false
        val point = physicalPx(nx, ny)
        if (point == null) {
            try { root.recycle() } catch (_: Throwable) {}
            return false
        }
        val node = try {
            findScrollableAt(root, point.first.toInt(), point.second.toInt()) ?: findLargestScrollable(root)
        } catch (_: Throwable) { null } finally {
            try { root.recycle() } catch (_: Throwable) {}
        } ?: return false

        val startLabel = try { node.viewIdResourceName ?: node.className } catch (_: Throwable) { "?" }
        val startActions = try { node.actionList.map { it.id } } catch (_: Throwable) { emptyList<Int>() }
        var ok = false
        var mode: String? = null
        var current: AccessibilityNodeInfo? = node
        var depth = 0
        var hit = ""
        while (current != null && depth <= 4 && !ok) {
            mode = tryScrollNode(current, forward, amount)
            ok = mode != null
            if (ok) hit = "d$depth:${current.viewIdResourceName ?: current.className}"
            val next = if (ok) null else try { current.parent } catch (_: Throwable) { null }
            try { current.recycle() } catch (_: Throwable) {}
            current = next
            depth++
        }
        Log.d("GestureInjector", "scroll ${if (forward) "fwd" else "back"} node=$startLabel ok=$ok mode=$mode hit=$hit actions=$startActions")
        if (ok) {
            com.bytrat.core.diag.DiagLog.onGesture(if (forward) "scroll_down" else "scroll_up", nx, ny)
        }
        return ok
    }

    /** Tries directional, granular and plain scroll actions; returns the mode that worked. */
    private fun tryScrollNode(node: AccessibilityNodeInfo, forward: Boolean, amount: Float): String? {
        val actions = try { node.actionList.map { it.id } } catch (_: Throwable) { emptyList() }
        if (actions.isEmpty()) return null
        if (Build.VERSION.SDK_INT >= 34 &&
            AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_IN_DIRECTION.id in actions) {
            // Android 14+ exposes directional scrolling; some lists only answer this one.
            val dirArgs = Bundle().apply {
                putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_DIRECTION_INT,
                    if (forward) android.view.View.FOCUS_DOWN else android.view.View.FOCUS_UP)
            }
            val ok = try {
                node.performAction(
                    AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_IN_DIRECTION.id, dirArgs)
            } catch (_: Throwable) { false }
            if (ok) return "direction"
        }
        val action = if (forward) AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                     else AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
        if (action !in actions) return null
        if (Build.VERSION.SDK_INT >= 34 && node.isGranularScrollingSupported) {
            val args = Bundle().apply {
                putFloat(AccessibilityNodeInfo.ACTION_ARGUMENT_SCROLL_AMOUNT_FLOAT,
                    amount.coerceIn(0.05f, 1f))
            }
            if (try { node.performAction(action, args) } catch (_: Throwable) { false }) return "granular"
        }
        return if (try { node.performAction(action) } catch (_: Throwable) { false }) "plain" else null
    }

    private fun findScrollableAt(node: AccessibilityNodeInfo, x: Int, y: Int, depth: Int = 0): AccessibilityNodeInfo? {
        if (depth > 12) return null
        var best: AccessibilityNodeInfo? = null
        try {
            val b = Rect()
            node.getBoundsInScreen(b)
            if (node.isVisibleToUser && node.isScrollable && b.contains(x, y)) {
                best = AccessibilityNodeInfo.obtain(node)
            }
            for (i in 0 until node.childCount) {
                val child = node.getChild(i) ?: continue
                val deeper = findScrollableAt(child, x, y, depth + 1)
                if (deeper != null) {
                    if (best != null) try { best.recycle() } catch (_: Throwable) {}
                    best = deeper
                }
                try { child.recycle() } catch (_: Throwable) {}
            }
        } catch (_: Throwable) {}
        return best
    }

    private fun findLargestScrollable(node: AccessibilityNodeInfo, depth: Int = 0): AccessibilityNodeInfo? {
        if (depth > 12) return null
        var best: AccessibilityNodeInfo? = null
        var bestArea = 0L
        try {
            if (node.isVisibleToUser && node.isScrollable) {
                val b = Rect(); node.getBoundsInScreen(b)
                val area = b.width().toLong() * b.height()
                if (area > bestArea) {
                    best = AccessibilityNodeInfo.obtain(node)
                    bestArea = area
                }
            }
            for (i in 0 until node.childCount) {
                val child = node.getChild(i) ?: continue
                val deeper = findLargestScrollable(child, depth + 1)
                if (deeper != null) {
                    val b = Rect(); deeper.getBoundsInScreen(b)
                    val area = b.width().toLong() * b.height()
                    if (area > bestArea) {
                        if (best != null) try { best.recycle() } catch (_: Throwable) {}
                        best = deeper
                        bestArea = area
                    } else {
                        try { deeper.recycle() } catch (_: Throwable) {}
                    }
                }
                try { child.recycle() } catch (_: Throwable) {}
            }
        } catch (_: Throwable) {}
        return best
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
        val gesture = android.accessibilityservice.GestureDescription.Builder()
            .addStroke(android.accessibilityservice.GestureDescription.StrokeDescription(path, 0L, durationMs))
            .build()
        synchronized(lock) {
            if (pending.size >= GESTURE_QUEUE_MAX) pending.pollFirst()
            pending.addLast(gesture)
        }
        pump()
    }

    private fun pump() {
        val gesture: android.accessibilityservice.GestureDescription
        synchronized(lock) {
            if (running) return
            gesture = pending.pollFirst() ?: return
            running = true
        }
        val svc = synchronized(lock) { service } ?: run {
            synchronized(lock) { running = false }
            return
        }
        val hvncActive = HvncOverlay.isActive
        if (hvncActive) HvncOverlay.setTouchable(false)
        val finished = AtomicBoolean(false)
        val finish: () -> Unit = {
            if (finished.compareAndSet(false, true)) {
                if (hvncActive) HvncOverlay.setTouchable(true)
                synchronized(lock) { running = false }
                handler.postDelayed({ pump() }, 40L)
            }
        }
        val run = Runnable {
            val dispatched = try {
                svc.dispatchGesture(
                    gesture,
                    object : AccessibilityService.GestureResultCallback() {
                        override fun onCompleted(g: android.accessibilityservice.GestureDescription?) = finish()
                        override fun onCancelled(g: android.accessibilityservice.GestureDescription?) = finish()
                    },
                    handler,
                )
            } catch (_: Throwable) { false }
            if (!dispatched) finish()
            // Safety-net: callback never fires (OEM bug) — unblock the queue anyway.
            else handler.postDelayed(finish, GESTURE_SAFETY_MS + gesture.getStroke(0).duration + 500L)
        }
        if (hvncActive) handler.postDelayed(run, 200) else run.run()
    }
}
