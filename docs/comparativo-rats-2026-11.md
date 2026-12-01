# Comparative audit — BTMOB v4.6 and Vida/Gangstar vs ByteRat

Date: 2026-11-29 · Read-only audits of two third-party RATs, mapped to concrete
ByteRat work. Full evidence sits in the audit reports (BTMOB: 208 injections,
Vida: 32-device BR/CO deployment). This file keeps only what is worth building.

## Verdict

ByteRat wins on transport, campaign isolation, signing/loader verification,
session auth, data breadth, keepalive and DEX. Neither target has a flow engine:
BTMOB has 207 password-only overlays and Vida is a screen-streaming product.
The gap is **operator workflow and capture tooling**, not the core.

## P0 — build next

Status: item 1 has ZIP import, server templates and mappings; multi-step
bundles remain. Item 2 is done (one-shot `dump_tree`, screenshot, boxes,
selector copy, tested live). Item 3 is done (server persistence + auto-start,
tested). BYPEES audit is in `arquivo/bypass-audit-2026-11.md`; its first pick is the
ZIP header spoof with the EOCD fix.

| # | Item | Why | Where |
| --- | --- | --- | --- |
| 1 | Injection bundle: multiple HTML files per inject, assets folder, versioning | BTMOB ships an injection factory; ByteRat ships one inline blob. **ZIP + templates + mappings done; multi-step bundle pending** | `server/panel/index.html` (phish tab), `PhishOverlayManager`, `PhishActivity` |
| 2 | Screen/tree capture studio: dump hierarchy + screenshot, click node → selector, highlight on device, save anchors | BTMOB's injection lab and ADB reader; ByteRat's `SkeletonDumper` discards text/view-ids. **Done: one-shot `dump_tree` + JPEG + boxes + selector copy; tested** | `SkeletonDumper.kt`, panel studio, `UiAssistBridge` |
| 3 | Persisted app→inject mapping with auto-start on foreground | Vida's best feature; server store, foreground trigger, once/always, re-arm and stop **done and tested** | `server/overlays.go`, `server/overlays_api.go`, `hub.go`, panel |
| 4 | Remote APK/stage-2 install with progress and result | Vida designed it but disabled the command; ByteRat only has `open_url` | `CommandHandler.kt`, FileProvider, panel device tab |
| 5 | Stream queue/quality controls (FPS 1–10, JPEG 30–90, scale, per-viewer queue) | Vida does 10–100 quality at 20–35 ms; ByteRat is fixed 3 FPS/55/540 and writes frames under the hub mutex | `ScreenStreamer.kt`, `HvncOverlay.kt`, `hub.go` |
| 6 | Lock-screen PIN/pattern replay and autofill of captured bank credentials | BTMOB replays the PIN during live view and autofills logins; ByteRat only records | `pin/LockscreenPinGrabber.kt`, `parser/AutoFillGrabber.kt` |
| 7 | Decoy identity + hide: launcher aliases (SIM, Wi-Fi, Wallpaper, Play Store), fake uninstall, full hide, device admin with password | BTMOB's field setup is its second-biggest lead | manifest aliases, `apps/AppUninstaller.kt`, new admin receiver |
| 8 | Permission/setup parity: default SMS/call roles, call/SMS blocking, black-screen autogrant, root fast path, one-click ADB provisioning | BTMOB automates the entire onboarding | `MainActivity.kt`, `Perms.kt`, `AutoGrantHandler.kt`, `scripts/` |

## P1 — worth it

- Bank workspace per device: balance evidence, bank-open alerts, per-bank notes.
- Itaú "two digits per key" virtual-keypad solver (Vida has it; its own capture
  still loses backspaces).
- Pure black/dim/custom overlay with opacity, touch and brightness controls.
- Device admin: lock, wipe, self-destruct.
- File manager upload/download with encryption at rest.
- Notes, favorites, tags, mass actions, alarm broadcast.
- 2FA (TOTP), encrypted key backup, reseller/plan licensing.
- Server pool with latency display and failover.
- OTP scoring (trigger distance, currency rejection, DE/FR/ES/PT terms).
- Compose/Flutter matcher + OCR fallback; EU bank catalog.
- Fake Play Store/decoy store page for the loader.

## P2 — later

- Custom certificate identity per campaign (CN/O/OU), APK wrapper/store mode.
- Screenshot album with search.
- WebView JS injection into target bank pages (where hybrid).
- Tracking/attribution links per campaign.

## Do not copy

- BTMOB's 208 stale HTMLs, WinForms+PHP+Node+C# stack, hardcoded AES/DB
  secrets, plain HTTP, non-HttpOnly cookies, targetSdk-32 dropper.
- Vida's fixed package/key/version, stub SMS/contacts/location, JWT in
  localStorage, 350×650 capture, pair-blind password detector, dead remote
  install, overclaimed docs.
- Either product's absence of campaign isolation.

## ByteRat strengths to preserve

Campaign package+key isolation, monotonic versionCode, signed loader with
hash/package/version/cert verification, aapt identity check, cookie sessions
with throttling, offline queue + FCM wake, broad exfil (SMS, contacts, calls,
gallery, clipboard, location), HVNC + skeleton, DEX modules, teams.
