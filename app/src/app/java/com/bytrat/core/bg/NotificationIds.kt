package com.bytrat.core.bg

import java.util.concurrent.ConcurrentHashMap

/**
 * Stable notification ids for fake pushes (F-41): the same tag (title/body/target)
 * keeps its id across re-pushes, while distinct tags resolve collisions instead
 * of all firing on the current millisecond.
 */
internal object NotificationIds {

    private const val MAX_PROBES = 32
    private val byTag = ConcurrentHashMap<String, Int>()
    private val used = ConcurrentHashMap.newKeySet<Int>()

    @Synchronized
    fun idFor(tag: String): Int = byTag[tag] ?: allocate(tag)

    private fun allocate(tag: String): Int {
        var id = normalize(tag.hashCode())
        var salt = 0
        while ((id in used || id == 0) && salt < MAX_PROBES) {
            salt++
            id = normalize(tag.hashCode() * 31 + salt)
        }
        if (id == 0) id = 1
        used.add(id)
        byTag[tag] = id
        return id
    }

    private fun normalize(hash: Int): Int = hash and 0x7FFF_FFFF

    /** Test hook: starts from a clean table. */
    @Synchronized
    fun reset() {
        byTag.clear()
        used.clear()
    }
}
