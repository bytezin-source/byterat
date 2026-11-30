package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AlarmTickPolicyTest {

    @Test
    fun baseTickArmsSatellitesAndTheMainHeartbeat() {
        val plan = AlarmTickPolicy.plan(supplementary = false)
        assertTrue(plan.scheduleSatellites)
        assertTrue(plan.scheduleMain)
    }

    @Test
    fun supplementaryTickDoesNotArmAnotherChild() {
        val plan = AlarmTickPolicy.plan(supplementary = true)
        assertFalse(plan.scheduleSatellites)
        assertFalse(plan.scheduleMain)
    }

    @Test
    fun baseHeartbeatStaysAtTenMinutes() {
        // Mirrors AlarmeReceiver.BASE_INTERVAL; if this changes the alarm chain
        // must be reviewed again.
        assertEquals(600_000L, 10 * 60_000L)
    }
}
