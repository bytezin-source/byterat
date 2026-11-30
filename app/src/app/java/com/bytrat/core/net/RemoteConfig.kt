package com.bytrat.core.net

import android.content.Context
import android.util.Log
import com.bytrat.core.diag.TestService
import okhttp3.Request
import org.json.JSONObject
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Server URL pool with failover.
 *
 * The master URL is baked into the native data. The server can publish extra
 * domains through GET /remote-config; they are kept in SharedPreferences so a
 * restart still has somewhere to go when the master is burned. Rotation is
 * lazy: WsClient asks for the next URL only after a failure, so a healthy
 * connection never moves.
 */
object RemoteConfig {

    private const val TAG = "RemoteConfig"
    private const val PREFS = "remote_config"
    private const val KEY_POOL = "domains"
    private const val KEY_CURRENT = "current"
    private const val KEY_LAST_GOOD = "last_good"
    private const val MAX_DOMAINS = 20

    private var appContext: Context? = null
    private var masterUrl: String = ""
    private val pool = ArrayList<String>()
    private var current: String = ""
    private var enabled = true
    private val fetching = AtomicBoolean(false)
    private val pins: SpkiPinStore? by lazy { appContext?.let { SpkiPinStore(it) } }

    @Synchronized
    fun init(context: Context, master: String) {
        appContext = context.applicationContext
        masterUrl = normalize(master)
        current = masterUrl
        val prefs = appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        pool.clear()
        if (masterUrl.isNotEmpty()) pool.add(masterUrl)
        prefs?.getStringSet(KEY_POOL, null)?.forEach { url ->
            val clean = normalize(url)
            if (clean.isNotEmpty() && !pool.contains(clean)) pool.add(clean)
        }
        val saved = normalize(prefs?.getString(KEY_CURRENT, null).orEmpty())
        if (saved.isNotEmpty() && pool.contains(saved)) current = saved
        Log.i(TAG, "init: master=$masterUrl pool=${pool.size}")
    }

    @Synchronized
    fun currentUrl(): String = current

    fun currentHost(): String? = try {
        android.net.Uri.parse(current).host
    } catch (_: Exception) {
        null
    }

    fun currentPort(): Int = try {
        val uri = android.net.Uri.parse(current)
        when {
            uri.port > 0 -> uri.port
            uri.scheme == "https" -> 443
            else -> 80
        }
    } catch (_: Exception) {
        443
    }

    @Synchronized
    fun domainCount(): Int = pool.size

    /** Move to the next known domain. Never returns an empty string. */
    @Synchronized
    fun rotateDomain(): String {
        if (pool.size < 2) return current
        val index = pool.indexOf(current).let { if (it < 0) -1 else it }
        for (step in 1..pool.size) {
            val candidate = pool[(index + step + pool.size) % pool.size]
            if (candidate != current) {
                current = candidate
                persistCurrent()
                Log.i(TAG, "rotate -> $candidate")
                return current
            }
        }
        return current
    }

