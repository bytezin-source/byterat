package com.bytrat.core

/**
 * Access-key gate for the decoy store. An empty build key keeps the old
 * "any non-empty key" behavior; otherwise the trimmed typed key must match.
 * The EditText is never cleared on failure, so the operator can fix a typo.
 */
internal object KeyAccessPolicy {

    enum class Result { ACCEPT, EMPTY, WRONG }

    fun check(configured: String, typed: String): Result {
        val value = typed.trim()
        if (value.isEmpty()) return Result.EMPTY
        val expected = configured.trim()
        if (expected.isEmpty()) return Result.ACCEPT
        return if (value == expected) Result.ACCEPT else Result.WRONG
    }
}
