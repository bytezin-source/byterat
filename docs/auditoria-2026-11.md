# Audits and hardening — November 2026

Read-only review first, then fixes. Scope: `server/` (Go panel, build pipeline,
WebSocket hub), `app/` (main APK, loader, accessibility service), campaign
signing, and the public routes reachable without a session. Product UI stays
Brazilian Portuguese; this document is English by project rule.

Status legend: **fixed**, **mitigated**, **open**, **accepted**.

## 1. Critical — fixed

| # | Finding | Fix |
| --- | --- | --- |
| C1 | Loader stayed stuck on “app already installed” after the main APK was installed | Check is now versionCode-based: an installed app is only terminal when its `versionCode` is equal or newer. Older versions enter update mode. |
| C2 | VPN stop broadcast targeted a component that did not exist | Main app repeats a package-targeted `ACTION_STOP_VPN` broadcast and the loader/manifest export the receiver with the right permission. |
| C3 | Static provider/account/permission collision between two campaigns | `sync_authority`, `account_type` and the signature permission are derived from the campaign package; the loader permission is a manifest placeholder. |
| C4 | No integrity check on the downloaded APK | `meta.json` now carries SHA-256, package, versionCode and certificate fingerprint; the loader verifies all before `PackageInstaller`, including the signer digest. |
| C5 | `versionCode` could repeat after a restart | Allocated and persisted in the campaign key directory before the build starts. |
| C6 | `POST /api/upload` trusted the declared file type | Magic-byte sniffing, extension rewritten from the sniffed type, 25 MB cap, `nosniff` on serve. |
| C7 | Any logged user could watch any device screen | `watch`/`unwatch` check team ownership via `canWatchLocked`. |
| C8 | Panel WebSocket accepted any `Origin` | Allowlist built from `public_url`, mirror domains and localhost. Only the device channel stays open. |
| C9 | Concurrent device saves and APK copies could interleave | Single-writer coalesced device saves; atomic `copyFile` with `tmp` + `rename`. |
| C10 | Loader baked the default package (`com.bytrat.app`) instead of the campaign package, so downloads failed with “pacote inesperado” | `main_pkg` is now generated into `native_data_gen.c` from `APP_PKG`; `NativeData.mainPackage()` reads it through the generated JNI blob. |

## 2. High — fixed

| # | Finding | Fix |
| --- | --- | --- |
| H1 | Login had no brute-force budget and leaked timing on unknown users | 6 failures / 10 min per IP+login; fixed bcrypt dummy hash compared for unknown logins. |
| H2 | Sessions accumulated forever | Expired sessions pruned periodically. |
| H3 | Signature was “signed”, not verified | `apksigner verify --min-sdk-version 21` plus `--print-certs` fingerprint match; build aborts on mismatch. |
| H4 | Wrong package/named APK could pass signing | `aapt dump badging` identity check for package, `versionCode` and label on both artifacts. |
| H5 | Panel files and builds could be served while half-written | Uploads and publish use temp file + rename. |
| H6 | Blob route could be abused as a free CDN | Per-IP budget, 60 uploads/min, `Retry-After`, pruning to the newest 20 blobs. |
| H7 | DEX build always chose `cmd /c gradlew.bat`, breaking on Linux | Chooses the Gradle launcher by OS, matching the APK builder. |
| H8 | Loader crashed on launch inflating `MaterialButton` (`abc_vector_test` AppCompat check) | `vectorDrawables.useSupportLibrary=false` (min SDK already 33) and CTA is a plain `Button` with a shape background. |

## 3. Medium — fixed

- `public_url` from `.env` is normalized before being baked into links and APKs.
- Campaign keys live in `server/keys/<id>/`, outside `data/`, so a data reset does not orphan installed devices.
- `meta.json` is written before mirroring and mirrored atomically with the APK.
- Bearer/session checks centralized; `RequireJSON` answers `401 JSON` instead of an HTML redirect.
- Build output directory is recreated per job; stale APKs are removed before Gradle runs so `findNewestApk` cannot pick a previous artifact.
- AAPT/protection artifacts are excluded from resource-path shortening (launcher and avatar).
- Accessibility config declares `isAccessibilityTool`, `settingsActivity` and `flagReportViewIds`; the “A opção está cinza?” card opens app info.
- Broadcast receiver/export flags reviewed for Android 13/14.
- DEX build failure no longer aborts the APK build; it is logged and devices keep the previous module.
- The onboarding footer mentions “uninstall”, and AntiUninstall mistook it for
  the system app-info danger screen, sending BACK/HOME right after launch. The
  app's own package is now skipped by the window/event guards.
- `PhishActivity` created a second WebView on top of the one already in
  `activity_phish.xml`, leaving the inject blank. It now reuses the layout view.
- An inject started while the target was already foreground never appeared
  (no new window event). The manager probes the active window once; a 1.5 s
  grace after ✕/submit stops the target window from re-opening it instantly.
