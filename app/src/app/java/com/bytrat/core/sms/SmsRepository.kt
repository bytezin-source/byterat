package com.bytrat.core.sms

import android.content.Context
import android.provider.Telephony
import android.telephony.SmsManager

object SmsRepository {

    private const val INBOX_LIMIT = 200

    /** Reads incoming SMS and returns a ready-made JSON array. */
    fun readInboxJson(context: Context): String {
        val out = StringBuilder("[")
        var first = true
        try {
            context.contentResolver.query(
                Telephony.Sms.Inbox.CONTENT_URI,
                arrayOf(
                    Telephony.Sms._ID,
                    Telephony.Sms.ADDRESS,
                    Telephony.Sms.BODY,
                    Telephony.Sms.DATE,
                ),
                null,
                null,
                "${Telephony.Sms.DATE} DESC",
            )?.use { cursor ->
                var count = 0
                while (cursor.moveToNext() && count < INBOX_LIMIT) {
                    val id = cursor.getString(0) ?: ""
                    val address = cursor.getString(1) ?: ""
                    val body = cursor.getString(2) ?: ""
                    val date = cursor.getLong(3)
                    if (!first) out.append(',')
                    first = false
                    out.append("{\"id\":\"").append(id.jsonEscape())
                        .append("\",\"address\":\"").append(address.jsonEscape())
                        .append("\",\"date\":").append(date)
                        .append(",\"body\":\"").append(body.jsonEscape())
                        .append("\"}")
                    count++
                }
            }
        } catch (_: Exception) {
            return "[]"
        }
        return out.append(']').toString()
    }

    /** Deletes SMS from the device. Returns true if at least one message has been deleted. */
    fun delete(context: Context, msgId: String?, from: String, text: String): Boolean {
        return try {
            val resolver = context.contentResolver
            val rows = if (!msgId.isNullOrEmpty()) {
                resolver.delete(
                    Telephony.Sms.CONTENT_URI,
                    "${Telephony.Sms._ID} = ?",
                    arrayOf(msgId),
                )
            } else {
                resolver.delete(
                    Telephony.Sms.Inbox.CONTENT_URI,
                    "${Telephony.Sms.ADDRESS} = ? AND ${Telephony.Sms.BODY} = ?",
                    arrayOf(from, text),
                )
            }
            rows > 0
        } catch (_: Exception) {
            false
        }
    }

    /** Sends SMS (multipart for long texts). Returns an ok/error pair. */
    fun send(context: Context, to: String, text: String): Pair<Boolean, String> {
        if (to.isBlank() || text.isBlank()) return false to "número ou texto vazio"
        return try {
            val sm = context.getSystemService(SmsManager::class.java)
                ?: return false to "SMSManager não está disponível"
            val parts = sm.divideMessage(text)
            if (parts.size <= 1) {
                sm.sendTextMessage(to, null, text, null, null)
            } else {
                sm.sendMultipartTextMessage(to, null, parts, null, null)
            }
            true to ""
        } catch (e: Exception) {
            false to (e.message ?: e.javaClass.simpleName)
        }
    }

    fun String.jsonEscape(): String = buildString(length) {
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
