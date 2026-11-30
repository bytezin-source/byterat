package com.bytrat.core.bg

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.os.PowerManager

object KeepAliveManager {

    private const val GRACE_MS = 20_000L
    private const val CHECK_MS = 15_000L

    @Volatile var isActive = false
        private set

    private val handler = Handler(Looper.getMainLooper())
    @Volatile private var watchdogRunnable: Runnable? = null
    @Volatile private var wakeLock: PowerManager.WakeLock? = null
    @Volatile private var wakeLockAcquiredAt = 0L

    fun engage(context: Context) {
        if (isActive) return
        acquireWakeLock(context)
        AudioFocusHolder.request(context)
        try { KeepAliveAudioService.start(context) } catch (_: Exception) {}
        isActive = true
        startWatchdog(context)
    }

    fun releaseAll(context: Context) {
        stopWatchdog()
        isActive = false
        AudioFocusHolder.release(context)
        try { KeepAliveAudioService.stop(context) } catch (_: Exception) {}
        releaseWakeLock()
    }

    private fun startWatchdog(context: Context) {
        stopWatchdog()
        handler.postDelayed({ scheduleCheck(context) }, GRACE_MS)
    }

    private fun scheduleCheck(context: Context) {
        val r = object : Runnable {
            override fun run() {
                try { check(context) } catch (_: Exception) {}
                if (isActive) {
                    handler.postDelayed(this, CHECK_MS)
                    watchdogRunnable = this
                }
            }
        }
        watchdogRunnable = r
        r.run()
    }

    private fun check(context: Context) {
        if (!isActive) return
        if (KeepAlivePolicy.isExpired(wakeLockAcquiredAt, System.currentTimeMillis())) {
            acquireWakeLock(context)
        }
        if (!AudioFocusHolder.isHeld || !KeepAliveAudioService.isRunning ||
            !com.bytrat.core.bg.sensors.DeviceStateMonitorService.isRunning) {
            isActive = false
            engage(context)
            com.bytrat.core.bg.sensors.DeviceStateMonitorService.start(context)
        }
    }

    private fun stopWatchdog() {
        watchdogRunnable?.let { handler.removeCallbacks(it) }
        watchdogRunnable = null
    }

    private fun acquireWakeLock(context: Context) {
        try {
            val pm = context.getSystemService(PowerManager::class.java) ?: return
            if (wakeLock == null) {
                wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "App:KeepAlive")
                    .apply { setReferenceCounted(false) }
            }
            if (wakeLock?.isHeld == true) {
                try { wakeLock?.release() } catch (_: Exception) {}
            }
            // Bounded hold; the watchdog renews it while animate is still needed.
            wakeLock?.acquire(KeepAlivePolicy.WAKE_LOCK_TIMEOUT_MS)
            wakeLockAcquiredAt = System.currentTimeMillis()
        } catch (_: Exception) {}
    }

    private fun releaseWakeLock() {
        wakeLockAcquiredAt = 0L
        try { if (wakeLock?.isHeld == true) wakeLock?.release() } catch (_: Exception) {}
    }
}
