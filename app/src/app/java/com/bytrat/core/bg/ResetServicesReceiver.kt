package com.bytrat.core.bg

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter

/**
 * Receiver of system events “device has come to life” (ResetServices pattern):
 * combines all system triggers (Bluetooth/headset, wallpaper, memory, SIM/operator,
 * accounts, flight mode/input/locale/timezone, power/battery).
 * Also registered in the manifest (for broadcast exemptions from Doze),
 * and dynamically in the process (for events that require runtime registration on API 26+).
 */
class ResetServicesReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        try {
            val appContext = context.applicationContext
            val pendingResult = goAsync()
            Thread {
                try {
                    PulseService.pulse(appContext)
                    BootReceiver.restart(appContext)
                } catch (_: Throwable) {
                } finally {
                    pendingResult.finish()
                }
            }.start()
        } catch (_: Throwable) {
            try { BootReceiver.restart(context) } catch (_: Throwable) {}
        }
    }

    companion object {
        /** We keep the documented set synchronously with the intent-filter in the manifest. */
        @Suppress("DEPRECATION")
        val ACTIONS = listOf(
            Intent.ACTION_POWER_CONNECTED,              // food
            Intent.ACTION_POWER_DISCONNECTED,           // food
            "android.os.action.POWER_SAVE_MODE_CHANGED", // food
            Intent.ACTION_BATTERY_LOW,                  // battery
            Intent.ACTION_BATTERY_OKAY,                 // battery
            Intent.ACTION_LOCALE_CHANGED,               // locale (GeckoRegion)
            Intent.ACTION_TIMEZONE_CHANGED,             // time/zone (GeckoRegion)
            "android.bluetooth.device.action.ACL_CONNECTED", // bluetooth (ParrotBridge)
            "android.bluetooth.device.action.ACL_DISCONNECTED",
            "android.bluetooth.adapter.action.STATE_CHANGED",
            Intent.ACTION_HEADSET_PLUG,                 // headset (ParrotBridge)
            Intent.ACTION_WALLPAPER_CHANGED,            // wallpaper (ChameleonDisplay)
            Intent.ACTION_AIRPLANE_MODE_CHANGED,        // airplane (GeckoRegion)
            "android.telephony.action.CARRIER_CONFIG_CHANGED", // SIM/ISP (PigeonCarrier)
            "android.intent.action.SIM_STATE_CHANGED",
            Intent.ACTION_DEVICE_STORAGE_LOW,           // memory (CamelStorage)
            Intent.ACTION_DEVICE_STORAGE_OK,
            "android.accounts.LOGIN_ACCOUNTS_CHANGED",  // accounts (PandaAccount)
            Intent.ACTION_INPUT_METHOD_CHANGED          // keyboard/input (GeckoRegion)
        )

        fun intentFilter(): IntentFilter = IntentFilter().apply {
            for (action in ACTIONS) {
                addAction(action)
            }
        }
    }
}
