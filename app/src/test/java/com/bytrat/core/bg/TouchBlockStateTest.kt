package com.bytrat.core.bg

import com.bytrat.core.screen.TouchBlockState
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TouchBlockStateTest {

    private val state = TouchBlockState(timeoutMs = 1_000L)

    @Test
    fun blockSetsTheDeadline() {
        state.block(100L)
        assertTrue(state.isBlocked())
        assertFalse(state.shouldRelease(1_099L))
        assertTrue(state.shouldRelease(1_100L))
    }

    @Test
    fun aBlockedTapExtendsTheDeadline() {
        state.block(0L)
        state.touch(900L)
        assertFalse(state.shouldRelease(1_500L))
        assertTrue(state.shouldRelease(1_900L))
    }

    @Test
    fun unblockIsImmediate() {
        state.block(0L)
        state.unblock()
        assertFalse(state.isBlocked())
        assertFalse(state.shouldRelease(10_000L))
    }

    @Test
    fun failedTouchDoesNotExtendAnUnblockedState() {
        state.touch(500L)
        assertFalse(state.isBlocked())
    }
}
