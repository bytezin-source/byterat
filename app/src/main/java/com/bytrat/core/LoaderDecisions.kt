package com.bytrat.core

/**
 * Pure decisions extracted from the loader so they can be unit-tested without
 * an Android runtime.
 */

/**
 * Only a settings redirect while the install permission is actually missing is
 * an unknown-sources flow. With the permission granted, a settings component
 * is just the OEM installer dialog and must not bounce the user to Settings.
 */
internal fun isUnknownSourcesRedirect(
    action: String?,
    componentPackage: String?,
    installGranted: Boolean,
): Boolean {
    if (installGranted) return false
    if (action == android.provider.Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES) return true
    return componentPackage?.contains("settings", ignoreCase = true) == true
}

/** at most one package scan at a time, and not twice within [ttlMs]. */
internal fun shouldScanPackages(
    now: Long,
    lastScanAt: Long,
    inFlight: Boolean,
    awaitingInstall: Boolean,
    ttlMs: Long = 1_500L,
): Boolean {
    if (inFlight) return false
    if (!awaitingInstall) return true
    return now - lastScanAt >= ttlMs
}

/**
 * `true` only when a *known* pre-install snapshot gained a package. Without a
 * snapshot the retry path must run instead of waiting forever for a "new app".
 */
internal fun hasNewPackageSince(current: Set<String>, snapshot: Set<String>): Boolean =
    snapshot.isNotEmpty() && current.any { it !in snapshot }
