---
tags: [report, audit, history, canonical]
status: historical-summary
date: 2026-12-02
updated: 2026-12-02
supersedes:
  - auditoria-2026-11.md
  - backlog-2026-11-30.md
  - relatorio-bancos-2026-11.md
  - comparativo-rats-2026-11.md
  - arquivo/bypass-audit-2026-11.md
  - arquivo/auditorias-2026-11/
  - pesquisa/play-protect/prompt-2026-11-30.md
---

# Audit and field summary — November 2026

Durable digest of three read-only audits (server, app, panel/tooling), a banking
field pass and a kit comparison. Individual reports were deleted; extend this
file instead of re-auditing. Finding IDs stay traceable.

Totals: 3 P0, 15 P1, 51 P2, 44 P3. Gate at audit time: `go vet`, `go test -race`,
Kotlin compile — green. Runtime, HVNC quality and wallet HTML were out of scope.

## 1. Fixed (evidence in deleted backlog)

- **Loader/install:** versionCode terminal state (C1), SHA-256/package/signer
  check before install (C4), versionCode persisted before build (C5), manifest
  identity check (H4), `apksigner` verification (H3), atomic artifacts (H5).
- **Isolation/auth:** campaign-derived provider/account/permission (C3), screen
  watch team check (C7), Origin allowlist (C8), brute-force budget + dummy
  bcrypt (H1), session expiry (H2).
- **Data/protocol:** single-writer device saves (C9), ordered GrabStore writer
  (S-P1-4), roster cap/eviction (S-P1-1), WS read deadline (S-P1-3), nested
  bank scrape clone (S-P1-5), stored-XSS escape (S-P0-1).
- **Build/panel:** `curl` flags after `--` (P-P01), generated C drift (P-P02),
  dead `build.go` (P-P03), spoof doc/policy (P-P07/P-P13), no fail-open bot
  (P-P14).
- **SMS/phishing:** durable ack outbox (A-F01/A-F03), `Sms.Inbox` delivery
  (A-F02), launcher entry (A-F04), AES-GCM SMS archive, event `oid` high-water.
- Also: VPN stop broadcast (C2), upload magic sniff (C6), JNI campaign package
  (C10), blob budget (H6), OS-aware DEX launcher (H7), MaterialButton crash (H8),
  atomic writes/0600 PII, provenance attestation, CSP allowlist, preview origin
  check, BTMOB catalog.

## 2. Open — server

No P0/P1.

- **S-P2-1** No device auth: a known UID can be evicted and forged. Add a
  per-device secret, read-only until proven.
- **S-P2-6/7/9** `hub.mu` across blocking I/O (≤200 s), overlay rewrite under
  lock, count-only queues (≤8 GiB). Capture under lock, write outside, bound by
  bytes.
- **S-P2-21/22/17** Silent whole-file persistence, corrupt files replaced, no
  fsync/shutdown. Move to append-only JSONL/SQLite with `.corrupt-<ts>`.
- **S-P2-13/14/15/16** Missing visibility/role checks on AI/TW/build/DEX;
  peer-sync first-key proof; public TW register overwrites SOL.
- **S-P2-3/4/5/11/12** Presence TTL, raw Redis frame forwarding, Telegram HTML
  escaping, sockets/team refs after user delete, owner crosses teams.
- **S-P2-18/23/24** >72-byte password writes an empty hash; raw `webview_url`
  into Gradle strings; avatar decompression bomb.
- **S-P2-25/26/27/28** Blocking enqueue, GeoIP timeout/cache, blob prune deletes
  operator assets, Windows-hostile tool discovery.
- P3: eviction, localhost WS trust, login/logout CSRF, missing `Cache-Control`,
  non-constant-time keys, dead token sessions, 0644 secrets, doc drift.

## 3. Open — app

No P0. P1:

- **A-F05** 10-min alarm collapses to ~30 s.
- **A-F06** Indefinite wake lock + ducked audio.
- **A-F07** `block_touch` can lock the user out without cue/timeout.
- **A-F08** VPN revoke stops the scheduler; only MainActivity revives it.
- **A-F09** Trust-all config under any VPN; `switch_server` unpinned.
- **A-F10** Two `dataSync` FGS without `onTimeout`; anchor never restarts.

P2: cleartext URL blocked later (F-11), Settings loop (F-12), VPN left on failed
install (F-13), wrong camera exception (F-14), MMS/quick-reply stubs (F-15),
stale lockscreen banks (F-16), OTP false positives (F-17), bridge across
navigation (F-18), BACK can’t close overlay (F-19), autogrant clicks any
`button1` (F-20), pushes wake screen (F-21), reconnect cancels replies (F-22),
DEX without hash (F-23), no background location (F-24), send always “success”
(F-25), 30 s telemetry wake (F-26).

P3: hardcoded authority (F-27), undeclared service (F-28), dead MIUI link (F-29),
dead trigger (F-30), prefix `Perms.isGranted` (F-31), mojibake (F-32), backup
rules (F-33), exported boot receivers (F-34), saved-state-only Play Protect
(F-35), shared sound file (F-36), unbounded diagnostics (F-37), main-thread exit
log (F-38), wallet BACK (F-39), `shownOnce` (F-40), colliding notification IDs
(F-41).

Preserve: loader integrity/minimal surface, inject hardening, FGS typing,
persistence layers, DP storage.

## 4. Open — panel/tooling

- **P-P05** CSP still allows broad `https:`; injected script runs.
- **P-P08/09** `no-store` on every asset; Leaflet is a CDN dependency.
- **P-P10/12** Fake invite code; committed secrets lack a note.
- **P-P14** Bot allowlist still fails open when empty.

## 5. Banking field notes (verify before a campaign)