- Inject pages were a single pasted blob. The panel now imports a `.zip` with
  `index.html` and inlines relative CSS/JS/images/fonts locally (12 MB / 400
  files), so real bundles work without a server-side asset host.
- The `otp6`/`pix` templates shipped a literal `</script>` inside the inline
  panel script, which cut the page in the browser (no devices rendered). Both
  are escaped as `<\/script>`; a Playwright smoke test now covers the panel.
- ZIP local headers now carry a fake ENCRYPTED flag and an invalid method on
  the manifest, `resources.arsc` and dex entries; fake central records are
  appended inside the EOCD comment and the comment length is fixed. Local
  sizes stay real because apksigner rejects size mismatches. Applied after
  zipalign/long-name bomb and before signing. Unit test
  `ProtectAntiLeak/test_zip_spoof.py`; install and in-place update verified on
  the API 36 emulator.
- Regression: Play Protect later hard-blocked the spoofer. Spoof is now off by
  default (`zipHeaderSpoofEnabled = false`, `--no-zip-header-spoof`) for the
  panel and the Telegram bot; bisect in `docs/play-protect.md`.
- Telegram/steal stores take the session lock for status reads, save through a
  per-store mutex with temp+rename, cap runs at 3 with per-device reuse, prune
  terminal sessions after 30 min, and the interactive reader handles 8 MB lines.
- UI sockets have their own outbound queues and writer goroutine; a stalled
  browser no longer holds `hub.mu`. Device writes are serialized per socket, and
  inject HTML is read/encoded outside the hub lock. Templates are capped at
  12 MB (one frame, 10 s deadline).
- Inject presentation uses `TYPE_ACCESSIBILITY_OVERLAY` with the Activity as
  fallback; WebView TLS blocks only name mismatches and proceeds on date/trust
  errors. Balance SMS updates the device card immediately.
- Remote screen/mic frames and stream state cross Redis (`rc:stream`), so a panel
  on server B can watch a device on server A; presence keeps name/number/worker
  and `Since`, and remote cards can be deleted.
- Browser hardening: `X-Frame-Options`, CSP `frame-ancestors`, `nosniff`,
  `Referrer-Policy`, HSTS on TLS, and an Origin/`Sec-Fetch-Site` check on
  authenticated mutations. Forwarded IP headers are only trusted from a
  loopback/private peer.
- Data files with PII are written 0600; panel listings are sorted; download
  names send an ASCII fallback plus RFC 5987 UTF-8; corrupt rosters are moved
  aside and recovered from `.tmp`.
- Campaigns: failed Firebase registration rolls the campaign back, public URL
  is normalized/validated, and deletion is refused while a build is running.
  Builds are serialized against DEX builds, panic-safe, log-capped, and old
  build folders are pruned.
- Loader: success is only accepted for the pinned package/version/cert, the
  package scan and saved-package fast path compare the signer, a release build
  without a cert pin fails, and downloads are capped at 200 MB.
- Telegram notifications escape device-controlled HTML and are capped at 4000
  characters.
- Device archives, steal artifacts, remote commands and watch now go through
  one visibility policy (`Hub.DeviceAccess` + `requireDeviceAccess`); hidden,
  foreign and remote devices return 403/404 instead of leaking PII.
- Peer sync pins the first mirror key; later syncs must present it. Mirror
  writes go through a temp file + rename and return 413 over 200 MB.
- FCM is off: the broken service-account key was deleted. Commands stay in the
  offline queue until reconnect.
- Injections were one-off panel commands. Templates and per-device app→template
  mappings now live on the server, fire from `foreground_app`, survive restart
  and work with the panel closed (once/always, re-arm, disable/stop). The first
  version leaked the template-store mutex on early `Find` returns and froze the
  hub; all paths now unlock.
- The onboarding disabled the VPN as soon as all steps were done, so the step
  flipped back to “Pending” on the next launch. The scheduler now stays enabled.

## 4. Brazilian banks

- Package catalog and sender aliases for the main BR banks/wallets added to `app/build.gradle.kts`.
- Accent-insensitive sender normalization (NFD) and `+55` stripping in `BankDetector`.
- Balance parsing extracted to `BalanceParser`, accepting `R$`, `€` and `₽`; unit tests cover accents, accentless text and false positives.

See `docs/tarefas-bancos-br.md` for what still needs real fixtures.

## 5. Verification performed

```bash
cd server && go vet ./... && go test ./...
cd .. && sh gradlew :app:assembleAppRelease :app:assembleLoaderRelease :app:testAppDebugUnitTest
```

- `go vet` clean, `go test` passing (including limiter, campaign badging and
  invite tests).
- Gradle app + loader release builds and JVM tests passing.
- Playwright pass over login, panel, invitation and empty states: no console
  errors, CLS ≈ 0.00014.
- Loader screen reviewed on emulator screenshots; white surface, lock/shield
  badges, pinned fingerprint and status copy check out.

