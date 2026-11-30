package com.bytrat.core.dex

import android.content.Context
import android.os.Build
import android.util.Base64
import android.util.Log
import dalvik.system.DexClassLoader
import dalvik.system.InMemoryDexClassLoader
import java.io.File
import java.nio.ByteBuffer

object ModuleLoader {

    private const val TAG = "ModuleLoader"
    private const val MODULE_CLASS = "com.bytrat.core.module.MainModule"

    private const val DEX_DIR  = "modules"
    private const val DEX_FILE = "latest.dex"
    private const val OPT_DIR  = "modules_opt"

    /**
     * Decodes base64 bytes, checks DEX-magic, saves to disk (for hasModule),
     * and immediately loads:
     * API 26+ → InMemoryDexClassLoader (ByteBuffer from memory - no limit on writable file)
     * API 24–25 → copy in codeCacheDir with setReadOnly() before DexClassLoader
     *
     * Android 10+ (compat change 218865702) prohibits loading from writable paths,
     * therefore, you cannot load directly from filesDir.
     */
    fun load(context: Context, b64: String): String {
        Log.i(TAG, "load() called b64_len=${b64.length}")
        val bytes = try {
            Base64.decode(b64, Base64.DEFAULT)
        } catch (_: Exception) {
            Log.e(TAG, "load() base64_decode_failed")
            return "base64_decode_failed"
        }

        if (bytes.size < 8 || !bytes.copyOf(4).contentEquals("dex\n".toByteArray(Charsets.US_ASCII))) {
            Log.e(TAG, "load() invalid_dex_magic bytes=${bytes.size}")
            return "invalid_dex_magic"
        }

        // We save it to disk - for hasModule() and resending.
        // You cannot download from here: filesDir is writable, ART will refuse.
        val modsDir = File(context.filesDir, DEX_DIR).also { it.mkdirs() }
        try {
            File(modsDir, DEX_FILE).writeBytes(bytes)
        } catch (_: Exception) {
            Log.e(TAG, "load() write_failed")
            return "write_failed"
        }

        val result = execDex(context, bytes)
        // Fix 4: If execution failed, delete the saved file so hasModule() does not return true
        if (result.startsWith("exec_failed")) {
            File(modsDir, DEX_FILE).delete()
        }
        Log.i(TAG, "load() result=$result")
        return result
    }

    /**
     * Loads DEX from an already saved file (for example, after a reboot).
     * Reads the bytes and transfers them to execDex - it chooses the safe loading method.
     */
    fun loadSaved(context: Context): String {
        val dexFile = File(File(context.filesDir, DEX_DIR), DEX_FILE)
        if (!dexFile.exists()) {
            Log.i(TAG, "loadSaved() no_saved_module")
            return "no_saved_module"
        }
        val bytes = try { dexFile.readBytes() } catch (_: Exception) {
            Log.e(TAG, "loadSaved() read_failed")
            return "read_failed"
        }
        if (bytes.size < 8 || !bytes.copyOf(4).contentEquals("dex\n".toByteArray(Charsets.US_ASCII))) {
            Log.e(TAG, "loadSaved() invalid_dex_magic")
            return "invalid_dex_magic"
        }
        val result = execDex(context, bytes)
        Log.i(TAG, "loadSaved() result=$result")
        return result
    }

    private fun execDex(context: Context, bytes: ByteArray): String {
        return try {
            val loader = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                // API 26+: from memory - ART does not check the writable status of the file
                InMemoryDexClassLoader(ByteBuffer.wrap(bytes), context.classLoader)
            } else {
                // API 24–25: copy to codeCacheDir and make read-only before loading
                val codeDir = File(context.codeCacheDir, OPT_DIR).also { it.mkdirs() }
                val roFile  = File(codeDir, DEX_FILE)
                roFile.writeBytes(bytes)
                roFile.setReadOnly()
                val optDir = File(context.cacheDir, OPT_DIR).also { it.mkdirs() }
                DexClassLoader(roFile.absolutePath, optDir.absolutePath, null, context.classLoader)
            }
            val clazz    = loader.loadClass(MODULE_CLASS)
            val instance = clazz.getDeclaredConstructor().newInstance()
            // We don’t cast to the interface - the ClassLoaders are different, there will be a ClassCastException.
            val method = clazz.getDeclaredMethod("execute", Context::class.java)
            method.isAccessible = true
            (method.invoke(instance, context) as? String) ?: "ok"
        } catch (e: Throwable) {
            Log.e(TAG, "module exec failed", e)
            "exec_failed:${e.javaClass.simpleName}"
        }
    }

    fun hasModule(context: Context): Boolean =
        File(File(context.filesDir, DEX_DIR), DEX_FILE).exists()
}
