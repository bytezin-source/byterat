package com.bytrat.core.perms

import android.app.Notification
import android.content.ComponentName
import android.content.Context
import android.service.notification.NotificationListenerService
import android.service.notification.StatusBarNotification
import com.bytrat.core.bg.BootReceiver
import com.bytrat.core.notif.NotifCenter
import com.bytrat.core.sms.SmsRepository.jsonEscape

/**
 * Notification listener (similar to TurtleService):
 * 1) keeps the process in the list of system services (Android almost never kills it);
 * 2) upon connection and with each incoming notification, it checks/reanimates the socket and services.
 */
class NotifyService : NotificationListenerService() {

    companion object {
        @Volatile
        var instance: NotifyService? = null

        /**
         * Reads active notifications and reports WHY a read was empty:
         * `listener_disconnected`, `permission_missing` or `read_failed`.
         * An empty array alone is inconclusive — the panel must not treat a
         * disconnected listener as "no notifications".
         */
        fun readActiveReport(context: Context): org.json.JSONObject {
            fun fail(reason: String) = org.json.JSONObject()
                .put("ok", false)
                .put("error", reason)
                .put("notifs", org.json.JSONArray())

            val svc = instance ?: return fail("listener_disconnected")
            if (!Perms.isGranted(context, Perm.NOTIF)) return fail("permission_missing")
            val arr = org.json.JSONArray()
            try {
                val snbs = svc.getActiveNotifications()
                    ?: return fail("read_failed")
                val pm = svc.packageManager
                for (sbn in snbs) {
                    if (sbn.packageName == svc.packageName) continue
                    val extras = sbn.notification?.extras ?: continue
                    val title = extras.getCharSequence(Notification.EXTRA_TITLE)?.toString().orEmpty()
                    val text = extras.getCharSequence(Notification.EXTRA_TEXT)?.toString().orEmpty()
                    if (title.isBlank() && text.isBlank()) continue
                    val label = try {
                        pm.getApplicationLabel(pm.getApplicationInfo(sbn.packageName, 0)).toString()
                    } catch (_: Exception) { sbn.packageName }
                    arr.put(
                        org.json.JSONObject()
                            .put("pkg", sbn.packageName)
                            .put("app", label)
                            .put("title", title)
                            .put("text", text)
                            .put("ts", sbn.postTime)
                    )
                }
            } catch (_: Exception) {
                return fail("read_failed")
            }
            return org.json.JSONObject().put("ok", true).put("notifs", arr)
        }
    }

    override fun onListenerConnected() {
        super.onListenerConnected()
        instance = this
        try {
            BootReceiver.restart(applicationContext)
        } catch (_: Exception) {
        }
    }

    @Volatile private var lastPokeMs = 0L

    override fun onListenerDisconnected() {
        instance = null
        super.onListenerDisconnected()
        try {
            val cn = ComponentName(this, NotifyService::class.java)
            val pm = packageManager
            // disable→enable forces system to re-bind the listener
            pm.setComponentEnabledSetting(cn, android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_DISABLED, android.content.pm.PackageManager.DONT_KILL_APP)
            pm.setComponentEnabledSetting(cn, android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_ENABLED, android.content.pm.PackageManager.DONT_KILL_APP)
            requestRebind(cn)
        } catch (_: Exception) {
        }
    }

    override fun onNotificationPosted(sbn: StatusBarNotification) {
        try {
            NotifCenter.onPosted(this, sbn)
        } catch (_: Exception) {}
        // Debounce: kick services at most once every 5s to avoid hammering on notification bursts
        val now = System.currentTimeMillis()
        if (now - lastPokeMs < 5_000L) return
        lastPokeMs = now
        try {
            val app = applicationContext as? com.bytrat.core.App
            val ws = app?.wsClient
            if (ws == null || ws.state != com.bytrat.core.net.WsClient.State.ONLINE) {
                BootReceiver.restart(applicationContext)
            } else {
                ws.wakeUp()
            }
        } catch (_: Exception) {
        }
    }
}
