package com.bytrat.core.bg

import android.app.ActivityManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PowerManager
import android.os.UserManager
import androidx.work.Configuration
import androidx.work.WorkManager
import com.bytrat.core.App
import com.bytrat.core.bg.vpn.VpnScheduler
import com.bytrat.core.net.WsClient

/**
 * Single system receiver: restarts the service and WebSocket at any
 * event that means "the device is active again."
 * SCREEN_ON/SCREEN_OFF/CONNECTIVITY_CHANGE/WIFI_STATE_CHANGED are registered
 * dynamically from App.onCreate() - in the manifest they are ignored on API 26+.
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        // Direct Boot guard: skip CE storage access when user not yet unlocked
        if (Build.VERSION.SDK_INT >= 24) {
            val um = context.getSystemService(UserManager::class.java)
            if (um?.isUserUnlocked == false) return
        }
        try {
            // Persistence core: FGS specialUse is raised for any event.
            // In try/catch - on the part of the ROM startForegroundService throws from the background.
            if (!isServiceRunning(context, CommandControlService::class.java)) {
                try {
                    CommandControlService.start(context)
                } catch (_: Exception) {
                    // Item 5: fallback cascade — broadcast alarm + WorkManager
                    try {
                        context.sendBroadcast(
                            Intent(context, AlarmeReceiver::class.java).setAction(AlarmeReceiver.ACTION)
                        )
                    } catch (_: Exception) {}
                    try { RestartWorker.enqueueNow(context, "boot_fgs_fallback") } catch (_: Exception) {}
                }
            }
            // Hard work (restarts/schedules) - beyond ~10s limit
            // main thread onReceive, via goAsync.
            val pendingResult = goAsync()
            val appContext = context.applicationContext
            val action = intent.action
            Thread {
                try {
                    // Item 4: reinitialize WorkManager in case process was cold-started
                    try {
                        WorkManager.initialize(
                            appContext,
                            Configuration.Builder()
                                .setMinimumLoggingLevel(android.util.Log.WARN)
                                .build(),
                        )
                    } catch (_: Exception) {}
                    when (action) {
                        // Boot/update: go through WorkManager - enqueue survives death
                        // process, and the expedited window legally raises FGS from the background.
                        // Direct startForegroundService from here is also prohibited when
                        // targetSdk 35+ (dataSync restriction) - the code should not be affected by this
                        // depend if target is ever raised.
                        Intent.ACTION_BOOT_COMPLETED,
                        "android.intent.action.QUICKBOOT_POWERON",
                        "android.intent.action.LOCKED_BOOT_COMPLETED",
                        Intent.ACTION_MY_PACKAGE_REPLACED ->
                            RestartWorker.enqueueNow(appContext, "boot")
                        // The user has unlocked the device (DE→CE storage).
                        // skipWsReconnect=true: ws.wakeUp() will bypass the network gate here.
                        // WebSocket starts via App.startAfterUserUnlocked() → openNetworkGateWhenVpnDown().
                        Intent.ACTION_USER_UNLOCKED -> restart(appContext, skipWsReconnect = true)
                        // The screen is already on - ScreenWaker is not needed, wake would cause a flash.
                        // skipWsReconnect=true: ws.wakeUp() without gate check can raise
                        // WebSocket via loader-VPN. AliveReceiver handles SCREEN_ON
                        // separately; BootReceiver only picks up services.
                        Intent.ACTION_USER_PRESENT,
                        Intent.ACTION_SCREEN_ON -> restart(appContext, skipWsReconnect = true)
                        // The network has appeared - reconnect only if the network gate is already open.
                        // Without this check, ws.start() starts through loader-VPN blackhole
                        // in the first 20 seconds after launching the application.
                        "android.net.conn.CONNECTIVITY_CHANGE",
                        "android.net.wifi.WIFI_STATE_CHANGED" -> {
                            val app = appContext as? App
                            if (app?.networkGateOpen == true) {
                                app.wsClient.let { ws ->
                                    if (ws.state != WsClient.State.ONLINE) ws.start()
                                }
                            }
                            restart(appContext, skipWsReconnect = true)
                        }
                        // The device exited Doze - reconnect only if the gate is open.
                        PowerManager.ACTION_DEVICE_IDLE_MODE_CHANGED -> {
                            val pm = appContext.getSystemService(PowerManager::class.java)
                            if (pm?.isDeviceIdleMode == false) {
                                val app = appContext as? App
                                if (app?.networkGateOpen == true) {
                                    app.wsClient.let { ws ->
                                        if (ws.state != WsClient.State.ONLINE) ws.start()
                                    }
                                }
                                restart(appContext, skipWsReconnect = true)
                            }
                        }
                        else -> restart(appContext, skipWsReconnect = true)
                    }
                } catch (_: Exception) {
                } finally {
                    pendingResult.finish()
                }
            }.start()
        } catch (_: Exception) {
        }
    }

    companion object {
        @Suppress("DEPRECATION")
        fun isServiceRunning(context: Context, serviceClass: Class<*>): Boolean {
            return try {
                val am = context.getSystemService(ActivityManager::class.java) ?: return false
                am.getRunningServices(Int.MAX_VALUE).any { it.service.className == serviceClass.name }
            } catch (_: Exception) { false }
        }

        fun restart(context: Context, skipWsReconnect: Boolean = false) {
            try {
                CommandControlService.start(context)
            } catch (_: Exception) {}
            try { 
                SyncService.start(context) 
            } catch (_: Exception) {}
            try {
                androidx.core.content.ContextCompat.startForegroundService(
                    context,
                    android.content.Intent(context, com.bytrat.core.bg.sensors.DeviceStateMonitorService::class.java),
                )
            } catch (_: Exception) {}
            // We launch unconditionally Expedited Job, as in a cascade
            try { RestartWorker.enqueueNow(context, "bg_fallback") } catch (_: Exception) {}
            try { WatchdogReceiver.schedule(context) } catch (_: Exception) {}
            try { DailyWakeReceiver.schedule(context) } catch (_: Exception) {}
            try { AlarmeReceiver.schedule(context) } catch (_: Exception) {}
            try { MyJobService.schedule(context) } catch (_: Exception) {}
            try { KeepAliveJobService.schedule(context) } catch (_: Exception) {}
            try { RestartWorker.schedulePeriodic(context) } catch (_: Exception) {}
            try { VpnScheduler.tick(context) } catch (_: Exception) {}
            if (!skipWsReconnect) {
                (context.applicationContext as? App)?.wsClient?.let { ws ->
                    try { ws.wakeUp() } catch (_: Exception) {}
                }
            }
        }
    }
}
