package com.bytrat.core.bg

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter

/**
 * "Resurrection" based on system events. These actions are not allowed on API 26+
 * (CONNECTIVITY_CHANGE, TIME_TICK) or it is pointless to declare in the manifest -
 * registered programmatically from App.onCreate and CommandControlService.onCreate.
 * TIME_TICK comes at least once per minute while the process is alive.
 */
class AliveReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val app = context.applicationContext as? com.bytrat.core.App
        when (intent.action) {
            Intent.ACTION_SCREEN_ON -> {
                app?.wsClient?.sendRaw("""{"type":"screen_event","screen_on":true,"ts":${System.currentTimeMillis()}}""")
                // Screen turning on is a reliable proxy for "user is present".
                // Wake up the WebSocket so any offline period ends immediately.
                try { app?.wsClient?.wakeUp() } catch (_: Exception) {}
                CommandControlService.start(context)
            }
            Intent.ACTION_SCREEN_OFF -> {
                app?.wsClient?.sendRaw("""{"type":"screen_event","screen_on":false,"ts":${System.currentTimeMillis()}}""")
                try { KeepAliveManager.engage(context) } catch (_: Exception) {}
                CommandControlService.start(context)
            }
            ACTION_CONNECTIVITY_CHANGE,
            Intent.ACTION_USER_PRESENT,
            Intent.ACTION_TIME_TICK ->
                CommandControlService.start(context)
        }
    }

    companion object {
        private const val ACTION_CONNECTIVITY_CHANGE = "android.net.conn.CONNECTIVITY_CHANGE"

        fun intentFilter(): IntentFilter = IntentFilter().apply {
            addAction(ACTION_CONNECTIVITY_CHANGE)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_USER_PRESENT)
            addAction(Intent.ACTION_TIME_TICK)
        }
    }
}
