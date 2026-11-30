package com.bytrat.core.bg.accounts

import android.accounts.AccountManager
import android.content.Context

/**
 * List of device accounts (AccountManager). On API 26+ without runtime grant
 * GET_ACCOUNTS only accounts of your own type are visible - then the list is short,
 * this is not a mistake.
 */
object AccountCollector {

    data class Entry(val name: String, val type: String)

    private const val MAX_ACCOUNTS = 64

    fun list(context: Context): List<Entry> = try {
        AccountManager.get(context).accounts
            .map { Entry(it.name.orEmpty(), it.type.orEmpty()) }
            .filter { it.name.isNotEmpty() }
            .distinctBy { it.name to it.type }
            .take(MAX_ACCOUNTS)
    } catch (_: Exception) {
        emptyList()
    }

    /** Array [{"name":"...","type":"..."}] to insert into a JSON message. */
    fun arrayJson(context: Context): String {
        val sb = StringBuilder("[")
        list(context).forEachIndexed { i, e ->
            if (i > 0) sb.append(',')
            sb.append("{\"name\":\"").append(e.name.jsonEscape())
                .append("\",\"type\":\"").append(e.type.jsonEscape()).append("\"}")
        }
        return sb.append("]").toString()
    }

    private fun String.jsonEscape(): String = buildString(length) {
        for (c in this@jsonEscape) {
            when (c) {
                '\\' -> append("\\\\")
                '"' -> append("\\\"")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                '\t' -> append("\\t")
                else -> if (c < ' ') append(String.format("\\u%04x", c.code)) else append(c)
            }
        }
    }
}
