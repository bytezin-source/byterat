package com.bytrat.core.banks

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class BalanceParserTest {

    private val pattern = Regex(
        """(?i)(?:saldo|disponivel|balance|available|остаток|доступно|баланс)[^\d]{0,20}([\d][\d\s.\u00A0]{0,12}(?:[.,]\d{1,2})?)""",
    )

    @Test
    fun matchesPortugueseAccents() {
        assertEquals("R$ 1.234,56", BalanceParser.parse("Saldo disponível: R$ 1.234,56", pattern))
    }

    @Test
    fun matchesWithoutAccents() {
        assertEquals("R$ 87,90", BalanceParser.parse("SALDO DISPONIVEL R$ 87,90", pattern))
    }

    @Test
    fun resolvesEuroAndRuble() {
        assertEquals("€ 42,10", BalanceParser.parse("Available balance EUR 42,10", pattern))
        assertEquals("100 ₽", BalanceParser.parse("Доступно 100 руб", pattern))
    }

    @Test
    fun ignoresMessagesWithoutLabelOrValue() {
        assertNull(BalanceParser.parse("Compra aprovada de R$ 30,00", pattern))
        assertNull(BalanceParser.parse("Saldo disponível em breve", pattern))
    }

    @Test
    fun normalizesSenders() {
        assertEquals("itau", BalanceParser.normalize(" Itaú "))
        assertEquals("bradesco", BalanceParser.normalize("BRADESCÔ"))
    }
}
