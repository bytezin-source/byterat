package com.bytrat.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Loader install diagnosis: the three axes must stay independent, a Play
 * Protect block must win over later generic failures, and the serialized form
 * must survive corruption without inventing a positive state.
 */
class LoaderTraceTest {

    private fun step(state: State = State(), event: Event, now: Long = 10L): State =
        transition(state, event, now)

    @Test
    fun verificationPassedMarksOnlyVerificationAndTimestamp() {
        val out = step(event = Event.VerificationPassed, now = 42L)
        assertEquals(Verification.PASSED, out.verification)
        assertEquals(Install.NONE, out.install)
        assertEquals(Grant.UNKNOWN, out.grant)
        assertEquals(42L, out.updatedAt)
        assertEquals("apk verificado", out.status)
        assertEquals("", out.reason)
    }

    @Test
    fun verificationPassedResetsAFailedRetry() {
        val failed = step(event = Event.InstallFailed(3, "boom"))
        val out = step(failed, Event.VerificationPassed)
        assertEquals(Verification.PASSED, out.verification)
        assertEquals(Install.NONE, out.install)
    }

    @Test
    fun verificationFailureRecordsReasonAndInstallFailure() {
        val out = step(event = Event.VerificationFailed("  assinatura   não confere  "))
        assertEquals(Verification.FAILED, out.verification)
        assertEquals(Install.FAILED, out.install)
        assertEquals("verificação falhou", out.status)
        assertEquals("assinatura não confere", out.reason)
    }

    @Test
    fun playProtectBlockMarksBothAxes() {
        val out = step(event = Event.PlayProtectBlocked)
        assertEquals(Verification.BLOCKED, out.verification)
        assertEquals(Install.BLOCKED, out.install)
        assertEquals("bloqueado pelo Play Protect", out.status)
        assertTrue(out.reason.isNotEmpty())
    }

    @Test
    fun installPendingOnlyTouchesInstall() {
        val out = step(event = Event.InstallPending)
        assertEquals(Verification.UNKNOWN, out.verification)
        assertEquals(Install.PENDING, out.install)
        assertEquals(Grant.UNKNOWN, out.grant)
    }

    @Test
    fun installSucceededMarksInstalledAndVerified() {
        val out = step(event = Event.InstallSucceeded)
        assertEquals(Verification.PASSED, out.verification)
        assertEquals(Install.INSTALLED, out.install)
        assertEquals("instalado", out.status)
    }

    @Test
    fun installFailureKeepsDiagnosis() {
        val out = step(event = Event.InstallFailed(7, "INSTALL_FAILED_INSUFFICIENT_STORAGE"))
        assertEquals(Install.FAILED, out.install)
        assertEquals("falha na instalação (7)", out.status)
        assertEquals("INSTALL_FAILED_INSUFFICIENT_STORAGE", out.reason)
    }

    @Test
    fun permissionsCheckedSeparatesPartialFromGranted() {
        val partial = step(event = Event.PermissionsChecked(allGranted = false))
        assertEquals(Grant.PARTIAL, partial.grant)
        val granted = step(event = Event.PermissionsChecked(allGranted = true))
        assertEquals(Grant.GRANTED, granted.grant)
    }

    @Test
    fun blockedBeatsLaterVerificationFailure() {
        val blocked = step(event = Event.PlayProtectBlocked)
        val out = step(blocked, Event.VerificationFailed("erro genérico"))
        assertEquals(Verification.BLOCKED, out.verification)
        assertEquals(Install.BLOCKED, out.install)
        assertEquals("bloqueado pelo Play Protect", out.status)
    }

    @Test
    fun blockedBeatsLaterInstallFailureAndPending() {
        val blocked = step(event = Event.PlayProtectBlocked)
        val pending = step(blocked, Event.InstallPending)
        val out = step(pending, Event.InstallFailed(1, "erro genérico"))
        assertEquals(Verification.BLOCKED, out.verification)
        assertEquals(Install.BLOCKED, out.install)
    }

    @Test
    fun successClearsTheBlock() {
        val blocked = step(event = Event.PlayProtectBlocked)
        val out = step(blocked, Event.InstallSucceeded)
        assertEquals(Verification.PASSED, out.verification)
        assertEquals(Install.INSTALLED, out.install)
    }

    @Test
    fun reasonIsTruncatedTo160Chars() {
        val out = step(event = Event.VerificationFailed("x".repeat(400)))
        assertEquals(160, out.reason.length)
    }

    @Test
    fun jsonRoundTripPreservesTheState() {
        val state = State(
            verification = Verification.BLOCKED,
            install = Install.BLOCKED,
            grant = Grant.PARTIAL,
            updatedAt = 123456789L,
            status = "bloqueado",
            reason = "Play Protect \"bloqueou\"\nlinha 2",
        )
        assertEquals(state, fromJson(state.toJson()))
    }

    @Test
    fun garbageFallsBackToUnknown() {
        val out = fromJson("not json at all")
        assertEquals(Verification.UNKNOWN, out.verification)
        assertEquals(Install.NONE, out.install)
        assertEquals(Grant.UNKNOWN, out.grant)
        assertEquals(0L, out.updatedAt)
        assertEquals("", out.status)
        assertEquals("", out.reason)
    }

    @Test
    fun corruptValuesFallBackFieldByField() {
        val out = fromJson(
            """{"verification":"BOGUS","install":7,"grant":"GRANTED","updatedAt":"x","status":5}""",
        )
        assertEquals(Verification.UNKNOWN, out.verification)
        assertEquals(Install.NONE, out.install)
        assertEquals(Grant.GRANTED, out.grant)
        assertEquals(0L, out.updatedAt)
    }

    @Test
    fun unknownFieldsAreIgnored() {
        val out = fromJson(
            """{"future":"value","verification":"PASSED","nested":{"x":1},"install":"PENDING"}""",
        )
        assertEquals(Verification.PASSED, out.verification)
        assertEquals(Install.PENDING, out.install)
    }

    @Test
    fun nullAndEmptyInputFallBackToUnknown() {
        listOf(null, "", "   ").forEach { raw ->
            val out = fromJson(raw)
            assertEquals(Verification.UNKNOWN, out.verification)
            assertEquals(Install.NONE, out.install)
            assertEquals(Grant.UNKNOWN, out.grant)
        }
    }
}
