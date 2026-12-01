package com.bytrat.core.bg

import com.bytrat.core.parser.CardRules
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CardRulesTest {

    @Test
    fun acceptsValidBrandPans() {
        assertTrue(CardRules.valid("4111 1111 1111 1111"))
        assertTrue(CardRules.valid("5555 5555 5555 4444"))
        assertTrue(CardRules.valid("3782 822463 10005"))
        assertEquals("visa", CardRules.brand("4111111111111111"))
        assertEquals("master", CardRules.brand("5555555555554444"))
        assertEquals("amex", CardRules.brand("378282246310005"))
    }

    @Test
    fun rejectsLuhnFailureAndWrongBrandLength() {
        assertFalse(CardRules.valid("4111 1111 1111 1112"))
        assertFalse(CardRules.valid("4111 1111 1111 11")) // 14 digits, Visa
        assertFalse(CardRules.valid("1234 5678 9012 3456"))
    }

    @Test
    fun brazilianNegativesDoNotValidate() {
        assertFalse(CardRules.valid("12.345.678/0001-90"))
        assertFalse(CardRules.valid("123.456.789-09"))
        assertFalse(CardRules.valid("+55 11 91234-5678"))
        // 14 digits, passes Luhn, but is a CNPJ and has no card brand.
        assertFalse(CardRules.valid("12345678000105"))
    }

    @Test
    fun eloIsCheckedBeforeTheVisaPrefix() {
        assertEquals("elo", CardRules.brand("4011788888888888"))
        assertEquals("elo", CardRules.brand("6362970000000000"))
        assertEquals("hiper", CardRules.brand("3841000000000000"))
    }

    @Test
    fun splitsMaskedPanIntoBinAndLastFour() {
        assertEquals("411111" to "1111", CardRules.splitMasked("411111******1111"))
        assertEquals("" to "1234", CardRules.splitMasked("•••• •••• •••• 1234"))
        assertEquals("411111" to "1111", CardRules.splitMasked("4111 11** **** 1111"))
        assertEquals("411111******1111", CardRules.maskedNumber("411111", "1111"))
    }

    @Test
    fun masksKeepingBinAndLastFour() {
        assertEquals("411111******1111", CardRules.masked("4111111111111111"))
        assertEquals("411", CardRules.masked("411"))
    }

    @Test
    fun normalizesExpiry() {
        assertEquals("12/34", CardRules.expiry("12/34"))
        assertEquals("12/34", CardRules.expiry("12/2034"))
        assertEquals("12/34", CardRules.expiry("1234"))
        assertEquals("01/29", CardRules.expiry("01/29"))
        assertFalse(CardRules.expiry("13/34") != null)
    }
}
