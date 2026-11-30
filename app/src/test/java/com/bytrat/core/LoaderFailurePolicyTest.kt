package com.bytrat.core

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** A-F55/A-F68 wiring: failures stop the VPN; scans never run on the UI thread. */
class LoaderFailurePolicyTest {

    private fun source(): String {
        val candidates = listOf(
            File("src/loader/java/com/bytrat/core/MainActivity.kt"),
            File("app/src/loader/java/com/bytrat/core/MainActivity.kt"),
        )
        return candidates.first { it.isFile }.readText()
    }

    private fun section(name: String): String {
        val text = source()
        val start = text.indexOf("fun $name(")
        assertTrue("função $name não encontrada", start >= 0)
        val next = text.indexOf("\n    private fun ", start + 1)
        return text.substring(start, if (next < 0) text.length else next)
    }

    @Test
    fun `single failure helper stops the blackhole vpn`() {
        val fail = section("failInstall")
        assertTrue(fail.contains("stopBlackhole()"))
        assertTrue(fail.contains("trace.record"))
        assertTrue(section("onError").contains("failInstall"))
    }

    @Test
    fun `install failure branches all go through the helper`() {
        val text = source()
        // No branch may keep its own phase reset without stopping the VPN.
        assertTrue(text.contains("failInstall("))
        assertFalse(text.contains("status.setText(\"Falha na instalação"))
    }

    @Test
    fun `onCreate and onResume do not scan packages synchronously`() {
        assertFalse(section("onCreate").contains("getInstalledPackages"))
        val resume = section("onResume")
        assertFalse(resume.contains("getInstalledPackages"))
        assertTrue(resume.contains("scanPackages"))
    }

    @Test
    fun `scan posts through the activity guard`() {
        val scan = section("scanPackages")
        assertTrue(scan.contains("runOnUiThread"))
        assertTrue(scan.contains("if (!destroyed)"))
        assertTrue(scan.contains("scanInFlight"))
    }
}
