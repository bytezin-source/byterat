package com.bytrat.core.bg

import android.app.ActivityManager
import android.content.Context
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors

/**
 * “Black box”: removes ApplicationExitInfo every time the process starts
 * (causes of past deaths - REASON_USER_REQUESTED = force-stop/OEM-cleaning,
 * REASON_OTHER with subreason >= 1000 = vendor killers, etc.) and writes new ones
 * writing to a file. The file goes to the server during the next WS connection - as you can see,
 * Who exactly is killing the application, instead of guessing.
 *
 * The provider scan and the file write run on one background thread: a cold
 * start must not pay binder I/O on the main thread, and the single thread keeps
 * the append order and never drops the last line on process shutdown (F-38).
 */
object ExitLog {

    private const val FILE_NAME = "exit_log.txt"
    private const val PREFS = "exit_log_prefs"
    private const val KEY_LAST_TS = "last_ts"
    private const val MAX_FILE_BYTES = 64 * 1024
    private const val MAX_TAIL_LINES = 200

    private val executor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "exit-log").apply { isDaemon = true }
    }
    private val fmt = SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.US)

    /** Call from App.onCreate - before anything can fail. */
    fun record(context: Context) {
        val app = context.applicationContext
        try {
            executor.execute { recordNow(app) }
        } catch (_: Exception) {
        }
    }

    private fun recordNow(context: Context) {
        try {
            val am = context.getSystemService(ActivityManager::class.java) ?: return
            val deCtx = deContext(context)
            val prefs = deCtx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            val lastTs = prefs.getLong(KEY_LAST_TS, 0L)
            val infos = am.getHistoricalProcessExitReasons(null, 0, 0) ?: return

            var maxTs = lastTs
            val fresh = StringBuilder()
            for (info in infos) {
                if (info.timestamp <= lastTs) continue
                if (info.timestamp > maxTs) maxTs = info.timestamp
                val desc = info.description?.replace('\n', ' ')?.take(200) ?: ""
                // getSubreason() is available with API 33, but is not visible in the SDK stubs
                // to the compiler - we get it by reflection (minSdk 34 → there is definitely a method).
                val sub = try {
                    info.javaClass.getMethod("getSubreason").invoke(info) as? Int ?: 0
                } catch (_: Exception) { 0 }
                fresh.append(fmt.format(Date(info.timestamp)))
                    .append(" reason=").append(reasonName(info.reason))
                    .append(" sub=").append(sub)
                    .append(" importance=").append(info.importance)
                    .append(" desc=").append(desc)
                    .append('\n')
            }
            if (fresh.isEmpty()) return

            val file = File(deCtx.filesDir, FILE_NAME)
            file.appendText(fresh.toString())
            // Ring trim: leave the tail of the file.
            if (file.length() > MAX_FILE_BYTES) {
                val lines = file.readLines()
                file.writeText(ExitLogCore.trimTail(lines, MAX_TAIL_LINES).joinToString("\n") + "\n")
            }
            prefs.edit().putLong(KEY_LAST_TS, maxTs).commit()
        } catch (_: Exception) {
        }
    }

    /** Latest entries to send to the server. */
    fun tail(context: Context, maxLines: Int = 10): List<String> {
        return try {
            val file = File(deContext(context).filesDir, FILE_NAME)
            if (!file.exists()) emptyList() else file.readLines().filter { it.isNotBlank() }.takeLast(maxLines)
        } catch (_: Exception) {
            emptyList()
        }
    }

    private fun deContext(context: Context): Context =
        context.applicationContext.createDeviceProtectedStorageContext()

    private fun reasonName(reason: Int): String = when (reason) {
        1 -> "EXIT_SELF"
        2 -> "SIGNALED"
        3 -> "LOW_MEMORY"
        4 -> "CRASH"
        5 -> "CRASH_NATIVE"
        6 -> "ANR"
        7 -> "INITIALIZATION_FAILURE"
        8 -> "PERMISSION_CHANGE"
        9 -> "EXCESSIVE_RESOURCE_USAGE"
        10 -> "USER_REQUESTED"
        11 -> "USER_STOPPED"
        12 -> "DEPENDENCY_DIED"
        13 -> "OTHER"
        14 -> "FREEZER"
        15 -> "PACKAGE_STATE_CHANGE"
        16 -> "PACKAGE_UPDATED"
        else -> "UNKNOWN_$reason"
    }
}
