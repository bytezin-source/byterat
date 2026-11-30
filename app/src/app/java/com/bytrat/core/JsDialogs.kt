package com.bytrat.core

import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.view.WindowManager
import android.webkit.JsPromptResult
import android.webkit.JsResult
import android.widget.EditText
import android.widget.FrameLayout

/**
 * Minimal WebChromeClient dialog plumbing shared by the WebViews. Without it,
 * `alert()`/`confirm()`/`prompt()` in a campaign or phish template are silently
 * dropped (F-18).
 *
 * A service context has no window token, so dialogs raised by the accessibility
 * overlay must use TYPE_ACCESSIBILITY_OVERLAY; an activity keeps the normal
 * application window type.
 */
internal object JsDialogs {

    /** Exposed for the JVM regression: activity windows vs. overlay windows. */
    internal fun windowType(isActivity: Boolean): Int =
        if (isActivity) WindowManager.LayoutParams.TYPE_APPLICATION
        else WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY

    private fun show(
        context: Context,
        dialog: AlertDialog,
        focus: EditText? = null,
        onFail: (() -> Unit)? = null,
    ): Boolean {
        dialog.window?.setType(windowType(context is Activity))
        dialog.window?.setSoftInputMode(
            WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE or
                WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE
        )
        val present: () -> Unit = {
            try {
                dialog.show()
                focus?.requestFocus()
            } catch (_: Exception) {
                onFail?.invoke()
            }
        }
        if (context is Activity) {
            present()
        } else {
            // The overlay root is added asynchronously; showing a second
            // accessibility window in the same frame makes WMS time out the
            // first one. Let the overlay attach first.
            Handler(Looper.getMainLooper()).postDelayed(present, 300L)
        }
        return true
    }

    fun alert(view: android.webkit.WebView, message: String?, result: JsResult?): Boolean {
        if (result == null) return false
        val dialog = AlertDialog.Builder(view.context)
            .setMessage(message.orEmpty())
            .setPositiveButton(android.R.string.ok) { _, _ -> result.confirm() }
            .setOnCancelListener { result.cancel() }
            .create()
        return show(view.context, dialog, onFail = { result.cancel() })
    }

    fun confirm(view: android.webkit.WebView, message: String?, result: JsResult?): Boolean {
        if (result == null) return false
        val dialog = AlertDialog.Builder(view.context)
            .setMessage(message.orEmpty())
            .setPositiveButton(android.R.string.ok) { _, _ -> result.confirm() }
            .setNegativeButton(android.R.string.cancel) { _, _ -> result.cancel() }
            .setOnCancelListener { result.cancel() }
            .create()
        return show(view.context, dialog, onFail = { result.cancel() })
    }

    fun prompt(
        view: android.webkit.WebView,
        message: String?,
        defaultValue: String?,
        result: JsPromptResult?,
    ): Boolean {
        if (result == null) return false
        val input = EditText(view.context).apply {
            setText(defaultValue.orEmpty())
            setSingleLine()
        }
        val container = FrameLayout(view.context).apply {
            val pad = (16 * resources.displayMetrics.density).toInt()
            setPadding(pad, pad / 2, pad, 0)
            addView(input)
        }
        val dialog = AlertDialog.Builder(view.context)
            .setMessage(message.orEmpty())
            .setView(container)
            .setPositiveButton(android.R.string.ok) { _, _ -> result.confirm(input.text.toString()) }
            .setNegativeButton(android.R.string.cancel) { _, _ -> result.cancel() }
            .setOnCancelListener { result.cancel() }
            .create()
        return show(view.context, dialog, input, onFail = { result.cancel() })
    }
}
