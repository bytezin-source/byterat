package com.bytrat.core.bg

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class KeepAlivePolicyTest {

    @Test
    fun wakeLockAndFocusHaveABoundedTimeout() {
        assertTrue(KeepAlivePolicy.WAKE_LOCK_TIMEOUT_MS in 5 * 60_000L..15 * 60_000L)
        assertTrue(KeepAlivePolicy.FOCUS_TIMEOUT_MS in 5 * 60_000L..15 * 60_000L)
    }

    @Test
    fun freshAnchorIsNotRenewed() {
        val now = 1_000_000L
        assertFalse(KeepAlivePolicy.isExpired(now, now + 1_000L))
    }

    @Test
    fun anchorExpiresAtTheTimeout() {
        val acquired = 5_000L
        assertFalse(KeepAlivePolicy.isExpired(acquired, acquired + KeepAlivePolicy.WAKE_LOCK_TIMEOUT_MS - 1))
        assertTrue(KeepAlivePolicy.isExpired(acquired, acquired + KeepAlivePolicy.WAKE_LOCK_TIMEOUT_MS))
    }

    @Test
    fun missingTimestampCountsAsExpired() {
        assertTrue(KeepAlivePolicy.isExpired(0L, 999L))
    }
}
