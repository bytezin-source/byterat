package com.bytrat.core.bg

import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.SystemClock
import androidx.annotation.RequiresApi
import androidx.core.content.ContextCompat
import com.bytrat.core.R
import com.bytrat.core.bg.vpn.VpnScheduler
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.TimeUnit

/**
 * Lightweight foreground service: keeps the process alive for WebSocket
 * did not die in the background and SMS/commands were received when the application was closed.
 *
 * API 34+ limitation: DATA_SYNC and REMOTE_MESSAGING in total give no more than ~6 hours
 * for one FGS “session”. After expiration, the system calls onTimeout() (API 35).
 * We stop cleanly - WatchdogReceiver will restart the service within 5 minutes.
 */
class SyncService : Service() {

    companion object {
        private const val CHANNEL_ID = "sync"
        private const val NOTIFICATION_ID = 1
        private const val RESTART_REQUEST_CODE = 0x5343

        fun start(context: Context) {
            try {
                val intent = Intent(context, SyncService::class.java)
                ContextCompat.startForegroundService(context, intent)
            } catch (e: Exception) {
                try { RestartWorker.enqueueNow(context, "sync_fallback") } catch (_: Exception) {}
            }
        }
    }

    private var ticker: ScheduledExecutorService? = null

    override fun onCreate() {
        super.onCreate()
        val nm = getSystemService(NotificationManager::class.java)
        nm?.createNotificationChannel(
            NotificationChannel(CHANNEL_ID, "Conexão em segundo plano", NotificationManager.IMPORTANCE_MIN)
        )
        val notification = Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.ic_popup_sync)
            .setContentTitle(getString(R.string.app_name))
            .setContentText("Conexão em segundo plano ativa")
            .setOngoing(true)
            .build()
        // Fix 3: 3-arg startForeground and ServiceInfo.FOREGROUND_SERVICE_TYPE_* require API 29+
        if (Build.VERSION.SDK_INT >= 29) {
            val fgType = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING or ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
            } else {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
            }
            startForeground(NOTIFICATION_ID, notification, fgType)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
        ticker = Executors.newSingleThreadScheduledExecutor()
        ticker?.scheduleWithFixedDelay(
            { VpnScheduler.tick(this) },
            60, 60, TimeUnit.SECONDS,
        )
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        scheduleImmediateRestart()
        try { AlarmeReceiver.schedule(this) } catch (_: Exception) {}
        try { RestartWorker.enqueueNow(this, "task_removed") } catch (_: Exception) {}
        super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        scheduleImmediateRestart()
        try { RestartWorker.enqueueNow(this, "sync_destroyed") } catch (_: Exception) {}
        try { AlarmeReceiver.schedule(this) } catch (_: Exception) {}
        ticker?.shutdownNow()
        ticker = null
        super.onDestroy()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    private fun scheduleImmediateRestart() {
        try {
            val pi = PendingIntent.getService(
                this,
                RESTART_REQUEST_CODE,
                Intent(this, SyncService::class.java),
                if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE
                else PendingIntent.FLAG_ONE_SHOT,
            )
            val am = getSystemService(AlarmManager::class.java) ?: return
            am.set(AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + 2_000L, pi)
        } catch (_: Exception) {}
    }

    override fun onBind(intent: Intent?): IBinder? = null

    /** API 34: first version with dataSync limit (~6 hours); calls the one-argument form. */
    @Suppress("DEPRECATION")
    @RequiresApi(34)
    override fun onTimeout(startId: Int) {
        stopAfterTimeout(startId)
    }

    /** API 35+: two-argument form with type FGS. */
    @RequiresApi(35)
    override fun onTimeout(startId: Int, fgsType: Int) {
        stopAfterTimeout(startId)
    }

    private fun stopAfterTimeout(startId: Int) {
        // Refund via WM immediately - no waiting for watchdog (up to 5-9 minutes offline).
        try { RestartWorker.enqueueNow(this, "fgs_timeout") } catch (_: Exception) {}
        // The return should not depend only on the Doze windows of the WorkManager:
        // we reset alarms directly.
        try { WatchdogReceiver.schedule(this) } catch (_: Exception) {}
        try { AlarmeReceiver.schedule(this) } catch (_: Exception) {}
        ticker?.shutdownNow()
        ticker = null
        stopSelf(startId)
    }
}
