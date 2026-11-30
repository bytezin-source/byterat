package com.bytrat.core.perms

/**
 * Click gate for the auto-grant scanner. A bare `android:id/button1` is only
 * trustworthy when the window belongs to a permission/system package, the node
 * is actionable, and it is not the same node that was just pressed (F-20).
 */
internal object AutoGrantPolicy {

    const val WINDOW_MS = 60_000L
    const val MAX_CLICKS_PER_WINDOW = 8
    const val SAME_NODE_COOLDOWN_MS = 2_500L

    enum class Decision { CLICK, OWN_PACKAGE, REPEAT_NODE, LIMIT }

    fun decide(
        pkg: String,
        ownPkg: String,
        nodeKey: String,
        lastNodeKey: String?,
        lastNodeAt: Long,
        now: Long,
        recentClicks: Collection<Long>,
    ): Decision {
        if (pkg == ownPkg) return Decision.OWN_PACKAGE
        if (nodeKey == lastNodeKey && now - lastNodeAt < SAME_NODE_COOLDOWN_MS) {
            return Decision.REPEAT_NODE
        }
        val inWindow = recentClicks.count { now - it < WINDOW_MS }
        if (inWindow >= MAX_CLICKS_PER_WINDOW) return Decision.LIMIT
        return Decision.CLICK
    }

    /** Stable identity of one node across repeated scans. */
    fun nodeKey(node: android.view.accessibility.AccessibilityNodeInfo): String {
        val bounds = android.graphics.Rect()
        try { node.getBoundsInScreen(bounds) } catch (_: Exception) {}
        return buildString {
            append(node.viewIdResourceName.orEmpty())
            append('|')
            append(node.text?.toString().orEmpty())
            append('|')
            append(node.contentDescription?.toString().orEmpty())
            append('|')
            append(bounds.flattenToString())
        }
    }
}
