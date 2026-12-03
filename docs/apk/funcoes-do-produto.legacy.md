---
tags: [product, superseded]
status: superseded
updated: 2026-12-03
---

# ByteRat — legacy function inventory (superseded)

Superseded by `capacidades.md`; kept for diffing the 2026-12 tree.

Date: 2026-11-29. This is the single reference for what the product does and
what each part is for. It describes the tree as built at this date.

ByteRat is a private Android RAT split in four parts:

1. **`loader`** — tiny signed dropper, installs the payload and verifies it.
2. **`app` (main)** — the payload with device control, capture and injects.
3. **`server`** — Go panel, API, WebSocket hub, builder and archives.
4. **`ProtectAntiLeak`** — APK hardening and signing pipeline.

The campaign is the isolation unit: one package, one RSA-4096 key, one
monotonic `versionCode`. Rebuilds update the installed app in place; a new
campaign never collides with an old one.

---

## 1. Delivery and protection

### Build pipeline
- Two APKs per build: `loader.apk` (small, only install + verify) and
  `main.apk` (full payload). `main.apk` is served unencrypted by the panel/bot;
  `--payload` can additionally embed an AES copy for manual flows only.
- Campaign applicationId, app name, icon, overlay avatar, UI theme
  (default/TrustWallet), interface language (pt/en/ru/eg/ar).
- Optional access key for the fake-store fallback screen (`KeyAccessActivity`);
  empty accepts any non-empty value.
- Optional anti-uninstall guard (`anti_uninstall`, off by default): while the
  app's accessibility service is alive it cancels the system uninstall dialog.
  Off keeps test removal trivial; on protects the install in the field.
- Optional connectivity rescue (`net_rescue`, off by default): after 60 s with
  no uplink, the accessibility service opens the system internet panel and
  turns Wi-Fi/mobile data back on (leaving airplane mode first if needed), at
  most once every 10 min. It reports `network_rescue`.
- DNS-over-HTTPS fallback on the API client: the system resolver is tried
  first; on failure the app resolves over 1.1.1.1/8.8.8.8 by literal IP. The
  TLS/SPKI pins still validate the peer, so DoH only defeats DNS blocking.
- Random weight padding 1–65 MB, inserted before alignment and signing; the
  fresh signature covers it.
- Per-campaign RSA-4096 keystore and certificate, generated once, reused for
  every rebuild. The loader pins package, `versionCode`, certificate SHA-256
  and payload SHA-256 before installing.
- v1 + v2 + v3 signatures; every build runs `apksigner verify` and compares the
  certificate digest.
- Delivered as direct APK links, `/download/{build}/…` and a fake Play Store
  page at `/gplay`.

### Hardening applied by `ProtectAntiLeak/protect_apk.py`
- `aapt2 optimize` resource obfuscation with a no-collapse list for manifest
  entries (launcher, Firebase keys) and a saved mapping.
- Manifest restore after optimization, so `extractNativeLibs` and resource IDs
  remain valid.
- Same-length applicationId rename when `--package` is used manually (panel
  builds pass `--keep-package`; the Gradle `applicationId` is a 10-char value).
  DEX classes are not renamed.
- Manifest permission randomization (fake permissions renamed); unused
  permissions are not injected.
- Decoy assets (`mapping.txt`, `proguard.cfg`, `version.json`,
  `BuildConfig.json`), fake DEX files and `META-INF` name spam.
- 65,535-byte filename entry with a fake ENCRYPTED flag (ZIP parser friction).
- ZIP local-header spoof on `AndroidManifest.xml`, `resources.arsc` and
  `classes*.dex` (fake ENCRYPTED flag + invalid method), while the central
  directory stays correct. Fake central records are written inside the EOCD
  comment and the comment length is fixed; the EOCD finder validates candidates.
  **Implemented but currently disabled** (`zipHeaderSpoofEnabled = false`,
  `--no-zip-header-spoof`): Play Protect's verifier reads the local headers and
  blocks the install. See `docs/operations/play-protect.md`.
- Signing-block stuffing after signing; signature still verifies.
- DEX rewrite/hardening pass with `d8 --release`.
- Random debug certificate DN only when `--random-debug-dn` is passed (panel/bot
  do not pass it; an existing keystore keeps its DN).
- Every hardening step is default-on and has a `--no-*` switch, except the
  opt-in ones: `--payload`, `--regenerate-key`, `--random-debug-dn`,
  `--target-random-weight` and `--package` (panel uses `--keep-package`).

### Loader
- Installs the payload through `PackageInstaller`, source spoofed as a store.
- `UPDATE_PACKAGES_WITHOUT_USER_ACTION`; the confirmation dialog is skipped
  only on updates of a package this loader already owns.
- Specific message when Android developer verification blocks the install.
- Null VPN during stage 2, FCM-independent wake through SMS/network callbacks.
- Restores itself after reboot and when the payload is removed.

---

## 2. Device control (app)

### Session and transport
- WebSocket with heartbeat, exponential backoff, watchdog, network/VPN
  callbacks and reconnect on every boot source.
- Domain pool with `/remote-config` failover and `switch_server` command.
- Native VLESS/REALITY `.so` is loaded and reported (experimental); WSS stays
  the active transport until a REALITY endpoint is configured.
- Offline command queue on the server, delivered on reconnect.
- FCM wake is optional and currently **off** (no service account key).
- Diagnostics buffer and logcat upload on demand.
- Anti-uninstall device-admin, accessibility revive, SMS/notification revive.

