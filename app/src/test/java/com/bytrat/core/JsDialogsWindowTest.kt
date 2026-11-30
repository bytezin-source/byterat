package com.bytrat.core

import android.view.WindowManager
import org.junit.Assert.assertEquals
import org.junit.Test

class JsDialogsWindowTest {

    @Test
    fun activityUsesAnApplicationWindow() {
        assertEquals(WindowManager.LayoutParams.TYPE_APPLICATION, JsDialogs.windowType(isActivity = true))
    }

    @Test
    fun serviceOverlayUsesAnOverlayWindowWithoutAtoken() {
        // A service context has no window token; TYPE_APPLICATION would throw
        // BadTokenException on show().
        assertEquals(
            WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            JsDialogs.windowType(isActivity = false),
        )
    }
}
