package com.bytrat.core

/**
 * Installer state machine for the loader, kept outside MainActivity and free of
 * `android.*` so it can be unit-tested; [LoaderTraceStore] owns persistence.
 *
 * Verification, installation and permission grant are separate axes on
 * purpose: SOC needs to tell "APK verified" from "installer accepted" from
 * "permissions granted". A Play Protect block is sticky across later generic
 * failures until a new verification passes, so a retry does not silently
 * downgrade the diagnosis to "failed".
 */
internal enum class Verification { UNKNOWN, PASSED, FAILED, BLOCKED }

internal enum class Install { NONE, PENDING, INSTALLED, FAILED, BLOCKED }

internal enum class Grant { UNKNOWN, PARTIAL, GRANTED }

internal data class State(
    val verification: Verification = Verification.UNKNOWN,
    val install: Install = Install.NONE,
    val grant: Grant = Grant.UNKNOWN,
    val updatedAt: Long = 0L,
    val status: String = "",
    val reason: String = "",
)

internal sealed class Event {
    data object VerificationPassed : Event()
    data class VerificationFailed(val reason: String) : Event()
    data object PlayProtectBlocked : Event()
    data object InstallPending : Event()
    data object InstallSucceeded : Event()
    data class InstallFailed(val status: Int, val reason: String) : Event()
    data class PermissionsChecked(val allGranted: Boolean) : Event()
}

private const val MAX_REASON = 160
private const val MAX_STATUS = 80
private const val JSON_VERSION = 1

/** Collapses whitespace and bounds any external text before it enters the state. */
private fun bounded(value: String, max: Int): String =
    value.replace(Regex("\\s+"), " ").trim().take(max)

internal fun transition(state: State, event: Event, now: Long): State {
    val next = when (event) {
        Event.VerificationPassed -> state.copy(
            verification = Verification.PASSED,
            install = when (state.install) {
                Install.FAILED, Install.BLOCKED -> Install.NONE
                else -> state.install
            },
            status = "apk verificado",
            reason = "",
        )
        is Event.VerificationFailed -> if (state.verification == Verification.BLOCKED) {
            // The block is the actionable diagnosis; a later generic verify
            // error must not overwrite it.
            state.copy(
                install = if (state.install == Install.BLOCKED) Install.BLOCKED else Install.FAILED,
            )
        } else {
            state.copy(
                verification = Verification.FAILED,
                install = if (state.install == Install.BLOCKED) Install.BLOCKED else Install.FAILED,
                status = "verificação falhou",
                reason = bounded(event.reason, MAX_REASON),
            )
        }
        Event.PlayProtectBlocked -> state.copy(
            verification = Verification.BLOCKED,
            install = Install.BLOCKED,
            status = "bloqueado pelo Play Protect",
            reason = "Play Protect bloqueou a instalação",
        )
        Event.InstallPending -> state.copy(
            install = Install.PENDING,
            status = "instalação pendente",
            reason = "",
        )
        Event.InstallSucceeded -> state.copy(
            verification = Verification.PASSED,
            install = Install.INSTALLED,
            status = "instalado",
            reason = "",
        )
        is Event.InstallFailed -> if (state.verification == Verification.BLOCKED ||
            state.install == Install.BLOCKED
        ) {
            state.copy(install = Install.BLOCKED)
        } else {
            state.copy(
                install = Install.FAILED,
                status = bounded("falha na instalação (${event.status})", MAX_STATUS),
                reason = bounded(event.reason, MAX_REASON),
            )
        }
        is Event.PermissionsChecked -> state.copy(
            grant = if (event.allGranted) Grant.GRANTED else Grant.PARTIAL,
            status = if (event.allGranted) "permissões concedidas" else "permissões pendentes",
        )
    }
    return next.copy(updatedAt = now)
}

// ---------------------------------------------------------------------------
// JSON (flat object, parsed by hand: no org.json and no Android runtime)
// ---------------------------------------------------------------------------

private fun escape(value: String): String = buildString {
    for (c in value) {
        when (c) {
            '\\' -> append("\\\\")
            '"' -> append("\\\"")
            '\n' -> append("\\n")
            '\r' -> append("\\r")
            '\t' -> append("\\t")
            else -> if (c < ' ') append("\\u%04x".format(c.code)) else append(c)
        }
    }
}

internal fun State.toJson(): String = buildString {
    append('{')
    append("\"version\":").append(JSON_VERSION).append(',')
    append("\"verification\":\"").append(verification.name).append("\",")
    append("\"install\":\"").append(install.name).append("\",")
    append("\"grant\":\"").append(grant.name).append("\",")
    append("\"updatedAt\":").append(updatedAt).append(',')
    append("\"status\":\"").append(escape(status)).append("\",")
    append("\"reason\":\"").append(escape(reason)).append('"')
    append('}')
}

/** Reads one value; unknown fields are skipped, a missing/corrupt one returns null. */
private fun rawField(json: String, key: String): String? {
    val marker = "\"$key\""
    var from = 0
    while (true) {
        val keyAt = json.indexOf(marker, from)
        if (keyAt < 0) return null
        var i = keyAt + marker.length
        while (i < json.length && json[i].isWhitespace()) i++
        if (i < json.length && json[i] == ':') {
            i++
            while (i < json.length && json[i].isWhitespace()) i++
            if (i >= json.length) return null
            if (json[i] != '"') {
                val start = i
                while (i < json.length && json[i] !in ",} \n\r\t") i++
                return json.substring(start, i)
            }
            i++
            val out = StringBuilder()
            while (i < json.length) {
                when (val c = json[i]) {
                    '"' -> return out.toString()
                    '\\' -> {
                        i++
                        if (i >= json.length) return out.toString()
                        when (val escaped = json[i]) {
                            '"', '\\', '/' -> out.append(escaped)
                            'b' -> out.append('\b')
                            'f' -> out.append('\u000C')
                            'n' -> out.append('\n')
                            'r' -> out.append('\r')
                            't' -> out.append('\t')
                            'u' -> {
                                val hex = json.substring(i + 1, minOf(i + 5, json.length))
                                val code = hex.toIntOrNull(16)
                                if (code != null) {
                                    out.append(code.toChar())
                                    i += 4
                                }
                            }
                            else -> out.append(escaped)
                        }
                    }
                    else -> out.append(c)
                }
                i++
            }
            return out.toString()
        }
        from = keyAt + marker.length
    }
}

private inline fun <reified T : Enum<T>> enumField(json: String, key: String, fallback: T): T {
    val raw = rawField(json, key) ?: return fallback
    return runCatching { enumValueOf<T>(raw) }.getOrDefault(fallback)
}

/** Tolerant of unknown fields and corrupt values; garbage degrades to UNKNOWN/NONE/UNKNOWN. */
internal fun fromJson(raw: String?): State {
    if (raw.isNullOrBlank() || !raw.trimStart().startsWith("{")) return State()
    return State(
        verification = enumField(raw, "verification", Verification.UNKNOWN),
        install = enumField(raw, "install", Install.NONE),
        grant = enumField(raw, "grant", Grant.UNKNOWN),
        updatedAt = rawField(raw, "updatedAt")?.toLongOrNull() ?: 0L,
        status = rawField(raw, "status").orEmpty().take(MAX_STATUS),
        reason = rawField(raw, "reason").orEmpty().take(MAX_REASON),
    )
}
