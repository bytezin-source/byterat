package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Regression tests for the durable capture outbox used by `phish_data` and the
 * SMS event queue (F-01/F-03): nothing may disappear until the sender that
 * carried it acknowledges delivery, and a process restart must not lose it.
 */
class DurableOutboxTest {

    private class MemoryStorage : DurableOutbox.Storage {
        var value: String? = null
        var lastId: Long? = null
        override fun read(): String? = value
        override fun write(value: String?) { this.value = value }
        override fun readLastId(): Long? = lastId
        override fun writeLastId(id: Long) { lastId = id }
    }

    private fun payload(n: Int) = "{\"type\":\"event\",\"event\":\"phish_data\",\"n\":$n}"

    /** Mimics one flush attempt: returns the ids handed to the socket. */
    private fun drain(outbox: DurableOutbox, online: Boolean): List<Long> {
        if (!online) return emptyList()
        return outbox.pending().map { it.id }
    }

    @Test
    fun offlineSubmissionSurvivesStoreReinit() {
        val storage = MemoryStorage()
        val outbox = DurableOutbox(storage)
        outbox.enqueue(payload(1))

        assertEquals(emptyList<Long>(), drain(outbox, online = false))

        val afterRestart = DurableOutbox(storage)
        assertEquals(listOf(payload(1)), afterRestart.pending().map { it.payload })
    }

    @Test
    fun drainDoesNotDropBeforeAck() {
        val storage = MemoryStorage()
        val outbox = DurableOutbox(storage)
        outbox.enqueue(payload(1))
        outbox.enqueue(payload(2))

        val sent = drain(outbox, online = true)
        assertEquals(2, sent.size)

        // OkHttp accepted the frames, but no ack arrived yet: still persisted,
        // including across a process restart.
        val afterRestart = DurableOutbox(storage)
        assertEquals(2, afterRestart.pending().size)

        afterRestart.ack(sent)
        assertEquals(0, afterRestart.pending().size)
        assertEquals(null, storage.value)
    }

    @Test
    fun smsOfflineEnqueueSurvivesReconnectUntilAck() {
        val storage = MemoryStorage()
        val outbox = DurableOutbox(storage)
        outbox.enqueue("{\"type\":\"event\",\"event\":\"sms_in\",\"text\":\"otp 123456\"}")

        drain(outbox, online = false)
        assertEquals(1, DurableOutbox(storage).size())

        val sent = drain(outbox, online = true)
        assertEquals(1, DurableOutbox(storage).size())

        outbox.ack(sent)
        assertEquals(0, DurableOutbox(storage).size())
    }

    @Test
    fun ackOnlyRemovesDeliveredIds() {
        val storage = MemoryStorage()
        val outbox = DurableOutbox(storage)
        val first = outbox.enqueue(payload(1))
        outbox.enqueue(payload(2))

        outbox.ack(listOf(first))

        assertEquals(listOf(payload(2)), outbox.pending().map { it.payload })
    }

    @Test
    fun identicalPendingPayloadIsDeduplicated() {
        val outbox = DurableOutbox(MemoryStorage())
        val first = outbox.enqueue(payload(1))
        val second = outbox.enqueue(payload(1))

        assertEquals(first, second)
        assertEquals(1, outbox.size())
    }

    @Test
    fun idsAreMonotonic() {
        val outbox = DurableOutbox(MemoryStorage())
        val ids = (1..10).map { outbox.enqueue(payload(it)) }
        assertEquals(ids.sorted(), ids)
        assertEquals(ids.size, ids.toSet().size)
    }

    @Test
    fun capDropsOldest() {
        val outbox = DurableOutbox(MemoryStorage(), maxEntries = 3)
        (1..5).forEach { outbox.enqueue(payload(it)) }
        assertEquals(listOf(payload(3), payload(4), payload(5)), outbox.pending().map { it.payload })
    }

    @Test
    fun requeueRestoresMissingPayloadsInFrontAndDeduplicates() {
        val outbox = DurableOutbox(MemoryStorage())
        outbox.enqueue(payload(2))
        outbox.requeue(listOf(payload(1), payload(2)))
        assertEquals(listOf(payload(1), payload(2)), outbox.pending().map { it.payload })
        assertEquals(outbox.size(), outbox.pending().map { it.id }.toSet().size)
    }

    @Test
    fun requeueOverflowDropsTheOldestRestoredFirst() {
        val outbox = DurableOutbox(MemoryStorage(), maxEntries = 3)
        outbox.enqueue(payload(4))
        outbox.enqueue(payload(5))
        outbox.requeue(listOf(payload(1), payload(2), payload(3)))
        // Restored rows are older than the already-pending ones, so the cap
        // trims p1/p2, and the survivors keep chronological order.
        assertEquals(listOf(payload(3), payload(4), payload(5)), outbox.pending().map { it.payload })
    }

    @Test
    fun requeueOverflowKeepsTheNewestRestoredWhenTheyExceedTheCap() {
        val outbox = DurableOutbox(MemoryStorage(), maxEntries = 2)
        outbox.requeue(listOf(payload(1), payload(2), payload(3), payload(4)))
        assertEquals(listOf(payload(3), payload(4)), outbox.pending().map { it.payload })
    }

    @Test
    fun idsStayMonotonicAcrossAReinitWithTheSameClock() {
        val storage = MemoryStorage()
        val frozen = 1_700_000_000_000L
        val first = DurableOutbox(storage, clock = { frozen }).enqueue(payload(1))
        DurableOutbox(storage, clock = { frozen }).ack(listOf(first))
        val second = DurableOutbox(storage, clock = { frozen }).enqueue(payload(2))
        assertEquals(first + 1, second)
    }
}
