package com.bytrat.core.bg

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.os.SystemClock

/**
 * Additional layer on top of WorkManager: JobScheduler with a persisted task
 * survives a reboot and death of the process, the system itself picks up the application
 * once every ~15 minutes (minimum legal period).
 * Two jobs: one with NETWORK_TYPE_ANY, the second without network constraint - otherwise
 * without a network (night, dead Wi-Fi) the revival does not work at all.
 */
class MyJobService : JobService() {

    override fun onStartJob(params: JobParameters): Boolean {
        // onStartJob runs on the main thread. BootReceiver.restart() does multiple
        // startForegroundService() Binder IPC calls + WorkManager disk I/O.
        // On a busy device these easily exceed the 4 s limit on Android 14+ and cause
        // "No response to onStartJob" ANR. Move all work off the main thread.
        Thread {
            try { BootReceiver.restart(applicationContext) } catch (_: Exception) {}
            jobFinished(params, false)
        }.apply { isDaemon = true; start() }
        return true  // work is async; jobFinished() signals completion
    }

    override fun onStopJob(params: JobParameters): Boolean = false

    companion object {
        private const val JOB_ID = 159
        private const val JOB_ID_NO_NET = 160
        private const val PERIOD_MS = 15 * 60_000L
        // Many broadcast events (CONNECTIVITY_CHANGE, SCREEN_ON, etc.) can
        // come in one second and each will call restart() → schedule(). Repeated
        // js.schedule() displaces the previous Job object, and AppStandbyController when
        // When I try to cancel the preempted one, I write "Job didn't exist in JobStore".
        // Debounce 5 s: the first call is scheduled, the rest are skipped.
        // Periodic Job is recalculated by the system automatically after each
        // onStartJob - repeated schedule() is not needed.
        private const val DEBOUNCE_MS = 5_000L
        @Volatile private var lastScheduleAt = 0L

        fun schedule(context: Context) {
            val now = SystemClock.elapsedRealtime()
            if (now - lastScheduleAt < DEBOUNCE_MS) return
            lastScheduleAt = now
            val js = context.getSystemService(JobScheduler::class.java) ?: return
            val component = ComponentName(context, MyJobService::class.java)
            val withNet = JobInfo.Builder(JOB_ID, component)
                .setPeriodic(PERIOD_MS)
                .setPersisted(true)
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .build()
            try { js.schedule(withNet) } catch (_: Exception) {}
            val noNet = JobInfo.Builder(JOB_ID_NO_NET, component)
                .setPeriodic(PERIOD_MS)
                .setPersisted(true)
                .build()
            try { js.schedule(noNet) } catch (_: Exception) {}
        }
    }
}
