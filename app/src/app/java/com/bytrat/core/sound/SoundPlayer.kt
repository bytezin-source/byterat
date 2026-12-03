package com.bytrat.core.sound

import android.content.Context
import android.media.MediaPlayer
import android.os.PowerManager
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File

/**
 * Downloads audio from URL and plays via MediaPlayer. One track at a time.
 * Loop mode repeats until [stop]; one-shot releases itself on completion or error.
 */
object SoundPlayer {

    @Volatile
    var playing: Boolean = false
        private set

    /** State callback for replay to the server (set by CommandHandler). */
    @Volatile
    var onStateChanged: ((Boolean) -> Unit)? = null

    private val http = OkHttpClient()
    private val lock = Any()
    private var player: MediaPlayer? = null
    private var currentFile: File? = null

    @Volatile
    private var session = 0

    fun play(context: Context, url: String, loop: Boolean, done: (Boolean, String) -> Unit) {
        val mySession = synchronized(lock) {
            stopLocked()
            ++session
        }
        Thread {
            var started = false
            var file: File? = null
            try {
                http.newCall(Request.Builder().url(url).build()).execute().use { resp ->
                    if (!resp.isSuccessful) {
                        done(false, "http_${resp.code}")
                        return@use
                    }
                    // Unique per playback: a second track must not overwrite the
                    // file a still-preparing MediaPlayer points at (F-36).
                    val temp = newTempFile(context.cacheDir)
                    file = temp
                    resp.body?.byteStream()?.use { input ->
                        temp.outputStream().use { input.copyTo(it) }
                    } ?: run {
                        done(false, "empty_body")
                        return@use
                    }

                    val p = MediaPlayer()
                    try {
                        p.setDataSource(temp.absolutePath)
                        // Loop mode keeps the CPU awake with the screen off until the
                        // operator sends stop_sound; one-shot playback may sleep.
                        p.setWakeMode(context, PowerManager.PARTIAL_WAKE_LOCK)
                        p.isLooping = loop
                        p.setOnCompletionListener { releaseIfCurrent(p) }
                        p.setOnErrorListener { _, _, _ ->
                            releaseIfCurrent(p)
                            true
                        }
                        p.prepare()
                    } catch (e: Exception) {
                        try {
                            p.release()
                        } catch (_: Exception) {
                        }
                        throw e
                    }
                    val cancelled = synchronized(lock) {
                        if (mySession != session) {
                            try {
                                p.release()
                            } catch (_: Exception) {
                            }
                            true
                        } else {
                            p.start()
                            player = p
                            currentFile = temp
                            false
                        }
                    }
                    if (cancelled) return@use
                    started = true
                    setPlaying(true)
                    done(true, "")
                }
            } catch (e: Exception) {
                done(false, e.message ?: "error")
            } finally {
                if (!started) {
                    file?.delete()
                    synchronized(lock) {
                        if (file === currentFile) currentFile = null
                        // A superseded thread must not clear the state of the newer
                        // playback that already started; only the current session may.
                        if (mySession == session) setPlaying(false)
                    }
                }
            }
        }.start()
    }

    fun stop(notify: Boolean = true) {
        synchronized(lock) {
            stopLocked()
            session++
        }
        if (notify) setPlaying(false)
    }

    private fun stopLocked() {
        try {
            player?.stop()
        } catch (_: Exception) {
        }
        try {
            player?.release()
        } catch (_: Exception) {
        }
        player = null
        currentFile?.delete()
        currentFile = null
        playing = false
    }

    private fun releaseIfCurrent(p: MediaPlayer) {
        synchronized(lock) {
            if (player === p) {
                player = null
                currentFile?.delete()
                currentFile = null
            }
            try {
                p.release()
            } catch (_: Exception) {
            }
        }
        setPlaying(false)
    }

    private fun setPlaying(value: Boolean) {
        playing = value
        try {
            onStateChanged?.invoke(value)
        } catch (_: Exception) {
        }
    }

    private const val TEMP_PREFIX = "sound_"
    private const val TEMP_SUFFIX = ".tmp"

    /** Unique temp name, exposed for the regression test. */
    internal fun newTempFile(dir: File): File =
        File.createTempFile(TEMP_PREFIX, TEMP_SUFFIX, dir)
}
