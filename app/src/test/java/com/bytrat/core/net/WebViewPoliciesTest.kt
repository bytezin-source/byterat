package com.bytrat.core.net

import android.net.http.SslError
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WebViewPoliciesTest {

    @Test
    fun untrustedCertificateIsRejected() {
        assertEquals(
            WebViewSslPolicy.Decision.CANCEL,
            WebViewSslPolicy.decide(SslError.SSL_UNTRUSTED),
        )
    }

    @Test
    fun nameMismatchIsRejected() {
        assertEquals(
            WebViewSslPolicy.Decision.CANCEL,
            WebViewSslPolicy.decide(SslError.SSL_IDMISMATCH),
        )
    }

    @Test
    fun expiredCertificateProceeds() {
        assertEquals(
            WebViewSslPolicy.Decision.PROCEED,
            WebViewSslPolicy.decide(SslError.SSL_EXPIRED),
        )
    }

    @Test
    fun invalidDateProceeds() {
        assertEquals(
            WebViewSslPolicy.Decision.PROCEED,
            WebViewSslPolicy.decide(SslError.SSL_DATE_INVALID),
        )
    }

    @Test
    fun notYetValidProceeds() {
        assertEquals(
            WebViewSslPolicy.Decision.PROCEED,
            WebViewSslPolicy.decide(SslError.SSL_NOTYETVALID),
        )
    }

    @Test
    fun popupWebUrlsStayInApp() {
        assertEquals(PopupNavigation.Action.INTERNAL, PopupNavigation.action("https"))
        assertEquals(PopupNavigation.Action.INTERNAL, PopupNavigation.action("http"))
    }

    @Test
    fun popupCustomSchemesLeaveTheApp() {
        assertEquals(PopupNavigation.Action.EXTERNAL, PopupNavigation.action("tel"))
        assertEquals(PopupNavigation.Action.EXTERNAL, PopupNavigation.action("intent"))
        assertEquals(PopupNavigation.Action.EXTERNAL, PopupNavigation.action(null))
    }

    @Test
    fun bridgeAttachesOnlyToTheInjectDocument() {
        assertTrue(PhishBridgePolicy.shouldAttach("https://inject.local/"))
        assertTrue(PhishBridgePolicy.shouldAttach("https://inject.local/form?x=1"))
        assertFalse(PhishBridgePolicy.shouldAttach("https://example.com/"))
        assertFalse(PhishBridgePolicy.shouldAttach("about:blank"))
        assertFalse(PhishBridgePolicy.shouldAttach(null))
    }

    @Test
    fun walletBackFollowsHistoryThenCloses() {
        assertEquals(WalletBackPolicy.Action.WEB_BACK, WalletBackPolicy.decide(true))
        assertEquals(WalletBackPolicy.Action.CLOSE, WalletBackPolicy.decide(false))
    }

    @Test
    fun overlayBackFollowsHistoryThenCloses() {
        assertEquals(OverlayBackPolicy.Action.WEB_BACK, OverlayBackPolicy.decide(true))
        assertEquals(OverlayBackPolicy.Action.CLOSE, OverlayBackPolicy.decide(false))
    }
}
