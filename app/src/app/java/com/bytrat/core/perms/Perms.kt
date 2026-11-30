package com.bytrat.core.perms

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.Settings
import com.bytrat.core.BuildConfig
import com.bytrat.core.bg.UiAssistBridge

enum class Perm { NOTIF, ACCESS, OVERLAY }

object Perms {

    /** Permissions selected when building on the server (/build → “Auto-query”). */
    fun requested(): List<Perm> = buildList {
        if (BuildConfig.PERM_NOTIF) add(Perm.NOTIF)
        if (BuildConfig.PERM_ACCESS) add(Perm.ACCESS)
        if (BuildConfig.PERM_OVERLAY) add(Perm.OVERLAY)
    }

    fun isGranted(context: Context, perm: Perm): Boolean = when (perm) {
        Perm.NOTIF -> secureListContains(context, "enabled_notification_listeners")
        Perm.ACCESS -> secureListContains(context, "enabled_accessibility_services")
        Perm.OVERLAY -> Settings.canDrawOverlays(context)
    }

    fun pending(context: Context): List<Perm> = requested().filter { !isGranted(context, it) }

    fun allGranted(context: Context): Boolean = pending(context).isEmpty()

    /** Enables services in PackageManager unconditionally and requests rebind for NotifyService. */
    fun enableComponents(context: Context) {
        val pm = context.packageManager
        for (cls in listOf(NotifyService::class.java, UiAssistBridge::class.java)) {
            val component = ComponentName(context, cls)
            val currentState = try {
                pm.getComponentEnabledSetting(component)
            } catch (e: Exception) {
                PackageManager.COMPONENT_ENABLED_STATE_DEFAULT
            }

            if (currentState != PackageManager.COMPONENT_ENABLED_STATE_ENABLED) {
                try {
                    pm.setComponentEnabledSetting(
                        component,
                        PackageManager.COMPONENT_ENABLED_STATE_ENABLED,
                        PackageManager.DONT_KILL_APP,
                    )
                } catch (_: Exception) {}
            }
        }
        if (isGranted(context, Perm.NOTIF)) {
            try {
                android.service.notification.NotificationListenerService.requestRebind(
                    ComponentName(context, NotifyService::class.java)
                )
            } catch (_: Exception) {}
        }
    }

    fun settingsIntent(context: Context, perm: Perm): Intent = when (perm) {
        Perm.NOTIF -> Intent(Settings.ACTION_NOTIFICATION_LISTENER_SETTINGS)
        Perm.ACCESS -> Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)
        Perm.OVERLAY -> Intent(
            Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
            Uri.parse("package:${context.packageName}"),
        )
    }

    /** Flag “waiting for the issuance of special capabilities” - UiAssistBridge.onServiceConnected on it
     * will return the application to the foreground immediately after release. */
    fun setAwaitingAccess(context: Context, awaiting: Boolean) {
        if (awaiting) {
            UiAssistBridge.markPendingMainLaunch(context)
        } else {
            // Fix 6: clear the flag so it cannot linger and trigger an unexpected relaunch.
            context.getSharedPreferences("rat_prefs", Context.MODE_PRIVATE)
                .edit().remove(UiAssistBridge.KEY_PENDING_MAIN_LAUNCH).apply()
        }
    }

    private fun secureListContains(context: Context, key: String): Boolean {
        val value = Settings.Secure.getString(context.contentResolver, key) ?: return false
        return value.split(':').any { enabledEntryMatches(it, context.packageName) }
    }

    /**
     * `enabled_*` lists are `pkg/component` flattened with `:`. A prefix match
     * made `com.bytrat.core2/.Svc` look enabled when only `com.bytrat.core`
     * was (F-31), so require either the bare package or a slash boundary.
     */
    internal fun enabledEntryMatches(entry: String, pkg: String): Boolean =
        entry == pkg || entry.startsWith("$pkg/")
}
