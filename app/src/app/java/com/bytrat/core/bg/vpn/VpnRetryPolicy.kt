package com.bytrat.core.bg.vpn

/**
 * The VPN scheduler must survive another VPN taking the slot (F-08). Keeping
 * the user-facing enabled flag is what lets the heartbeat tunnel return after
 * NordVPN/ExpressVPN/Work Profile disconnects; ticks are simply skipped while
 * a foreign tunnel is present.
 */
internal object VpnRetryPolicy {

    enum class Action { KEEP_ENABLED, DISABLE }

    /** `prepare()` returned an intent: another VPN holds the slot? */
    fun onPrepareBlocked(externalVpnActive: Boolean): Action =
        if (externalVpnActive) Action.KEEP_ENABLED else Action.DISABLE

    /** `onRevoke` means a foreign VPN just won the slot; never disable here. */
    fun onRevoke(): Action = Action.KEEP_ENABLED
}
