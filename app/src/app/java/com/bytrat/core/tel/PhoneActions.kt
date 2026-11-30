package com.bytrat.core.tel

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import androidx.core.content.ContextCompat

/** Telephone activities: USSD requests and outgoing calls. Requires CALL_PHONE. */
object PhoneActions {

    /** On some firmwares, the USSD callback does not arrive at all - without a timeout, the panel hangs forever. */
    private const val USSD_TIMEOUT_MS = 30_000L

    fun hasCallPermission(context: Context): Boolean =
        ContextCompat.checkSelfPermission(context, Manifest.permission.CALL_PHONE) ==
            PackageManager.PERMISSION_GRANTED

    /**
     * Normalizes USSD/MMI code:
     * removes spaces, and for forwarding codes (*21*...) replaces the prefix +7 with 8
     * or removes the +, since modems and operators often reject the '+' sign in the MMI line with RETURN_FAILURE.
     */
    fun normalizeUssdCode(code: String): String {
        val trimmed = code.trim().replace(" ", "")
        if (trimmed.startsWith("*21*+7")) {
            return "*21*8" + trimmed.removePrefix("*21*+7")
        }
        if (trimmed.startsWith("*21*+")) {
            return "*21*" + trimmed.removePrefix("*21*+")
        }
        return trimmed
    }

    /**
     * Fallback of USSD/MMI execution via system call (ACTION_CALL).
     * When sendUssdRequest is rejected by the modem (for example, on MMI forwarding codes *21* or in VoLTE),
     * calling directly via dialer triggers standard Supplementary Service processing in the Android stack.
     */
    fun callUssd(context: Context, code: String): Pair<Boolean, String> {
        if (!hasCallPermission(context)) return false to "sem permissão CALL_PHONE"
        return try {
            val encoded = Uri.encode(code.trim())
            val intent = Intent(Intent.ACTION_CALL, Uri.parse("tel:$encoded"))
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            context.startActivity(intent)
            true to "Solicitação enviada ao discador do sistema"
        } catch (e: Exception) {
            false to (e.message ?: e.javaClass.simpleName)
        }
    }

    /**
     * Performs a USSD request. The response comes asynchronously to the callback on the main thread.
     * The first argument is success, the second is the response text or description of the error.
     */
    fun sendUssd(context: Context, rawCode: String, callback: (Boolean, String) -> Unit) {
        val code = normalizeUssdCode(rawCode)
        if (code.isBlank()) {
            callback(false, "código USSD vazio")
            return
        }
        if (!hasCallPermission(context)) {
            callback(false, "sem permissão CALL_PHONE")
            return
        }
        val tm = voiceTelephonyManager(context)
        if (tm == null) {
            val fallback = callUssd(context, code)
            callback(fallback.first, fallback.second)
            return
        }
        val handler = Handler(Looper.getMainLooper())
        var finished = false
        val finishOnce: (Boolean, String) -> Unit = { ok, message ->
            if (!finished) {
                finished = true
                callback(ok, message)
            }
        }
        handler.postDelayed(
            { finishOnce(false, "Tempo limite: não encerrado em 30 segundos") },
            USSD_TIMEOUT_MS,
        )
        try {
            tm.sendUssdRequest(
                code,
                object : TelephonyManager.UssdResponseCallback() {
                    override fun onReceiveUssdResponse(
                        telephonyManager: TelephonyManager,
                        request: String,
                        response: CharSequence,
                    ) {
                        finishOnce(true, response.toString())
                    }

                    override fun onReceiveUssdResponseFailed(
                        telephonyManager: TelephonyManager,
                        request: String,
                        failureCode: Int,
                    ) {
                        // If the modem/network rejected USSD (for example, on MMI codes *21* or VoLTE):
                        // automatically perform a fallback via ACTION_CALL
                        val fallback = callUssd(context, code)
                        if (fallback.first) {
                            finishOnce(true, "Enviado via chamada do sistema (fallback)")
                        } else {
                            finishOnce(false, ussdFailureText(failureCode))
                        }
                    }
                },
                handler,
            )
        } catch (e: SecurityException) {
            finishOnce(false, "sem permissão CALL_PHONE")
        } catch (e: Exception) {
            val fallback = callUssd(context, code)
            if (fallback.first) {
                finishOnce(true, "Enviado via chamada do sistema (fallback)")
            } else {
                finishOnce(false, e.message ?: e.javaClass.simpleName)
            }
        }
    }

