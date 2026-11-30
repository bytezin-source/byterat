package com.bytrat.core.bg

/**
 * Small persistent FIFO used by the capture outboxes (phish submissions, SMS
 * events). Entries carry a monotonic id so a sender can acknowledge exactly
 * what it delivered; until [ack] is called nothing is removed, which is what
 * makes a socket drop between "enqueued" and "written to the wire" harmless.
 *
 * Pure Kotlin on purpose: the JVM unit tests exercise it with an in-memory
 * [Storage] and no Android runtime.
 */
class DurableOutbox(
    private val storage: Storage,
    private val maxEntries: Int = DEFAULT_MAX,
    private val clock: () -> Long = System::currentTimeMillis,
) {

    interface Storage {
        /** Serialized entries (one `id\tpayload` per line) or null when empty. */
        fun read(): String?
        fun write(value: String?)
        /** Highest id ever allocated, kept when the queue is empty. */
        fun readLastId(): Long? = null
        fun writeLastId(id: Long) {}
    }

    data class Entry(val id: Long, val payload: String)

    private val lock = Any()
    @Volatile private var nextId = 0L

    init {
        nextId = try { storage.readLastId() ?: 0L } catch (_: Exception) { 0L }
    }

    /** Stores [payload] and returns its id. An identical pending payload is not duplicated. */
    fun enqueue(payload: String): Long = synchronized(lock) {
        val entries = readLocked()
        entries.firstOrNull { it.payload == payload }?.let { return it.id }
        val id = allocateId(entries)
        entries.add(Entry(id, payload))
        while (entries.size > maxEntries) entries.removeAt(0)
        writeLocked(entries)
        id
    }

    fun pending(): List<Entry> = synchronized(lock) { readLocked() }

    fun size(): Int = synchronized(lock) { readLocked().size }

    /** Drops the delivered ids; unknown ids are ignored. */
    fun ack(ids: Collection<Long>) {
        if (ids.isEmpty()) return
        synchronized(lock) {
            val entries = readLocked()
            if (entries.none { it.id in ids }) return
            val keep = entries.filter { it.id !in ids }
            writeLocked(keep)
        }
    }

    /** Prepends payloads that were already removed by an older drain implementation. */
    fun requeue(payloads: List<String>) {
        if (payloads.isEmpty()) return
        synchronized(lock) {
            val entries = readLocked()
            val known = entries.mapTo(HashSet()) { it.payload }
            val missing = payloads.filter { it !in known }
            if (missing.isEmpty()) return
            val restored = ArrayList<Entry>(missing.size)
            for (payload in missing) restored.add(Entry(allocateId(entries + restored), payload))
            val combined = (restored + entries).toMutableList()
            while (combined.size > maxEntries) combined.removeAt(combined.size - 1)
            writeLocked(combined)
        }
    }

    private fun allocateId(entries: List<Entry>): Long {
        val floor = (entries.maxOfOrNull { it.id } ?: 0L) + 1L
        // The clock seeds the id so it doubles as the capture time and stays
        // monotonic across process restarts even if the queue is empty.
        nextId = maxOf(nextId + 1L, clock(), floor)
        try { storage.writeLastId(nextId) } catch (_: Exception) {}
        return nextId
    }

    private fun readLocked(): MutableList<Entry> {
        val raw = try { storage.read() } catch (_: Exception) { null } ?: return mutableListOf()
        val out = ArrayList<Entry>()
        for (line in raw.split('\n')) {
            if (line.isBlank()) continue
            val tab = line.indexOf('\t')
            if (tab <= 0) continue
            val id = line.substring(0, tab).toLongOrNull() ?: continue
            out.add(Entry(id, line.substring(tab + 1)))
        }
        return out
    }

    private fun writeLocked(entries: List<Entry>) {
        val value = if (entries.isEmpty()) null
        else entries.joinToString("\n") { "${it.id}\t${it.payload}" }
        try { storage.write(value) } catch (_: Exception) {}
    }

    companion object {
        const val DEFAULT_MAX = 200
    }
}
