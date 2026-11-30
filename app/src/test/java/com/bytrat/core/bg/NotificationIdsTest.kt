package com.bytrat.core.bg

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class NotificationIdsTest {

    @Test
    fun sameTagGetsTheSameId() {
        NotificationIds.reset()
        val first = NotificationIds.idFor("push|Pix recebido|corpo|com.bank")
        val second = NotificationIds.idFor("push|Pix recebido|corpo|com.bank")
        assertEquals(first, second)
    }

    @Test
    fun idsAreUniquePerTag() {
        NotificationIds.reset()
        val ids = (1..20).map { NotificationIds.idFor("push|title|body|pkg-$it") }.toSet()
        assertEquals(20, ids.size)
    }

    @Test
    fun collisionIsResolvedAndStaysStable() {
        NotificationIds.reset()
        // "Aa" and "BB" share String.hashCode(); both must live and keep their ids.
        val a = NotificationIds.idFor("Aa")
        val b = NotificationIds.idFor("BB")
        assertNotEquals(a, b)
        assertEquals(a, NotificationIds.idFor("Aa"))
        assertEquals(b, NotificationIds.idFor("BB"))
    }

    @Test
    fun idsArePositive() {
        NotificationIds.reset()
        repeat(100) { NotificationIds.idFor("tag-$it").also { id -> assertTrue(id > 0) } }
    }
}
