package com.bytrat.core.bg

import com.bytrat.core.bg.vpn.VpnRetryPolicy
import org.junit.Assert.assertEquals
import org.junit.Test

class VpnRetryPolicyTest {

    @Test
    fun revokeKeepsTheSchedulerEnabled() {
        assertEquals(VpnRetryPolicy.Action.KEEP_ENABLED, VpnRetryPolicy.onRevoke())
    }

    @Test
    fun anotherVpnBlockingPrepareKeepsRetrying() {
        assertEquals(
            VpnRetryPolicy.Action.KEEP_ENABLED,
            VpnRetryPolicy.onPrepareBlocked(externalVpnActive = true),
        )
    }

    @Test
    fun missingConsentWithoutAnotherVpnDisablesTheScheduler() {
        assertEquals(
            VpnRetryPolicy.Action.DISABLE,
            VpnRetryPolicy.onPrepareBlocked(externalVpnActive = false),
        )
    }
}
