package com.bytrat.core

/** Upper bound for a package name (Android itself allows up to 255 bytes). */
private const val MAX_PACKAGE = 200

/**
 * Sanitizes a package name received through an exported activity extra.
 * Returns an empty string when the value cannot be a package name, so the
 * caller can keep its current target instead of logging bogus text.
 */
internal fun cleanPkg(raw: String?): String {
    val value = raw?.trim().orEmpty()
    if (value.isEmpty() || value.length > MAX_PACKAGE) return ""
    val valid = value.all { c ->
        c in 'a'..'z' || c in 'A'..'Z' || c in '0'..'9' || c == '.' || c == '_'
    }
    return if (valid) value else ""
}

/**
 * Sanitizes a URL received through an activity extra or a build field.
 * Only absolute `http`/`https` URLs without whitespace or control characters
 * survive; everything else (javascript:, intent:, file:, blank, oversized)
 * returns null.
 */
internal fun cleanUrl(raw: String?, max: Int = 2048): String? {
    val value = raw?.trim().orEmpty()
    if (value.isEmpty() || value.length > max) return null
    if (value.any { it.isWhitespace() || Character.isSpaceChar(it) || it.isISOControl() }) return null
    val lower = value.lowercase()
    if (!lower.startsWith("http://") && !lower.startsWith("https://")) return null
    // Require a host part after the scheme separator.
    if (value.substringAfter("://", "").isEmpty()) return null
    return value
}
