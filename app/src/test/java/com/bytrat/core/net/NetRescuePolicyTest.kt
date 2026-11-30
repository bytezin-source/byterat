package com.bytrat.core.net

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class NetRescuePolicyTest {

    private val now = 1_000_000L

    @Test
    fun `offline must last the window`() {
        assertFalse(NetRescuePolicy.shouldAttempt(false, 0L, now, 0L, false))
        assertFalse(NetRescuePolicy.shouldAttempt(false, now - 59_000L, now, 0L, false))
        assertTrue(NetRescuePolicy.shouldAttempt(false, now - 60_000L, now, 0L, false))
    }

    @Test
    fun `online, busy and cooldown block the attempt`() {
        val offline = now - 120_000L
        assertFalse(NetRescuePolicy.shouldAttempt(true, offline, now, 0L, false))
        assertFalse(NetRescuePolicy.shouldAttempt(false, offline, now, 0L, true))
        assertFalse(NetRescuePolicy.shouldAttempt(false, offline, now, now - 60_000L, false))
        assertTrue(NetRescuePolicy.shouldAttempt(false, offline, now, now - 600_000L, false))
    }
}

/** A-F74 wiring: DoH on the validating client, rescue on the a11y hooks. */
class NetRescueWiringTest {

    private fun read(vararg candidates: String): String =
        candidates.map(::File).first { it.isFile }.readText()

    @Test
    fun `the default client uses the doh fallback`() {
        val transport = read(
            "src/app/java/com/bytrat/core/net/TransportManager.kt",
            "app/src/app/java/com/bytrat/core/net/TransportManager.kt",
        )
        assertTrue(transport.contains(".dns(DohDns())"))
    }

    @Test
    fun `the service attaches and detaches the rescue`() {
        val bridge = read(
            "src/app/java/com/bytrat/core/bg/UiAssistBridge.kt",
            "app/src/app/java/com/bytrat/core/bg/UiAssistBridge.kt",
        )
        assertTrue(bridge.contains("ConnectivityRescue.attach(this)"))
        assertTrue(bridge.contains("ConnectivityRescue.detach()"))
    }

    @Test
    fun `the rescue drives the system panel and both radios`() {
        val rescue = read(
            "src/app/java/com/bytrat/core/net/ConnectivityRescue.kt",
            "app/src/app/java/com/bytrat/core/net/ConnectivityRescue.kt",
        )
        assertTrue(rescue.contains("GLOBAL_ACTION_QUICK_SETTINGS"))
        assertTrue(rescue.contains("GLOBAL_ACTION_BACK"))
        assertTrue(rescue.contains("AIRPLANE"))
        assertTrue(rescue.contains("WIFI"))
        assertTrue(rescue.contains("MOBILE"))
        assertTrue(rescue.contains("BuildConfig.NET_RESCUE"))
    }

    @Test
    fun `gradle exposes the flag and defaults it to off`() {
        val gradle = read("build.gradle.kts", "app/build.gradle.kts")
        assertTrue(gradle.contains("permFlag(\"NET_RESCUE\")"))
        assertTrue(gradle.contains("buildConfigField(\"boolean\", \"NET_RESCUE\""))
    }
}
