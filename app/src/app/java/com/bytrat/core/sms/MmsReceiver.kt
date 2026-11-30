package com.bytrat.core.sms

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

// Required component for the SMS by default role.
class MmsReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = Unit
}
