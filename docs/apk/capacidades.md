---
tags: [apk, capabilities, canonical]
status: active
updated: 2026-12-03
---

# Capability inventory

Every row is wired in the tree at this date. “Panel” means the Go route or panel
control exists; an empty cell means device-only. Preconditions are listed because
most commands return an `*_state` error instead of acting when they fail.

Anchors are stable: `../ai-map.json` points module docs here.

## entrega

| Capability | Where | Notes |
| --- | --- | --- |
| Loader onboarding | `loader/MainActivity.kt` | VPN consent + unknown-sources step, then download/verify/install |
| Blackhole VPN during install | `loader:860-895` | keeps the routing stable while `PackageInstaller` runs; torn down by the payload on first start |
| Source spoof | `loader:938-970` | `PACKAGE_SOURCE_STORE`; user confirmation skipped only for loader-owned updates |
| Hash/cert/package/version pins | `loader:762-850` | cert/version baked; SHA-256 read from `meta.json`; aborts on any mismatch |
| Play Protect recovery | `loader:521-550`, `PlayProtect.kt` | opens the Play Protect screen and retries after the operator pauses verification |
| Direct links | `server/routes_transfer.go` | `/download/{id}/{file}`, `/main.apk`, `/loader.apk` |
| Fake store page | `server/routes_misc.go` (`/gplay`) | static Play-like page with the APK link |

## transporte

| Capability | Where | Precondition / limit |
| --- | --- | --- |
| Device WS session | `net/WsClient.kt` | scheme follows the URL; server must answer `/ws?role=device`; no device secret |
| Hello metadata | `WsClient.kt:438-455` | model, Android version, theme, permission flags, a11y state |
| Heartbeat and watchdog | `WsClient.kt:720-760, 1250-1285` | app-level ping/pong; inactivity threshold forces reconnect |
| Domain pool | `net/RemoteConfig.kt`, `/remote-config` | lazy rotation after failure; master URL in native blob |
| TLS pin | `net/SpkiPin.kt` | first-use leaf SPKI; a changed key blocks until repin or a stored-pin reset |
| DoH fallback | `net/DohDns.kt` | resolver failure only; TLS still validates |
| Offline command queue | `server/hub.go` | server-side, delivered on reconnect |
| Durable event outboxes | `bg/DurableOutbox.kt`, `bg/PhishOutbox.kt` | SMS/phish survive process death; flush after server pong |
| `switch_server` / `repin_domain` | `CommandHandler.kt:582-610` | operator-driven |
| Network rescue | `net/ConnectivityRescue.kt` | build flag `NET_RESCUE`; 60 s offline, 10 min cooldown |
| REALITY | `net/RealityBridge.kt`, `libreality_transport.so` | library loaded/reported; WSS remains active until an endpoint is configured |

## controle-de-tela

| Capability | Where | Precondition / limit |
| --- | --- | --- |
| Live screen | `screen/ScreenStreamer.kt` | accessibility + screenshot; params accept 3-5 fps, pacing is capped near 3 fps by the system; quality 20-90, width 240-1080 |
| Black-frame compensation | `ScreenStreamer.kt:178-205` | detects mostly-black frames and amplifies; `FLAG_SECURE` still needs skeleton |
| Skeleton mode | `screen/SkeletonDumper.kt`, panel canvas | a11y tree boxes; VNC stays warm behind it; screen does not shrink |
| HVNC overlay | `screen/HvncOverlay.kt` | a11y overlay; can hide the real screen and block touch |
| Gestures | `screen/GestureInjector.kt` | tap/swipe/long press/scroll; normalized coordinates |
| Humanized text | `bg/UiAssistBridge.kt:120-230` | `ACTION_SET_TEXT` first, clipboard paste fallback, digit-by-digit PIN on pads |
| Global actions | `UiAssistBridge.kt:88-110` | home, back, recents, power dialog, lock, toggle screen |
| Keep screen on | `HvncOverlay.setKeepScreenOn` | a11y only |
| Capture studio | `dump_tree`, panel studio | node boxes plus an optional screenshot; needs foreground target |

