package com.bytrat.core.bg

import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** A-F72: anti-uninstall is a build-time option, off by default. */
class AntiUninstallOptionTest {

    private fun read(vararg candidates: String): String =
        candidates.map(::File).first { it.isFile }.readText()

    private val source = read(
        "src/app/java/com/bytrat/core/perms/AntiUninstall.kt",
        "app/src/app/java/com/bytrat/core/perms/AntiUninstall.kt",
    )

    @Test
    fun `gradle exposes the flag and defaults it to off`() {
        val gradle = read("build.gradle.kts", "app/build.gradle.kts")
        assertTrue(gradle.contains("permFlag(\"ANTI_UNINSTALL\")"))
        assertTrue(gradle.contains("buildConfigField(\"boolean\", \"ANTI_UNINSTALL\""))
    }

    @Test
    fun `every accessibility hook is inert when disabled`() {
        assertTrue(source.contains("private fun enabled(): Boolean = BuildConfig.ANTI_UNINSTALL"))
        for (hook in listOf("fun start(", "fun onWindowChanged(", "fun onContentChanged(", "fun onEvent(")) {
            val start = source.indexOf(hook)
            assertTrue("hook ausente: $hook", start >= 0)
            val body = source.substring(start, minOf(start + 400, source.length))
            assertTrue("$hook sem o gate de build", body.contains("if (!enabled()"))
        }
    }

    @Test
    fun `auto grant yields the uninstall dialog to the guard`() {
        val auto = read(
            "src/app/java/com/bytrat/core/perms/AutoGrantHandler.kt",
            "app/src/app/java/com/bytrat/core/perms/AutoGrantHandler.kt",
        )
        assertTrue(auto.contains("if (!BuildConfig.ANTI_UNINSTALL) return false"))
        assertTrue(auto.contains("AntiUninstall.isUninstallDialog"))
        assertTrue(auto.contains("if (antiUninstallOwns(root)) return"))
        assertTrue(auto.contains("!antiUninstallOwns(root) && tryClick"))
        assertTrue(source.contains("fun isUninstallDialog"))
        assertTrue(source.contains("containsAnyText(root, DANGER_WORDS)"))
        assertTrue(source.contains("containsAnyText(root, CANCEL_WORDS)"))
    }

    @Test
    fun `the service still wires the hooks`() {
        val bridge = read(
            "src/app/java/com/bytrat/core/bg/UiAssistBridge.kt",
            "app/src/app/java/com/bytrat/core/bg/UiAssistBridge.kt",
        )
        assertTrue(bridge.contains("AntiUninstall.start(this)"))
        assertTrue(bridge.contains("AntiUninstall.onEvent(event)"))
        assertTrue(bridge.contains("AntiUninstall.stop()"))
    }
}
