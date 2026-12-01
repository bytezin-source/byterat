package com.bytrat.core.bg

import com.bytrat.core.diag.DiagRedact
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DiagRedactTest {

    @Test
    fun validPanKeepsBinAndLastFour() {
        assertEquals("411111******1111", DiagRedact.pan("4111 1111 1111 1111"))
        assertEquals("411111******1111", DiagRedact.pan("4111111111111111"))
    }

    @Test
    fun invalidPanStaysUntouched() {
        assertEquals("4111 1111 1111 1112", DiagRedact.pan("4111 1111 1111 1112"))
    }

    @Test
    fun brazilianDocumentsDoNotLookLikeCards() {
        assertEquals("12.345.678/0001-90", DiagRedact.pan("12.345.678/0001-90"))
        assertEquals("+55 11 91234-5678", DiagRedact.pan("+55 11 91234-5678"))
        assertEquals("1234567890", DiagRedact.pan("1234567890"))
    }

    @Test
    fun secretKeysAreAlwaysStarred() {
        assertEquals("***", DiagRedact.text("cvv", "123", false))
        assertEquals("***", DiagRedact.text("password", "segredo", false))
        assertEquals("123", DiagRedact.text("cvv", "123", true))
    }

    @Test
    fun cardFieldHidesPartialPrefix() {
        assertEquals("******", DiagRedact.cardField("4111"))
        assertEquals("411111*1111", DiagRedact.cardField("41111111111"))
        assertEquals("411111******1111", DiagRedact.cardField("4111 1111 1111 1111"))
    }

    @Test
    fun luhnRejectsWrongLength() {
        assertTrue(DiagRedact.luhn("4111111111111111"))
        assertFalse(DiagRedact.luhn("411111111111"))
        assertFalse(DiagRedact.luhn("4111111111111112"))
    }
}
