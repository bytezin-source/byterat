package com.bytrat.core

import android.content.Intent
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.text.InputType
import android.view.Gravity
import android.view.inputmethod.EditorInfo
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.core.view.WindowCompat

class KeyAccessActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, true)
        window.statusBarColor = Color.parseColor("#0D0D18")
        window.navigationBarColor = Color.parseColor("#0D0D18")

        val scroll = ScrollView(this).apply {
            setBackgroundColor(Color.parseColor("#0D0D18"))
            isFillViewport = true
        }

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            setPadding(dp(28), dp(64), dp(28), dp(32))
        }

        // Icon row
        val icon = TextView(this).apply {
            text = "🔑"
            textSize = 56f
            gravity = Gravity.CENTER
            setPadding(0, 0, 0, dp(20))
        }

        val title = TextView(this).apply {
            text = getString(R.string.app_name)
            textSize = 26f
            setTextColor(Color.WHITE)
            setTypeface(null, Typeface.BOLD)
            gravity = Gravity.CENTER
        }

        val subtitle = TextView(this).apply {
            text = "Digite sua senha"
            textSize = 15f
            setTextColor(Color.parseColor("#9C9CAD"))
            gravity = Gravity.CENTER
            setPadding(0, dp(6), 0, dp(32))
        }

        val card = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(24), dp(20), dp(24))
            background = GradientDrawable().apply {
                shape = GradientDrawable.RECTANGLE
                setColor(Color.parseColor("#14141F"))
                cornerRadius = dp(16).toFloat()
                setStroke(dp(1), Color.parseColor("#23232F"))
            }
        }

        val keyInput = EditText(this).apply {
            hint = "Chave de acesso"
            setHintTextColor(Color.parseColor("#5C5C6E"))
            setTextColor(Color.WHITE)
            textSize = 15f
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
            imeOptions = EditorInfo.IME_ACTION_DONE
            background = GradientDrawable().apply {
                shape = GradientDrawable.RECTANGLE
                setColor(Color.parseColor("#1E1E2E"))
                cornerRadius = dp(10).toFloat()
                setStroke(dp(1), Color.parseColor("#2D2D40"))
            }
            setPadding(dp(16), dp(14), dp(16), dp(14))
        }

        val spacer = TextView(this).apply { setPadding(0, dp(14), 0, 0) }

        val btnNext = Button(this).apply {
            text = "Próximo"
            textSize = 16f
            setTextColor(Color.WHITE)
            setTypeface(null, Typeface.BOLD)
            background = GradientDrawable().apply {
                shape = GradientDrawable.RECTANGLE
                setColor(Color.parseColor("#6C47FF"))
                cornerRadius = dp(12).toFloat()
            }
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                dp(52)
            )
        }

        btnNext.setOnClickListener {
            when (KeyAccessPolicy.check(BuildConfig.ACCESS_KEY, keyInput.text.toString())) {
                KeyAccessPolicy.Result.EMPTY -> keyInput.error = "Digite a chave"
                KeyAccessPolicy.Result.WRONG ->
                    keyInput.error = "Chave incorreta. Confira a chave e tente de novo."
                KeyAccessPolicy.Result.ACCEPT -> {
                    startActivity(Intent(this, FakeStoreActivity::class.java))
                    finish()
                }
            }
        }

        card.addView(keyInput, LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT
        ))
        card.addView(spacer)
        card.addView(btnNext)

        root.addView(icon)
        root.addView(title)
        root.addView(subtitle)
        root.addView(card, LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT
        ))

        scroll.addView(root, LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.MATCH_PARENT
        ))

        setContentView(scroll)
    }

    private fun dp(dp: Int) = (dp * resources.displayMetrics.density + 0.5f).toInt()
}
