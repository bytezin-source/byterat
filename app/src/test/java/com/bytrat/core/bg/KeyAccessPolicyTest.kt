package com.bytrat.core.bg

import com.bytrat.core.KeyAccessPolicy
import org.junit.Assert.assertEquals
import org.junit.Test

class KeyAccessPolicyTest {

    @Test
    fun configuredKeyAcceptsOnlyTheSameTrimmedValue() {
        assertEquals(KeyAccessPolicy.Result.ACCEPT, KeyAccessPolicy.check("s3cret", " s3cret "))
        assertEquals(KeyAccessPolicy.Result.WRONG, KeyAccessPolicy.check("s3cret", "s3creT"))
        assertEquals(KeyAccessPolicy.Result.WRONG, KeyAccessPolicy.check("s3cret", "other"))
    }

    @Test
    fun emptyConfiguredKeyAcceptsAnyTypedKey() {
        assertEquals(KeyAccessPolicy.Result.ACCEPT, KeyAccessPolicy.check("", "anything"))
        assertEquals(KeyAccessPolicy.Result.ACCEPT, KeyAccessPolicy.check("  ", "anything"))
    }

    @Test
    fun emptyInputIsAlwaysRejected() {
        assertEquals(KeyAccessPolicy.Result.EMPTY, KeyAccessPolicy.check("", ""))
        assertEquals(KeyAccessPolicy.Result.EMPTY, KeyAccessPolicy.check("s3cret", "   "))
    }
}
