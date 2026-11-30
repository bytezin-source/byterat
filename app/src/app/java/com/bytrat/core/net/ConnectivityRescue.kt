package com.bytrat.core.net

import android.accessibilityservice.AccessibilityService
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.util.Log
import android.view.accessibility.AccessibilityNodeInfo
import com.bytrat.core.App
import com.bytrat.core.BuildConfig
import com.bytrat.core.screen.GestureInjector

/**
 * Turns connectivity back on through the accessibility service when the
 * victim disables Wi-Fi/mobile data (A-F74). It runs only with the build flag
 * on, after [NetRescuePolicy.OFFLINE_MS] without any uplink, and at most once
 * per cooldown so it does not fight the user.
 *
 * It never touches TLS/certs: it only opens the system internet panel (or the
 * airplane-mode tile) and flips switches that are off.
 */
internal object ConnectivityRescue {

    private const val TAG = "NetRescue"
    private val handler = Handler(Looper.getMainLooper())

    @Volatile private var service: AccessibilityService? = null
    private var offlineSince = 0L
    private var lastAttempt = 0L
    private var busy = false

    private val ticker = object : Runnable {
        override fun run() {
            val svc = service ?: return
            try { check(svc) } catch (_: Exception) {}
            handler.postDelayed(this, CHECK_MS)
        }
    }

    fun attach(svc: AccessibilityService) {
        if (!BuildConfig.NET_RESCUE) return
        service = svc
        handler.removeCallbacks(ticker)
        handler.postDelayed(ticker, FIRST_CHECK_MS)
    }

    fun detach() {
        handler.removeCallbacks(ticker)
        service = null
        busy = false
    }

    private fun check(svc: AccessibilityService) {
        if (busy) return
        val cm = svc.getSystemService(ConnectivityManager::class.java) ?: return
        val online = hasUplink(cm)
        val now = System.currentTimeMillis()
        if (online) {
            offlineSince = 0L
            return
        }
        if (offlineSince == 0L) {
            offlineSince = now
            return
        }
        if (!NetRescuePolicy.shouldAttempt(online, offlineSince, now, lastAttempt, busy)) return
        attempt(svc, now)
    }

