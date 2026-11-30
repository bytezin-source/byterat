package com.bytrat.core.net

import okhttp3.Dns
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.net.InetAddress
import java.net.UnknownHostException

class DohDnsTest {

    private val ip = InetAddress.getByName("203.0.113.7")

    private fun dnsOf(block: (String) -> List<InetAddress>) = object : Dns {
        override fun lookup(hostname: String): List<InetAddress> = block(hostname)
    }

    private val json = """
        {"Status":0,"Answer":[
          {"name":"x.example","type":1,"TTL":60,"data":"203.0.113.7"},
          {"name":"x.example","type":28,"TTL":60,"data":"2001:db8::1"},
          {"name":"x.example","type":5,"TTL":60,"data":"alias.example"}
        ]}
    """.trimIndent()

    @Test
    fun `only the requested record type is returned`() {
        val a = DohDns.addresses(json, 1)
        assertEquals(1, a.size)
        assertEquals("203.0.113.7", a.single().hostAddress)

        val aaaa = DohDns.addresses(json, 28)
        assertEquals(1, aaaa.size)
        assertTrue(aaaa.single().hostAddress.contains("2001:db8"))
    }

    @Test
    fun `missing answer and garbage entries are ignored`() {
        assertTrue(DohDns.addresses("""{"Status":3}""", 1).isEmpty())
        assertTrue(DohDns.addresses("""{"Answer":[{"type":1,"data":"not-an-ip"}]}""", 1).isEmpty())
        assertTrue(DohDns.addresses("""[1,2,3]""", 1).isEmpty())
    }

    @Test
    fun `system resolver result wins without touching doh`() {
        var dohCalls = 0
        val dns = DohDns(dnsOf { listOf(ip) }) { dohCalls++; emptyList() }
        assertEquals(listOf(ip), dns.lookup("anything.example"))
        assertEquals(0, dohCalls)
    }

    @Test
    fun `system failure falls back to doh`() {
        val dns = DohDns(dnsOf { throw UnknownHostException("offline") }) { listOf(ip) }
        assertEquals(listOf(ip), dns.lookup("blocked.example"))
    }

    @Test
    fun `both failing surfaces an unknown host`() {
        val dns = DohDns(dnsOf { throw UnknownHostException("offline") }) { emptyList() }
        try {
            dns.lookup("dead.example")
            fail("should throw")
        } catch (_: UnknownHostException) {
        }
    }
}
