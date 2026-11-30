package com.bytrat.core.browser

import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo
import java.util.concurrent.ConcurrentHashMap

/**
 * Intercepts URLs/search requests from the browser address bar via accessibility.
 * Sends {"type":"browser","pkg":"...","url":"..."} every time the address changes.
 * Deduplication: The same URL from the same package is not duplicated during DEDUP_MS.
 */
object BrowserWatcher {

    // Browser package → resource-id of its address bar
    private val BROWSERS: Map<String, String> = mapOf(
        "com.android.chrome"           to "com.android.chrome:id/url_bar",
        "com.chrome.beta"              to "com.chrome.beta:id/url_bar",
        "com.chrome.dev"               to "com.chrome.dev:id/url_bar",
        "com.chrome.canary"            to "com.chrome.canary:id/url_bar",
        "org.mozilla.firefox"          to "org.mozilla.firefox:id/mozac_browser_toolbar_url_view",
        "org.mozilla.fenix"            to "org.mozilla.fenix:id/mozac_browser_toolbar_url_view",
        "com.microsoft.emmx"           to "com.microsoft.emmx:id/url_bar",
        "com.sec.android.app.sbrowser" to "com.sec.android.app.sbrowser:id/location_bar_edit_text",
        "com.yandex.browser"           to "com.yandex.browser:id/bro_omnibar_address_title_text",
        "com.opera.browser"            to "com.opera.browser:id/url_field",
        "com.opera.mini.native"        to "com.opera.mini.native:id/url_field",
        "com.brave.browser"            to "com.brave.browser:id/url_bar",
        "com.vivaldi.browser"          to "com.vivaldi.browser:id/url_bar",
        "com.kiwibrowser.browser"      to "com.kiwibrowser.browser:id/url_bar",
    )

    @Volatile var sender: ((String) -> Unit)? = null

    // pkg → (last url, time of sending)
    private val lastSent = ConcurrentHashMap<String, Pair<String, Long>>()
    private const val DEDUP_MS = 30_000L
    private const val MAX_CACHE = 32

    fun isBrowser(pkg: String): Boolean = pkg in BROWSERS

    fun onEvent(event: AccessibilityEvent, root: AccessibilityNodeInfo?) {
        root ?: return
        val pkg = event.packageName?.toString() ?: return
        val barId = BROWSERS[pkg] ?: return

        val url = extractUrl(root, barId) ?: return

        val now = System.currentTimeMillis()
        val prev = lastSent[pkg]
        if (prev != null && prev.first == url && now - prev.second < DEDUP_MS) return

        lastSent[pkg] = url to now
        // We don’t let the cache grow endlessly - we delete the oldest entry
        if (lastSent.size > MAX_CACHE) {
            lastSent.entries.minByOrNull { it.value.second }?.key?.let { lastSent.remove(it) }
        }

        sender?.invoke(buildJson(pkg, url))
    }

    private fun extractUrl(root: AccessibilityNodeInfo, barId: String): String? {
        val nodes = try {
            root.findAccessibilityNodeInfosByViewId(barId)
        } catch (_: Exception) {
            return null
        }
        val text = nodes?.mapNotNull { n ->
            val t = n.text?.toString()?.trim()
            @Suppress("DEPRECATION")
            try { n.recycle() } catch (_: Exception) {}
            t?.takeIf { it.isNotBlank() }
        }?.firstOrNull()
        return text
    }

    private fun buildJson(pkg: String, url: String): String =
        """{"type":"browser","pkg":"${pkg.esc()}","url":"${url.esc()}"}"""

    private fun String.esc() = buildString(length + 8) {
        for (c in this@esc) when (c) {
            '\\' -> append("\\\\")
            '"'  -> append("\\\"")
            '\n' -> append("\\n")
            '\r' -> append("\\r")
            else -> if (c < ' ') append(' ') else append(c)
        }
    }
}
