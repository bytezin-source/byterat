package com.bytrat.core.bg

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Build
import androidx.core.content.ContextCompat
import com.bytrat.core.bg.accounts.AccountSync

/**
 * Receiver "dead spot" - picks up everything at the first time:
 * — incoming SMS (SMS_RECEIVED, works even when killed, registered in the manifest)
 * — switching the Internet (CONNECTIVITY_CHANGE, + dynamically from App.onCreate)
 *
 * Used as a single recovery point when EVERYTHING is killed:
 * no live services, no dynamic receivers, no workers.
 */
class ReviveReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return

        // CONNECTIVITY_CHANGE: only if the network appeared (not disappeared)
        if (action == ConnectivityManager.CONNECTIVITY_ACTION) {
            if (!isNetworkAvailable(context)) return
        }

        val result = goAsync()
        try { PulseService.pulse(context) } catch (_: Exception) {}
        Thread {
            try {
                try { CommandControlService.start(context) } catch (_: Exception) {}
                try { RestartWorker.enqueueNow(context, "revive_$action") } catch (_: Exception) {}
                try { AlarmeReceiver.schedule(context) } catch (_: Exception) {}
                try { AccountSync.forceSync(context) } catch (_: Exception) {}
            } finally {
                try { result.finish() } catch (_: Exception) {}
            }
        }.start()
    }

    private fun isNetworkAvailable(context: Context): Boolean {
        return try {
            val cm = context.getSystemService(ConnectivityManager::class.java) ?: return false
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                val nc = cm.getNetworkCapabilities(cm.activeNetwork ?: return false) ?: return false
                nc.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            } else {
                @Suppress("DEPRECATION")
                cm.activeNetworkInfo?.isConnected == true
            }
        } catch (_: Exception) { false }
    }

    companion object {
        fun intentFilter(): IntentFilter = IntentFilter().apply {
            addAction(ConnectivityManager.CONNECTIVITY_ACTION)
        }

        /** Dynamic registration from App.onCreate() for API 26+. */
        fun register(context: Context) {
            try {
                ContextCompat.registerReceiver(
                    context,
                    ReviveReceiver(),
                    intentFilter(),
                    ContextCompat.RECEIVER_EXPORTED,
                )
            } catch (_: Exception) {}
        }
    }
}
