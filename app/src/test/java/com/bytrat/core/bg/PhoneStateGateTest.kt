package com.bytrat.core.bg

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PhoneStateGateTest {

    @Test
    fun ringingOffhookAndIdleAreAccepted() {
        assertTrue(PhoneStateGate.accept("RINGING"))
        assertTrue(PhoneStateGate.accept("OFFHOOK"))
        assertTrue(PhoneStateGate.accept("IDLE"))
    }

    @Test
    fun missingOrUnknownStateIsRejected() {
        assertFalse(PhoneStateGate.accept(null))
        assertFalse(PhoneStateGate.accept(""))
        assertFalse(PhoneStateGate.accept("SOMETHING"))
        assertFalse(PhoneStateGate.accept("ringing"))
    }
}