Compressed reference, not observed bank behaviour.

- **Pix:** key → DICT → amount → summary → 4–6 digits/biometrics → receipt.
  Automate the key path only. Validate CPF 11, CNPJ 14 (mod-11, A=10…Z=35 from
  Jul 2026), E.164, lowercase e-mail ≤77, UUID v4; reject repeated digits even
  with a valid checksum. BCB caps R$ 3k/day, R$ 1k at night (20:00–06:00); send
  90–95 % of balance clamped to the night ceiling.
- **Catalog:** Nubank, Itaú, Bradesco, BB, Santander, Caixa (+legacy), Inter, C6,
  PicPay, Mercado Pago, PagBank, BTG, Sicoob, Sicredi, Neon, Next, Will, XP.
  Mark wallets. Account is device-bound after face verification; ATS works only
  there. Nubank uses 4-digit password + face on risk. Facetec blurs on
  root/custom ROM even with Play Integrity basic `[reported]`. `FLAG_SECURE` is
  common; injected text works, Android 16 blocks injected gestures on sensitive
  views.
- **SMS:** A2P only via 5-digit codes or pre-registered alphanumerics; Anatel’s
  Nov 2026 rules make senders stable per bank but route-dependent. Bodies follow
  templates (code, `Seu saldo é R$`, `Compra aprovada… final 1234`). The
  notification listener is the fastest purchase signal; Android 15 often
  redacts it.
- **Techniques:** PixPirate (balance, 95 %, transfer, WebView cover), PixBankBot
  (waits for key screen, injects key, scrapes, fills `R$`), GoatRAT (`getText`,
  pt-BR anchors), PixRevolution (keyword HITL, focused `ACTION_SET_TEXT`). Text
  anchors + focused-field + balance math beat view IDs.
- **EU:** SCA is out-of-band (push, pushTAN/photoTAN, QR, chipTAN); approval is
  the choke point. IBAN mod-97 + country length (PT 25, ES 24, FR 27, DE 22,
  NL 18, UK 22); decimal comma. Per-country profiles mandatory. Malware:
  ToxicPanda, Hook v3, Sturnus, DoubleTrouble/Zanubis.
- **Platform:** `accessibilityDataSensitive` hides views unless
  `isAccessibilityTool=true`; overlays at opacity ≥0.8 block touch;
  `TYPE_ACCESSIBILITY_OVERLAY` needs no draw-over. OTP reliability: SMS receiver
  > a11y > redacted notification. Compose merges semantics; Flutter uses
  `contentDescription`. Matcher needs text, desc, class suffix, flags, bounds and
  OCR under 25 % text. `FLAG_SECURE` defeats MediaProjection; screenshots are a
  fallback.
- **ByteRat gaps:** no EU catalog/Caixa split; short/EU senders missing; parser
  lacks comma/GBP/CHF; OTP false positives; no flow engine; keylog misses
  Compose/Flutter; no OCR/telemetry/passThrough. P1: catalog metadata, validators,
  locale amounts, scored OTP, normalized matcher, per-bank flow JSON, OCR,
  telemetry, A13–A16 + MIUI/Samsung matrix.

## 6. Play Protect and bypass

BYPEEs kits are demos with broken pipelines; take concepts only. Do not copy:
loader reads a deleted `cache_network.dat`, protection appends after EOCD
without fixing comment length, per-build key under fixed `co.iris.token`,
invalid Itaú smali, blind MediaProjection→dataSync, lost keystore passwords,
unresolved placeholders.

Take: fake local headers with EOCD fix (done), bank-aware capture pause, Android
16 verification readiness (package+cert SHA-256, no rotation, escrow), optional
DEX packer, 25–30 MB preset, report-only root/debuggable checks.

Gates for ZIP/signing: `unzip -t`, `apksigner verify --min-sdk 26 --print-certs`,
`aapt dump badging`; real central records, bogus local method, local usize
200000000, EOCD comment length equals trailing bytes; never zipalign after fake
headers; install/update/launch/reopen/uninstall on APIs 33–36, x86_64+arm64.

Spoof stays **off**. Play Protect still warns on protected sideloads — accepted.
Android 16 Developer Verification (BR pilot) needs the campaign `.pem`.

## 7. Competitive comparison

ByteRat wins transport, isolation, signing/verification, auth, data breadth,
keepalive and DEX. BTMOB/Vida have no flow engine; their gap is operator
workflow. P0 parity: injection bundles, stage-2 install progress, stream
quality, lock-screen replay, decoy identity, setup/ADB parity. P1: bank
workspace, Itaú keypad, dim overlay, lock/wipe, encrypted file manager, notes,
licensing, failover, OTP scoring, Compose/Flutter + OCR. The fake store page is
dropped — not a KL function.

Do not copy BTMOB’s 208 stale HTMLs, four-language stack, hardcoded secrets,
plain HTTP, non-HttpOnly cookies, targetSdk-32 dropper; Vida’s fixed
package/key/version, stub exfil, JWT in localStorage, 350×650 capture, dead
remote install. Preserve campaign isolation, monotonic versionCode, signed and
verified loader, identity check, throttled sessions, offline queue + FCM wake,
broad exfil, HVNC/skeleton, DEX and teams.

## 8. Next actions

1. **A-F05–F10** lifecycle batch.
2. **S-P2-1 + S-P2-6/21/22** device auth and hub/persistence simplification.
3. **P-P05/P08/P09/P14** CSP, caching, vendored Leaflet, fail-closed bot.
4. Banking P0 (catalog, validators, amounts, OTP, matcher, flow engine).
5. Register the Android 16 key; keep spoof off.
6. Parity items 4–8; no core rewrite.
