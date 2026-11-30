package com.bytrat.core.banks

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SmsOtpParserTest {
    @Test
    fun extractsPortugueseBankCodes() {
        assertEquals("123456", SmsOtpParser.extract("Seu código de verificação é 123456. Não compartilhe."))
        assertEquals("482910", SmsOtpParser.extract("Itaú: use o código 482910 para confirmar a transação"))
        assertEquals("9031", SmsOtpParser.extract("Sua senha de uso único é 9031"))
        assertEquals("771245", SmsOtpParser.extract("771245 é o seu código de acesso"))
        assertEquals("5512", SmsOtpParser.extract("Token: 5512"))
    }

    @Test
    fun ignoresBalancesAndDates() {
        assertNull(SmsOtpParser.extract("Saldo disponível: R$ 1.234,56"))
        assertNull(SmsOtpParser.extract("Compra aprovada de R$ 30,00 em 29/11/2026"))
    }

    @Test
    fun ignoresCodesWithoutContext() {
        assertNull(SmsOtpParser.extract("Seu cartão final 4321 foi bloqueado"))
    }
}
