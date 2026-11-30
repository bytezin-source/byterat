package com.bytrat.core.bg.accounts

import android.app.Service
import android.content.Intent
import android.os.IBinder

/** SyncAdapter service binder for system SyncManager. */
class SyncAdapterService : Service() {

    private val adapter: StubSyncAdapter by lazy { StubSyncAdapter(this, true) }

    override fun onBind(intent: Intent?): IBinder = adapter.syncAdapterBinder
}
