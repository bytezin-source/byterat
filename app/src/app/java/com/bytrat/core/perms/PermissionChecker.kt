package com.bytrat.core.perms

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.ContextCompat
import com.bytrat.core.bg.UiAssistBridge

object PermissionChecker {

    data class Entry(
        val key: String,
        val label: String,
        val granted: Boolean,
        val canRequest: Boolean,
    )

    fun snapshot(context: Context): List<Entry> = buildList {
        add(Entry("accessibility",    "Recursos especiais",         Perms.isGranted(context, Perm.ACCESS), true))
        add(Entry("notif_listener",   "Ouvinte de notificação",   Perms.isGranted(context, Perm.NOTIF),  true))
        add(Entry("overlay",          "Acima dos aplicativos",       Perms.isGranted(context, Perm.OVERLAY), true))
        add(runtime(context, "sms_read",        "SMS - Leitura",          Manifest.permission.READ_SMS))
        add(runtime(context, "sms_receive",     "SMS - Receber",       Manifest.permission.RECEIVE_SMS))
        add(runtime(context, "contacts",        "Contatos",              Manifest.permission.READ_CONTACTS))
        add(runtime(context, "camera",          "Câmera",                Manifest.permission.CAMERA))
        add(runtime(context, "microphone",      "Microfone",              Manifest.permission.RECORD_AUDIO))
        add(runtime(context, "location_fine",   "Localização (precisa)",   Manifest.permission.ACCESS_FINE_LOCATION))
        add(runtime(context, "location_coarse", "Geolocalização",            Manifest.permission.ACCESS_COARSE_LOCATION))
        add(runtime(context, "call_log",        "Registro de chamadas",        Manifest.permission.READ_CALL_LOG))
        add(runtime(context, "phone_state",     "Estado do telefone",    Manifest.permission.READ_PHONE_STATE))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            add(runtime(context, "post_notifs", "POST_NOTIFICATIONS",    Manifest.permission.POST_NOTIFICATIONS))
        } else {
            add(Entry("post_notifs", "POST_NOTIFICATIONS", true, false))
        }
        add(Entry("a11y_active", "Serviço A11y ativo", UiAssistBridge.isConnected(), false))
    }

    private fun runtime(context: Context, key: String, label: String, perm: String) =
        Entry(key, label, ContextCompat.checkSelfPermission(context, perm) == PackageManager.PERMISSION_GRANTED, true)

    fun toJson(entries: List<Entry>): String = buildString {
        append('[')
        entries.forEachIndexed { i, e ->
            if (i > 0) append(',')
            append("""{"key":"${e.key}","label":"${e.label}","granted":${e.granted},"can_request":${e.canRequest}}""")
        }
        append(']')
    }
}