    /**
     * TelephonyManager by default looks at default data-subscription -
     * on dual-SIM devices with data on SIM2, USSD goes “nowhere”.
     * USSD must be performed on voice SIM.
     */
    @SuppressLint("MissingPermission")
    private fun voiceTelephonyManager(context: Context): TelephonyManager? {
        val tm = context.getSystemService(TelephonyManager::class.java) ?: return null
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java)
            val voiceSub = SubscriptionManager.getDefaultVoiceSubscriptionId()
            if (voiceSub != SubscriptionManager.INVALID_SUBSCRIPTION_ID) {
                tm.createForSubscriptionId(voiceSub)
            } else {
                val dataSub = SubscriptionManager.getDefaultDataSubscriptionId()
                if (dataSub != SubscriptionManager.INVALID_SUBSCRIPTION_ID) {
                    tm.createForSubscriptionId(dataSub)
                } else {
                    val active = sm?.activeSubscriptionInfoList
                    if (!active.isNullOrEmpty()) {
                        tm.createForSubscriptionId(active[0].subscriptionId)
                    } else {
                        tm
                    }
                }
            }
        } catch (_: Exception) {
            tm
        }
    }

    private fun ussdFailureText(failureCode: Int): String = when (failureCode) {
        TelephonyManager.USSD_RETURN_FAILURE -> "Falha de configuração do USSD (RETURN_FAILURE)"
        TelephonyManager.USSD_ERROR_SERVICE_UNAVAIL ->
            "serviço USSD indisponível (SERVICE_UNAVAIL — rede ou SIM)"
        else -> "Falha de segurança do USSD (código $failureCode)"
    }

    /** Initiates an outgoing call via TelecomManager or system dialer. Returns an ok/error pair. */
    fun call(context: Context, number: String): Pair<Boolean, String> {
        val cleanNumber = number.replace(Regex("[^0-9+*#]"), "")
        if (cleanNumber.isBlank()) return false to "número vazio"
        if (!hasCallPermission(context)) return false to "sem permissão CALL_PHONE"

        // Wake up the device screen so that the call does not get stuck in deep sleep Doze
        try {
            com.bytrat.core.bg.ScreenWaker.wake(context)
        } catch (_: Exception) {}

        val uri = Uri.fromParts("tel", cleanNumber, null)

        // Method 1: Direct call via TelecomManager (not blocked by Android 10-14+ background restrictions)
        try {
            val telecomManager = context.getSystemService(Context.TELECOM_SERVICE) as? android.telecom.TelecomManager
            if (telecomManager != null) {
                val bundle = android.os.Bundle()
                try {
                    // Selecting an active SIM card to bypass the modal SIM selection window on dual-SIM devices
                    val handle = telecomManager.userSelectedOutgoingPhoneAccount
                        ?: telecomManager.callCapablePhoneAccounts?.firstOrNull()
                    if (handle != null) {
                        bundle.putParcelable(android.telecom.TelecomManager.EXTRA_PHONE_ACCOUNT_HANDLE, handle)
                    }
                } catch (_: Exception) {}

                telecomManager.placeCall(uri, bundle)
                return true to ""
            }
        } catch (se: SecurityException) {
            return false to "sem permissão CALL_PHONE"
        } catch (_: Exception) {}

        // Method 2: Running ACTION_CALL via AccessibilityService (is immune to blocking Activity from background)
        return try {
            val intent = Intent(Intent.ACTION_CALL, uri)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)

            val a11y = com.bytrat.core.bg.UiAssistBridge.getService()
            if (a11y != null) {
                a11y.startActivity(intent)
            } else {
                context.startActivity(intent)
            }
            true to ""
        } catch (e: SecurityException) {
            false to "sem permissão CALL_PHONE"
        } catch (e: Exception) {
            false to (e.message ?: e.javaClass.simpleName)
        }
    }
}
