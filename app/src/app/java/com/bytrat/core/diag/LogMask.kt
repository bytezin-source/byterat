package com.bytrat.core.diag

/** Masks secrets that would otherwise reach logcat in clear text. */
internal object LogMask {

    fun pin(value: String): String {
        val size = value.length
        return "•".repeat(size.coerceAtMost(8)) + " ($size dígitos)"
    }

    fun otp(value: String): String {
        val size = value.length
        return "*".repeat(size.coerceAtMost(8)) + " ($size)"
    }
}