## dispositivo

| Capability | Where | Precondition |
| --- | --- | --- |
| Clipboard read/write | `device/ClipboardReader.kt`, `CommandHandler.kt:657-670` | direct read, cached fallback; write is direct |
| Clipboard watcher | `device/ClipboardWatcher.kt` | a11y paste events |
| Location | `device/LocationReader.kt` | fine or coarse permission; newest cached fix |
| Volume mix / lock | `device/VolumeMixer.kt` | none; lock re-applies on changes |
| Brightness | `CommandHandler.kt:1116` | `WRITE_SETTINGS` |
| Flashlight | `CommandHandler.kt:1093` | camera feature |
| Vibrate, toast, TTS, sound | `CommandHandler.kt` | per feature |
| Wallpaper | `wallpaper/Wallpapers.kt` | URL fetch + `SET_WALLPAPER` |
| Open URL | `CommandHandler.kt:1136` | sanitized by `IntentGuards` |
| Device identity | `device/DeviceIdentity.kt` | install UUID in device-protected prefs |
| Process list / kill | `CommandHandler.kt:1052-1092` | `KILL_BACKGROUND_PROCESSES` for others |
| Shell | `CommandHandler.kt:990-1040` | `sh -c`, capped output, daemon thread |

## captura

| Capability | Where | Precondition / artifact |
| --- | --- | --- |
| Keylog | `keylog/KeyLogger.kt` → `keylog` event | a11y + text fields; 1.5 s debounce |
| PIN grabber | `pin/PinGrabber.kt` → `pin_grabbed` | a11y digit grid; 1.2 s idle flush, 4-8 digits |
| Lockscreen PIN | `pin/LockscreenPinGrabber.kt` | screen-on + lock screen; separate overlay path |
| OTP watcher | `parser/OtpWatcher.kt` → `otp_grabbed` | a11y or notification containing an OTP context |
| Bank SMS OTP | `banks/SmsOtpParser.kt` | PT-BR keyword + 4-8 digits; ignores currency |
| SMS inbox/send/delete | `sms/SmsRepository.kt` | default-SMS role or READ/SEND_SMS |
| SMS live receive | `sms/SmsReceiver.kt` | default-SMS role; also writes the system inbox and posts a notification |
| SMS relay | `SmsReceiver.kt` (`159R|`) | relay number from `sms_store` |
| MMS | `sms/MmsReceiver.kt` | `BROADCAST_WAP_PUSH` |
| Call log / call / USSD | `tel/PhoneActions.kt` | read log, `CALL_PHONE` |
| Contacts read/create | `contacts/ContactsRepository.kt` | read/write contacts |
| Notifications | `notif/NotifCenter.kt`, `perms/NotifyService.kt` | listener permission; skips own notifications |
| Gallery | `media/GalleryReader.kt` | `READ_MEDIA_IMAGES`/selected-photos on 33+ or `READ_EXTERNAL_STORAGE` on 30-32; 150 items, 384/1024 px JPEG |
| Camera photo/stream | `cam/CameraStreamService.kt` | camera permission; FGS type camera |
| Microphone stream | `media/MicStreamer.kt` | record permission; PCM16, 16 kHz default |
| Accounts | `bg/accounts/AccountCollector.kt` | `GET_ACCOUNTS` |
| Traffic | `contacts/TrafficRepository.kt` | contact/SMS interaction graph; needs contacts + SMS |
| Installed apps | `apps/AppRepository.kt` | `QUERY_ALL_PACKAGES` |
| Foreground usage | `perms/ForegroundTracker.kt` | accessibility events; top 5 ranked by accumulated time |
| App block | `apps/AppBlocker.kt` + `UiAssistBridge` | blocked set; a11y sends Back + Home on foreground |
| App uninstall | `apps/AppUninstaller.kt` | `REQUEST_DELETE_PACKAGES` |

## sms

- `SmsReceiver` works only as the default SMS app for `SMS_DELIVER`; otherwise
  the manifest `SMS_RECEIVED` copy still triggers revival.
