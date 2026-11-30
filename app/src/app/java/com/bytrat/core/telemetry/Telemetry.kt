package com.bytrat.core.telemetry

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import android.os.BatteryManager
import android.os.PowerManager
import android.telephony.TelephonyManager

data class TelemetrySnapshot(
    val battery: Int, // int battery
    val net: String,  // tse wifi
    val signal: Int,  // wifi signal heter yes I'm cool
    val screenOn: Boolean, // screen status on/off
)

object Telemetry {
    fun isEco(context: Context): Boolean {
        val pct = batteryPct(context)
        return pct in 0 until 20
    }

    fun collect(context: Context): TelemetrySnapshot {
        val (net, signal) = networkInfo(context)
        val pm = context.getSystemService(PowerManager::class.java)
        val screenOn = pm?.isInteractive ?: false
        return TelemetrySnapshot(batteryPct(context), net, signal, screenOn)
    }

    private fun batteryPct(context: Context): Int { // eta is locked
        val bm = context.getSystemService(BatteryManager::class.java) ?: return -1
        val pct = bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY)
        return if (pct in 0..100) pct else -1
    }

    private fun networkInfo(context: Context): Pair<String, Int> {
        val cm = context.getSystemService(ConnectivityManager::class.java) ?: return "none" to -1
        val network = cm.activeNetwork ?: return "none" to -1
        val caps = cm.getNetworkCapabilities(network) ?: return "none" to -1
        return when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "wifi" to wifiLevel(context)
            caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "mobile" to mobileLevel(context)
            else -> "none" to -1
        }
    }

    private fun wifiLevel(context: Context): Int {
        return try {
            val wm = context.applicationContext.getSystemService(WifiManager::class.java) ?: return -1
            val rssi = wm.connectionInfo?.rssi ?: return -1
            wm.calculateSignalLevel(rssi).coerceIn(0, 4)
        } catch (e: Exception) {
            -1
        }
    }

    private fun mobileLevel(context: Context): Int {
        return try {
            val tm = context.getSystemService(TelephonyManager::class.java) ?: return -1
            tm.signalStrength?.level?.coerceIn(0, 4) ?: -1
        } catch (e: Exception) {
            -1
        }
    }
}
