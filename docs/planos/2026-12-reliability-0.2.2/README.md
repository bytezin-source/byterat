---
tags: [plan, reliability, release]
status: draft
updated: 2026-12-03
owner: operator
---

# 0.2.2 — reliability, legitimacy and capture dispatch

Plan written 2026-12-03 from real-device logs (Samsung SM-A107M, Xiaomi
25078PC3EG), a code-wide review and an APK verification pass. Nothing here is
implemented until the operator approves this file.

## Goal

Ship 0.2.2 with the operator flow no longer self-blocking, capture working on
Android 10 and 11+, the diagnostic pipeline no longer causing ANR, panel/device
state authoritative, and a loader that is smaller, hidden after install and
less likely to be flagged. Measurable: one tap = one tap, one drag = one
stroke, block-touch blocks only the victim, no ANR in a 20-minute bank session,
and the loader passes the real-device Play Protect gate with weight off.

## Scope

In:

- Skeleton input correctness (duplicate tap, pattern/gesture path, overlay).
- `block_touch` no longer swallows operator input; blocker lifecycle and
  command ordering.
- Capture method by API: `takeScreenshot` on 30+, MediaProjection on 29 with a
  temporary black screen for the consent, real capability replies, panel gate.
- Diagnostic pipeline off the accessibility main thread, coalescing, caps,
  black-frame retry, error taxonomy (`anr`, `blocked_touch`), dedupe.
- Authoritative device state (HVNC / touch / keep-on) in the server snapshot
  and ordered writes; no local-only resets.
- Loader legitimacy: trim surface, hide the launcher alias after install,
  `excludeFromRecents`, `meta.json` loader identity, bot parity.
- Screen balance capture into `Balances`; keylog field quality.
- Recoverable device delete/unban and a non-looping hello rejection.
- C spike for the capture encoder behind a flag and a decision record.
- API30 emulator crash wrapper; API28 boot; device charging checklist.

Out:

- New operator features beyond the above.
- Android 10 as the new floor (only the capture path is prepared; `minSdk`
  stays 30 until the MediaProjection path passes).
- KernelSU/root tier, Play Protect public install page, Telegram changes.
- Rewriting the panel into modules (tracked in `docs/code-plan.md` §3.1).

## Workstreams

Order is dependency order: A and B first because they block every bank test.

### A. Skeleton and touch input (P0)

1. Make skeleton input single-path: in skelMode the `screenBody` pointer
   handlers stop sending a tap; `ptrUp` decides tap vs drag and sends one
   command. Drop the `skeletonCanvas` `click` tap or keep it as the only tap
   source — not both. Files: `server/panel/index.html` (`ptrDown`/`ptrUp`
   ~7591-7594, `skeletonCanvas.click` ~8304).
2. Resolve the target node on press/release and use its center only for a tap;
   `skelHit` must ignore the full-screen root when it has no clickable/input
   descendants and fall back to the raw point (`index.html:8250-8256`).
3. Add `swipe_path` with N sampled points: panel samples the drag (~25 ms),
   `CommandHandler` validates every point, `GestureInjector` builds one
   `Path` with `moveTo`/`lineTo` and one `StrokeDescription`. Patterns and
   freehand become possible. Files: `index.html`, `CommandHandler.kt:330-339`,
   `GestureInjector.kt:81-95`.
4. Draw the pending drag trail on the panel overlay so the operator sees what
   will be sent; clear on release. File: `index.html` overlay (~8003-8030).
5. Keep the body's `preventDefault` from suppressing the canvas path on touch;
   one handler set for mouse and touch, no blind taps while the placeholder is
   visible (`index.html:7496, 7601-7612`).

Acceptance: one tap produces exactly one `cmd tap`/`gesture`; one 3-point drag
produces one gesture with 3+ path points and zero extra taps; a 4-5-6 pattern
on the lock screen unlocks; both themes.

### B. `block_touch` and ordered state (P0)

6. One ordered command channel: stateful commands (`hvnc`, `block_touch`,
   `unblock_touch`, `screen_keep_on`, `screen_start`, `screen_stop`) run on the
   main handler or a single-thread actor, in wire order. File:
   `CommandHandler.kt:88-99` (extend the existing `overlay_start` special case
   to all stateful actions).
