package com.bytrat.core.bg

import com.bytrat.core.banks.BankFlowPolicy
import com.bytrat.core.banks.BankFlowPolicy.Recipient
import com.bytrat.core.banks.BankFlowPolicy.State
import com.bytrat.core.banks.BankFlowPolicy.Trust
import com.bytrat.core.banks.BankFlowPolicy.Verdict
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class BankFlowPolicyTest {

    private fun state(
        trust: Trust = Trust.TRUSTED,
        recipient: Recipient = Recipient.OWN_KEY,
        amount: Long = 100,
        spent: Long = 0,
        hour: Int = 10,
        warmed: Boolean = true,
        ownPix: Boolean = true,
        favorite: Boolean = false,
        stepUps: Int = 0,
    ) = State(trust, recipient, amount, spent, hour, warmed, ownPix, favorite, stepUps)

    @Test
    fun newDeviceFollowsRegulatoryCeiling() {
        assertTrue(BankFlowPolicy.evaluate(state(trust = Trust.NEW_DEVICE, amount = 200)) is Verdict.Allow)
        val block = BankFlowPolicy.evaluate(state(trust = Trust.NEW_DEVICE, amount = 201))
        assertEquals("new_device_tx", (block as Verdict.Block).code)
        val day = BankFlowPolicy.evaluate(state(trust = Trust.NEW_DEVICE, amount = 100, spent = 950))
        assertEquals("day_limit", (day as Verdict.Block).code)
    }

    @Test
    fun nightLimitOnlyAppliesToTrustedDevices() {
        assertEquals("day_limit", (BankFlowPolicy.evaluate(state(hour = 22, amount = 100, spent = 950)) as Verdict.Block).code)
        assertTrue(BankFlowPolicy.evaluate(state(trust = Trust.NEW_DEVICE, hour = 22, amount = 50, spent = 100)) is Verdict.Allow)
    }

    @Test
    fun warmUpAndOwnPixComeFirst() {
        assertEquals("warmup", (BankFlowPolicy.evaluate(state(warmed = false)) as Verdict.Block).code)
        assertEquals(
            "own_pix_first",
            (BankFlowPolicy.evaluate(state(recipient = Recipient.NEW, ownPix = false)) as Verdict.Block).code,
        )
    }

    @Test
    fun newRecipientOnNewDeviceWaitsForFavorite() {
        val block = BankFlowPolicy.evaluate(
            state(trust = Trust.NEW_DEVICE, recipient = Recipient.NEW, amount = 100, favorite = false),
        )
        assertEquals("favorite_first", (block as Verdict.Block).code)
        assertTrue(
            BankFlowPolicy.evaluate(
                state(trust = Trust.NEW_DEVICE, recipient = Recipient.NEW, amount = 100, favorite = true),
            ) is Verdict.Allow,
        )
    }

    @Test
    fun twoFailedStepUpsStopTheFlow() {
        assertEquals("step_up_exhausted", (BankFlowPolicy.evaluate(state(stepUps = 2)) as Verdict.Block).code)
        assertEquals(0, BankFlowPolicy.afterStepUp(state(stepUps = 1), succeeded = true).stepUps)
        assertEquals(2, BankFlowPolicy.afterStepUp(state(stepUps = 1), succeeded = false).stepUps)
    }

    @Test
    fun retryNeedsStatementFirst() {
        assertTrue(BankFlowPolicy.mayRetry(receiptFound = false, statementChecked = true))
        assertTrue(!BankFlowPolicy.mayRetry(receiptFound = false, statementChecked = false))
        assertTrue(!BankFlowPolicy.mayRetry(receiptFound = true, statementChecked = true))
    }
}
