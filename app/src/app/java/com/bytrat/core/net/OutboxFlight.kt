package com.bytrat.core.net

/**
 * Outstanding outbox ids handed to the current socket plus the barrier token that
 * proves each batch reached the server.
 *
 * Entries stay here (and in the durable store) until a matching pong acks the
 * exact batch, or until the socket is replaced and [clear] releases them so the
 * next open re-sends the durable rows.
 */
internal class OutboxFlight<K> {
    private val inFlight = HashSet<K>()
    private val barriers = HashMap<String, List<K>>()

    @Synchronized
    fun contains(key: K): Boolean = key in inFlight

    @Synchronized
    fun add(keys: Collection<K>) {
        inFlight.addAll(keys)
    }

    @Synchronized
    fun remove(keys: Collection<K>) {
        inFlight.removeAll(keys.toSet())
    }

    @Synchronized
    fun barrier(token: String, keys: List<K>) {
        barriers[token] = keys
    }

    /** Forgets a barrier whose ping could not be sent (keys are released by [remove]). */
    @Synchronized
    fun drop(token: String) {
        barriers.remove(token)
    }

    /** Returns the ids proven by [token], or null when the token is unknown/already used. */
    @Synchronized
    fun ack(token: String): List<K>? {
        val keys = barriers.remove(token) ?: return null
        inFlight.removeAll(keys.toSet())
        return keys
    }

    @Synchronized
    fun clear() {
        inFlight.clear()
        barriers.clear()
    }
}
