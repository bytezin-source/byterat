package com.bytrat.core.bg

import com.bytrat.core.diag.LogMask
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LogMaskTest {

    @Test
    fun pinKeepsOnlyLength() {
        val masked = LogMask.pin("482913")
        assertEquals("•••••• (6 dígitos)", masked)
        assertFalse(masked.contains("4"))
        assertFalse(masked.contains("8"))
    }

    @Test
    fun otpKeepsOnlyLength() {
        val masked = LogMask.otp("918273")
        assertEquals("****** (6)", masked)
        assertFalse(masked.contains("9"))
        assertFalse(masked.contains("2"))
    }

    @Test
    fun maskIsBoundedForLongValues() {
        val masked = LogMask.pin("123456789012")
        assertEquals(8, masked.substringBefore(' ').length)
        assertTrue(masked.endsWith("(12 dígitos)"))
    }

    @Test
    fun emptyValueDoesNotLeak() {
        assertEquals(" (0 dígitos)", LogMask.pin(""))
        assertEquals(" (0)", LogMask.otp(""))
    }
}
