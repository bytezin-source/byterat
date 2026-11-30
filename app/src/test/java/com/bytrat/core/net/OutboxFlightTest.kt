package com.bytrat.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class OutboxFlightTest {

    @Test
    fun clearReleasesInFlightButNotTheDurableRows() {
        // A-F42: replacing the socket must let the new connection re-send. The
        // durable store is untouched by this class, so "released" means the id
        // is no longer filtered by flushDurable.
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1", "phish:2"))
        flight.clear()
        assertFalse(flight.contains("sms:1"))
        assertFalse(flight.contains("phish:2"))
    }

    @Test
    fun barrierAckOnlyAcksItsOwnBatch() {
        // A-F47: entry B flushed after A's barrier must not be acked by A's pong.
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1"))
        flight.barrier("ack-1", listOf("sms:1"))
        flight.add(listOf("phish:2"))
        flight.barrier("ack-2", listOf("phish:2"))

        assertEquals(listOf("sms:1"), flight.ack("ack-1"))
        assertFalse(flight.contains("sms:1"))
        assertTrue(flight.contains("phish:2"))

        assertEquals(listOf("phish:2"), flight.ack("ack-2"))
        assertFalse(flight.contains("phish:2"))
    }

    @Test
    fun staleOrRepeatedTokensAreIgnored() {
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1"))
        flight.barrier("ack-1", listOf("sms:1"))
        assertEquals(listOf("sms:1"), flight.ack("ack-1"))
        assertNull(flight.ack("ack-1"))
        assertNull(flight.ack("ack-unknown"))
    }

    @Test
    fun clearForgetsOutstandingBarriers() {
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1"))
        flight.barrier("ack-1", listOf("sms:1"))
        flight.clear()
        assertNull(flight.ack("ack-1"))
    }

    @Test
    fun dropForgetsOnlyTheBarrier() {
        // The ping failed to send: the token must not linger, but the ids stay
        // blocked until the caller releases them for the next socket.
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1"))
        flight.barrier("ack-1", listOf("sms:1"))
        flight.drop("ack-1")
        assertNull(flight.ack("ack-1"))
        assertTrue(flight.contains("sms:1"))
    }

    @Test
    fun removeReleasesAFailedBarrierBatch() {
        val flight = OutboxFlight<String>()
        flight.add(listOf("sms:1"))
        flight.remove(listOf("sms:1"))
        assertFalse(flight.contains("sms:1"))
    }
}
