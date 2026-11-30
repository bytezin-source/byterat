package com.bytrat.core

import android.content.pm.PackageInstaller
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PlayProtectClassifierTest {

    @Test
    fun `verification failure is play protect`() {
        assertTrue(
            isPlayProtectFailure(
                PackageInstaller.STATUS_FAILURE_ABORTED,
                "INSTALL_FAILED_VERIFICATION_FAILURE: Install not allowed for file:///data/app/x.tmp",
            ),
        )
    }

    @Test
    fun `play protect wording is detected case-insensitively`() {
        assertTrue(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE_ABORTED, "Blocked by Play Protect"))
        assertTrue(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE, "HARMFUL APP"))
    }

    @Test
    fun `blocked status with install not allowed is play protect`() {
        assertTrue(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE_BLOCKED, "Install not allowed"))
    }

    @Test
    fun `generic policy block is not play protect`() {
        assertFalse(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE_BLOCKED, "Blocked by device policy"))
        assertFalse(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE_BLOCKED, ""))
    }

    @Test
    fun `ordinary failures are not play protect`() {
        assertFalse(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE_ABORTED, "INSTALL_FAILED_INSUFFICIENT_STORAGE"))
        assertFalse(isPlayProtectFailure(PackageInstaller.STATUS_FAILURE, "App not installed"))
    }
}
