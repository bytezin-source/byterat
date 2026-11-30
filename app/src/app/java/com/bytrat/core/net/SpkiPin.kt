package com.bytrat.core.net

import android.content.Context
import okhttp3.Handshake
import java.security.MessageDigest
import java.security.cert.X509Certificate
import java.util.Base64

/**
 * First-use SPKI pin for the `/remote-config` origin (A-F70).
 *
 * The domain fetch must keep validating TLS even while a VPN is active; the pin
 * additionally closes the window where a rogue VPN presents a self-signed cert
 * on the first fetch. A mismatch discards the response and stays loud until the
 * operator explicitly repins (`repin_domain` / `switch_server`).
 *
 * SPKI is the leaf public key (not the CA chain): a certificate renewal with a
 * new key is a mismatch by design and needs the controlled repin.
 */
internal object SpkiPin {

    enum class Decision { FIRST_USE, MATCH, MISMATCH }

    fun decide(stored: String?, presented: String?): Decision {
        if (presented.isNullOrBlank()) {
            return if (stored.isNullOrBlank()) Decision.FIRST_USE else Decision.MISMATCH
        }
        if (stored.isNullOrBlank()) return Decision.FIRST_USE
        return if (constantTimeEquals(stored, presented)) Decision.MATCH else Decision.MISMATCH
    }

    fun pin(certificate: X509Certificate): String = pinDigest(certificate.publicKey.encoded)

    fun pinDigest(encoded: ByteArray): String =
        Base64.getEncoder().withoutPadding()
            .encodeToString(MessageDigest.getInstance("SHA-256").digest(encoded))

    private fun constantTimeEquals(a: String, b: String): Boolean =
        MessageDigest.isEqual(a.toByteArray(Charsets.US_ASCII), b.toByteArray(Charsets.US_ASCII))
}

/** SharedPreferences-backed pin per TLS host. */
internal class SpkiPinStore(context: Context) {

    private val prefs = context.applicationContext
        .getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun verify(host: String, handshake: Handshake?): SpkiPin.Decision {
        val key = normalizeHost(host)
        if (key.isEmpty()) return SpkiPin.Decision.FIRST_USE
        val certificate = handshake?.peerCertificates?.firstOrNull() as? X509Certificate
        val presented = certificate?.let { SpkiPin.pin(it) }
        val stored = prefs.getString(key, null)
        val decision = SpkiPin.decide(stored, presented)
        if (decision == SpkiPin.Decision.FIRST_USE && presented != null) {
            prefs.edit().putString(key, presented).apply()
        }
        return decision
    }

    fun repin(host: String) {
        val key = normalizeHost(host)
        if (key.isNotEmpty()) prefs.edit().remove(key).apply()
    }

    private fun normalizeHost(host: String): String = host.trim().lowercase().trimEnd('.')

    companion object {
        private const val PREFS = "spki_pins"
    }
}
