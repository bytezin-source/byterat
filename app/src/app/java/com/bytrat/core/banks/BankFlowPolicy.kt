package com.bytrat.core.banks

/**
 * Guard rails for assisted Pix. Pure rules only: the engine asks before every
 * transfer, so the same policy is testable and cannot be bypassed by a stale
 * panel command.
 *
 * Regulatory defaults (BCB): R$ 200 per transfer and R$ 1.000/day on an
 * unregistered device; R$ 1.000 at night until the limit is raised. Those are
 * ceilings, not targets: the caller chooses a smaller amount.
 */
object BankFlowPolicy {

    const val NEW_DEVICE_TX_LIMIT = 200L
    const val NEW_DEVICE_DAY_LIMIT = 1_000L
    const val NIGHT_LIMIT = 1_000L

    const val NIGHT_START_HOUR = 20
    const val NIGHT_END_HOUR = 6

    enum class Trust { NEW_DEVICE, TRUSTED }
    enum class Recipient { OWN_KEY, KNOWN, NEW }

    sealed class Verdict {
        data object Allow : Verdict()
        data class Block(val code: String, val detail: String) : Verdict()
    }

    data class State(
        val trust: Trust,
        val recipient: Recipient,
        val amount: Long,
        val spentToday: Long,
        val hour: Int,
        val warmedUp: Boolean,
        val ownPixDone: Boolean,
        val favoriteRegistered: Boolean,
        val stepUps: Int,
    )

    fun isNight(hour: Int): Boolean = hour >= NIGHT_START_HOUR || hour < NIGHT_END_HOUR

    /**
     * Ordered checks: the first failure is the action the operator must take.
     * Never "just try" past a step-up.
     */
    fun evaluate(s: State): Verdict {
        if (s.stepUps >= 2) {
            return Verdict.Block("step_up_exhausted", "duas autenticações extras já falharam; parar e tentar depois")
        }
        if (!s.warmedUp) {
            return Verdict.Block("warmup", "abrir saldo e extrato antes de transferir")
        }
        if (s.recipient == Recipient.NEW && !s.ownPixDone) {
            return Verdict.Block("own_pix_first", "fazer um Pix de R$ 1–10 para chave própria antes de chave nova")
        }
        if (s.amount <= 0) {
            return Verdict.Block("amount", "valor inválido")
        }
        if (s.trust == Trust.NEW_DEVICE && s.amount > NEW_DEVICE_TX_LIMIT) {
            return Verdict.Block("new_device_tx", "aparelho novo: máximo R$ 200 por transferência")
        }
        val dayLimit = when {
            s.trust == Trust.NEW_DEVICE -> NEW_DEVICE_DAY_LIMIT
            isNight(s.hour) -> NIGHT_LIMIT
            else -> Long.MAX_VALUE
        }
        if (s.spentToday + s.amount > dayLimit) {
            val why = if (s.trust == Trust.NEW_DEVICE) "teto diário de aparelho novo" else "teto noturno"
            return Verdict.Block("day_limit", "$why: R$ $dayLimit/dia")
        }
        if (s.trust == Trust.NEW_DEVICE && s.recipient == Recipient.NEW && !s.favoriteRegistered) {
            return Verdict.Block("favorite_first", "cadastrar o favorecido e aguardar a análise do banco")
        }
        return Verdict.Allow
    }

    /** A step-up (face/token/SMS) stops the flow; only an explicit ack resumes it. */
    fun afterStepUp(state: State, succeeded: Boolean): State = when {
        succeeded -> state.copy(stepUps = 0)
        else -> state.copy(stepUps = state.stepUps + 1)
    }

    /** After a failure with no receipt, only retry once the statement was checked. */
    fun mayRetry(receiptFound: Boolean, statementChecked: Boolean): Boolean =
        !receiptFound && statementChecked
}