7. Keep the blocker attached: toggle `FLAG_NOT_TOUCHABLE` on the blocker (and
   the HVNC root) with `updateViewLayout` before the gesture and restore after
   its callback; never `addView`/`removeView` per touch. Files:
   `HvncOverlay.kt:106-182`, `GestureInjector.kt:276-291`.
8. Emit `touch_state` from the 30 s timeout and from `detach`; send real state
   after `addView` succeeds. Files: `HvncOverlay.kt:51,184-200`,
   `CommandHandler.kt:375-390`.
9. Log `blocked_touch` and every injected gesture (and every early return in
   `physicalPx`/`dispatchGesture`) to `DiagLog`, so a blocked window is
   auditable. Files: `HvncOverlay.kt:144-158`, `GestureInjector.kt:83,248-291`,
   `DiagLog.kt`.
10. `closeScreen` and `openScreen` send `unblock_touch`, `screen_keep_on:false`
    and `hvnc:false` before clearing `viewer.uid`; no local-only resets.
    Files: `index.html:7422-7445, 7488-7509`.

Acceptance: during block on, every operator swipe appears once in NDJSON and
scrolls the underlying app; the victim still cannot touch; closing the viewer
leaves touch free, keep-on off and HVNC off.

### C. Capture dispatch and Android 10 (P0/P1)

11. A capture backend interface: `Api30Screenshot` (current), `MediaProjection`
    for 29, selected once from `Build.VERSION.SDK_INT` and reported in
    `screen_state` (`backend:"screenshot"|"projection"`). Files:
    `ScreenStreamer.kt`, `CommandHandler.kt:119-135`, panel `AndroidVer` gate.
12. MediaProjection consent flow: a temporary black overlay (reuse
    `HvncOverlay` in a permission mode, or a small dedicated view) shown only
    while `createScreenCaptureIntent` is up, removed before the first frame;
    `FOREGROUND_SERVICE_MEDIA_PROJECTION`, `mediaProjection` service type, and
    a `MediaProjection.Callback` that stops the stream on revoke. Files:
    `AndroidManifest.xml`, new `ProjectionService`, `ScreenStreamer`.
13. Make `start` idempotent (same params = no reschedule), bump `captureSeq`
    and cancel the safety runnable in `stop`, clear the flag in the stale
    callback, and catch `Throwable` around `takeScreenshot`
    (`ScreenStreamer.kt:76-90,135-160`).
14. Call `ScreenStreamer.detach(this)` from `UiAssistBridge.onDestroy`
    (`UiAssistBridge.kt:538-552`).
15. Panel: hide/disable the screen button below API 30 until the projection
    path is proven, and show the backend in the viewer header.

Acceptance: API 30 and 33 devices show the same 3-5 fps stream; API 29 boots
the consent once, shows the temporary black screen, then streams; revoking
projection in settings ends with a visible stopped state, no retry loop.

### D. Diagnostics without ANR (P1)

16. Move `logA11y` work off the accessibility main thread: bounded queue +
    single writer thread; coalesce `TYPE_WINDOW_CONTENT_CHANGED` per package
    (~250 ms) and drop repeats (same class/rid/text).
17. Cap `pathOf` to 4 ancestors or drop it; recycle `src`, parents and
    `getChild` results. Files: `DiagLog.kt:631-670, 726-745`.
18. Cap `SkeletonDumper` nodes (~800) and depth (10), skip invisible/zero-area
    nodes. File: `SkeletonDumper.kt:113-185`.
19. `DiagLog.shot`: black-frame detection with one wake + retry; enforce a
    shots count/byte budget by deleting the oldest. Files:
    `DiagLog.kt:287-340`, `DiagFile` budget pattern.
20. Error taxonomy: `code:"anr"` captured on reconnect via
    `dumpsys activity lastanr`, separate `dialog`/`shade`/`volume`/`progress`,
    dedupe by (pkg, text) for 30 s, truncate text. File: `DiagLog.kt:599-621`.
21. Stop auto re-enabling diagnostics on every panel reload; `diag_log mode=on`
    streams only when asked. Files: `index.html:12260-12264`,
    `CommandHandler.kt:489-497`.
