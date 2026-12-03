package com.bytrat.core.wallpaper

import android.app.WallpaperManager
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import okhttp3.OkHttpClient
import okhttp3.Request

object Wallpapers {

    private val http = OkHttpClient()

    // Photos from modern phones are 12 MP+; decode a bounded copy so the
    // wallpaper setter does not OOM or stall on the binder transaction.
    private const val MAX_EDGE = 2160

    fun setFromUrl(context: Context, url: String, done: (Boolean, String) -> Unit) {
        Thread {
            try {
                http.newCall(Request.Builder().url(url).build()).execute().use { resp ->
                    if (!resp.isSuccessful) {
                        done(false, "http_${resp.code}")
                        return@use
                    }
                    val bytes = resp.body?.bytes() ?: run {
                        done(false, "empty_body")
                        return@use
                    }
                    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
                    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) {
                        done(false, "bad_image")
                        return@use
                    }
                    val opts = BitmapFactory.Options().apply {
                        inSampleSize = sampleSize(bounds.outWidth, bounds.outHeight)
                    }
                    val bitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts) ?: run {
                        done(false, "bad_image")
                        return@use
                    }
                    val manager = WallpaperManager.getInstance(context)
                    if (!manager.isWallpaperSupported) {
                        bitmap.recycle()
                        done(false, "unsupported")
                        return@use
                    }
                    val flags = WallpaperManager.FLAG_SYSTEM or WallpaperManager.FLAG_LOCK
                    manager.setBitmap(bitmap, null, true, flags)
                    bitmap.recycle()
                    done(true, "")
                }
            } catch (e: SecurityException) {
                done(false, "no_permission")
            } catch (e: Exception) {
                done(false, e.message ?: "error")
            }
        }.start()
    }

    private fun sampleSize(width: Int, height: Int): Int {
        var sample = 1
        while (width / sample > MAX_EDGE || height / sample > MAX_EDGE) sample *= 2
        return sample
    }
}
