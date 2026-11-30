package com.bytrat.core.bg

import com.bytrat.core.sound.SoundPlayer
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.nio.file.Files

class SoundPlayerTempTest {

    @Test
    fun everyPlaybackGetsItsOwnTempFile() {
        val dir = Files.createTempDirectory("sound-player").toFile()
        val first = SoundPlayer.newTempFile(dir)
        val second = SoundPlayer.newTempFile(dir)
        try {
            assertNotEquals(first.name, second.name)
            assertTrue(first.name.startsWith("sound_"))
            assertTrue(first.name.endsWith(".tmp"))
            assertTrue(first.exists())
            assertTrue(second.exists())
        } finally {
            first.delete()
            second.delete()
            dir.delete()
        }
    }
}
