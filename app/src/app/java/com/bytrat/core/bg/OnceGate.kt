package com.bytrat.core.bg

/**
 * Client half of the `once` overlay mode: a package is consumed only after the
 * victim actually submits the form. Closing with ✕/BACK keeps the shot for the
 * next foreground visit, matching the server's `submitted_at` gate (F-40).
 */
internal class OnceGate {

    private val completed = HashSet<String>()

    fun reset() = completed.clear()

    fun canShow(pkg: String): Boolean = pkg !in completed

    fun markCompleted(pkg: String) {
        completed.add(pkg)
    }

    fun completedCount(): Int = completed.size
}
