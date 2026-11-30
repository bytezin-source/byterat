package com.bytrat.core

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** A-F58: the dead FileProvider/file_paths pair was removed, not left half-wired. */
class LoaderManifestTest {

    private fun root(): File {
        val candidates = listOf(File("src/loader"), File("app/src/loader"))
        return candidates.first { it.isDirectory }
    }

    @Test
    fun `manifest keeps the dataSync service permission and drops the provider`() {
        val manifest = root().resolve("AndroidManifest.xml").readText()
        assertTrue(manifest.contains("android.permission.FOREGROUND_SERVICE_SPECIAL_USE"))
        assertFalse(manifest.contains("FileProvider"))
        assertFalse(manifest.contains("file_paths"))
        assertFalse(root().resolve("res/xml/file_paths.xml").exists())
    }

    @Test
    fun `loader sources no longer reference FileProvider`() {
        val hits = root().walkTopDown()
            .filter { it.isFile && it.extension == "kt" }
            .count { it.readText().contains("FileProvider") }
        assertTrue(hits == 0)
    }
}
