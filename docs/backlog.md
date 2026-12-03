---
tags: [backlog, planning]
status: active
updated: 2026-12-03
---

# Backlog

Ordered work queue. IDs match `reports/2026-11-audit-summary.md`. One item per
commit; add a test/evidence line before checking it off. Structure work follows
`code-plan.md`; this queue only sets order.

## Awaiting operator “ok”

Do not start these before the operator says **“ok”**. Plan:
`planos/2026-12-consolidacao/README.md`.

- [x] **CONS-2** Telegram: admin token; single-use panel code binds a chat;
  notifications only for devices the user can access. Code/tests/docs and the
  real `/start`, `/stop`, list and revoke gate passed 2026-12-03; two-chat
  device delivery still needs an online device.
- [x] **CONS-3** wipe accounts, leave 1 admin + 2 operators; delete generated
  APKs. Evidence: logins and 401/403 checks passed 2026-12-03; one job kept.
- [x] **CONS-4** AI UI named “Lina”, Venice key from env, DeepSeek 1017
  uncensored, 1/hour with the limit off during tests. Evidence: `ai_test.go`,
  `go test -race -run 'Lina|Ai' ./...` 2026-12-03.
- [x] **CONS-5** remove BytePass system/site; keep one strategy/what-worked
  report; forget BT mode. Evidence: service and bypass code removed 2026-12-03,
  report in `reports/2026-12-03-bytepass-lessons.md`, campaign build done with
  the service absent.
- [ ] **CONS-6** Play Protect always passes, later and without APK recompile;
  ask the operator first.
- [ ] **AND-1** Android 10/API 29 support; do not start before approval. Plan:
  lower `minSdk` 30 → 29, guard `takeScreenshot` (DiagLog, ScreenStreamer);
  `getHistoricalProcessExitReasons` (ExitLog) and `getCurrentWindowMetrics`
  (GestureInjector:76/251, UiAssistBridge:304) get fallbacks;
  `calculateSignalLevel(rssi)` → 2-arg form. Screen mirroring on API 29 needs
  MediaProjection + accessibility auto-accept (manual dialog fallback). Cost ~1 h plus an API 29 emulator pass
  (install, onboarding, permissions, capture, reboot); lint done 2026-12-03
  with a temporary `minSdk 29` (8 NewApi sites), reverted after.

## Now

- [ ] **SCR-1** screen viewer lag: newest-frame drop and 480px/50 JPEG are in;
  needs a real-device check and, if still slow, an HVNC path.
- [ ] **SCR-2** wallpaper change: bounded decode, system+lock flags and clearer
  errors are in; needs a device check with a large photo.
- [ ] **DEV-1** visual validation of skeleton mode on a real/online device; zero
  devices online when the APK map snapshot was written.
- [ ] **A-F05–F10** lifecycle batch: alarm cadence, wake lock, block-touch
  escape, VPN revoke recovery, FGS timeouts, config pinning.
- [ ] **S-P2-1** device authentication secret; read-only until proven.
- [ ] **S-P2-6/21/22** hub writes outside the lock, ordered persistence,
  surfaced save errors.
- [ ] **P-P05/P08/P09/P14** panel CSP, asset caching, vendored Leaflet,
  fail-closed bot allowlist.

## Next

- [ ] **HVNC-1** activation pretexts with variations, only when the operator asks:
  at least 4 built-in templates (e.g. low battery, system update) whose icon
  follows the device language, plus a custom one with optional operator icon and
  free text.
- [ ] **ORG-1** split `server/panel/index.html` inline JS by tab/feature; see
  `code-plan.md` §3.1. Keep `check-panel` green and both themes checked.
- [ ] **ORG-2** split `style.css` into base/screen/skeet/crimson and load them
  in order; see `code-plan.md` §3.2. Screenshot both themes after.
- [ ] **ORG-3** split `server/hub.go` into session/commands/presence files
  without changing the hub → store lock order; see `code-plan.md` §3.3.
- [ ] Banking P0: EU catalog, validators, locale amounts, scored OTP, matcher,
  per-bank flow profiles (see audit summary §6).
- [ ] Parity items 4–8: stage-2 install progress, stream quality, lock-screen
  replay, decoy identity, setup parity.
- [ ] **S-P2-13/14** visibility/role checks on AI/TW/build/DEX. Config read is
  fixed; AI analyze still checks existence without `hidden_from`; start from the
  role matrix in `ai-map.md` §6, ordered in `code-plan.md` §4.
- [ ] **A-F23** DEX hash + size cap + last-known-good rollback.
- [ ] Register the Android 16 verification key; keep spoof off.

## Later

- [x] **ORG-5** remove the fake Play Store screen and all its plumbing from
  BytePass — obsolete: the whole service left in CONS-5 (2026-12-03).
- [ ] **S-P2-3/4/5** presence TTL, final Redis frame forwarding, Telegram
  escaping.
- [ ] Banking P1: bank workspace, Itaú keypad, dim overlay, admin lock/wipe,
  OCR/telemetry.
- [ ] **P-P10/12** real invite code, secret inventory note.

## Done

- **AND-0** Android 11/API 30 support: `minSdk` 30, `getPhoneNumber` guarded
  with `SubscriptionInfo.number` below 33, granular-scroll guard raised to 35,
  `READ_EXTERNAL_STORAGE` (`maxSdkVersion=32`) with gallery fallback and the
  media permission chosen by SDK in the onboarding. Evidence: `lintAppDebug`
  at `minSdk 30` exit 0 with 0 NewApi and both Kotlin variants compile,
  2026-12-03.

- **CONS-1** removed the public landing page and its standalone distribution.
- **DOC-1** APK map (`docs/apk/`): layers, capabilities, tactics, persistence,
  libraries and field operation; old flat inventory kept as superseded.
- **DOC-2** docs reorganized into `apk/` and `operations/` with role-based
  reading paths and a full index.
- **ORG-0** module contract: every source file mapped, every module needs
  invariants, tests/`test_gap` and a verify command; `check-modules.sh` gates it
  and `code-index.md` is generated.
- **ORG-4** BytePass gate + ZIP tests: `BytePass/scripts/check.sh` compiles,
  runs 12 tests and checks docs/comments/stray files.
- Audit fixes: see `reports/2026-11-audit-summary.md` §2.
