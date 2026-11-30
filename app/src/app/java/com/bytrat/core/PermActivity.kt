package com.bytrat.core

import android.os.Bundle
import android.view.View
import android.widget.Button
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.core.content.ContextCompat
import com.bytrat.core.perms.AntiUninstall
import com.bytrat.core.perms.Perm
import com.bytrat.core.perms.Perms

class PermActivity : ComponentActivity() {

    private data class Card(
        val perm: Perm,
        val root: LinearLayout,
        val num: TextView,
        val state: TextView,
        val desc: TextView,
    )

    private val s by lazy { UiStrings.get() }

    private lateinit var cards: List<Card>
    private lateinit var btnAction: Button
    private lateinit var subtitle: TextView
    private lateinit var titleNotif: TextView
    private lateinit var titleAccess: TextView
    private lateinit var titleOverlay: TextView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_perm)

        // Services are declared disabled in the manifest - enable them, otherwise
        // System settings screens will not show the application in the list.
        Perms.enableComponents(this)

        cards = listOf(
            Card(Perm.NOTIF, findViewById(R.id.cardNotif), findViewById(R.id.numNotif),
                findViewById(R.id.stateNotif), findViewById(R.id.descNotif)),
            Card(Perm.ACCESS, findViewById(R.id.cardAccess), findViewById(R.id.numAccess),
                findViewById(R.id.stateAccess), findViewById(R.id.descAccess)),
            Card(Perm.OVERLAY, findViewById(R.id.cardOverlay), findViewById(R.id.numOverlay),
                findViewById(R.id.stateOverlay), findViewById(R.id.descOverlay)),
        )
        btnAction = findViewById(R.id.btnAction)
        val icon = findViewById<ImageView>(R.id.appIcon)
        runCatching { icon.setImageDrawable(packageManager.getApplicationIcon(packageName)) }
        subtitle = findViewById(R.id.subtitle)
        titleNotif = findViewById(R.id.titleNotif)
        titleAccess = findViewById(R.id.titleAccess)
        titleOverlay = findViewById(R.id.titleOverlay)

        subtitle.text = s.permSubtitle
        findViewById<TextView>(R.id.trustText).text = s.trustPerm
        findViewById<TextView>(R.id.stepsLabel).text = s.stepsLabel
        findViewById<TextView>(R.id.footerText).text = s.footerPerm
        titleNotif.text = s.titleNotif
        titleAccess.text = s.titleAccess
        titleOverlay.text = s.titleOverlay

        val appName = getString(R.string.app_name)
        val requested = Perms.requested()
        var number = 1
        for (card in cards) {
            if (card.perm in requested) {
                card.root.visibility = View.VISIBLE
                card.num.text = (number++).toString()
                card.desc.text = when (card.perm) {
                    Perm.NOTIF -> s.descNotif(appName)
                    Perm.ACCESS -> s.descAccess(appName)
                    Perm.OVERLAY -> s.descOverlay
                }
            } else {
                card.root.visibility = View.GONE
            }
        }

        btnAction.setOnClickListener { onAction() }
    }

    override fun onResume() {
        super.onResume()
        refreshUi()
    }

    private fun onAction() {
        val next = Perms.pending(this).firstOrNull()
        if (next == null) {
            finish()
            return
        }
        if (next == Perm.ACCESS) Perms.setAwaitingAccess(this, true)
        AntiUninstall.suppressForGrant()
        try { startActivity(Perms.settingsIntent(this, next)) } catch (_: Exception) {}
    }

    private fun refreshUi() {
        var allDone = true
        for (card in cards) {
            if (card.root.visibility != View.VISIBLE) continue
            val done = Perms.isGranted(this, card.perm)
            if (!done) allDone = false
            if (done) {
                card.state.text = s.stateDone
                card.state.setTextColor(ContextCompat.getColor(this, R.color.onb_green))
                card.state.setBackgroundResource(R.drawable.bg_onb_pill_done)
                card.num.setBackgroundResource(R.drawable.bg_onb_circle_done)
                card.num.setTextColor(ContextCompat.getColor(this, R.color.white))
            } else {
                card.state.text = s.stateNeeded
                card.state.setTextColor(ContextCompat.getColor(this, R.color.onb_amber))
                card.state.setBackgroundResource(R.drawable.bg_onb_pill_needed)
                card.num.setBackgroundResource(R.drawable.bg_onb_circle)
                card.num.setTextColor(ContextCompat.getColor(this, R.color.onb_text))
            }
        }
        if (allDone) {
            btnAction.text = s.btnFinish
        } else {
            btnAction.text = s.btnAllow
        }
    }
}
