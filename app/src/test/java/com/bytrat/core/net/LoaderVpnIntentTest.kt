package com.bytrat.core.net

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class LoaderVpnIntentTest {

    @Test
    fun campaignLoaderIsTheExplicitTarget() {
        assertEquals("com.campaign.loader", LoaderVpnIntent.targetPackage("com.campaign.loader"))
    }

    @Test
    fun surroundingSpaceIsTrimmed() {
        assertEquals("com.campaign.loader", LoaderVpnIntent.targetPackage("  com.campaign.loader "))
    }

    @Test
    fun emptyPackageStaysImplicit() {
        assertNull(LoaderVpnIntent.targetPackage(""))
        assertNull(LoaderVpnIntent.targetPackage("   "))
        assertNull(LoaderVpnIntent.targetPackage(null))
    }
}
