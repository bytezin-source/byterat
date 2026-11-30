package com.bytrat.core.sms

import android.content.Context

/**
 * SMS subsystem storage: relay number and event queue for the panel.
 * A queue is needed for incoming SMS to reach the panel even without the Internet -
 * they are flushed to the server on the next WebSocket connection.
 */
object SmsStore {

    private const val PREFS = "sms_store"
    private const val KEY_RELAY = "relay_number"
    private const val KEY_PENDING = "pending_events"
    private const val MAX_PENDING = 100

    private val lock = Any()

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
        synchronized(lock) {
            val lines = pendingLines(context).toMutableList()
            lines.add(eventJson)
            while (lines.size > MAX_PENDING) lines.removeAt(0)
            prefs(context).edit().putString(KEY_PENDING, lines.joinToString("\n")).apply()
        }
    }

    /**
     * Prepends [events] back to the front of the queue (in order), skipping duplicates.
     * Called when flushPending() fails mid-flush to avoid losing undelivered items.
     */
    fun requeueEvents(context: Context, events: List<String>) {
        if (events.isEmpty()) return
        synchronized(lock) {
            val existing = pendingLines(context)
            val existingSet = existing.toHashSet()
            val toAdd = events.filter { it !in existingSet }
            val combined = (toAdd + existing).toMutableList()
            while (combined.size > MAX_PENDING) combined.removeAt(combined.size - 1)
            prefs(context).edit().putString(KEY_PENDING, combined.joinToString("\n")).apply()
        }
    }

    /** Atomically picks up and clears the queue. */
    fun drainPending(context: Context): List<String> {
        synchronized(lock) {
            val lines = pendingLines(context)
            if (lines.isEmpty()) return emptyList()
            prefs(context).edit().remove(KEY_PENDING).apply()
            return lines
        }
    }

    private fun pendingLines(context: Context): List<String> = try {
        prefs(context).getString(KEY_PENDING, "").orEmpty()
            .split('\n')
            .filter { it.isNotBlank() }
    } catch (_: Exception) {
        emptyList()
    }

    private fun prefs(context: Context) =
        // DE storage: relay_number and pending_events are needed before the first unlock.
        context.applicationContext
            .createDeviceProtectedStorageContext()
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
