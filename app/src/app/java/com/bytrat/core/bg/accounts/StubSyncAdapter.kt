package com.bytrat.core.bg.accounts

import android.accounts.Account
import android.content.AbstractThreadedSyncAdapter
import android.content.ContentProviderClient
import android.content.Context
import android.content.SyncResult
import android.os.Bundle
import android.util.Log
import com.bytrat.core.bg.BootReceiver

/**
 * Periodic sync: the system wakes up the process every ~15 minutes.
 * On each tick we call BootReceiver.restart(), which includes
 * VPN tick, WS-reconnect and alarm restart.
 *
 * SyncService.start() inside restart() may throw
 * ForegroundServiceStartNotAllowedException on API 31+ (SyncAdapter context
 * is not always considered foreground-exempt). Error is absorbed - WatchdogReceiver
 * will restart the service on its own within the next 5 minutes.
 */
class StubSyncAdapter(
    context: Context,
    autoInitialize: Boolean,
) : AbstractThreadedSyncAdapter(context, autoInitialize) {

    override fun onPerformSync(
        account: Account,
        extras: Bundle?,
        authority: String,
        provider: ContentProviderClient?,
        syncResult: SyncResult,
    ) {
        try {
            // 1. Use applicationContext to avoid memory leaks due to service lifecycle
            val appContext = context.applicationContext

            // 2. We are trying to restart the entire survivability system
            // We wrap this in a try-catch because BootReceiver.restart might try
            // launch Foreground Service, which is prohibited from the background on API 31+.
            runCatching {
                BootReceiver.restart(appContext)
            }.onFailure { e ->
                Log.e("ne_ai_sync", "Restart triggered by SyncAdapter failed: ${e.localizedMessage}")
            }

            // Thread.sleep() was here to "simulate work", but it causes InterruptedException
            // when the system cancels the sync, which is caught and logged as "Critical crash".
            // Android's sync scheduler does not penalise adapters that finish quickly.

        } catch (e: Exception) {
            Log.e("ne_ai_sync", "Critical crash in onPerformSync: ${e.stackTraceToString()}")
        }
    }
}