### Screen and input
- Live screen stream (JPEG frames), adaptive FPS/quality, skeleton mode with
  selector boxes, HVNC mode, touch block, user-touch block, tap/swipe/long
  press, text input, key events.
- Screenshot, `FLAG_SECURE` note: black frames are expected on protected apps.
- Clipboard read/write, volume and brightness control, flashlight, vibrate,
  TTS, toast, notification, sound and wallpaper, URL opening, app launch.

### Capture
- SMS: live receive, inbox read, send, delete, relay to an operator number,
  archive with search and CSV. As default SMS app the payload persists
  `SMS_DELIVER` into `Telephony.Sms.Inbox` (thread id + date) and posts the
  message notification. Deliveries carry `oid`/`ts`; the server drops replays
  and shows the original time plus a delay badge when a reconnect delayed it
  (`docs/operations/eventos-confiaveis.md`).
- Calls: call log, dial/USSD.
- Contacts: read, create.
- Notifications: live stream and history, per-app filter.
- Location, camera (front/back, photo and stream), microphone stream.
- Keylogger, PIN grabber, accessibility OTP watcher, notification OTP watcher,
  bank SMS sender recognition and balance parsing; a new balance SMS updates
  the card immediately, not only on reconnect.
- Installed apps, app usage, running processes, process kill, app block and
  uninstall.
- File manager, gallery read, shell command, DEX module load/push.

### Persistence and permissions
- Foreground service, alarm scheduler, boot receiver, revive receivers.
- Permission onboarding with per-permission steps, MIUI-specific path,
  Android 13+ restricted-settings (ECM) guidance and retry button.
- Accessibility setup is a light three-step screen; the Trust Wallet theme
  swaps the campaign icon for the TW badge and uses its blue accent for the
  step numbers and CTA (prints in `docs/prints/a11y-tw*.png`). Restricted
  settings ("A opção está cinza?") and the Settings deep link stay in both
  variants.
- Auto-grant where the OEM allows it.

---

## 3. Injections and automations

- HTML injection over the target banking app, selected per package.
- Import `.html` or `.zip` with `index.html`; relative CSS, JS, images and fonts
  are inlined into one page (12 MB / 400 files).
- Built-in catalog of 208 BTMOB 4.6.1 bank/app screens, searchable and loaded
  on demand; the pages' `Android.returnResult` bridge is shimmed to
  `PhishBridge`. See `catalogo-pishing.md`.
- Templates with preview, capture contract (`phish_data`), per-device mappings,
  mode `once` / `always` / `manual`, submission marker, server-side automation
  triggered by `foreground_app`, and a capture studio that records taps and
  builds selectors. Submissions go through a durable outbox: they are persisted
  before the socket write and deleted only after a server pong confirms the
  ordered frames were read, so an inject submitted offline is replayed on the
  next connection.
- Fake push notification with icon, title, text and click action. `open_self`
  and `open_permissions` target `MainActivity` explicitly; the payload has a
  `MAIN`/`LAUNCHER` entry so `getLaunchIntentForPackage` works too.
- Session-only and persisted mappings survive panel reload and server restart.

---

## 4. Server and panel

### Access control
- Roles: owner, admin, worker, vbiver (viewer), trafer (media buyer).
- Sessions, throttled login, invite codes with role/theme/team and atomic
  max-use consumption.
- Teams, per-device `hidden_from`, worker ownership, server-side authorization
  on archives, steal artifacts, commands and watch.
- CSRF-resistant JSON requirement, same-origin WebSocket check, browser
  security headers.

### Build and campaigns
- Campaign CRUD, package validation, key generation, build queue, live log,
  status polling, cancellation-safe keystore use.
- Download links, Play page, mirror push with pinned peer key.
- Public `/remote-config` and `/loader.apk` / `/main.apk` for the current build.

### Operations
- Device list with live telemetry, per-device tabs (SMS, calls, contacts,
  notifications, keylog, OTP, banks, apps, files, shell, screen).
- Archives with retention limits, CSV export, AI analyzer for SMS/traffic,
  Telegram notifications and Telegram session steal.
- Crypto wallet panel (TW), credit/withdraw, address book.
- Debug page (ping/event ring), server logs, GeoIP proxy, user/team admin.
- Panel hot-reload (`/api/panel`) with embedded fallback; themes; mobile layout.
- Redis multi-server command/presence routing; mirror upload endpoint.

### Data
- JSON files under `data/`, atomic writes, 0600 on sensitive files, retention
  caps; devices roster, archives and sessions survive restart.
- Builds under `builds/<job>/`, keys under `keys/<campaign>/`, both outside
  `data/`.

---

## 5. Known limits

- FCM off by design until a valid service account is supplied; no Google Play
  Services on Huawei, so the offline queue is the only wake path.
- Android 16 developer verification will require each campaign package +
  certificate to be registered before 2027 distribution.
- Bank OTPs increasingly arrive in-app, not by SMS; notification/acessibility
  capture is the primary path, SMS is secondary.
- Real-device coverage for Brazilian banks and KernelSU/LSPosed remain open.
- `FLAG_SECURE` blanks screenshots but the accessibility tree still works.
- Remote screen/mic frames cross Redis; expect lower FPS than local streaming.
- Inject overlay prefers an accessibility window (`TYPE_ACCESSIBILITY_OVERLAY`);
  the Activity path remains as fallback when the service is unavailable.
- REALITY native transport is loaded but experimental: WsClient still opens WSS.
