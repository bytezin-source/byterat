package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class OnceGateTest {

    @Test
    fun firstVisitIsAllowed() {
        assertTrue(OnceGate().canShow("com.bank"))
    }

    @Test
    fun closingWithoutSubmitKeepsTheShot() {
        val gate = OnceGate()
        assertTrue(gate.canShow("com.bank"))
        // ✕/BACK: no markCompleted call.
        assertTrue(gate.canShow("com.bank"))
    }

    @Test
    fun submitConsumesOnlyThatPackage() {
        val gate = OnceGate()
        gate.markCompleted("com.bank")
        assertFalse(gate.canShow("com.bank"))
        assertTrue(gate.canShow("com.other"))
        assertEquals(1, gate.completedCount())
    }

    @Test
    fun resetRearmsTheCampaign() {
        val gate = OnceGate()
        gate.markCompleted("com.bank")
        gate.reset()
        assertTrue(gate.canShow("com.bank"))
    }
}
