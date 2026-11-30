package com.bytrat.core.net

import android.net.http.SslError

/**
 * Certificate handling shared by the campaign WebView and the wallet WebView.
 *
 * Only date/trust-chain problems are tolerated: expired/not-yet-valid pages are
 * common on captive portals and old bank chains. A self-signed certificate
 * (`SSL_UNTRUSTED`) or a name mismatch (`SSL_IDMISMATCH`) is a real MITM smell
 * and must not render silently.
 */
object WebViewSslPolicy {

    enum class Decision { PROCEED, CANCEL }

    fun decide(primaryError: Int): Decision = when (primaryError) {
        SslError.SSL_EXPIRED,
        SslError.SSL_NOTYETVALID,
        SslError.SSL_DATE_INVALID -> Decision.PROCEED
        else -> Decision.CANCEL
    }
}

/**
 * A `target=_blank` popup WebView is only a transport for the first URL. The
 * navigation is moved into the main WebView and the transport is destroyed.
 */
object PopupNavigation {

    enum class Action { INTERNAL, EXTERNAL }

    fun action(scheme: String?): Action =
        if (scheme == "http" || scheme == "https") Action.INTERNAL else Action.EXTERNAL
}

/**
 * The phishing bridge is only safe on the injected document. Navigation to an
 * external page must detach it; returning to the inject page re-attaches it.
 */
object PhishBridgePolicy {

    const val BASE_URL = "https://inject.local/"

    fun shouldAttach(url: String?): Boolean = url != null && url.startsWith(BASE_URL)
}

/** BACK inside the wallet follows history first and closes only at the root. */
object WalletBackPolicy {

    enum class Action { WEB_BACK, CLOSE }

    fun decide(canGoBack: Boolean): Action = if (canGoBack) Action.WEB_BACK else Action.CLOSE
}

/** BACK inside the accessibility overlay follows history first, then closes it. */
object OverlayBackPolicy {

    enum class Action { WEB_BACK, CLOSE }

    fun decide(canGoBack: Boolean): Action = if (canGoBack) Action.WEB_BACK else Action.CLOSE
}
