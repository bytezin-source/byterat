package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ExitLogCoreTest {

    @Test
    fun trimKeepsTheLastLines() {
        val lines = (1..500).map { "line$it" }
        val kept = ExitLogCore.trimTail(lines, 10)
        assertEquals((491..500).map { "line$it" }, kept)
    }

    @Test
    fun trimIsANoOpBelowTheLimit() {
        val lines = listOf("a", "b")
        assertEquals(lines, ExitLogCore.trimTail(lines, 10))
    }

    @Test
    fun trimNeverLosesTheLastLine() {
        val kept = ExitLogCore.trimTail((1..10).map { "x$it" }, 1)
        assertEquals(listOf("x10"), kept)
    }

    @Test
    fun bufferOrderIsPreserved() {
        val buf = ExitLogCore.LineBuffer(3)
        (1..5).forEach { buf.add("l$it") }
        assertEquals(listOf("l3", "l4", "l5"), buf.snapshot())
        assertTrue(buf.toString().contains("l5"))
    }
}
