package com.bytrat.core.bg

/**
 * Pure helpers for the exit black box: order-preserving tail trimming and a
 * bounded line buffer used before the file append.
 */
internal object ExitLogCore {

    fun trimTail(lines: List<String>, maxLines: Int): List<String> {
        if (maxLines <= 0) return emptyList()
        return if (lines.size <= maxLines) lines else lines.takeLast(maxLines)
    }

    class LineBuffer(private val maxLines: Int) {
        private val lines = ArrayDeque<String>(maxLines.coerceAtLeast(1))

        @Synchronized
        fun add(line: String) {
            lines.addLast(line)
            while (lines.size > maxLines) lines.removeFirst()
        }

        @Synchronized
        fun snapshot(): List<String> = lines.toList()

        @Synchronized
        override fun toString(): String = lines.joinToString("\n")
    }
}
