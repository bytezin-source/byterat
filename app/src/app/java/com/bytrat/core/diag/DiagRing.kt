package com.bytrat.core.diag

import java.io.File

/**
 * NDJSON file plus rotated siblings. Each file is capped at [maxBytes]; when
 * the cap is hit the current file becomes `.1`, older siblings move up and the
 * oldest is dropped. Only the newest [maxRotated] siblings are kept.
 */
internal class DiagRing(
    private val dir: File,
    private val baseName: String,
    private val maxBytes: Int,
    private val maxRotated: Int,
) {

    private var current = File(dir, baseName)
    private var file = DiagFile(current, maxBytes * 2)

    init {
        dir.mkdirs()
    }

    @Synchronized
    fun append(line: String) {
        if (current.length() >= maxBytes) roll()
        file.append(line)
    }

    @Synchronized
    fun close() = file.close()

    @Synchronized
    fun files(): List<File> {
        val out = ArrayList<File>(maxRotated + 1)
        if (current.exists()) out.add(current)
        for (i in 1..maxRotated) {
            val f = File(dir, "$baseName.$i")
            if (f.exists()) out.add(f)
        }
        return out
    }

    private fun roll() {
        file.close()
        File(dir, "$baseName.$maxRotated").delete()
        for (i in maxRotated - 1 downTo 1) {
            val src = File(dir, "$baseName.$i")
            if (src.exists()) src.renameTo(File(dir, "$baseName.${i + 1}"))
        }
        if (current.exists()) current.renameTo(File(dir, "$baseName.1"))
        current = File(dir, baseName)
        file = DiagFile(current, maxBytes * 2)
    }
}
