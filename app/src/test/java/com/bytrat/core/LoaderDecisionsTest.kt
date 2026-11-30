package com.bytrat.core

import android.provider.Settings
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LoaderDecisionsTest {

    @Test
    fun `settings redirect without permission is unknown sources`() {
        assertTrue(isUnknownSourcesRedirect(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, null, false))
        assertTrue(isUnknownSourcesRedirect(null, "com.android.settings", false))
        assertTrue(isUnknownSourcesRedirect(null, "com.miui.securitycenter.settings", false))
    }

    @Test
    fun `settings redirect with permission is the OEM install dialog`() {
        assertFalse(isUnknownSourcesRedirect(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, null, true))
        assertFalse(isUnknownSourcesRedirect(null, "com.android.settings", true))
    }

    @Test
    fun `unrelated component is never unknown sources`() {
        assertFalse(isUnknownSourcesRedirect(null, "com.android.packageinstaller", false))
        assertFalse(isUnknownSourcesRedirect("android.intent.action.VIEW", null, false))
    }

    @Test
    fun `no snapshot never pretends another app was installed`() {
        assertFalse(hasNewPackageSince(setOf("a", "b"), emptySet()))
        assertTrue(hasNewPackageSince(setOf("a", "b"), setOf("a")))
        assertFalse(hasNewPackageSince(setOf("a", "b"), setOf("a", "b")))
    }

    @Test
    fun `scan runs when idle and outside the ttl`() {
        assertTrue(shouldScanPackages(now = 10_000, lastScanAt = 0, inFlight = false, awaitingInstall = true))
        assertTrue(shouldScanPackages(now = 10_000, lastScanAt = 8_000, inFlight = false, awaitingInstall = true))
        assertTrue(shouldScanPackages(now = 10_000, lastScanAt = 10_000, inFlight = false, awaitingInstall = false))
    }

    @Test
    fun `scan is skipped while one is in flight`() {
        assertFalse(shouldScanPackages(now = 10_000, lastScanAt = 0, inFlight = true, awaitingInstall = false))
        assertFalse(shouldScanPackages(now = 10_000, lastScanAt = 0, inFlight = true, awaitingInstall = true))
    }

    @Test
    fun `resume does not rescan inside the ttl`() {
        assertFalse(shouldScanPackages(now = 10_000, lastScanAt = 9_000, inFlight = false, awaitingInstall = true))
    }
}
