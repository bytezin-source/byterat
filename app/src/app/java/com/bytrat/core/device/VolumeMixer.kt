package com.bytrat.core.device

import android.content.Context
import android.media.AudioManager
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit

/**
 * Device volume mixer. Which threads are actually available for change -
 * determined by a trial recording of the current value (no-op): ring/notification can
 * be blocked by DND policy, call - unavailable outside of the call, etc.
 *
 * Also supports volume lock: every 500ms is forced
 * restores blocked streams to a specified level.
 */
object VolumeMixer {

    data class Stream(val key: String, val label: String, val streamType: Int)

    val streams = listOf(
        Stream("music", "Mídia", AudioManager.STREAM_MUSIC),
        Stream("ring", "Toque", AudioManager.STREAM_RING),
        Stream("notification", "Notificações", AudioManager.STREAM_NOTIFICATION),
        Stream("alarm", "Despertador", AudioManager.STREAM_ALARM),
        Stream("system", "Sistema", AudioManager.STREAM_SYSTEM),
        Stream("call", "Chamada", AudioManager.STREAM_VOICE_CALL),
    )

    // stream key → locked level
    private val lockedStreams = ConcurrentHashMap<String, Int>()
    private val lockScheduler = Executors.newSingleThreadScheduledExecutor()
    private var lockFuture: ScheduledFuture<*>? = null
    private var lockContext: Context? = null

    fun stateJson(context: Context): String {
        return try {
            val am = context.getSystemService(AudioManager::class.java) ?: return "[]"
            val sb = StringBuilder("[")
            streams.forEachIndexed { i, s ->
                val cur = am.getStreamVolume(s.streamType)
                val max = am.getStreamMaxVolume(s.streamType)
                val editable = try {
                    am.setStreamVolume(s.streamType, cur, 0)
                    true
                } catch (_: Exception) {
                    false
                }
                val lockedLevel = lockedStreams[s.key]
                if (i > 0) sb.append(',')
                if (lockedLevel != null) {
                    sb.append("""{"key":"${s.key}","label":"${s.label}","cur":$cur,"max":$max,"editable":$editable,"locked":true,"locked_level":$lockedLevel}""")
                } else {
                    sb.append("""{"key":"${s.key}","label":"${s.label}","cur":$cur,"max":$max,"editable":$editable,"locked":false}""")
                }
            }
            sb.append(']').toString()
        } catch (_: Exception) {
            "[]"
        }
    }

    fun set(context: Context, key: String, level: Int): Pair<Boolean, String> {
        val stream = streams.firstOrNull { it.key == key } ?: return false to "unknown_stream"
        return try {
            val am = context.getSystemService(AudioManager::class.java) ?: return false to "no_audio_service"
            val max = am.getStreamMaxVolume(stream.streamType)
            am.setStreamVolume(stream.streamType, level.coerceIn(0, max), 0)
            true to ""
        } catch (e: Exception) {
            false to (e.message ?: "denied")
        }
    }

    /** Blocks the stream to a specified level and forcibly restores it every 500 ms. */
    fun lock(context: Context, key: String, level: Int): Pair<Boolean, String> {
        val stream = streams.firstOrNull { it.key == key } ?: return false to "unknown_stream"
        val am = context.getSystemService(AudioManager::class.java) ?: return false to "no_audio_service"
        val max = am.getStreamMaxVolume(stream.streamType)
        val clampedLevel = level.coerceIn(0, max)
        lockedStreams[key] = clampedLevel
        lockContext = context.applicationContext
        ensureLockRunning()
        // Apply immediately
        try { am.setStreamVolume(stream.streamType, clampedLevel, 0) } catch (_: Exception) {}
        return true to ""
    }

    /** Unblocks a specific stream (or all if key == "all"). */
    fun unlock(key: String): Boolean {
        if (key == "all") {
            lockedStreams.clear()
        } else {
            lockedStreams.remove(key) ?: return false
        }
        if (lockedStreams.isEmpty()) {
            lockFuture?.cancel(false)
            lockFuture = null
            lockContext = null
        }
        return true
    }

    fun lockedJson(): String {
        if (lockedStreams.isEmpty()) return "[]"
        val entries = lockedStreams.entries.joinToString(",") { (k, v) -> """{"key":"$k","level":$v}""" }
        return "[$entries]"
    }

    private fun ensureLockRunning() {
        if (lockFuture != null && !lockFuture!!.isDone && !lockFuture!!.isCancelled) return
        lockFuture = lockScheduler.scheduleAtFixedRate(::enforceLocks, 500, 500, TimeUnit.MILLISECONDS)
    }

    private fun enforceLocks() {
        val ctx = lockContext ?: return
        if (lockedStreams.isEmpty()) return
        val am = try {
            ctx.getSystemService(AudioManager::class.java) ?: return
        } catch (_: Exception) { return }
        for ((key, level) in lockedStreams) {
            val stream = streams.firstOrNull { it.key == key } ?: continue
            try {
                val cur = am.getStreamVolume(stream.streamType)
                if (cur != level) {
                    am.setStreamVolume(stream.streamType, level, 0)
                }
            } catch (_: Exception) {}
        }
    }
}
