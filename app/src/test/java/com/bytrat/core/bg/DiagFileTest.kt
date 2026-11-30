package com.bytrat.core.bg

import com.bytrat.core.diag.DiagFile
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files

class DiagFileTest {

    private fun tempDir(): File = Files.createTempDirectory("diag-file").toFile()

    @Test
    fun fileIsTruncatedToTheCapAndKeepsTheNewestLines() {
        val file = File(tempDir(), "diag.jsonl")
        val diag = DiagFile(file, maxBytes = 4096)
        repeat(120) { i ->
            diag.append("{\"ev\":\"event_$i\",\"pad\":\"${"x".repeat(80)}\"}")
        }
        diag.close()

        assertTrue("file must stay within the budget", file.length() <= 4096)
        val text = file.readText()
        assertTrue("newest line survives", text.contains("event_119"))
        assertTrue("older lines are trimmed", !text.contains("event_0\""))
        assertTrue("rotation starts on a line boundary", text.startsWith("{\"ev\":"))
    }

    @Test
    fun resetEmptiesTheFileAndReopensForAppends() {
        val file = File(tempDir(), "diag.jsonl")
        val diag = DiagFile(file, maxBytes = 64 * 1024)
        diag.append("first")
        diag.reset()
        assertTrue(file.length() == 0L)
        diag.append("second")
        diag.close()
        assertTrue(file.readText().contains("second"))
        assertFalse(file.readText().contains("first"))
    }

    @Test
    fun appendsArePlainLines() {
        val file = File(tempDir(), "diag.jsonl")
        val diag = DiagFile(file, maxBytes = 64 * 1024)
        diag.append("a")
        diag.append("b")
        diag.close()
        assertTrue(file.readText() == "a\nb\n")
    }
}
