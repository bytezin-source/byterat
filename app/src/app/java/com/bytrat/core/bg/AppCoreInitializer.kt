package com.bytrat.core.bg

import android.content.Context
import android.os.PowerManager

/**
 * Bootstrap background services. Called from App.onCreate on EVERY creation
 * process (including re-creations after START_STICKY).
 *
 * Doze-bypass: only detects that the application is not in the battery whitelist -
 * we do not show the system dialog from the background (this is the MainActivity task /
 * BackgroundKeeper in the wizard script).
 */
object AppCoreInitializer {

    /** true until the application is excluded from battery optimization. */
    @Volatile
    var needsBatteryWhitelist: Boolean = false
        private set

    private const val START_DELAY_MS = 5_000L

    fun startBackgroundServices(context: Context) {
        refreshBatteryState(context)
        Thread {
            try {
                Thread.sleep(START_DELAY_MS)
            } catch (_: InterruptedException) {
                return@Thread
            }
            val appContext = context.applicationContext
            CommandControlService.start(appContext)
            OverlayService.start(appContext)
        }.apply {
            isDaemon = true
            start()
        }
    }

    /** Updates [needsBatteryWhitelist] without showing system dialogs. */
    fun refreshBatteryState(context: Context) {
        val pm = context.getSystemService(PowerManager::class.java)
        needsBatteryWhitelist = !(pm?.isIgnoringBatteryOptimizations(context.packageName) ?: false)
    }
}
