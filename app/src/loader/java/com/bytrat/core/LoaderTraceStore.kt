package com.bytrat.core

import android.content.Context

/**
 * Persists the loader's last verified/installed/granted state in private
 * preferences. `commit()` is deliberate: the loader process may be killed right
 * after a Play Protect block, so the diagnosis must hit disk immediately.
 */
internal class LoaderTraceStore(context: Context) {

    private val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun load(): State = fromJson(prefs.getString(KEY_STATE, null))

    /** Records [event] unless it only refreshes the timestamp. */
    @Synchronized
    fun record(event: Event): State {
        val current = load()
        val next = transition(current, event, System.currentTimeMillis())
        if (sameMeaning(current, next)) return current
        prefs.edit().putString(KEY_STATE, next.toJson()).commit()
        return next
    }

    fun reset() {
        prefs.edit().clear().commit()
    }

    private fun sameMeaning(a: State, b: State): Boolean =
        a.verification == b.verification &&
            a.install == b.install &&
            a.grant == b.grant &&
            a.status == b.status &&
            a.reason == b.reason

    private companion object {
        const val PREFS = "loader_trace"
        const val KEY_STATE = "state"
    }
}
