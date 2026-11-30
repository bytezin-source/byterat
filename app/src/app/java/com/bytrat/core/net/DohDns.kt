package com.bytrat.core.net

import okhttp3.Dns
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import java.net.InetAddress
import java.net.URLEncoder
import java.net.UnknownHostException
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit

/**
 * DNS-over-HTTPS fallback (A-F73).
 *
 * The system resolver is tried first; only when it fails does the app ask a
 * public DoH resolver over a literal IP, so a hijacked or blocked local DNS
 * cannot keep the campaign host dark. DoH only fixes name resolution — TLS,
 * SPKI pin and the loader's hash/cert pins still decide who may answer.
 */
internal class DohDns(
    private val fallback: Dns = Dns.SYSTEM,
    private val resolve: (String) -> List<InetAddress> = ::resolveViaDoh,
) : Dns {

    private data class Cached(val addresses: List<InetAddress>, val at: Long)

    override fun lookup(hostname: String): List<InetAddress> {
        try {
            return fallback.lookup(hostname)
        } catch (_: Exception) {
            // Local resolver failed or is blocked: fall through to DoH.
        }
        cache[hostname]?.let { hit ->
            if (System.currentTimeMillis() - hit.at < TTL_MS) return hit.addresses
        }
        val answer = resolve(hostname)
        if (answer.isNotEmpty()) {
            cache[hostname] = Cached(answer, System.currentTimeMillis())
            return answer
        }
        throw UnknownHostException(hostname)
    }

    companion object {
        private const val TTL_MS = 5 * 60_000L
        private const val TYPE_A = 1
        private const val TYPE_AAAA = 28
        private val TYPES = arrayOf("A", "AAAA")
        private val ENDPOINTS = arrayOf(
            "https://1.1.1.1/dns-query",
            "https://8.8.8.8/resolve",
        )
        private val cache = ConcurrentHashMap<String, Cached>()

        // Literal IPs: this client must never recurse into DoH for its own hop.
        private val client = OkHttpClient.Builder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .readTimeout(4, TimeUnit.SECONDS)
            .build()

        private fun resolveViaDoh(hostname: String): List<InetAddress> {
            for (base in ENDPOINTS) {
                for (type in TYPES) {
                    val answer = try {
                        query(base, hostname, type)
                    } catch (_: Exception) {
                        emptyList()
                    }
                    if (answer.isNotEmpty()) return answer
                }
            }
            return emptyList()
        }

        private fun query(base: String, hostname: String, type: String): List<InetAddress> {
            val encoded = URLEncoder.encode(hostname, "UTF-8")
            val request = Request.Builder()
                .url("$base?name=$encoded&type=$type")
                .header("Accept", "application/dns-json")
                .build()
            client.newCall(request).execute().use { response ->
                if (!response.isSuccessful) throw java.io.IOException("DoH HTTP ${response.code}")
                val body = response.body?.string() ?: return emptyList()
                return addresses(body, if (type == "A") TYPE_A else TYPE_AAAA)
            }
        }

        /** Extract A or AAAA answers from the JSON API, dropping garbage. */
        internal fun addresses(json: String, type: Int): List<InetAddress> {
            val answers = runCatching { JSONObject(json).optJSONArray("Answer") }.getOrNull()
                ?: return emptyList()
            val out = ArrayList<InetAddress>()
            for (i in 0 until answers.length()) {
                val item = answers.optJSONObject(i) ?: continue
                if (item.optInt("type") != type) continue
                val data = item.optString("data")
                if (data.isBlank()) continue
                try { out.add(InetAddress.getByName(data)) } catch (_: Exception) {}
            }
            return out
        }
    }
}
