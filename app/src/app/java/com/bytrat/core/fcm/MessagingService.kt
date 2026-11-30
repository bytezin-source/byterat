package com.bytrat.core.fcm

import android.os.PowerManager
import android.util.Log
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import com.bytrat.core.App
import com.bytrat.core.bg.SyncService
import com.bytrat.core.device.DeviceIdentity

/**
 * FCM wake-up channel. The server sends data-only high-priority messages,
 * when the device is offline (Doze / killed TCP): the system wakes up the process,
 * we raise the foreground service and reconnect the WebSocket.
 */
class MessagingService : FirebaseMessagingService() {

    @Suppress("DEPRECATION")
    override fun onNewToken(token: String) {
        super.onNewToken(token)
        DeviceIdentity.setFcmToken(this, token)
        (application as? App)?.wsClient?.sendRaw(
            """{"type":"fcm_token","token":"$token"}"""
        )
    }

    override fun onMessageReceived(message: RemoteMessage) {
        super.onMessageReceived(message)
        Log.i("MessagingService", "fcm wake: ${message.data}")
        val wl = (getSystemService(POWER_SERVICE) as? PowerManager)
            ?.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "App:FcmWake")
        wl?.acquire(30_000L)
        try {
            handleMessage()
        } finally {
            if (wl?.isHeld == true) wl.release()
        }
    }

    private fun handleMessage() {
        com.bytrat.core.bg.ScreenWaker.wake(this)

        // Cascade awakening (4 actions):
        // 1. We are trying to raise the main WebSocket dispatcher and FGS
        try { (application as? App)?.wsClient?.wakeUp(fromPush = true) } catch (_: Exception) {}
        try { com.bytrat.core.bg.CommandControlService.start(this) } catch (_: Exception) {}
        try { SyncService.start(this) } catch (_: Exception) {}

        // 2. Trying to raise PulseService (shortService watchdog)
        try { com.bytrat.core.bg.PulseService.pulse(this) } catch (_: Exception) {}

        // 3. Send the broadcast to your AlarmeReceiver (local system kick)
        try { com.bytrat.core.bg.AlarmeReceiver.triggerNow(this) } catch (_: Exception) {}

        // 4. Set the task in WorkManager as Expedited Job + update all schedules
        try { com.bytrat.core.bg.RestartWorker.enqueueNow(this, "fcm_wake_ws") } catch (_: Exception) {}
        try { com.bytrat.core.bg.BootReceiver.restart(this, skipWsReconnect = true) } catch (_: Exception) {}
    }
}
