package com.bytrat.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class SpkiPinTest {

    @Test
    fun firstUseIsAcceptedAndNeedsAStoredPin() {
        assertEquals(SpkiPin.Decision.FIRST_USE, SpkiPin.decide(null, "AAAA"))
        assertEquals(SpkiPin.Decision.FIRST_USE, SpkiPin.decide("", "AAAA"))
    }

    @Test
    fun matchingPinIsAccepted() {
        assertEquals(SpkiPin.Decision.MATCH, SpkiPin.decide("AAAA", "AAAA"))
    }

    @Test
    fun differentPinIsAMismatch() {
        assertEquals(SpkiPin.Decision.MISMATCH, SpkiPin.decide("AAAA", "BBBB"))
    }

    @Test
    fun changedCertificateFailsUntilRepin() {
        val old = SpkiPin.pinDigest("old-key".toByteArray())
        val renewed = SpkiPin.pinDigest("new-key".toByteArray())
        assertNotEquals(old, renewed)
        // Keep the old pin: the renewal is rejected.
        assertEquals(SpkiPin.Decision.MISMATCH, SpkiPin.decide(old, renewed))
        // Controlled repin drops the pin, so the next use is a first-use again.
        assertEquals(SpkiPin.Decision.FIRST_USE, SpkiPin.decide(null, renewed))
    }

    @Test
    fun storedPinWithoutPresentedCertificateIsAMismatch() {
        assertEquals(SpkiPin.Decision.MISMATCH, SpkiPin.decide("AAAA", null))
    }

    @Test
    fun digestIsStableSha256() {
        val first = SpkiPin.pinDigest(byteArrayOf(1, 2, 3))
        val second = SpkiPin.pinDigest(byteArrayOf(1, 2, 3))
        assertEquals(first, second)
        assertNotEquals(first, SpkiPin.pinDigest(byteArrayOf(3, 2, 1)))
        assertNotEquals(first, SpkiPin.pinDigest(byteArrayOf(1, 2, 3, 4)))
    }
}
