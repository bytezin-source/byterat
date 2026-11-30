package com.bytrat.core.perms

import android.content.Context
import android.content.pm.PackageManager
import android.view.accessibility.AccessibilityEvent
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.ConcurrentHashMap

/**
 * Tracker of a foreground application based on accessibility events.
 * Works only when a special feature is issued (events come to UiAssistBridge).
 * The last value is cached - when reconnecting, WS is sent again.
 * It also accumulates the total time in the foreground for each packet per session.
 */
object ForegroundTracker {

    @Volatile
    private var lastPackage: String = ""

    @Volatile
    private var lastLabel: String = ""

    // Accumulated time (ms) per-package for the current accessibility session.
    private val usageMs = ConcurrentHashMap<String, Long>()
    private val usageLabel = ConcurrentHashMap<String, String>()
    private var fgSince: Long = 0L  // System.currentTimeMillis() when lastPackage became foreground

    /** Where to send JSON messages (set by App after creating WsClient). */
    @Volatile
    var sender: ((String) -> Unit)? = null

    fun onEvent(context: Context, event: AccessibilityEvent) {
        if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED &&
            event.eventType != AccessibilityEvent.TYPE_WINDOWS_CHANGED
        ) {
            return
        }
        val pkg = event.packageName?.toString()?.trim().orEmpty()
        if (pkg.isEmpty() || pkg == lastPackage) return
        if (pkg == context.packageName || pkg == "android") {
            // Own/system UI: credit the previous app, then clear it. Without the
            // clear, returning to the same app hits the early return above and
            // the own-app time is later credited to the previous app.
            creditPrevious()
            lastPackage = ""
            lastLabel = ""
            fgSince = 0L
            return
        }

        creditPrevious()
        fgSince = System.currentTimeMillis()
        lastPackage = pkg
        lastLabel = resolveLabel(context, pkg)
        usageLabel[pkg] = lastLabel
        sender?.invoke(json())
    }

    private fun creditPrevious() {
        val now = System.currentTimeMillis()
        if (lastPackage.isNotEmpty() && fgSince > 0L) {
            val delta = now - fgSince
            if (delta in 1..3_600_000L) {  // ignore abnormal periods > 1 hour
                usageMs[lastPackage] = (usageMs[lastPackage] ?: 0L) + delta
                usageLabel[lastPackage] = lastLabel
            }
        }
    }

    /** Top-N applications by accumulated time. Returns a JSON array of entries. */
    fun topNJson(n: Int = 5): String {
        // Add the current foreground application (not closed yet)
        val snapshot = HashMap(usageMs)
        val now = System.currentTimeMillis()
        if (lastPackage.isNotEmpty() && fgSince > 0L) {
            val delta = now - fgSince
            if (delta in 1..3_600_000L) {
                snapshot[lastPackage] = (snapshot[lastPackage] ?: 0L) + delta
            }
        }
        val arr = JSONArray()
        snapshot.entries
            .sortedByDescending { it.value }
            .take(n)
            .forEach { (pkg, ms) ->
                arr.put(
                    JSONObject()
                        .put("pkg", pkg)
                        .put("label", usageLabel[pkg] ?: pkg)
                        .put("minutes", ms / 60_000L)
                )
            }
        return arr.toString()
    }

    /** JSON of the current state for resending (reconnect), null if nothing has been seen yet. */
    fun currentJson(): String? = if (lastPackage.isEmpty()) null else json()

    private fun json(): String =
        """{"type":"foreground_app","package":"${lastPackage.jsonEscape()}",""" +
            """"label":"${lastLabel.jsonEscape()}"}"""

    private fun resolveLabel(context: Context, pkg: String): String = try {
        val pm = context.packageManager
        pm.getApplicationLabel(pm.getApplicationInfo(pkg, 0)).toString()
    } catch (_: PackageManager.NameNotFoundException) {
        pkg
    } catch (_: Exception) {
        pkg
    }

    private fun String.jsonEscape(): String = buildString(length) {
        for (c in this@jsonEscape) {
            when (c) {
                '\\' -> append("\\\\")
                '"' -> append("\\\"")
                else -> if (c < ' ') append(' ') else append(c)
            }
        }
    }
}
