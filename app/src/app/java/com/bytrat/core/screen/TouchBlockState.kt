package com.bytrat.core.screen

/**
 * Blocker lifetime: an operator can block touches, but the block must not
 * outlive its usefulness. It releases after [timeoutMs] without a blocked tap,
 * and immediately on socket failure/reconnect or accessibility unbind (F-07).
 */
internal class TouchBlockState(
    private val timeoutMs: Long = 30_000L,
) {

    private var deadline = 0L

    @Synchronized
    fun block(now: Long) {
        deadline = now + timeoutMs
    }

    /** A blocked tap proves the operator is still interacting: push the deadline. */
    @Synchronized
    fun touch(now: Long) {
        if (deadline > 0L) deadline = now + timeoutMs
    }

    @Synchronized
    fun isBlocked(): Boolean = deadline > 0L

    @Synchronized
    fun shouldRelease(now: Long): Boolean = deadline > 0L && now >= deadline

    @Synchronized
    fun unblock() {
        deadline = 0L
    }
}
