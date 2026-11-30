package com.bytrat.core.net

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/** A-F70 regression: the domain fetch must never use the VPN trust-all client. */
class RemoteConfigTlsSourceTest {

    private val source: String = listOf(
        File("src/app/java/com/bytrat/core/net/RemoteConfig.kt"),
        File("app/src/app/java/com/bytrat/core/net/RemoteConfig.kt"),
    ).first { it.exists() }.readText()

    @Test
    fun fetchUsesTheValidatingClient() {
        assertTrue(source.contains("TransportManager.defaultClient()"))
        assertFalse(source.contains("TransportManager.buildHttpClient"))
    }

    @Test
    fun fetchChecksTheSpkiPinBeforeMerging() {
        val pinCheck = source.indexOf("SpkiPin.Decision.MISMATCH")
        val merge = source.indexOf("merge(incoming)")
        assertTrue(pinCheck > 0)
        assertTrue(merge > pinCheck)
    }
}
