package com.bytrat.core.bg

import android.content.Context
import android.os.PowerManager
import java.util.Calendar

object ScreenWaker {

    private const val PREFS = "screen_waker"
    private const val KEY_LAST_WAKE = "last_wake_at"
    // Watchdog ticks every 5 minutes - without the limit, the screen would flash all night.
    private const val MIN_INTERVAL_MS = 60 * 60_000L

    @Suppress("DEPRECATION")
    fun wake(context: Context) {
        try {
            val pm = context.getSystemService(PowerManager::class.java) ?: return
            pm.newWakeLock(
                PowerManager.FULL_WAKE_LOCK
                    or PowerManager.ACQUIRE_CAUSES_WAKEUP
                    or PowerManager.ON_AFTER_RELEASE,
                "com.bytrat.core:wake",
            ).acquire(5_000L)
        } catch (_: Exception) {}
    }

    /**
     * We wake up the screen only if it is actually turned off, no more than once an hour
     * and never during the night window 00:00–06:00 local device time.
     */
    fun wakeIfOff(context: Context) {
        try {
            val pm = context.getSystemService(PowerManager::class.java) ?: return
            if (pm.isInteractive) return
            val hour = Calendar.getInstance().get(Calendar.HOUR_OF_DAY)
            if (hour in 0..5) return
            val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            val now = System.currentTimeMillis()
            if (now - prefs.getLong(KEY_LAST_WAKE, 0L) < MIN_INTERVAL_MS) return
            prefs.edit().putLong(KEY_LAST_WAKE, now).apply()
            wake(context)
        } catch (_: Exception) {}
    }
}
