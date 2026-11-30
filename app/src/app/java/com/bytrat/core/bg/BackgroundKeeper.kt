package com.bytrat.core.bg

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings

/**
 * Survival mechanics in the background:
 * - exclusion from battery optimization (Doze/App Standby);
 * — OEM autostart (Xiaomi/POCO, Oppo/Realme, Vivo, Huawei/Honor, Samsung) —
 * these vendors have a system that kills background processes without “Autorun”.
 */
object BackgroundKeeper {

    fun isIgnoringBatteryOptimizations(context: Context): Boolean {
        val pm = context.getSystemService(PowerManager::class.java) ?: return false
        return pm.isIgnoringBatteryOptimizations(context.packageName)
    }

    /**
     * On MIUI, ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS opens the consumption page,
     * not Activity Control. For Xiaomi, open HiddenAppsConfigActivity directly.
     */
    fun batterySettingsIntent(context: Context): Intent {
        val m = Build.MANUFACTURER.lowercase()
        if (m.contains("xiaomi") || m.contains("redmi") || m.contains("poco")) {
            val label = try {
                context.applicationInfo.loadLabel(context.packageManager).toString()
            } catch (_: Exception) { context.packageName }
            val miui = Intent().apply {
                component = ComponentName(
                    "com.miui.powerkeeper",
                    "com.miui.powerkeeper.ui.HiddenAppsConfigActivity",
                )
                putExtra("package_name", context.packageName)
                putExtra("package_label", label)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            if (miui.resolveActivity(context.packageManager) != null) return miui
        }
        return Intent(
            Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
            Uri.parse("package:${context.packageName}"),
        )
    }

    fun ignoreBatteryOptimizationsIntent(context: Context): Intent =
        batterySettingsIntent(context)

    /** Manufacturers with aggressive management of background processes. */
    fun isAggressiveOem(): Boolean {
        val m = Build.MANUFACTURER.lowercase()
        return listOf("xiaomi", "redmi", "poco", "oppo", "realme", "oneplus", "vivo", "huawei", "honor")
            .any { m.contains(it) }
    }

    fun manufacturerName(): String =
        Build.MANUFACTURER.replaceFirstChar { it.uppercase() }

    /**
     * Intents on the “Autostart” screen for known firmware.
     * The order is from most likely to alternate; the first one is resolved and opens.
     */
    private fun autostartIntents(context: Context): List<Intent> {
        val m = Build.MANUFACTURER.lowercase()
        val intents = mutableListOf<Intent>()
        fun comp(pkg: String, cls: String) =
            Intent().setComponent(ComponentName(pkg, cls))

        when {
            m.contains("xiaomi") || m.contains("redmi") || m.contains("poco") -> {
                intents += comp("com.miui.securitycenter", "com.miui.permcenter.autostart.AutoStartManagementActivity")
                intents += Intent("miui.intent.action.OP_AUTO_START")
                    .addCategory(Intent.CATEGORY_DEFAULT)
            }
            m.contains("oppo") || m.contains("realme") || m.contains("oneplus") -> {
                intents += comp("com.coloros.safecenter", "com.coloros.safecenter.permission.startup.StartupAppListActivity")
                intents += comp("com.coloros.safecenter", "com.coloros.safecenter.startupapp.StartupAppListActivity")
                intents += comp("com.oplus.safecenter", "com.oplus.safecenter.permission.startup.StartupAppListActivity")
            }
            m.contains("vivo") -> {
                intents += comp("com.vivo.permissionmanager", "com.vivo.permissionmanager.activity.BgStartUpManagerActivity")
                intents += comp("com.iqoo.secure", "com.iqoo.secure.ui.phoneoptimize.AddWhiteListActivity")
            }
            m.contains("huawei") || m.contains("honor") -> {
                intents += comp("com.huawei.systemmanager", "com.huawei.systemmanager.startupmgr.ui.StartupNormalAppListActivity")
                intents += comp("com.huawei.systemmanager", "com.huawei.systemmanager.appcontrol.activity.StartupAppControlActivity")
            }
            m.contains("samsung") -> {
                intents += comp("com.samsung.android.lool", "com.samsung.android.sm.ui.battery.BatteryActivity")
                intents += comp("com.samsung.android.lool", "com.samsung.android.sm.battery.ui.BatteryActivity")
            }
        }
        // A universal fallback option is the settings screen of our application.
        intents += Intent(
            Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
            Uri.parse("package:${context.packageName}"),
        )
        return intents
    }

    /** Opens the AutoPlay screen. Returns false if no screens were found. */
    fun openAutostartSettings(context: Context): Boolean {
        for (intent in autostartIntents(context)) {
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            if (intent.resolveActivity(context.packageManager) != null) {
                return try {
                    context.startActivity(intent)
                    true
                } catch (_: Exception) {
                    false
                }
            }
        }
        return false
    }
}
