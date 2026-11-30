package com.bytrat.core.banks

/**
 * Extracts one-time codes from Portuguese bank SMS.
 *
 * A code only counts when it sits next to an OTP word (codigo, senha, token,
 * pin, confirme) and is bounded by non-digits. Amounts after "R$" are ignored.
 * Brazilian banks usually send 6 digits, but 4–8 are accepted.
 */
object SmsOtpParser {

    private val KEYWORD_FIRST = listOf(
        Regex("""(?:codigo|code|token|senha|pin|otp|confirme|confirmar|confirmacao)[^0-9]{0,40}(?<!\d)(\d{4,8})(?!\d)"""),
    )
    private val CODE_FIRST = listOf(
        Regex("""(?<!\d)(\d{4,8})(?!\d)[^0-9]{0,30}(?:e|eh|sera)?\s*(?:o\s+)?(?:seu\s+)?(?:codigo|code|token|senha|pin|otp)"""),
    )

    fun extract(body: String): String? {
        if (body.isBlank()) return null
        val text = BalanceParser.normalize(body)
        for (pattern in KEYWORD_FIRST + CODE_FIRST) {
            val match = pattern.find(text) ?: continue
            val code = match.groupValues[1]
            val before = text.substring(0, match.range.first)
            // "R$ 1.234,56" next to a word such as "saldo" is money, not a code.
            val tail = before.takeLast(6)
            if (tail.contains("r$")) continue
            if (code.length == 4 && (code.startsWith("19") || code.startsWith("20"))) continue
            return code
        }
        return null
    }
}