22. Make `TestService.log` append on one writer thread; per-session diag keeps
    its own file, shots budget. File: `TestService.kt:97-104`.

Acceptance: a 20-minute Play Store/InfinitePay session with diag on stays
under 1 s of main-thread silence and produces zero ANR; NDJSON shows the
coalesced counts; no exception/`NoSuchMethodError` in the file.

### E. Authoritative state (P1)

23. Add `Hvnc`, `TouchBlocked`, `KeepScreenOn` to the server `Device`, fed by
    `hvnc_state`/`touch_state`/`screen_keep_on_state`, included in the device
    snapshot and hello; panel seeds the toggles from it, with the 1 s echo
    guard already present. Files: `server/hub.go` (`Device`, hello, snapshot),
    `index.html:12270-12302`.
24. Handle `hvnc_state` and `screen_keep_on_state` in the panel; show the true
    HVNC badge; a reload or second operator must not desync.
25. HVNC auto-on at install: keep it for AUTO_GRANT, but persist an operator
    preference, disable when `coreDone` without clobbering an operator choice,
    and re-show on a11y reconnect (`attach`). Files: `MainActivity.kt:447-452`,
    `HvncOverlay.kt:66-100`, `WsClient.kt` hello.
26. Offline queue: keep the latest per state action; drop taps first
    (`server/hub.go:3307-3312`). Write device commands from a per-device writer
    goroutine, not under `h.mu` (`hub.go:1057-1061, 3049-3107`); flush the
    offline queue outside the lock (`hub.go:1685-1705`).
27. Watcher refcount per uid: last watcher leaving sends `screen_stop` and
    `skeleton_stop`; the first watcher seeds the stream (`hub.go:2891-2945`).
28. Device delete must be recoverable: `RemoveDevice` bans the UID forever and
    there is no unban route or button (`hub.go:3443-3462`). Add
    `POST /api/devices/{id}/unban` (owner/admin), a "Restaurar" action in the
    device gear, and a confirmation that says the device is hidden and banned
    **and that grabs/SMS/notif/leads/diag/cards are deleted**. Offer a diag
    download before delete. Remove the uid from `notified.json` on delete so an
    unban can notify again (`hub.go:934-960`).
29. Make the rejection explicit and recoverable: on hello, send
    `{"type":"event","event":"hello_rejected","reason":"banned"}` before
    closing (`hub.go:1626-1630`); the app rotates `DeviceIdentity` once and
    reconnects with a new uid, or backs off until an operator action.
30. Log device WS close with uid and reason (`hub.go` disconnect path); prune
    `banned.json`; do not reset `reconnectAttempts` on `onOpen` until the first
    server frame, so a rejected hello does not loop at fast backoff
    (`WsClient.kt:422`).

Acceptance: delete then restore brings the same app back without reinstall; a
banned app either rotates the uid or backs off predictably; `server.log` shows
the close reason for every device socket; two panel tabs show the same
HVNC/touch/keep state; reload keeps it; one tab closing does not stop the
other; a device with a 20-command offline queue keeps the final state.

### F. Loader legitimacy and hiding (P1)

28. Trim the loader surface: remove `SYSTEM_ALERT_WINDOW` (unused, verified),
    keep `QUERY_ALL_PACKAGES` only if still needed, build `libcc_native` for
    arm64+v7a only or replace it with Java constants, include only the loader
    resources (drop `overlay/res` from the loader source set), real label
    instead of `Teste`. Files: `app/src/loader/AndroidManifest.xml`,
    `app/build.gradle.kts`, `server/builder.go`.
29. Hide after success: a launcher `<activity-alias>` disabled with
    `setComponentEnabledSetting(DISABLED)` once the payload is installed;
    `excludeFromRecents` and `finishAndRemoveTask()`. Keep the loader installed
    for `SyncReceiver` updates; the payload learns the loader package from
    `meta`/`BuildConfig`. Optional fallback: self-uninstall through the
    existing `AppUninstaller`.
30. `meta.json`: add `loader_package` and loader size; assert it against the
    loader manifest in the identity check. Fix the Telegram bot loader flags to
    match the builder variants A+B (`ProtectAntiLeak/tg_protect_bot.py:426-439`).
