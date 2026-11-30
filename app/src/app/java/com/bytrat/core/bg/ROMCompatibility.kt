package com.bytrat.core.bg

import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Settings

/**
 * Vendor background/battery management screens.
 * We do not duplicate autostart - it is already in [BackgroundKeeper.openAutostartSettings].
 */
object ROMCompatibility {

    /** Opens the vendor's battery/background screen; fallback
     * system screen "Ignore battery optimization".
     * Returns false if nothing is opened. */
    fun openBatterySettings(context: Context): Boolean {
        val intents = vendorBatteryIntents() +
            Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
        for (intent in intents) {
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            try {
                context.startActivity(intent)
                return true
            } catch (_: ActivityNotFoundException) {
            } catch (_: Exception) {
            }
        }
        return false
    }

    /** Autorun screen - let's reuse the existing BackgroundKeeper implementation. */
    fun openAutostartSettings(context: Context): Boolean =
        BackgroundKeeper.openAutostartSettings(context)

    private fun vendorBatteryIntents(): List<Intent> {
        val m = Build.MANUFACTURER.lowercase()
        fun comp(pkg: String, cls: String) = Intent().setComponent(ComponentName(pkg, cls))
        return when {
            m.contains("xiaomi") || m.contains("redmi") || m.contains("poco") -> listOf(
                comp("com.miui.powerkeeper", "com.miui.powerkeeper.ui.HiddenAppsConfigActivity"),
                comp("com.miui.securitycenter", "com.miui.powercenter.PowerSettings"),
            )
            m.contains("huawei") || m.contains("honor") -> listOf(
                comp("com.huawei.systemmanager", "com.huawei.systemmanager.power.ui.HwPowerManagerActivity"),
                comp("com.huawei.systemmanager", "com.huawei.systemmanager.optimize.process.ProtectActivity"),
            )
            m.contains("oppo") || m.contains("realme") || m.contains("oneplus") -> listOf(
                comp("com.coloros.oppoguardelf", "com.coloros.powermanager.fuelgaue.PowerConsumptionActivity"),
                comp("com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity"),
            )
            m.contains("vivo") -> listOf(
                comp("com.vivo.abe", "com.vivo.applicationbehaviorengine.ui.ExcessivePowerManagerActivity"),
                comp("com.iqoo.powersaving", "com.iqoo.powersaving.PowerSavingManagerActivity"),
            )
            m.contains("samsung") -> listOf(
                comp("com.samsung.android.lool", "com.samsung.android.sm.ui.battery.BatteryActivity"),
                comp("com.samsung.android.sm", "com.samsung.android.sm.ui.battery.BatteryActivity"),
            )
            else -> emptyList()
        }
    }
}