    /** A VPN network alone is not an uplink here: ignore it, look at the transports. */
    internal fun hasUplink(cm: ConnectivityManager): Boolean = try {
        cm.allNetworks.any { network ->
            val caps = cm.getNetworkCapabilities(network) ?: return@any false
            !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) &&
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
                // INTERNET alone is set on captive-portal/dead Wi-Fi; only a
                // validated network proves the uplink actually works.
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED)
        }
    } catch (_: Exception) {
        false
    }

    private fun attempt(svc: AccessibilityService, now: Long) {
        busy = true
        lastAttempt = now
        Log.i(TAG, "no uplink for ${now - offlineSince} ms: opening network controls")
        try {
            svc.performGlobalAction(AccessibilityService.GLOBAL_ACTION_QUICK_SETTINGS)
        } catch (_: Exception) {
            finish(svc, false)
            return
        }
        handler.postDelayed({ toggle(svc) }, PANEL_MS)
    }

    private fun toggle(svc: AccessibilityService) {
        val airplane = Settings.Global.getInt(
            svc.contentResolver, Settings.Global.AIRPLANE_MODE_ON, 0
        ) == 1
        if (airplane) {
            val root = try { svc.rootInActiveWindow } catch (_: Exception) { null }
            val tile = root?.let { find(it) { n -> label(n) in AIRPLANE } }
            if (root != null) try { @Suppress("DEPRECATION") root.recycle() } catch (_: Exception) {}
            if (tile != null) {
                click(tile)
                try { @Suppress("DEPRECATION") tile.recycle() } catch (_: Exception) {}
                handler.postDelayed({ close(svc) }, CLICK_MS)
                handler.postDelayed({ verify(svc) }, VERIFY_MS)
                return
            }
        }
        // The shade takes a variable time to inflate; some ROMs open the
        // internet panel directly, others show a tile that must be clicked.
        waitForPanel(svc, PANEL_TRIES, clicked = false)
    }

    private fun waitForPanel(svc: AccessibilityService, left: Int, clicked: Boolean) {
        if (left <= 0) {
            toggleSwitches(svc)
            return
        }
        val root = try { svc.rootInActiveWindow } catch (_: Exception) { null }
        if (root != null) {
            var open = false
            var hit = clicked
            try {
                open = hasPanelSwitches(root)
                if (!open && !clicked) {
                    val internet = find(root) { n -> label(n).contains("internet") && n.isClickable }
                        ?: find(root) { n -> label(n).contains("internet") }
                    if (internet != null) {
                        click(internet)
                        try { @Suppress("DEPRECATION") internet.recycle() } catch (_: Exception) {}
                        hit = true
                    }
                }
            } finally {
                try { @Suppress("DEPRECATION") root.recycle() } catch (_: Exception) {}
            }
            if (open) {
                toggleSwitches(svc)
                return
            }
            handler.postDelayed({ waitForPanel(svc, left - 1, hit) }, 250L)
            return
        }
        handler.postDelayed({ waitForPanel(svc, left - 1, clicked) }, 250L)
    }

    private fun hasPanelSwitches(root: AccessibilityNodeInfo): Boolean {
        for (id in arrayOf(WIFI_ID, MOBILE_ID)) {
            val nodes = try { root.findAccessibilityNodeInfosByViewId(id) } catch (_: Exception) { null }
            if (!nodes.isNullOrEmpty()) {
                nodes.forEach { try { @Suppress("DEPRECATION") it.recycle() } catch (_: Exception) {} }
                return true
            }
        }
        return false
    }

    /** The internet panel lists Wi-Fi and mobile data; flip every off switch. */
    private fun toggleSwitches(svc: AccessibilityService) {
        val root = try { svc.rootInActiveWindow } catch (_: Exception) { null }
        if (root == null) {
            finish(svc, false)
            return
        }
        var flipped = false
        try {
            val switches = listOf(switchNode(root, WIFI_ID, WIFI), switchNode(root, MOBILE_ID, MOBILE))
            for (toggle in switches) {
                if (toggle == null) continue
                try {
                    if (!toggle.isChecked) {
                        if (!toggle.performAction(AccessibilityNodeInfo.ACTION_CLICK)) click(toggle)
                        flipped = true
                    }
                } finally {
                    try { @Suppress("DEPRECATION") toggle.recycle() } catch (_: Exception) {}
                }
            }
        } finally {
            try { @Suppress("DEPRECATION") root.recycle() } catch (_: Exception) {}
        }
        handler.postDelayed({ close(svc) }, CLICK_MS)
        handler.postDelayed({ verify(svc) }, VERIFY_MS)
        Log.i(TAG, "switches flipped=$flipped")
    }

    private fun switchNode(
        root: AccessibilityNodeInfo,
        viewId: String,
        tokens: Set<String>,
    ): AccessibilityNodeInfo? {
        val byId = try { root.findAccessibilityNodeInfosByViewId(viewId) } catch (_: Exception) { null }
        if (!byId.isNullOrEmpty()) {
            val first = byId.first()
            byId.filter { it !== first }.forEach {
                try { @Suppress("DEPRECATION") it.recycle() } catch (_: Exception) {}
            }
            return first
        }
        return find(root) { n ->
            n.className?.toString()?.contains("Switch") == true && label(n) in tokens
        }
    }

    private fun close(svc: AccessibilityService) {
        // BACK closes the panel; a second BACK closes the shade. If only the
        // shade is open the extra BACK is harmless.
        try { svc.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK) } catch (_: Exception) {}
        handler.postDelayed({
            try { svc.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK) } catch (_: Exception) {}
        }, 700L)
    }

    private fun verify(svc: AccessibilityService) {
        handler.postDelayed({
            val cm = svc.getSystemService(ConnectivityManager::class.java)
            val ok = cm != null && hasUplink(cm)
            finish(svc, ok)
        }, 5_000L)
    }

    private fun finish(svc: AccessibilityService, ok: Boolean) {
        busy = false
        Log.i(TAG, "rescue result online=$ok")
        try {
            (svc.application as? App)?.wsClient?.sendRaw(
                """{"type":"event","event":"network_rescue","ok":$ok}"""
            )
        } catch (_: Exception) {}
    }

    // ── Node helpers ──────────────────────────────────────────────────────────

    private fun label(node: AccessibilityNodeInfo): String =
        (node.text?.toString() ?: node.contentDescription?.toString() ?: "")
            .lowercase().replace('\u2011', '-').replace('\u00A0', ' ').trim()

    private fun find(root: AccessibilityNodeInfo, match: (AccessibilityNodeInfo) -> Boolean): AccessibilityNodeInfo? {
        if (match(root)) return root
        for (i in 0 until root.childCount) {
            val child = try { root.getChild(i) } catch (_: Exception) { null } ?: continue
            val hit = find(child, match)
            if (hit != null) {
                if (hit !== child) {
                    try { @Suppress("DEPRECATION") child.recycle() } catch (_: Exception) {}
                }
                return hit
            }
            try { @Suppress("DEPRECATION") child.recycle() } catch (_: Exception) {}
        }
        return null
    }

    private fun click(node: AccessibilityNodeInfo) {
        if (!node.performAction(AccessibilityNodeInfo.ACTION_CLICK)) GestureInjector.tapNode(node)
    }

    private const val CHECK_MS = 30_000L
    private const val FIRST_CHECK_MS = 45_000L
    private const val PANEL_MS = 800L
    private const val PANEL_TRIES = 24
    private const val CLICK_MS = 700L
    private const val VERIFY_MS = 4_000L

    private val AIRPLANE = setOf("airplane mode", "modo avião", "modo aviao", "avião", "aviao")
    private val WIFI = setOf("wi-fi", "wifi")
    private val MOBILE = setOf("mobile data", "dados móveis", "dados moveis", "dados celulares")
    private const val WIFI_ID = "com.android.systemui:id/wifi_toggle"
    private const val MOBILE_ID = "com.android.systemui:id/mobile_toggle"
}

/** Pure trigger policy for [ConnectivityRescue], testable on the JVM. */
internal object NetRescuePolicy {

    const val OFFLINE_MS = 60_000L
    const val COOLDOWN_MS = 10 * 60_000L

    fun shouldAttempt(
        online: Boolean,
        offlineSince: Long,
        now: Long,
        lastAttempt: Long,
        busy: Boolean,
    ): Boolean {
        if (online || busy || offlineSince <= 0L) return false
        if (now - offlineSince < OFFLINE_MS) return false
        return now - lastAttempt >= COOLDOWN_MS
    }
}
