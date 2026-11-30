package com.bytrat.core.device

import android.content.Context
import java.util.UUID

/** Stable device identity: uid (generated once) and FCM token. */
object DeviceIdentity {

    private const val PREFS = "device_identity"
    private const val KEY_UID = "uid"
    private const val KEY_FCM = "fcm_token"

    fun uid(context: Context): String {
        val prefs = prefs(context)
        val existing = prefs.getString(KEY_UID, null)
        if (!existing.isNullOrBlank()) return existing
        val fresh = UUID.randomUUID().toString()
        prefs.edit().putString(KEY_UID, fresh).apply()
        return fresh
    }

    fun fcmToken(context: Context): String =
        prefs(context).getString(KEY_FCM, "").orEmpty()

    fun setFcmToken(context: Context, token: String) {
        prefs(context).edit().putString(KEY_FCM, token).apply()
    }

    private fun prefs(context: Context) =
        // DE storage is available until the first unlock: the UID is stable from boot.
        context.applicationContext
            .createDeviceProtectedStorageContext()
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
