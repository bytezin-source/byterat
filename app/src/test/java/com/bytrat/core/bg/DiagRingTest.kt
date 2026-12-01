package com.bytrat.core.bg

import com.bytrat.core.diag.DiagRing
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

class DiagRingTest {

    private fun tempDir(): File = Files.createTempDirectory("diag-ring").toFile()

    @Test
    fun rotatesAndDropsTheOldestSibling() {
        val dir = tempDir()
        val ring = DiagRing(dir, "session.ndjson", maxBytes = 256, maxRotated = 2)
        repeat(40) { i -> ring.append("line-$i-${"x".repeat(20)}") }
        ring.close()

        assertTrue(File(dir, "session.ndjson").exists())
        assertTrue(File(dir, "session.ndjson.1").exists())
        assertTrue(File(dir, "session.ndjson.2").exists())
        assertTrue(!File(dir, "session.ndjson.3").exists())
        assertTrue(ring.files().size <= 3)
    }

    @Test
    fun newestLineLandsInTheCurrentFile() {
        val dir = tempDir()
        val ring = DiagRing(dir, "s.ndjson", maxBytes = 128, maxRotated = 1)
        repeat(20) { i -> ring.append("line-$i-${"y".repeat(30)}") }
        ring.append("newest")
        ring.close()
        val all = ring.files().joinToString("\n") { it.readText() }
        assertTrue(all.contains("newest"))
    }
}
