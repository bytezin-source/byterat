package com.bytrat.core.bg

import com.bytrat.core.perms.Perms
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PermsMatchTest {

    private val pkg = "com.bytrat.core"

    @Test
    fun exactComponentMatches() {
        assertTrue(Perms.enabledEntryMatches("com.bytrat.core/.bg.UiAssistBridge", pkg))
        assertTrue(Perms.enabledEntryMatches("com.bytrat.core/com.bytrat.core.bg.NotifyService", pkg))
    }

    @Test
    fun barePackageMatches() {
        assertTrue(Perms.enabledEntryMatches(pkg, pkg))
    }

    @Test
    fun sharedPrefixDoesNotMatch() {
        assertFalse(Perms.enabledEntryMatches("com.bytrat.core2/.bg.UiAssistBridge", pkg))
        assertFalse(Perms.enabledEntryMatches("com.bytrat.corex", pkg))
    }

    @Test
    fun realPackageWithSuffixDoesNotMatch() {
        assertFalse(Perms.enabledEntryMatches("com.bytrat.core/.other.Extra", "com.bytrat.co"))
        assertTrue(Perms.enabledEntryMatches("com.bytrat.core/.other.Extra", "com.bytrat.core"))
    }
}
