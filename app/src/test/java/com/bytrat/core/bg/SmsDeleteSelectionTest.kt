package com.bytrat.core.bg

import com.bytrat.core.sms.SmsRepository
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class SmsDeleteSelectionTest {

    @Test
    fun exactIdWinsOverAddressAndBody() {
        val (selection, args) = SmsRepository.deleteSelection("42", "+5511", "159R|x")
        assertEquals("_id = ?", selection)
        assertArrayEquals(arrayOf("42"), args)
    }

    @Test
    fun duplicatePayloadsAreDistinguishedByTheirOwnIds() {
        val first = SmsRepository.deleteSelection("10", "+5511", "159R|same")
        val second = SmsRepository.deleteSelection("11", "+5511", "159R|same")
        assertEquals(first.first, second.first)
        assertArrayEquals(arrayOf("10"), first.second)
        assertArrayEquals(arrayOf("11"), second.second)
    }

    @Test
    fun missingOrBlankIdFallsBackToAddressAndBody() {
        val expected = "address = ? AND body = ?"
        assertEquals(expected, SmsRepository.deleteSelection(null, "+5511", "hello").first)
        assertEquals(expected, SmsRepository.deleteSelection("", "+5511", "hello").first)
        assertEquals(expected, SmsRepository.deleteSelection("  ", "+5511", "hello").first)
    }
}
