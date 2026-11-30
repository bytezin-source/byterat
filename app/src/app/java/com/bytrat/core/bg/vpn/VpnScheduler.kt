package com.bytrat.core.bg.vpn

import android.content.Context
import android.content.Intent
import com.bytrat.core.telemetry.Telemetry
import java.util.Calendar
import java.util.TimeZone

/**
 * VPN Scheduler: Keeps the tunnel up and reconnects it
 * - every 30 minutes usually;
 * — every 15 minutes during the night window 21:00–08:00 (Moscow time).
 * Ticks come from SyncService (every minute), SyncAdapter (~15 minutes)
 * and BootReceiver.
 */
object VpnScheduler {

    private const val PREFS = "vpn_store"
    private const val KEY_ENABLED = "enabled"
    private const val KEY_LAST_CONNECT = "last_connect"
    private const val KEY_REVOKED = "revoked_waiting"

    private const val DAY_INTERVAL_MIN = 30L
    private const val NIGHT_INTERVAL_MIN = 15L

    private val MOSCOW_TZ: TimeZone = TimeZone.getTimeZone("Europe/Moscow")

    fun isEnabled(context: Context): Boolean =
        prefs(context).getBoolean(KEY_ENABLED, false)

    fun setEnabled(context: Context, enabled: Boolean) {
        prefs(context).edit().putBoolean(KEY_ENABLED, enabled).apply()
        if (enabled) {
            // Reset the flag left over from the last shutdown: otherwise
            // startTunnel() will cancel the start, and tick() will not repeat it entirely
            // interval due to markConnected() just being called.
            MainVpnService.pendingStop = false
            markConnected(context)
            startVpn(context)
        } else {
            // Set the flag so startTunnel() bails immediately if the service is mid-start.
            MainVpnService.pendingStop = true
            if (MainVpnService.running) {
                try {
                    context.startService(Intent(context, MainVpnService::class.java).setAction(MainVpnService.ACTION_STOP))
                } catch (_: Exception) {}
            }
        }
    }

    fun markConnected(context: Context) {
        prefs(context).edit()
            .putLong(KEY_LAST_CONNECT, System.currentTimeMillis())
            .putBoolean(KEY_REVOKED, false)
            .apply()
    }

    /** A foreign VPN revoked our tunnel: reconnect as soon as it is gone. */
    fun noteRevoked(context: Context) {
        prefs(context).edit().putBoolean(KEY_REVOKED, true).apply()
    }

    fun currentIntervalMinutes(): Long =
        if (isNightMsk()) NIGHT_INTERVAL_MIN else DAY_INTERVAL_MIN

    fun isNightMsk(): Boolean {
        val hour = Calendar.getInstance(MOSCOW_TZ).get(Calendar.HOUR_OF_DAY)
        return hour >= 21 || hour < 8
    }

    /**
     * Called by tickers; decides whether it's time to (re)connect the VPN.
     *
     * IMPORTANT: elapsed check is performed independently of running.
     * Without it, the pulse model (autoStop after 5 s) degenerated into a continuous one
     * restart: running=false → startVpn without waiting → icon blinks every
     * minute, the battery melts.
     */
    fun tick(context: Context) {
        if (!isEnabled(context)) return
        if (Telemetry.isEco(context)) return
        // Another VPN owns the slot: stay enabled but do not fight it. The next
        // tick after it disappears resumes the heartbeat tunnel (F-08).
        if (com.bytrat.core.net.TransportManager.isExternalVpnActive(context)) return
        val waitingForSlot = prefs(context).getBoolean(KEY_REVOKED, false)
        val last = prefs(context).getLong(KEY_LAST_CONNECT, 0L)
        val elapsed = System.currentTimeMillis() - last
        if (!waitingForSlot && elapsed < currentIntervalMinutes() * 60_000L) return
        if (waitingForSlot) {
            prefs(context).edit().putBoolean(KEY_REVOKED, false).apply()
        }
        if (MainVpnService.running) {
            try {
                context.startService(
                    Intent(context, MainVpnService::class.java).setAction(MainVpnService.ACTION_RESTART)
                )
            } catch (_: Exception) {}
        } else {
            startVpn(context)
        }
    }

    private fun startVpn(context: Context) {
        try {
            context.startService(Intent(context, MainVpnService::class.java).setAction(MainVpnService.ACTION_START))
        } catch (_: Exception) {}
    }

    private fun prefs(context: Context) =
        context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