- Deliveries are queued in `SmsStore` with `oid`/`ts`; the server drops replays
  and shows a delay badge after a reconnect (`../operations/eventos-confiaveis.md`).
- Current SMS archive writes are encrypted by the server with `data/sms.key`;
  a legacy plaintext archive stays readable and is rewritten encrypted on the
  next append. Retention caps are server-side.
- The relay prefix `159R|` marks operator-originated messages.

## bancos

| Capability | Where | Notes |
| --- | --- | --- |
| Bank/package catalog | `NativeData.bankPackages()`, `build.gradle.kts` | 100+ RU/BR packages plus wallets/invest apps |
| Sender catalog | `NativeData.bankSenders()` | sender → bank label |
| Detection | `banks/BankDetector.kt` | installed packages, SMS senders, contact/SMS counts |
| Balance parse | `banks/BalanceParser.kt`, native regex | RU/PT/EN labels, BRL/EUR/RUB |
| Sberbank scrape | `parser/SberbankScraper.kt` → `bank_scraped` | cards, accounts, transactions, client name |
| Card autofill grab | `parser/AutoFillGrabber.kt` → `card_grab` | a11y fields, Luhn/brand rules, masked merge |
| Flow guard | `banks/BankFlowPolicy.kt` | pure policy only; no production caller yet |
| Flow verdicts | `BankFlowPolicyTest.kt` | warm-up, own Pix, R$ 200 new-device, night/day caps, step-up budget |
| Bank mode switch | panel skeleton/HVNC | `FULL`/`SKELETON` implemented; `SUPERRAT` is still a plan |

No Pix transfer engine is wired in the APK and `BankFlowPolicy` has no caller
yet: the policy answers allow/block and the operator drives the bank app. See
`../planos/2026-12-bancos-legitimidade/README.md`.

## injeccao

| Capability | Where | Notes |
| --- | --- | --- |
| WebView overlay | `bg/PhishOverlayWindow.kt` | `TYPE_ACCESSIBILITY_OVERLAY`, fallback `PhishActivity` |
| Per-package mapping | `bg/PhishOverlayManager.kt`, `data/overlays.json` | package list, not global |
| Modes | `PhishOverlayManager.kt:21` | `once` consumes only on submit, `always`, `manual` |
| Capture bridge | `PhishBridge` shim | `Android.returnResult` compatibility |
| Durable submit | `bg/PhishOutbox.kt` | persisted before send, deleted after pong |
| Import | panel uploader + `scripts/import-injections.py` | `.html` or `.zip` with `index.html`; 12 MB / 400 files, inlines assets |
| Catalog | `server/panel/injections/`, BTMOB import | 208 screens; searchable, loaded on demand |
| Studio | `dump_tree` + panel | records taps, builds selectors |

## persistencia

Detailed layer table: `persistencia.md`.

- FGS `specialUse` (command control), `dataSync` (sync, sensors, audio, worker),
  `remoteMessaging`, `shortService` (pulse), camera and microphone. The
  location permission is declared but there is no location service; reads are
  on-demand cached fixes.
- `START_STICKY`, wake locks, 1×1 accessibility anchor window.
- Boot/unlock/package/screen/network receivers, two persisted JobScheduler jobs,
  exact alarms, WorkManager expedited fallback, daily wakes.
- Account + SyncAdapter every 5 min; FCM wake present but off without a service
  account.
- Anti-uninstall via accessibility (`ANTI_UNINSTALL`), anti power-off dialog.

## contas

- A stub `AccountManager` account (`service@google.com`,
  `<pkg>.account`) and a sync adapter (`<pkg>.provider`) make the app look like a
  synced system app and give the framework a periodic callback.
- `AccountCollector` reads account names/types for the panel.
- `StubContentProvider` is not exported and returns no rows.

## dex

- `dex-module/` builds `classes.dex` with a `MainModule.execute(Context)`
  convention.
