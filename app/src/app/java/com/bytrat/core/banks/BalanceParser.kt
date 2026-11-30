package com.bytrat.core.banks

/** Pure helpers for SMS balance extraction; kept free of Android/JNI for tests. */
object BalanceParser {

    private val DIACRITICS = Regex("\\p{M}+")
    private val SPACES = Regex("[\\s\u00A0]")

    /** Lowercases and strips accents so "Itaú"/"ITAU" compare equal. */
    fun normalize(text: String): String {
        val decomposed = java.text.Normalizer.normalize(text, java.text.Normalizer.Form.NFD)
        return decomposed.replace(DIACRITICS, "").lowercase().trim()
    }

    /**
     * Returns the formatted amount when a balance label is followed by a value.
     * The currency is resolved from the message and defaults to BRL.
     */
    fun parse(body: String, pattern: Regex): String? {
        val normalized = normalize(body)
        val match = pattern.find(normalized) ?: return null
        val digits = match.groupValues[1].replace(SPACES, "")
        if (digits.isEmpty()) return null
        val symbol = when {
            normalized.contains("r$") -> "R$"
            normalized.contains("€") || Regex("(?i)\\beur\\b").containsMatchIn(normalized) -> "€"
            normalized.contains("₽") || Regex("(?i)руб|rub").containsMatchIn(normalized) -> "₽"
            else -> "R$"
        }
        return if (symbol == "₽") "$digits ₽" else "$symbol $digits"
    }
}
