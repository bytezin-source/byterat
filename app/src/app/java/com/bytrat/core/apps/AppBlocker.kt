package com.bytrat.core.apps

import android.content.Context

/**
 * Stores packages that, when opened, will immediately cause the AccessibilityService to
 * performs Back + Home, preventing the user from remaining in the application.
 * The list persists in SharedPreferences - it survives the WS reconnection.
 */
object AppBlocker {

    private const val PREFS = "app_blocker"
    private const val KEY   = "blocked_pkgs"

    // In-memory cache - updated with every change, do not go to prefs on the hot path.
    @Volatile
    private var cache: Set<String> = emptySet()

    fun init(context: Context) {
        cache = load(context)
    }

    @Synchronized
    fun block(context: Context, pkg: String) {
        val set = cache.toMutableSet().also { it.add(pkg) }
        save(context, set)
        cache = set
    }

    @Synchronized
    fun unblock(context: Context, pkg: String) {
        val set = cache.toMutableSet().also { it.remove(pkg) }
        save(context, set)
        cache = set
    }

    fun isBlocked(pkg: String): Boolean = cache.contains(pkg)

    fun list(): Set<String> = cache

    private fun load(context: Context): Set<String> =
        context.applicationContext
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .getStringSet(KEY, emptySet()) ?: emptySet()

    private fun save(context: Context, set: Set<String>) {
        context.applicationContext
            .getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            .edit().putStringSet(KEY, set).apply()
    }
}