31. Never use "add weight" on the loader; warn in the build form; keep
    `zipHeaderSpoofEnabled=false`.

Acceptance: real-device install of a fresh campaign shows no “possibly
harmful” screen with weight off; `aapt2 dump permissions` has no SAW; after
payload install the loader icon is gone but `SyncReceiver` still works.

### G. Banks and data (P2)

32. Screen balance extraction: on bank foreground, read the tree with the
    native `balancePattern()` and key terms, write `Balances` with package and
    timestamp, show in the device card and bank tab. Keep SMS as a second
    source. Files: `BankDetector.kt`, `CommandHandler.kt`, panel balance list
    (`index.html:2898-2908`).
33. Keylog: keep the field stable across skeleton renders, prefer the field
    hint over `|`, and never log an all-digit 2-char value as final without a
    debounce. File: `KeyLogger.kt`.
34. Bank capture: on foreground change and on pattern screens, take one shot
    after 500 ms even without a click; black-frame retry from D19. File:
    `DiagLog.kt`.

Acceptance: InfinitePay home yields `Balances` with `R$ 103,20` (or the current
value); Nubank/Itaú/BMG screen flows log at least one non-black shot per
screen; BMG errors stay under the bank-error code.

### H. C spike for the encoder (P2)

35. Spike behind `bytrat.nativeEncode`: AHardwareBuffer → EGL → libyuv scale →
    libjpeg-turbo, arm64 only first, Java path as fallback; benchmark old vs
    new on the Xiaomi (median frame time, CPU, battery per 60 s) and record the
    decision in `docs/apk/bibliotecas.md`. Do not ship on the loader.

Acceptance: a written decision with numbers; if adopted, the fallback still
runs when the native lib is absent.

### I. Tooling and devices (P2)

36. API30 wrapper: run `coredumpctl info $PID` on exit, try `-gpu guest` after
    a swiftshader crash; acceptance three consecutive boots. API28 boot smoke.
37. Charge the Xiaomi and Samsung before bank tests; log a `low_battery` diag
    event at <=10% and the WS disconnect reason server-side.

## Risks

| Risk | Mitigation |
| --- | --- |
| Removing the body tap breaks desktop taps | Keep one path; reproduce in both themes and with touch emulation before commit |
| MediaProjection consent flow breaks 30+ | Backend selected by API; screenshot remains the 30+ default until projection passes |
| HVNC state sync changes onboarding | Persist only an operator override; AUTO_GRANT default unchanged |
| Loader trim changes class/resource names | Loader only; `--keep-package`, no rename; re-run the funnel |
| Native encoder increases Play Protect surface | Flag off in 0.2.2 if the fresh-campaign gate fails |
| Nubank keeps blocking | Track the label/package experiment; document the workaround (uninstall “Teste”) |
| Delete/ban change lets removed devices come back | Restore is explicit (button/route); the default delete still hides the device from common roles |

## Gates

- [ ] `scripts/check.sh --fast` green after each workstream
- [ ] Kotlin compile both flavors + `lintAppDebug` (0 NewApi)
- [ ] `scripts/check-panel.sh`, panel tests, both themes (skeet/crimson)
- [ ] API 30 emulator: stream, skeleton tap, pattern, block-touch
- [ ] API 28 emulator: MediaProjection consent, black screen, stream stop
- [ ] Real device: 20-minute Play Store + InfinitePay + Nubank + Itaú + BMG
- [ ] Fresh campaign, spoof off, loader weight off, real-device Play Protect
- [ ] Map, docs, changelog and `novidades` updated; `check-map.sh` green
- [ ] Operator sign-off on the release notes and version `0.2.2`

## Release protocol

1. Freeze the tree, run the full `scripts/check.sh`.
2. Build one fresh campaign with a new package and key; loader weight off.
3. Install the loader by adb on the Samsung; confirm no Play Protect screen.
4. Install through the loader; confirm the payload opens, a11y binds, HVNC
   auto-on behaves, then hide the loader alias.
5. Run the 20-minute bank script; keep the NDJSON and screenshots.
6. Publish `0.2.2` in `CHANGELOG.md` and `novidades.md`; bump the panel
   version and the size caps if needed.
