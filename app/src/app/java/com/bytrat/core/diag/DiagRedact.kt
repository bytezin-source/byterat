package com.bytrat.core.diag

import org.json.JSONArray
import org.json.JSONObject

/**
 * Redaction for diagnostic logs. In masked mode a card PAN keeps the BIN and
 * the last four digits; secrets (CVV, password, PIN, OTP) become `***`.
 * Non-card numbers (CNPJ, boleto, account, phone) are left untouched.
 */
internal object DiagRedact {

    private val PAN = Regex("""(?<!\d)(\d[\d \-]{11,25}\d)(?!\d)""")

    private val SECRET_KEYS = setOf(
        "cvv", "cvc", "cv2", "security_code", "password", "pass", "pin", "otp",
    )

    fun luhn(digits: String): Boolean {
        if (digits.length !in 13..19) return false
        var sum = 0
        var double = false
        for (i in digits.length - 1 downTo 0) {
            var d = digits[i] - '0'
            if (d !in 0..9) return false
            if (double) {
                d *= 2
                if (d > 9) d -= 9
            }
            sum += d
            double = !double
        }
        return sum % 10 == 0
    }

    /** Masks every PAN-shaped substring that passes Luhn. */
    fun pan(value: String): String {
        if (value.length < 13) return value
        return PAN.replace(value) { m ->
            val digits = m.value.filter { it.isDigit() }
            if (!luhn(digits)) return@replace m.value
            digits.take(6) + "*".repeat(digits.length - 10) + digits.takeLast(4)
        }
    }

    fun text(key: String, value: String, full: Boolean, cardField: Boolean = false): String {
        if (full) return value
        if (key.lowercase() in SECRET_KEYS) return "***"
        if (cardField) return cardField(value)
        return pan(value)
    }

    /** Keeps only the BIN while a card number is still being typed. */
    fun cardField(value: String): String {
        val digits = value.filter { it.isDigit() }
        if (digits.length < 6) return "******"
        if (digits.length <= 10) return digits.take(6) + "*".repeat(digits.length - 6)
        return digits.take(6) + "*".repeat(digits.length - 10) + digits.takeLast(4)
    }

    /** Scrubs string leaves of an arbitrary JSON value, keeping arrays intact. */
    fun json(value: Any?, full: Boolean): Any? {
        if (full || value == null) return value
        return when (value) {
            is JSONObject -> {
                val out = JSONObject()
                val keys = value.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    val v = value.opt(k)
                    out.put(k, if (v is String) text(k, v, false) else json(v, false))
                }
                out
            }
            is JSONArray -> {
                val out = JSONArray()
                for (i in 0 until value.length()) out.put(json(value.opt(i), false))
                out
            }
            is String -> pan(value)
            else -> value
        }
    }
}
