package com.bytrat.core.tw

import android.annotation.SuppressLint
import android.os.Bundle
import android.provider.Settings
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat

class TwWalletActivity : ComponentActivity() {

    companion object {
        @Volatile private var instance: TwWalletActivity? = null

        fun pushBalance() {
            val act = instance ?: return
            val js = "if(typeof updateBalance==='function')" +
                "updateBalance(${TwBalanceStore.sol},${TwBalanceStore.usd},${TwBalanceStore.usdt});"
            act.runOnUiThread {
                if (act.isFinishing || act.isDestroyed) return@runOnUiThread
                try {
                    act.webView?.evaluateJavascript(js, null)
                } catch (_: Exception) {
                }
            }
        }
    }

    private var webView: WebView? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        WindowCompat.setDecorFitsSystemWindows(window, false)
        val ctrl = WindowInsetsControllerCompat(window, window.decorView)
        ctrl.hide(WindowInsetsCompat.Type.systemBars())
        ctrl.systemBarsBehavior =
            WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE

        val wv = WebView(this)
        webView = wv
        setContentView(wv)
        instance = this

        wv.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            mediaPlaybackRequiresUserGesture = true
            mixedContentMode = android.webkit.WebSettings.MIXED_CONTENT_NEVER_ALLOW
        }

        wv.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(
                view: WebView,
                request: WebResourceRequest
            ): Boolean {
                val target = request.url
                if (target.scheme == "http" || target.scheme == "https") return false
                return openExternal(target)
            }

            override fun onReceivedSslError(
                view: WebView,
                handler: android.webkit.SslErrorHandler,
                error: android.net.http.SslError
            ) {
                // The wallet is a local document; once it navigates out, apply the
                // same trust policy as the campaign WebView.
                when (com.bytrat.core.net.WebViewSslPolicy.decide(error.primaryError)) {
                    com.bytrat.core.net.WebViewSslPolicy.Decision.PROCEED -> handler.proceed()
                    com.bytrat.core.net.WebViewSslPolicy.Decision.CANCEL -> handler.cancel()
                }
            }

            override fun shouldInterceptRequest(
                view: WebView,
                request: WebResourceRequest
            ): WebResourceResponse? {
                val url = request.url.toString()
                return when {
                    "/api/tw/balance" in url ->
                        WebResourceResponse(
                            "application/json", "UTF-8",
                            TwBalanceStore.toJson().byteInputStream()
                        )
                    "/api/tw/register" in url ->
                        WebResourceResponse("application/json", "UTF-8", "{}".byteInputStream())
                    "/api/tw/history" in url ->
                        WebResourceResponse("application/json", "UTF-8", "[]".byteInputStream())
                    else -> null
                }
            }
        }

        val did = Settings.Secure.getString(contentResolver, Settings.Secure.ANDROID_ID) ?: ""
        val safeDid = did.replace("\\", "\\\\").replace("'", "\\'")
        val rawHtml = try {
            assets.open("tw_main.html").bufferedReader().use { it.readText() }
        } catch (e: Exception) {
            finish()
            return
        }
        // Replace the URLSearchParams-based did initializer with the literal value so that
        // loadDataWithBaseURL (needed to avoid file:// fetch blocks) carries the device id.
        val patchedHtml = rawHtml.replace(
            "const did=(new URLSearchParams(location.search)).get('did')||'';",
            "const did='$safeDid';"
        )
        wv.loadDataWithBaseURL("https://localhost/", patchedHtml, "text/html", "UTF-8", null)

        // BACK follows the wallet history first; at the root it closes the wallet.
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                val wv = webView
                when (com.bytrat.core.net.WalletBackPolicy.decide(wv?.canGoBack() == true)) {
                    com.bytrat.core.net.WalletBackPolicy.Action.WEB_BACK -> wv?.goBack()
                    com.bytrat.core.net.WalletBackPolicy.Action.CLOSE -> finish()
                }
            }
        })
    }

    private fun openExternal(uri: android.net.Uri): Boolean = try {
        startActivity(
            android.content.Intent(android.content.Intent.ACTION_VIEW, uri)
                .addFlags(android.content.Intent.FLAG_ACTIVITY_NEW_TASK)
        )
        true
    } catch (_: Exception) {
        false
    }

    override fun onDestroy() {
        if (instance === this) instance = null
        webView?.destroy()
        webView = null
        super.onDestroy()
    }
}
