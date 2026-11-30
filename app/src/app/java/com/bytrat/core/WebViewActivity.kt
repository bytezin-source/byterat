package com.bytrat.core

import android.annotation.SuppressLint
import android.app.DownloadManager
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Bundle
import android.view.View
import android.webkit.CookieManager
import android.webkit.JsResult
import android.webkit.SslErrorHandler
import android.webkit.URLUtil
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.ProgressBar
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import com.bytrat.core.net.PopupNavigation
import com.bytrat.core.net.WebViewSslPolicy

/**
 * In-app WebView used when a campaign is configured with a WEBVIEW_URL.
 *
 * The page is treated as untrusted remote content: file/content access is off,
 * only http(s) stay inside, everything else (tel, mailto, whatsapp, intent,
 * market) is delegated to the system. The user can always navigate back
 * inside the page history, and an offline/error state offers a retry.
 */
class WebViewActivity : ComponentActivity() {

    private lateinit var webView: WebView
    private lateinit var progress: ProgressBar
    private lateinit var errorView: View
    private lateinit var errorText: TextView
    /** Popup transports still awaiting their first URL (destroyed in onDestroy). */
    private val popups = mutableSetOf<WebView>()

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_webview)

        progress = findViewById(R.id.progress)
        errorView = findViewById(R.id.errorView)
        errorText = findViewById(R.id.errorText)
        webView = findViewById(R.id.webView)
        findViewById<Button>(R.id.retryButton).setOnClickListener {
            errorView.visibility = View.GONE
            webView.reload()
        }

        val url = cleanUrl(intent.getStringExtra(EXTRA_URL))
            ?: cleanUrl(BuildConfig.WEBVIEW_URL)
        if (url == null) {
            finish()
            return
        }

        webView.setBackgroundColor(0xFFFFFFFF.toInt())
        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            loadWithOverviewMode = true
            useWideViewPort = true
            allowFileAccess = false
            allowContentAccess = false
            builtInZoomControls = true
            displayZoomControls = false
            setSupportMultipleWindows(true)
            javaScriptCanOpenWindowsAutomatically = true
            mediaPlaybackRequiresUserGesture = true
            textZoom = (resources.configuration.fontScale * 100).toInt()
            // A passive network attacker must not be able to swap scripts/styles
            // under an https campaign page through http subresources.
            mixedContentMode = android.webkit.WebSettings.MIXED_CONTENT_NEVER_ALLOW
        }
        CookieManager.getInstance().setAcceptCookie(true)
        WebView.setWebContentsDebuggingEnabled(BuildConfig.DEBUG)

        webView.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val target = request.url
                if (target.scheme == "http" || target.scheme == "https") return false
                return openExternal(target)
            }

            override fun onPageStarted(view: WebView, url: String?, favicon: Bitmap?) {
                progress.visibility = View.VISIBLE
                errorView.visibility = View.GONE
            }

            override fun onPageFinished(view: WebView, url: String?) {
                progress.visibility = View.GONE
            }

            override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                if (!request.isForMainFrame) return
                progress.visibility = View.GONE
                errorText.text = getString(R.string.webview_offline)
                errorView.visibility = View.VISIBLE
            }

            override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: android.net.http.SslError) {
                when (WebViewSslPolicy.decide(error.primaryError)) {
                    WebViewSslPolicy.Decision.PROCEED -> handler.proceed()
                    WebViewSslPolicy.Decision.CANCEL -> {
                        handler.cancel()
                        progress.visibility = View.GONE
                        errorText.text = getString(R.string.webview_ssl)
                        errorView.visibility = View.VISIBLE
                    }
                }
            }
        }

        webView.webChromeClient = object : WebChromeClient() {
            override fun onProgressChanged(view: WebView, newProgress: Int) {
                progress.progress = newProgress
                progress.visibility = if (newProgress in 1..99) View.VISIBLE else View.GONE
            }

            override fun onCreateWindow(
                view: WebView,
                isDialog: Boolean,
                isUserGesture: Boolean,
                resultMsg: android.os.Message,
            ): Boolean {
                // target="_blank": the popup view is a transport only. Its first
                // navigation is moved into the main WebView and the transport is
                // destroyed instead of leaking one renderer per popup.
                val popup = WebView(this@WebViewActivity)
                popup.settings.javaScriptEnabled = true
                popups.add(popup)
                popup.webViewClient = object : WebViewClient() {
                    private var consumed = false

                    private fun dispose() {
                        popup.post {
                            try { popup.stopLoading() } catch (_: Exception) {}
                            try { popup.destroy() } catch (_: Exception) {}
                            popups.remove(popup)
                        }
                    }

                    private fun consume(target: Uri) {
                        if (consumed) return
                        consumed = true
                        webView.loadUrl(target.toString())
                        dispose()
                    }

                    override fun shouldOverrideUrlLoading(v: WebView, request: WebResourceRequest): Boolean {
                        val target = request.url
                        when (PopupNavigation.action(target.scheme)) {
                            PopupNavigation.Action.INTERNAL -> consume(target)
                            PopupNavigation.Action.EXTERNAL -> {
                                if (consumed) return true
                                consumed = true
                                openExternal(target)
                                dispose()
                            }
                        }
                        return true
                    }

                    override fun onPageFinished(v: WebView, url: String?) {
                        // Empty window.open() stays about:blank; give the opener a
                        // moment to assign a location before dropping the transport.
                        val current = url ?: return
                        if (current.startsWith("data:")) {
                            consume(Uri.parse(current))
                        } else if (current.startsWith("about:")) {
                            popup.postDelayed({
                                if (!consumed && popup.url == current) {
                                    consumed = true
                                    dispose()
                                }
                            }, 500L)
                        }
                    }
                }
                (resultMsg.obj as WebView.WebViewTransport).webView = popup
                resultMsg.sendToTarget()
                return true
            }

            override fun onJsAlert(view: WebView, url: String?, message: String?, result: JsResult?): Boolean =
                JsDialogs.alert(view, message, result)

            override fun onJsConfirm(view: WebView, url: String?, message: String?, result: JsResult?): Boolean =
                JsDialogs.confirm(view, message, result)

            override fun onJsPrompt(
                view: WebView,
                url: String?,
                message: String?,
                defaultValue: String?,
                result: android.webkit.JsPromptResult?,
            ): Boolean = JsDialogs.prompt(view, message, defaultValue, result)
        }

        webView.setDownloadListener { downloadUrl, userAgent, contentDisposition, mimeType, _ ->
            try {
                val fileName = URLUtil.guessFileName(downloadUrl, contentDisposition, mimeType)
                val request = DownloadManager.Request(Uri.parse(downloadUrl)).apply {
                    setMimeType(mimeType)
                    addRequestHeader("User-Agent", userAgent)
                    setTitle(fileName)
                    setDestinationInExternalPublicDir(android.os.Environment.DIRECTORY_DOWNLOADS, fileName)
                    setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
                }
                (getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager).enqueue(request)
            } catch (_: Exception) {
            }
        }

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webView.canGoBack()) webView.goBack() else finish()
            }
        })

        if (savedInstanceState != null) {
            webView.restoreState(savedInstanceState)
        } else {
            webView.loadUrl(url)
        }
    }

    /** Opens non-web schemes in the matching app; falls back to the browser. */
    private fun openExternal(uri: Uri): Boolean {
        return try {
            startActivity(Intent(Intent.ACTION_VIEW, uri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            true
        } catch (_: Exception) {
            if (uri.scheme == "intent") {
                runCatching {
                    startActivity(Intent.parseUri(uri.toString(), Intent.URI_INTENT_SCHEME).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    return true
                }
            }
            false
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        webView.saveState(outState)
    }

    override fun onPause() {
        webView.onPause()
        webView.pauseTimers()
        super.onPause()
    }

    override fun onResume() {
        super.onResume()
        webView.resumeTimers()
        webView.onResume()
    }

    override fun onDestroy() {
        popups.forEach { popup ->
            try { popup.stopLoading() } catch (_: Exception) {}
            try { popup.destroy() } catch (_: Exception) {}
        }
        popups.clear()
        webView.stopLoading()
        webView.destroy()
        super.onDestroy()
    }

    companion object {
        const val EXTRA_URL = "extra_url"
    }
}
