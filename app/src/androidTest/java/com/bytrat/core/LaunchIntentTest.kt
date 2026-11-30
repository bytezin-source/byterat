package com.bytrat.core

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Test
import org.junit.runner.RunWith

/** F-04: the payload needs a MAIN/LAUNCHER entry so `open_self`/`launch_app` resolve. */
@RunWith(AndroidJUnit4::class)
class LaunchIntentTest {

    @Test
    fun launchIntentResolvesToMainActivity() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val intent = context.packageManager.getLaunchIntentForPackage(context.packageName)
        assertNotNull("getLaunchIntentForPackage returned null", intent)
        assertEquals(MainActivity::class.java.name, intent!!.component?.className)
    }
}
