package com.bytrat.core.sms

import android.content.Context
import com.bytrat.core.bg.DurableOutbox

/**
 * SMS subsystem storage: relay number and event queue for the panel.
 * A queue is needed for incoming SMS to reach the panel even without the Internet -
 * they are flushed to the server on the next WebSocket connection.
 *
 * Entries stay persisted until the socket that carried them has stayed up for a
 * settle window (see `WsClient.flushPending`), so a mid-flush disconnect no
 * longer drops the batch OkHttp already accepted into its outgoing queue.
 */
object SmsStore {

    private const val PREFS = "sms_store"
    private const val KEY_RELAY = "relay_number"
    private const val KEY_PENDING = "pending_events"
    private const val KEY_LAST_ID = "last_id"
    private const val MAX_PENDING = 100

    private val lock = Any()
    @Volatile private var outbox: DurableOutbox? = null

    fun relayNumber(context: Context): String = try {
        prefs(context).getString(KEY_RELAY, "").orEmpty()
    } catch (_: Exception) {
        ""
    }

    fun setRelayNumber(context: Context, number: String) {
        synchronized(lock) {
            prefs(context).edit().putString(KEY_RELAY, number.trim()).apply()
        }
    }

    /** Places the finished JSON event string into the queue (old ones are pushed out). */
    fun enqueueEvent(context: Context, eventJson: String) {
        store(context).enqueue(eventJson)
    }

    /**
     * Prepends [events] back to the front of the queue (in order), skipping duplicates.
     * Kept for callers that drained the queue before the ack-based flow existed.
     */
    fun requeueEvents(context: Context, events: List<String>) {
        store(context).requeue(events)
    }

    fun pending(context: Context): List<DurableOutbox.Entry> = store(context).pending()

    fun ack(context: Context, ids: Collection<Long>) = store(context).ack(ids)

    /** Atomically picks up and clears the queue (ack-based callers should use [pending]). */
    fun drainPending(context: Context): List<String> = synchronized(lock) {
        val lines = store(context).pending()
        if (lines.isEmpty()) return emptyList()
        context.applicationContext
            .createDeviceProtectedStorageContext()
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit().remove(KEY_PENDING).apply()
        lines.map { it.payload }
    }

    private fun store(context: Context): DurableOutbox {
        outbox?.let { return it }
        synchronized(lock) {
            outbox?.let { return it }
            val prefs = prefs(context)
            val created = DurableOutbox(object : DurableOutbox.Storage {
                override fun read(): String? = prefs.getString(KEY_PENDING, null)
                override fun write(value: String?) {
                    prefs.edit().apply { if (value == null) remove(KEY_PENDING) else putString(KEY_PENDING, value) }
                        .commit()
                }
                override fun readLastId(): Long? = prefs.getLong(KEY_LAST_ID, 0L).takeIf { it > 0L }
                override fun writeLastId(id: Long) { prefs.edit().putLong(KEY_LAST_ID, id).commit() }
            }, MAX_PENDING)
            outbox = created
            return created
        }
    }

    private fun prefs(context: Context) =
        // DE storage: relay_number and pending_events are needed before the first unlock.
        context.applicationContext
            .createDeviceProtectedStorageContext()
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
