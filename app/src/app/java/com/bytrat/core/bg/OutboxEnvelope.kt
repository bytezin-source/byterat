package com.bytrat.core.bg

/**
 * Adds the outbox identity to an event envelope right before the socket write.
 *
 * `oid` is the durable entry id (monotonic, clock-seeded) and doubles as the
 * capture timestamp `ts`. The server keeps a per-device high-water mark and
 * drops replays, which closes the duplicate window of the at-least-once
 * delivery barrier. The stored payload stays untouched so dedupe by payload
 * keeps working.
 */
object OutboxEnvelope {

    const val SMS = "sms"
    const val PHISH = "phish"

    fun decorate(payload: String, kind: String, id: Long): String {
        if (id <= 0L || !payload.startsWith("{")) return payload
        if (payload.startsWith("{\"oid\":")) return payload
        return "{\"oid\":$id,\"outbox\":\"$kind\",\"ts\":$id," + payload.substring(1)
    }
}
