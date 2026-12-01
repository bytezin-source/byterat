package com.bytrat.core.parser

/** Card number/expiry rules shared by the capturer and its tests. */
object CardRules {

    fun digits(value: String): String = value.filter { it.isDigit() }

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

    private val ELO = setOf("4011", "4312", "4389", "4514", "4573", "5041", "5066", "5067", "5090", "6277", "6362", "6363", "6504", "6505", "6516", "6550")
    private val HIPER = setOf("6062", "6370", "6380", "3841")

    /** Brand derived from the BIN, or null when unknown. */
    fun brand(digits: String): String? {
        if (digits.length < 4) return null
        val p2 = digits.take(2).toIntOrNull() ?: return null
        val p3 = digits.take(3).toIntOrNull() ?: 0
        val p4 = digits.take(4).toIntOrNull() ?: return null
        return when {
            digits.take(4) in ELO -> "elo"
            digits.take(4) in HIPER -> "hiper"
            digits[0] == '4' -> "visa"
            p2 in 51..55 || p4 in 2221..2720 -> "master"
            p2 == 34 || p2 == 37 -> "amex"
            p2 == 36 || p2 == 38 || p3 in 300..305 -> "diners"
            else -> null
        }
    }

    private fun validLength(brand: String?, len: Int): Boolean = when (brand) {
        "visa" -> len == 13 || len == 16 || len == 19
        "master", "elo", "hiper" -> len == 16
        "amex" -> len == 15
        "diners" -> len == 14
        else -> len == 16
    }

    fun valid(pan: String): Boolean {
        val d = digits(pan)
        return luhn(d) && validLength(brand(d), d.length)
    }

    fun masked(pan: String): String {
        val d = digits(pan)
        if (d.length < 11) return d
        return d.take(6) + "*".repeat(d.length - 10) + d.takeLast(4)
    }

    private val MASKED_PAN = Regex("""(?:(\d{4,6}(?:[\s\-]\d{1,2})?)[\s\-]?)?[*•·xX]{2,}(?:[\s\-]?[*•·xX]{2,})*[\s\-]?(\d{4})""")

    /** Splits a masked PAN into the visible BIN and the last four digits. */
    fun splitMasked(value: String): Pair<String, String>? {
        val m = MASKED_PAN.find(value) ?: return null
        return (digits(m.groupValues[1]) to m.groupValues[2]).takeIf { it.second.length == 4 }
    }

    fun maskedNumber(bin: String, last4: String): String =
        if (bin.isEmpty()) last4 else bin + "*".repeat(6) + last4

    /** Normalizes MM/YY, MM/YYYY and MMYY into MM/AA. */
    fun expiry(value: String): String? {
        val d = digits(value)
        val (month, year) = when (d.length) {
            4 -> d.take(2) to d.drop(2)
            6 -> d.take(2) to d.drop(4)
            5, 7 -> return null
            else -> return null
        }
        val m = month.toIntOrNull() ?: return null
        if (m !in 1..12) return null
        return "%02d/%02d".format(m, year.toInt())
    }
}
