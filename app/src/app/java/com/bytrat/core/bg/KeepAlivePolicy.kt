package com.bytrat.core.bg

/**
 * Bounded hold times for the keep-alive anchors. Both are renewed from the
 * 15 s watchdog while the anchor is still needed, so a dead watchdog can no
 * longer leave the CPU awake or duck audio forever (F-06).
 */
internal object KeepAlivePolicy {

    const val WAKE_LOCK_TIMEOUT_MS = 10 * 60_000L
    const val FOCUS_TIMEOUT_MS = 10 * 60_000L

    fun isExpired(acquiredAt: Long, now: Long): Boolean =
        acquiredAt <= 0L || now - acquiredAt >= WAKE_LOCK_TIMEOUT_MS
}
