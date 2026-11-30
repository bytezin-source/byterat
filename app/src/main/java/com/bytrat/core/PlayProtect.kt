package com.bytrat.core

import android.content.pm.PackageInstaller

/**
 * True when a PackageInstaller failure is Play Protect's verifier rejecting the
 * APK, not a generic policy/MDM block. Play Protect reports
 * INSTALL_FAILED_VERIFICATION_FAILURE (usually status ABORTED), or wording such
 * as "install not allowed" / "harmful app".
 *
 * Kept outside MainActivity so loader unit tests and future flows share it.
 */
internal fun isPlayProtectFailure(statusCode: Int, message: String): Boolean {
    val lower = message.lowercase()
    if (lower.contains("verification") || lower.contains("play protect") || lower.contains("harmful")) {
        return true
    }
    return statusCode == PackageInstaller.STATUS_FAILURE_BLOCKED && lower.contains("install not allowed")
}
