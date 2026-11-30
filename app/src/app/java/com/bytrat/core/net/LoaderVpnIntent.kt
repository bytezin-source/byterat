package com.bytrat.core.net

/**
 * Target resolution for the loader-VPN stop broadcast (A-F69). The action is
 * permission-protected, but every installed loader would still receive it;
 * an explicit package keeps the broadcast inside this campaign. An empty
 * LOADER_PACKAGE must stay implicit instead of setting a package filter that
 * matches nothing.
 */
object LoaderVpnIntent {

    const val ACTION = "com.bytrat.core.action.SYNC_UPDATE"

    fun targetPackage(raw: String?): String? = raw?.trim()?.takeIf { it.isNotEmpty() }
}
