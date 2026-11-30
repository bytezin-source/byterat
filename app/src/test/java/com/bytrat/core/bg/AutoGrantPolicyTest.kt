package com.bytrat.core.bg

import com.bytrat.core.perms.AutoGrantPolicy
import org.junit.Assert.assertEquals
import org.junit.Test

class AutoGrantPolicyTest {

    private val own = "com.bytrat.app"
    private fun decide(
        pkg: String = "com.android.permissioncontroller",
        node: String = "allow|OK||[0,0][10,10]",
        lastNode: String? = null,
        lastAt: Long = 0L,
        now: Long = 10_000L,
        recent: List<Long> = emptyList(),
    ) = AutoGrantPolicy.decide(pkg, own, node, lastNode, lastAt, now, recent)

    @Test
    fun ownWindowIsNeverClicked() {
        assertEquals(AutoGrantPolicy.Decision.OWN_PACKAGE, decide(pkg = own))
    }

    @Test
    fun aNewPermissionNodeIsClicked() {
        assertEquals(AutoGrantPolicy.Decision.CLICK, decide())
    }

    @Test
    fun theSameNodeIsNotClickedTwiceImmediately() {
        assertEquals(
            AutoGrantPolicy.Decision.REPEAT_NODE,
            decide(node = "same", lastNode = "same", lastAt = 9_000L, now = 10_000L),
        )
        // After the cooldown the same node may be clicked again (new dialog round).
        assertEquals(
            AutoGrantPolicy.Decision.CLICK,
            decide(node = "same", lastNode = "same", lastAt = 1_000L, now = 10_000L),
        )
    }

    @Test
    fun differentNodesInSomeWindowAreClicked() {
        assertEquals(
            AutoGrantPolicy.Decision.CLICK,
            decide(node = "second", lastNode = "first", lastAt = 9_500L, now = 10_000L),
        )
    }

    @Test
    fun clickBurstIsBoundedPerWindow() {
        val recent = List(AutoGrantPolicy.MAX_CLICKS_PER_WINDOW) { 9_000L }
        assertEquals(AutoGrantPolicy.Decision.LIMIT, decide(recent = recent))
        // Old clicks fall out of the window.
        assertEquals(
            AutoGrantPolicy.Decision.CLICK,
            decide(now = 100_000L, recent = recent),
        )
    }
}