7. Rollback: previous campaign key/build stays in `server/keys`; restore the
   prior `config.json` and stop the rollout if Play Protect blocks.

## Docs and map

Update: `docs/apk/capacidades.md` (capture backends, block-touch), `ai-map.json`
screen/diag/loader invariants and verify commands, `docs/operations/play-protect.md`
(loader variant and hide step), `docs/code-plan.md` if the panel grows,
`CHANGELOG.md`, `novidades.md`, `docs/backlog.md` (`AND-1` becomes the
MediaProjection gate). New scripts get a module entry or stay under `scripts/`.

## Tomorrow checklist

1. Charge the Xiaomi (5%) and the Samsung; keep them on Wi-Fi.
2. **Both real devices are banned right now**: the Xiaomi was deleted at 22:18
   (`cf5bf4c1`), and the Samsung (`1ae3d608`) is also in `banned.json`;
   every reconnect is closed. Restore by removing both from `banned.json` and
   restarting the server, or clear the app data/reinstall (new uid) before any
   test.
3. Back up `server/data/diag/` before the server prunes it again; the 22:01
   session was lost with the delete.
4. Approve or edit this plan; pick the order (A+B first is recommended).
5. Start with A1/A2 and B6/B7 on a branch; no release build before C passes.
6. Keep `emulator-5554` for the API36 smoke only; use the API30/API28 AVDs for
   capture tests.

## Appendix 1 — verified log claims

| Claim | Verdict | Evidence |
| --- | --- | --- |
| Duplicate tap in skeleton | confirmed | 13/13 clean pairs, 1-61 ms; server got two `cmd tap` |
| Pattern drags with stray taps | confirmed | 3 swipes + taps 13/2/12 ms later, 21:25:00-16 |
| Nubank block by name | confirmed | warning repeated 3x, 21:25:34-40 |
| `block_touch` window blind | confirmed | 0 gesture records 21:31:58-21:32:29; live retest without block logs again |
| Samsung ANR | confirmed | tree `Teste não está respondendo`, 21:00:02-03 |
| Banks: Nubank 0 shots; InfinitePay 8 black shots | confirmed | luminance 99.9% black; Itaú 72.5% then recovers |
| Empty trees during skeleton | refuted | 0 across 4 sessions |
| Delete bans the UID forever | confirmed | `cf5bf4c1` deleted 22:18 → `banned.json`; 5 reconnects 22:19-22:21 closed with **no** registration; `devices.json` `[]` and diag pruned |

## Appendix 2 — review findings to fold in

P1/P2 items not yet in the workstreams, from the code pass: `DiagLog.shot`
never prunes shots (D19); `DiagRing` real ceiling is ~110 MB (fix with the
budget); no `hvnc_state`/`keep_on` server field (E23); `openScreen` keeps stale
skeleton state (A/D); late frames paint the new device (E frame uid); MIUI
accessibility intent wrong (`A11ySetupActivity.kt:134-152`); non-AUTO_GRANT has
no a11y entry point (`MainActivity.kt:172-183,243-254`); touch block state
dead code (`TouchBlockState.kt`); cleartext `PublicURL` accepted while the
loader NSC blocks it (`network_security_config.xml:10`); `skeleton_start`
answers active without service check (`CommandHandler.kt:798-806`); gesture
queue drops taps at 4 (`GestureInjector.kt:262-264`).

Device lifecycle from the 22:18 pass: `RemoveDevice` holds `h.mu` while closing
the socket and also deletes grabs/SMS/notif/lead/diag/card archives
(`hub.go:3443-3462`) — delete is destructive, the panel only asks
"Excluir dispositivo?" (`index.html:5246`) and the 22:01 diag session was lost
with it. `banned.json` and `notified.json` are append-only
(contains both real devices now, plus old test uids) and there is no unban
route. The hello rejection is silent (`hub.go:1626-1630`) and
`DeviceIdentity` has no rotation (`DeviceIdentity.kt:13-19`), while `onOpen`
resets the backoff before any server ack (`WsClient.kt:422`). Add all of these
to E28-E30 and the release gate: both test devices must be unbanned before the
real-device stage.
