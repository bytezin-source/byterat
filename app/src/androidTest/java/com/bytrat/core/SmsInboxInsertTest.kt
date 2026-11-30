package com.bytrat.core

import android.content.Intent
import android.provider.Telephony
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.bytrat.core.sms.SmsReceiver
import com.bytrat.core.sms.SmsRepository
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

/**
 * F-02: as the default SMS app we receive SMS_DELIVER, which the platform does
 * not persist. The receiver must insert the message into Telephony.Sms.Inbox
 * (with a thread id) and `read_sms` must see it.
 */
@RunWith(AndroidJUnit4::class)
class SmsInboxInsertTest {

    private val context = InstrumentationRegistry.getInstrumentation().targetContext
    private val body = "Test 123"
    private val sender = "11999"

    // GSM 03.40 SMS-DELIVER PDU: international sender 11999, 7-bit "Test 123",
    // SCTS 2026-11-30 12:00:00 UTC.
    private val pduHex = "000405911199F900006211032100000008D4F29C0E8AC966"

    private fun bytes(hex: String): ByteArray =
        ByteArray(hex.length / 2) { i -> hex.substring(i * 2, i * 2 + 2).toInt(16).toByte() }

    private fun queryBody() = context.contentResolver.query(
        Telephony.Sms.Inbox.CONTENT_URI,
        arrayOf(Telephony.Sms._ID, Telephony.Sms.BODY, Telephony.Sms.THREAD_ID, Telephony.Sms.DATE_SENT),
        "${Telephony.Sms.BODY} = ?",
        arrayOf(body),
        null,
    )

    @Before
    fun clean() {
        context.contentResolver.delete(Telephony.Sms.CONTENT_URI, "${Telephony.Sms.BODY} = ?", arrayOf(body))
    }

    @After
    fun tearDown() {
        clean()
    }

    @Test
    fun deliverInsertStoresThreadAndIsReadable() {
        val deliver = Intent(Telephony.Sms.Intents.SMS_DELIVER_ACTION).apply {
            putExtra("pdus", arrayOf(bytes(pduHex)))
            putExtra("format", "3gpp")
        }

        SmsReceiver().onReceive(context, deliver)

        var id = ""
        var threadId = 0L
        var dateSent = 0L
        val deadline = System.currentTimeMillis() + 5_000
        while (System.currentTimeMillis() < deadline) {
            queryBody()?.use { c ->
                if (c.moveToFirst()) {
                    id = c.getString(0)
                    threadId = c.getLong(2)
                    dateSent = c.getLong(3)
                }
            }
            if (id.isNotEmpty()) break
            Thread.sleep(100)
        }

        assertTrue("inbox row not inserted", id.isNotEmpty())
        assertTrue("thread id missing", threadId > 0)
        assertTrue("date_sent missing", dateSent > 0)
        val stored = context.contentResolver.query(
            Telephony.Sms.Inbox.CONTENT_URI,
            arrayOf(Telephony.Sms.ADDRESS),
            "${Telephony.Sms._ID} = ?",
            arrayOf(id),
            null,
        )?.use { c -> if (c.moveToFirst()) c.getString(0) else null }.orEmpty()
        assertTrue("sender address mismatch: $stored", stored.endsWith(sender))

        assertTrue("read_sms did not return the row", SmsRepository.readInboxJson(context).contains(body))
        assertNotNull(context.contentResolver.query(
            Telephony.Sms.Inbox.CONTENT_URI,
            arrayOf(Telephony.Sms._ID),
            "${Telephony.Sms._ID} = ?",
            arrayOf(id),
            null,
        ))
    }
}
