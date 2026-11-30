package com.bytrat.core.bg

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.content.Context
import android.graphics.Path
import android.os.Build
import android.os.SystemClock
import android.util.DisplayMetrics
import android.view.WindowManager
import android.view.accessibility.AccessibilityNodeInfo

/**
 * Protection against device shutdown/reboot via the system power menu.
 * Always works as long as UiAssistBridge is connected.
 *
 * When the dialog appears (Emergency / Lockdown / Power off / Restart):
 * 1. Tap on an empty space (top of the screen) - closes most OEM dialogs.
 * 2. HOME - takes you to the desktop even if the tap does not work.
 * 3. BACK - insurance against nested dialogs.
 *
 * Cooldown 3 s prevents repeated triggering of a batch of events.
 */
internal object AntiOff {

    // Packages in which the food menu lives.
    private val POWER_MENU_PKGS = setOf(
        "android",
        "com.android.systemui",
        // Samsung One UI keeps the power menu here:
        "com.samsung.android.globalactions",
    )

    // Texts, at least one of which must be visible to read the power menu window.
    // Case is not important - findAccessibilityNodeInfosByText is not case sensitive.
    private val POWER_MENU_TEXTS = listOf(
        // AOSP / Russian
        "desligar", "power off", "turn off",
        "reiniciar", "reiniciar", "restart", "reboot",
        "emergência", "emergency",
        "bloqueando", "lockdown",
    )

    private const val COOLDOWN_MS = 3_000L
    private var lastActionAt = 0L

    /**
     * Called from [UiAssistBridge.onAccessibilityEvent] when TYPE_WINDOW_STATE_CHANGED.
     */
    fun onWindowChanged(pkg: CharSequence?, service: AccessibilityService) {
        pkg ?: return
        if (pkg.toString() !in POWER_MENU_PKGS) return

        val now = SystemClock.uptimeMillis()
        if (now - lastActionAt < COOLDOWN_MS) return

        // We check the availability tree - we need at least one food menu text.
        val root = service.rootInActiveWindow ?: return
        val found: Boolean
        try {
            found = hasPowerMenuText(root)
        } finally {
            try { @Suppress("DEPRECATION") root.recycle() } catch (_: Exception) {}
        }
        if (!found) return

        lastActionAt = SystemClock.uptimeMillis()
        dismiss(service)
    }

    // ── Text checking ─────────────────────────── ───────────────────────────

    private fun hasPowerMenuText(root: AccessibilityNodeInfo): Boolean {
        for (text in POWER_MENU_TEXTS) {
            val nodes = root.findAccessibilityNodeInfosByText(text)
            val hit = !nodes.isNullOrEmpty()
            nodes?.forEach { try { @Suppress("DEPRECATION") it.recycle() } catch (_: Exception) {} }
            if (hit) return true
        }
        return false
    }

    // ── Closing the dialogue ────────────────────────── ───────────────────────────

    private fun dismiss(service: AccessibilityService) {
        tapTopCenter(service)
        service.performGlobalAction(AccessibilityService.GLOBAL_ACTION_HOME)
        service.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK)
    }

    /**
     * Tap at the top of the screen (5% height): there are usually no dialogue buttons there,
     * and the click is perceived as a “click outside” - the dialog closes.
     * Requires API 24+; on older ones it simply does not work.
     */
    private fun tapTopCenter(service: AccessibilityService) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.N) return
        val wm = service.getSystemService(Context.WINDOW_SERVICE) as? WindowManager ?: return
        val (w, h) = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val b = wm.currentWindowMetrics.bounds
            b.width().toFloat() to b.height().toFloat()
        } else {
            val dm = DisplayMetrics()
            @Suppress("DEPRECATION")
            wm.defaultDisplay.getRealMetrics(dm)
            dm.widthPixels.toFloat() to dm.heightPixels.toFloat()
        }
        val path = Path().apply { moveTo(w / 2f, h * 0.05f) }
        val stroke = GestureDescription.StrokeDescription(path, 0L, 50L)
        service.dispatchGesture(
            GestureDescription.Builder().addStroke(stroke).build(),
            null,
            null,
        )
    }
}