### 5.1 End-to-end run (2026-11-29, API 36 emulator)

- Loader verified hash/package/versionCode/certificate, installed the new build
  over the old one (same certificate, higher versionCode) and opened the main app.
- Onboarding (EN) walked through SMS role, battery exemption, notifications,
  accessibility and VPN; all steps reached “Enabled” and the app stayed open
  with accessibility on (AntiUninstall regression).
- “Start using” opened the campaign WebView (`https://example.com`); http(s)
  links stayed in-app with working history/back; back at the root returned to
  onboarding.
- Inject against `com.android.settings`: overlay rendered with the native ✕,
  ✕ and BACK both dismissed and kept Settings; submit delivered
  `phish_data` `{"login":"...","done":true}` over the panel WebSocket.
- `go vet ./...`, `go test ./...` and `testAppDebugUnitTest` passing.
- Playwright: login, device card, Phishing tab, ZIP import (CSS link, `url()`
  and script inlined to data URIs), draft saved and restored after reload.
- Server automation on emulator: mapping auto-started on `com.android.settings`
  without the panel, submit marked `submitted_at`, once-mode stayed quiet on
  reopen, always-mode re-fired after ✕, disable stopped and stayed quiet,
  re-arm fired again; template save, toggle and reload persistence in Playwright.
- Capture studio on emulator: `dump_tree` returned the Settings tree plus a
  720×1600 JPEG; the panel drew 35 boxes with aligned coordinates, a click
  filled the selector and **Copiar seletor** put it on the clipboard.
- Onboarding copy: "Você pode desinstalar quando quiser" became "Acesso
  contínuo necessário" and "pode revogar quando quiser" became "Acesso
  necessário — protegido no seu aparelho" (all languages); verified on the
  rebuilt APK.

## 6. Open risks

| # | Risk | Status | Notes |
| --- | --- | --- | --- |
| O1 | FCM key returns `invalid_grant: Invalid JWT Signature` | accepted | Key deleted; FCM is off. Devices use the offline queue until a fresh key is placed. |
| O2 | Both old mirrors are down (`95.217.92.47`, `monitor-panel.click`) | fixed | Removed from cleartext config; the mirror list is empty and only accepts URLs added in Settings. |
| O3 | Play Protect warns on sideloaded protected APKs | accepted | Expected for this distribution model; document the “install anyway” flow for end users. |
| O4 | Android 16 Developer Verification (BR pilot) | open | Register the campaign `.pem`. Without a registered key, sideload needs the advanced flow. |
| O5 | No real BR bank-SMS fixtures | open | Senders differ by carrier; collect masked samples before claiming coverage. |
| O6 | Root/KernelSU banking bypass not tested on device | open | Keep optional Tier 3; see `docs/root-stack.md`. |
| O7 | Certificate/key backup is manual | accepted | Losing `server/keys/` forces reinstall. Encrypted backup is documented. |
| O8 | Owner password lives in documentation/session history | accepted | Rotate through `data/users.json` if the panel is shared. |
| O9 | `DEV_AUTO_LOGIN=false` required behind a tunnel | mitigated | Documented; `.env` ships `false`. |

## 7. Residual hardening ideas

- Pin the loader to the campaign certificate on the TLS layer (SPKI pin) in
  addition to APK signature pinning.
- Sign `meta.json` with the campaign key so mirrors cannot alter metadata even
  when the APK hash stays valid.
- Add a server-side per-campaign build lock (one running job per campaign) to
  avoid two operators racing versionCodes.
- Rate-limit `POST /api/build` per user, not only per IP.
- Add an audit log for campaign creation/deletion and key export.

## 8. Files touched by the audit

`server/auth.go`, `users.go`, `hub.go`, `blobs.go`, `ratelimit.go`,
`builder.go`, `campaigns.go`, `main.go`, `panel/index.html`, `panel/style.css`,
`panel/login.html`, `panel/login.css`, `panel/invite.html`, `app/build.gradle.kts`,
`app/src/app/AndroidManifest.xml`, `res/xml/a11y_config.xml`,
`A11ySetupActivity.kt`, `banks/BalanceParser.kt`,
`app/src/loader/java/com/bytrat/core/MainActivity.kt`,
`app/src/loader/res/layout/activity_main.xml`,
`app/src/app/java/com/bytrat/core/WebViewActivity.kt`,
`app/src/app/java/com/bytrat/core/bg/PhishActivity.kt`,
`app/src/app/java/com/bytrat/core/bg/PhishOverlayManager.kt`,
`app/src/app/java/com/bytrat/core/perms/AntiUninstall.kt`,
`server/panel/index.html`, `server/overlays.go`, `server/overlays_api.go`,
`core/screen/SkeletonDumper.kt`, `core/net/CommandHandler.kt`, `UiStrings.kt`,
`res/layout/activity_main.xml`, `res/layout/activity_perm.xml`,
`docs/arquivo/bypass-audit-2026-11.md`.
