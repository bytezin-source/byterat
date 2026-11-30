package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class OutboxEnvelopeTest {

    @Test
    fun addsOidKindAndTsBeforeTheOriginalFields() {
        val out = OutboxEnvelope.decorate(
            "{\"type\":\"event\",\"event\":\"sms_in\",\"text\":\"oi\"}",
            OutboxEnvelope.SMS,
            1700000000000L,
        )
        assertTrue(out.startsWith("{\"oid\":1700000000000,\"outbox\":\"sms\",\"ts\":1700000000000,"))
        assertTrue(out.contains("\"event\":\"sms_in\""))
        assertTrue(out.contains("\"text\":\"oi\""))
    }

    @Test
    fun keepsAnAlreadyDecoratedPayload() {
        val payload = "{\"oid\":1,\"outbox\":\"phish\",\"type\":\"event\"}"
        assertEquals(payload, OutboxEnvelope.decorate(payload, OutboxEnvelope.PHISH, 2L))
    }

    @Test
    fun ignoresNonObjectAndZeroId() {
        assertEquals("[]", OutboxEnvelope.decorate("[]", OutboxEnvelope.SMS, 3L))
        assertEquals("{}", OutboxEnvelope.decorate("{}", OutboxEnvelope.SMS, 0L))
    }
}