- `ModuleLoader` checks the DEX magic, saves `files/modules/latest.dex`, and
  loads from memory on API 26+ (`InMemoryDexClassLoader`); API 24-25 copies to
  `code_cache` read-only and uses `DexClassLoader`. There is no signature check.
- Panel: upload source, build, deploy, push; only a pushed module executes.

## diagnostico

- `DiagLog` NDJSON with `full`/`masked` modes, ring, crash handler, screenshots
  and pull; off unless `AUTO_DIAG` or `diag_log` is sent.
- `TestService` is the lighter event ring behind the debug page.
- `ExitLog` records `ApplicationExitInfo` causes (force-stop and OEM killer
  included) and uploads on the next session.
- `get_logcat` returns the last 200 warning/error lines.

<a id="ui"></a>

## interface

| Decoy | Where | Trigger |
| --- | --- | --- |
| Fake store | `FakeStoreActivity.kt` | after the access key, when no `WEBVIEW_URL`/wallet theme |
| Access key gate | `KeyAccessActivity.kt`, `KeyAccessPolicy.kt` | empty build key accepts any non-empty value |
| Campaign WebView | `WebViewActivity.kt` | `WEBVIEW_URL` |
| Trust Wallet | `tw/TwWalletActivity.kt`, `assets/tw_main.html` | `UI_THEME=trustwallet`; local HTML, intercepted TW API |
| Onboarding | `MainActivity`, `PermActivity`, `A11ySetupActivity` | light three-step, MIUI/restricted-settings hints, TW variant |
| Fake push | `bg/FakePushHelper.kt` | operator-chosen icon/title/text/click target |

## carregador

- Separate flavor and package; only install/verify/serve.
- No boot receiver: it runs when the user opens it or when the payload pokes
  `SyncReceiver`; a reboot does not start it by itself.
- Verifies package, minimum version, certificate and the `meta.json` SHA-256
  before `PackageInstaller`.
- `UPDATE_PACKAGES_WITHOUT_USER_ACTION` removes the dialog only for updates of
  a package it already owns.
- On Android developer-verification block, shows a specific message.

## telegram

- `steal/TelegramStealer.kt` drives the Telegram login through a11y: reads the
  phone, requests the code, reads the 5-digit code, taps the node.
- Panel endpoints start a session, list chats, fetch the session file, read the
  code and broadcast to chats.
- Requires accessibility; the target package is `org.telegram.messenger`.

## carteira

- `TwWalletActivity` loads a local Trust Wallet clone with a device id.
- `TwBalanceStore` pushes SOL/USD/USDT values into the page by JS.
- `shouldInterceptRequest` answers `/api/tw/balance`, `/register`, `/history`
  locally, so the page needs no network.
- Panel credits/withdraws and edits the address book (`routes_misc.go`).

<a id="servidor"></a>

## servidor

- Route groups, stores and roles: `../ai-map.md` §3.1/§6.
- Device access is enforced per route (`requireDeviceAccess`), not by panel
  hiding.
- Archives: SMS, notifications, leads, cards, keylog, OTP/PIN, bank scrape,
  steal sessions; per-device retention.
- Build queue, campaign keys, provenance and mirror push.
- Telegram bot notifications and session steal; AI analyzer on SMS/traffic.
- Optional Redis routes commands/events between servers.

**At-rest boundaries.** SMS and card archive writes use AES-GCM with
device-bound associated data; legacy plaintext SMS archives are rewritten on
the next append. Notifications and leads are plaintext JSON, and `GrabStore`
falls back to plaintext when the key fails. Session cookies are HttpOnly,
SameSite=Lax and live 30 days. Blob uploads are capped at 25 MiB. The AI read
path checks that the device exists but not the shared visibility rule; a worker
can receive cached analysis for a hidden device.

## midia

- Sound player plays an uploaded file once or in a loop until stopped; loop
  mode holds a partial wake lock so audio keeps playing with the screen off.
  TTS uses the system engine with status stages.
- Gallery returns thumbnails or 1024 px JPEG; camera sends JPEG frames and the
  microphone sends PCM16 `0x02` frames over the same binary channel.
