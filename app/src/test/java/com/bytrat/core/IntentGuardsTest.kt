package com.bytrat.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Export-boundary guards: only plain package names and http(s) URLs pass. */
class IntentGuardsTest {

    @Test
    fun cleanPkgAcceptsPlainPackageNames() {
        assertEquals("com.bytrat.app", cleanPkg("  com.bytrat.app  "))
        assertEquals("br.com.bb.android", cleanPkg("br.com.bb.android"))
        assertEquals("a_b.c9", cleanPkg("a_b.c9"))
    }

    @Test
    fun cleanPkgRejectsInvalidInput() {
        assertEquals("", cleanPkg(null))
        assertEquals("", cleanPkg(""))
        assertEquals("", cleanPkg("   "))
        assertEquals("", cleanPkg("com.bytrat app"))
        assertEquals("", cleanPkg("com.bytrat/app"))
        assertEquals("com.bytrat.app", cleanPkg("com.bytrat.app\n"))
        assertEquals("", cleanPkg("pacote.acentuado.ção"))
    }

    @Test
    fun cleanPkgRejectsOverlongValues() {
        assertEquals("", cleanPkg("a".repeat(201)))
        assertEquals("a".repeat(200), cleanPkg("a".repeat(200)))
    }

    @Test
    fun cleanUrlAcceptsHttpAndHttps() {
        assertEquals("https://example.com/a?b=1", cleanUrl(" https://example.com/a?b=1 "))
        assertEquals("http://10.0.0.1:8080/", cleanUrl("http://10.0.0.1:8080/"))
        assertEquals("HTTPS://EXAMPLE.COM/", cleanUrl("HTTPS://EXAMPLE.COM/"))
    }

    @Test
    fun cleanUrlRejectsOtherSchemes() {
        assertNull(cleanUrl("javascript:alert(1)"))
        assertNull(cleanUrl("intent://x#Intent;scheme=https;end"))
        assertNull(cleanUrl("file:///sdcard/a.html"))
        assertNull(cleanUrl("ftp://example.com/"))
        assertNull(cleanUrl("example.com"))
    }

    @Test
    fun cleanUrlRejectsWhitespaceAndControlChars() {
        assertNull(cleanUrl("https://example.com/a b"))
        assertEquals("https://example.com/", cleanUrl("https://example.com/\n"))
        assertNull(cleanUrl("https://example.com/\u0000x"))
        assertNull(cleanUrl("https://exa\tmple.com/"))
        assertNull(cleanUrl("https://example.com/\u00A0x"))
    }

    @Test
    fun cleanUrlEnforcesLengthAndHost() {
        assertNull(cleanUrl(null))
        assertNull(cleanUrl(""))
        assertNull(cleanUrl("https://"))
        assertEquals("https://example.com/" + "a".repeat(2028), cleanUrl("https://example.com/" + "a".repeat(2028)))
        assertNull(cleanUrl("https://example.com/" + "a".repeat(2029)))
    }
}