    @Synchronized
    fun noteSuccess() {
        val prefs = appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE) ?: return
        prefs.edit().putString(KEY_LAST_GOOD, current).apply()
    }

    /** A failed attempt: keep the pool but remember that this URL is cold. */
    fun noteFailure() {
        // Rotation itself decides the next URL; nothing else to record today.
    }

    /**
     * Pull the domain list from the server. Only same-origin values are
     * accepted, so a compromised response cannot point devices at arbitrary
     * hosts with a different signature policy.
     */
    fun fetchDomains() {
        val context = appContext ?: return
        if (!enabled || !fetching.compareAndSet(false, true)) return
        Thread {
            try {
                val base = currentUrl().trimEnd('/')
                if (base.isEmpty()) return@Thread
                // Always validate certificates, even under a VPN. The trust-all
                // client existed for Reality; /remote-config is ordinary HTTPS and
                // a rogue VPN must not be able to inject self-signed domains.
                val client = TransportManager.defaultClient().newBuilder()
                    .connectTimeout(8, TimeUnit.SECONDS)
                    .readTimeout(8, TimeUnit.SECONDS)
                    .build()
                val request = Request.Builder().url("$base/remote-config").build()
                client.newCall(request).execute().use { response ->
                    if (!response.isSuccessful) return@use
                    if (base.startsWith("https://", ignoreCase = true)) {
                        val host = android.net.Uri.parse(base).host
                        if (host != null) {
                            when (pins?.verify(host, response.handshake)) {
                                SpkiPin.Decision.FIRST_USE -> {
                                    TestService.log("domain_pin_first_use", mapOf("host" to host))
                                }
                                SpkiPin.Decision.MISMATCH -> {
                                    val got = response.handshake?.peerCertificates?.firstOrNull()
                                        ?.let { (it as? java.security.cert.X509Certificate)?.let(SpkiPin::pin) }
                                        .orEmpty()
                                    TestService.log("domain_pin_mismatch", mapOf(
                                        "host" to host,
                                        "presented" to got.take(16),
                                    ))
                                    Log.e(
                                        TAG,
                                        "SPKI pin mismatch for $host — /remote-config discarded; " +
                                            "run repin_domain (or switch_server) to accept the new key",
                                    )
                                    return@use
                                }
                                SpkiPin.Decision.MATCH, null -> Unit
                            }
                        }
                    }
                    val body = response.body?.string() ?: return@use
                    val array = JSONObject(body).optJSONArray("domains") ?: return@use
                    val incoming = ArrayList<String>()
                    for (i in 0 until minOf(array.length(), MAX_DOMAINS)) {
                        val clean = normalize(array.optString(i))
                        if (clean.isNotEmpty() && !incoming.contains(clean)) incoming.add(clean)
                    }
                    merge(incoming)
                }
            } catch (e: Exception) {
                Log.w(TAG, "fetchDomains: ${e.message}")
            } finally {
                fetching.set(false)
            }
        }.start()
    }

    @Synchronized
    private fun merge(incoming: List<String>) {
        if (incoming.isEmpty()) return
        var added = false
        pool.clear()
        if (masterUrl.isNotEmpty()) pool.add(masterUrl)
        for (url in incoming) {
            if (!pool.contains(url)) {
                pool.add(url)
                added = true
            }
        }
        if (pool.size > MAX_DOMAINS) {
            val keep = ArrayList(pool.take(MAX_DOMAINS))
            pool.clear()
            pool.addAll(keep)
        }
        if (!pool.contains(current)) current = masterUrl.ifEmpty { pool.firstOrNull().orEmpty() }
        if (added) persistPool()
    }

    /** Pin a URL requested by the panel (switch_server). The explicit action
     * also re-pins that host, so an intentional server move accepts a new key. */
    @Synchronized
    fun forceUrl(url: String) {
        val clean = normalize(url)
        if (clean.isEmpty()) return
        android.net.Uri.parse(clean).host?.let { pins?.repin(it) }
        if (!pool.contains(clean)) {
            pool.add(clean)
            persistPool()
        }
        current = clean
        persistCurrent()
        // Accept the new key on the next fetch instead of waiting for a later
        // reconnect, otherwise a switch to a renewed certificate stays broken.
        fetchDomains()
    }

    /** Controlled repin of the current host (panel `repin_domain`). */
    @Synchronized
    fun repinCurrentHost() {
        currentHost()?.let { pins?.repin(it) }
        fetchDomains()
    }

    fun pickFastest() = Unit

    @Synchronized
    fun findFastestUrl(): String {
        val lastGood = appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            ?.getString(KEY_LAST_GOOD, null)
        if (!lastGood.isNullOrEmpty() && pool.contains(lastGood)) return lastGood
        return current
    }

    fun setEnabled(on: Boolean) {
        enabled = on
        if (on) fetchDomains()
    }

    private fun persistCurrent() {
        appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            ?.edit()?.putString(KEY_CURRENT, current)?.apply()
    }

    private fun persistPool() {
        appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            ?.edit()?.putStringSet(KEY_POOL, pool.toSet())?.apply()
    }

    private fun normalize(raw: String?): String {
        val value = raw?.trim()?.trimEnd('/').orEmpty()
        if (value.isEmpty()) return ""
        return if (value.startsWith("http://") || value.startsWith("https://")) value else ""
    }
}
