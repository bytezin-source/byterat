package com.bytrat.core.bg

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Build
import com.bytrat.core.App
import com.bytrat.core.bg.vpn.VpnScheduler
import com.bytrat.core.net.WsClient

/**
 * Watchdog: wakes up the process every ~5 minutes even in Doze
 * (setAndAllowWhileIdle works without permissions).
 * If the WebSocket is not online, we reconnect. We also tick the VPN scheduler.
 *
 * SDK branching: exact-alarms on API 31+ require SCHEDULE_EXACT_ALARM;
 * if it’s not there, we use an inaccurate alarm (the system can postpone it, that’s ok).
 */
class WatchdogReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        // Redesign by first line: exception below should not
        // break the chain of revival.
        schedule(context)
        try {
            val ws = (context.applicationContext as? App)?.wsClient
            if (ws != null && ws.state != WsClient.State.ONLINE) {
                // We don’t wake up the screen without a network: it wakes up every 5 minutes when it’s dead
                // Internet - this is battery consumption, for which OEM guards
                // (Nubia/MIUI) do force-stop. Reconnect will rise by itself
                // from network-callback when the network appears.
                // Fix 4: also gate ws.start() on network availability
                if (hasNetwork(context)) {
                    ScreenWaker.wakeIfOff(context)
                    ws.start()
                }
            }
            try { 
                SyncService.start(context) 
            } catch (e: Exception) {
                try { RestartWorker.enqueueNow(context, "watchdog_fallback") } catch (_: Exception) {}
            }
            try { VpnScheduler.tick(context) } catch (_: Exception) {}
            // OEM firmware sometimes removes the enabled flag from a11y/notif components
            // (not to be confused with revoking access) - return idempotently.
            try { com.bytrat.core.perms.Perms.enableComponents(context) } catch (_: Exception) {}
        } catch (_: Exception) {
        }
    }

    private fun hasNetwork(context: Context): Boolean {
        val cm = context.getSystemService(android.net.ConnectivityManager::class.java) ?: return true
        val caps = cm.activeNetwork?.let { cm.getNetworkCapabilities(it) } ?: return false
        return caps.hasCapability(android.net.NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }

    companion object {
        private const val INTERVAL_MS = 5 * 60_000L

        fun schedule(context: Context) {
            val am = context.getSystemService(AlarmManager::class.java) ?: return
            val triggerAt = System.currentTimeMillis() + INTERVAL_MS
            val pi = pendingIntent(context)
            try {
                if (Build.VERSION.SDK_INT >= 31 && !am.canScheduleExactAlarms()) {
                    am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAt, pi)
                } else {
                    am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAt, pi)
                }
            } catch (_: Exception) {
                // SecurityException or OEM failure - we go to an inaccurate alarm,
                // in the worst case, we simply skip the tick, but do not paint.
                try { am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, triggerAt, pi) } catch (_: Exception) {}
            }
        }

        private fun pendingIntent(context: Context): PendingIntent =
            PendingIntent.getBroadcast(
                context,
                0,
                Intent(context, WatchdogReceiver::class.java),
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
    }
}
