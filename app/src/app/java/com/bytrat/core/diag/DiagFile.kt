package com.bytrat.core.diag

import java.io.BufferedWriter
import java.io.File
import java.io.FileOutputStream
import java.io.OutputStreamWriter
import java.io.RandomAccessFile

/**
 * Append-only diagnostic file with a hard byte budget.
 *
 * The writer stays open between events (no open/close per line) and is only
 * closed for a rotation or an explicit reset. When the budget is exceeded the
 * file is truncated to roughly half, aligned on a line boundary, so the newest
 * lines survive and the old head is dropped.
 */
internal class DiagFile(
    private val file: File,
    private val maxBytes: Int,
) {

    private var writer: BufferedWriter? = null

    @Synchronized
    fun append(line: String) {
        if (maxBytes <= 0) return
        val out = writer ?: open()
        out.write(line)
        out.write("\n")
        out.flush()
        if (file.length() > maxBytes) {
            close()
            trim()
        }
    }

    @Synchronized
    fun reset() {
        close()
        file.parentFile?.mkdirs()
        file.writeText("")
    }

    @Synchronized
    fun close() {
        try { writer?.close() } catch (_: Exception) {}
        writer = null
    }

    private fun open(): BufferedWriter =
        BufferedWriter(OutputStreamWriter(FileOutputStream(file, true), Charsets.UTF_8))
            .also { writer = it }

    private fun trim() {
        val keep = (maxBytes / 2).coerceAtLeast(64)
        val length = file.length()
        if (length <= keep) return
        val tail = RandomAccessFile(file, "r").use { raf ->
            val start = (length - keep).coerceAtLeast(0L)
            raf.seek(start)
            val bytes = ByteArray((length - start).toInt())
            raf.readFully(bytes)
            bytes
        }
        // Start after the first partial line so the file never begins mid-record.
        var from = 0
        if (length > keep) {
            val newline = tail.indexOf('\n'.code.toByte())
            if (newline >= 0) from = newline + 1
        }
        // Atomic swap: a panel download must not read a half-truncated file.
        val tmp = File(file.parentFile, "${file.name}.tmp")
        FileOutputStream(tmp, false).use { it.write(tail, from, tail.size - from) }
        if (!tmp.renameTo(file)) {
            file.writeBytes(tail.copyOfRange(from, tail.size))
            tmp.delete()
        }
    }
}
