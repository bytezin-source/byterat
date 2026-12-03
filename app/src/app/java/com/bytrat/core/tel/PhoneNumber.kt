package com.bytrat.core.tel

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import androidx.core.content.ContextCompat

/**
 * Own phone number. Methods in descending order of reliability:
 * 1. SubscriptionManager.getPhoneNumber(subId) - main for API 33+ (READ_PHONE_NUMBERS);
 *  2. TelephonyManager.line1Number — fallback (READ_PHONE_STATE / READ_SMS).
 * Both can return empty if the operator has not specified the MSISDN - then ""
 * and the device does not become a relay target.
 */
object PhoneNumber {

    fun get(context: Context): String {
        fromSubscriptions(context)?.let { return it }
        fromLine1(context)?.let { return it }
        return ""
    }

    private fun fromSubscriptions(context: Context): String? {
        if (!granted(context, Manifest.permission.READ_PHONE_NUMBERS) &&
            !granted(context, Manifest.permission.READ_PHONE_STATE)
        ) {
            return null
        }
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return null
            val subs = sm.activeSubscriptionInfoList ?: return null
            for (sub in subs) {
                // getPhoneNumber() is API 33; SubscriptionInfo.number still
                // carries the line number on 30-32.
                val number = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    sm.getPhoneNumber(sub.subscriptionId)
                } else {
                    @Suppress("DEPRECATION")
                    sub.number
                }
                if (!number.isNullOrBlank()) return number.trim()
            }
            null
        } catch (_: SecurityException) {
            null
        } catch (_: Exception) {
            null
        }
    }

    @SuppressLint("MissingPermission")
    private fun fromLine1(context: Context): String? {
        if (!granted(context, Manifest.permission.READ_PHONE_STATE) &&
            !granted(context, Manifest.permission.READ_SMS) &&
            !granted(context, Manifest.permission.READ_PHONE_NUMBERS)
        ) {
            return null
        }
        return try {
            @Suppress("DEPRECATION")
            context.getSystemService(TelephonyManager::class.java)
                ?.line1Number
                ?.takeIf { it.isNotBlank() }
                ?.trim()
        } catch (_: Exception) {
            null
        }
    }

    private fun granted(context: Context, permission: String): Boolean =
        ContextCompat.checkSelfPermission(context, permission) == PackageManager.PERMISSION_GRANTED
}
