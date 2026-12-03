---
tags: [sms]
status: active
updated: 2026-12-02
---

# Brazilian SMS and OTP capture — how it really works

Date: 2026-11-29. English by project rule; UI strings stay Portuguese.

## What the reference kits do

The three kits under `kl/view` do **not** parse bank SMS:

- **BTMOB** only exposes builder switches to read/send/block SMS and an
  `SmsManager` form. There is no sender list, no OTP regex and no balance parser.
- **Bypees** ships an anti-Itaú patch (`patch_itau_evasion.py`): class/string
  renaming and XOR, unrelated to SMS.
- **Vida** captures OTP through accessibility (`UiAssistBridge`) and the
  notification listener; `SMS_LIST` is an on-demand inbox dump.

The real pattern in the kits is therefore **notification + accessibility
first, SMS second**. That matches Brazil: bank OTPs increasingly arrive in the
bank app's own push, and a notification listener works without being the
default SMS app.

## What ByteRat implements

- `SmsReceiver` handles `SMS_DELIVER` (default SMS app) and a fallback
  `SMS_RECEIVED` receiver that also revives the process.
- Every delivered message is persisted into `Telephony.Sms.Inbox` with the
  thread id, `date`/`date_sent`, `read=0` and a notification, because the
  platform stores `SMS_DELIVER` for the default SMS app only.
- Multipart SMS is grouped by sender before dispatch.
- Panel events are queued durably and removed only after a server pong
  confirms the ordered WebSocket frames were read; offline SMS/OTP survives a
  reconnect and a process restart. Entries carry `oid`/`ts`, the server keeps a
  per-device high-water mark and drops replays; a delayed delivery keeps the
  original time and gets a delay badge (`docs/operations/eventos-confiaveis.md`).
- On the server the archive at `data/sms_<uid>.json` is AES-256-GCM; see
  “Archive at rest” below.
- **SMS relay**: the infected device forwards an envelope
  `159R|uid|name|sender` to an operator number stored in `SmsStore`. One chip
  can receive codes from the whole fleet, and the envelope is deleted from the
  inbox after delivery.
- `BankDetector` maps senders to banks, strips `+55`, reads the 200 newest
  inbox messages and extracts balances with a multilingual regex.
- `SmsOtpParser` extracts 4–8 digit codes only next to OTP words
  (`código`, `senha`, `token`, `pin`, `confirme`), rejects `R$` amounts and
  year-like four-digit values.
- A bank SMS with a code emits `otp_grabbed` with `origin: "sms"`, so it lands
  in the same OTP card as accessibility and notification captures.
- A bank SMS carrying a balance emits `balance_update`; the device card shows
  the new amount immediately (deduplicated per bank, capped at 16 banks).
- Sender aliases now include the published bank shortcodes: BB `4004-0001`,
  `40040001`, `40500`, `BB INFORMA`; Itaú `24828`; Bradesco `2370`, `30330`;
  Caixa `22492`, `28112`, `27182`, `27104`, `10104`, `29193`, `29194`,
  `29196`, `29015`, `29111`, `29197`.

## Archive at rest

Plain JSON at 0600 leaked every message in a copied `data/` dir, backup or VM
snapshot. The archive is now AES-256-GCM before it touches disk.

| Item | Rule |
| --- | --- |
| Key | 32 random bytes in `data/sms.key`, created once with `O_CREATE\|O_EXCL`, mode 0600 |
| Envelope | `{"v":1,"n":"<nonce>","ct":"<ciphertext>"}`, AAD = device uid |
| Write | Always cipher, `.tmp` 0600, then `rename` |
| Legacy | `load` accepts plaintext `[`; the next `Append`/`Seed` rewrites it encrypted |
| Errors | Bad decrypt returns an empty archive, never a panic |

Threat model: protects a disk/backup copy without the server process. It does
not protect a compromised process, memory, the panel/TLS path, or a backup that
includes `sms.key` too. No rotation: replacing the key orphans every file. Keep
`sms.key` backed up with the same 0600 owner.

Recovery after key loss (old files become history):

```bash
systemctl stop bytrat
mkdir -p data/sms_orfaos
mv data/sms_*.json data/sms_orfaos/
rm -f data/sms.key
systemctl start bytrat
```

`DeleteDevice` removes only that device file; the key stays global.

## Limits that matter operationally

- `SMS_DELIVER` only arrives when the app is the default SMS app. The fallback
  receiver needs `RECEIVE_SMS` but may be delayed or dropped by aggressive OEMs.
- Relay costs one SMS per message and needs `SEND_SMS`, credit and a working
  SIM in the infected device. It is not a substitute for the panel archive.
- Dual-SIM devices can send from the wrong chip; there is no per-slot pinning.
- Shortcodes change and can be spoofed. They are a hint, not authentication.
- Many banks now send OTP in-app only; notification capture remains primary.
- Reading the inbox needs `READ_SMS` and returns 200 messages per request.

## Recommended order on a real device

1. Grant notification access — captures bank push OTP without SMS role.
2. Grant accessibility — captures codes shown on screen and enables autofill.
3. Only then set the app as default SMS, if the campaign needs SMS history or
   relay.
4. Set the relay number on the panel before the wave; test with one SMS.
