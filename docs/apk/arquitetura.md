---
tags: [apk, architecture, canonical]
status: active
updated: 2026-12-03
---

# Architecture and trust boundaries

The product is a chain of small artifacts, not one monolith. Each layer exists
because the layer before it cannot do the next job safely or cheaply.

## 1. Build topology

```
campaign (package, RSA-4096 key, versionCode)
        │
        ├── loader.apk  ── installs, verifies, survives removal
        │      └── pins package + version + cert SHA-256 + payload SHA-256
        │
        └── main.apk    ── payload, signed with the same campaign key
               ├── classes.dex        Kotlin/R8
               ├── lib/*/cc_native.so JNI blob: URL, banks, senders, paths
               ├── assets/tw_main.html wallet decoy
               └── res/overlay/*      campaign icon and avatar (source: `app/src/overlay/res`)
```

The loader never stores the payload encryption key from `--payload`; the panel
serves `main.apk` unencrypted and the AES copy is a manual-flow extra only.

### Identity matrix

| Field | Source | Rule |
| --- | --- | --- |
| loader `applicationId` | `-PLOADER_PKG`, `com.` + random 10 chars | new value per campaign; classes stay in `com.bytrat.core` |
| payload `applicationId` | campaign `APP_PKG` | fixed per campaign; rebuild updates in place |
| `versionCode` | campaign store, monotonic | loader rejects a server version lower than its baked target |
| signing key | `keys/<campaign>/` | RSA-4096; both APKs share it for the signature permission |
| certificate pin | `MAIN_CERT_SHA256` in the loader | install aborts on mismatch |
| payload pin | `meta.json.sha256` + on-disk SHA-256 | install aborts on mismatch |
| label/icon | campaign avatar/icon | copied into both manifests and launcher resources |
| `versionName` | `1.0.<versionCode>` | informational only |

The loader’s `SyncReceiver` is protected by
`${loaderPackage}.permission.SYNC` (`signature`). The payload holds the same
key, so only the campaign can poke it.

### Build flags (APK behavior, not permissions)

| Flag | Default | Effect |
| --- | --- | --- |
| `PERM_NOTIF` | off | requests notification-listener onboarding |
| `PERM_ACCESS` | off | requests accessibility onboarding |
| `PERM_OVERLAY` | off | requests `SYSTEM_ALERT_WINDOW` |
| `PERM_LOCATION` | off | adds the location step |
| `AUTO_GRANT` | off | hides known-done cards and can skip steps while accessibility is up; manual steps still surface |
| `ANTI_UNINSTALL` | off | accessibility cancels the system uninstall dialog |
| `AUTO_DIAG` | off | starts the NDJSON diagnostic log on first launch |
| `NET_RESCUE` | off | accessibility turns connectivity back on |
| `UI_THEME` | `default` | `trustwallet` swaps the end screen and wallet |
| `WEBVIEW_URL` | empty | end screen opens a campaign URL instead of the decoy store |
| `LANG` | `ru` | one of `ru/pt/en/eg/ar`; UI packs exist for pt/en/eg/ar |

## 2. Layers and trust

| Layer | Path | Trust boundary | Lifecycle |
| --- | --- | --- | --- |
| Loader | `app/src/loader/` | exported launcher, signature permission to payload | user installs/removes manually; the payload can poke it with a signature sync intent |
| Payload base | `app/src/app/` | campaign signature, no exported payload activity except the launcher | updated by loader, replaced on new campaign |
| Accessibility bridge | `bg/UiAssistBridge.kt` | system BIND_ACCESSIBILITY_SERVICE | dies with process; revived by boot/restart paths |
| Notification listener | `perms/NotifyService.kt` | system BIND_NOTIFICATION_LISTENER_SERVICE | same |
| Screen/control | `screen/`, `CommandHandler.kt` | device WS; no device secret, UI WS has session + origin check | per-command |
| Native blob | `src/main/cpp/` | data is XOR-split, not a crypto boundary | static |
| DEX module | `dex/`, `dex-module/` | app-private file; DEX magic checked, no authenticity check | per process |
| Overlay assets | `res/overlay/`, `assets/` | campaign input; active WebView HTML, JS enabled | static |
| Build pipeline | `ProtectAntiLeak/` | host-side; not shipped | per build |

The XOR key is split across two noinline function pairs; `native_impl.c:8-33`
is the derivation overview, and the second pair is defined later. The 16 bytes
are never contiguous in `.so`. The bank list, sender list, balance regex,
server URL and package name all live in that blob.

<a id="ui"></a>

## 3. Components

Full export audit: `superficie-exportada.md`. Summary:

- **Exported by need:** payload and loader launchers, SMS/MMS receivers,
  headless SMS responder, boot/reset/revive/phone-state receivers, both job
  services, notification listener, accessibility service and their system
  bind permissions.
- **Not exported:** every activity other than the two launchers, all overlay,
  capture, VPN, account, FCM and DEX services.
- **Guards:** platform signature permissions for SMS, jobs, notifications and
  accessibility; campaign signature permission for the phone-state trigger,
  loader sync and accessibility setup activity. Mixed-source receivers are
  intentionally open and filter the action in code.

`AndroidManifest.xml` is the contract. A new `exported="true"` component enters
`superficie-exportada.md` before merge.

## 4. Permissions by purpose

The payload declares 47 permissions. Grouped:

| Purpose | Permissions |
| --- | --- |
| Transport | `INTERNET`, `ACCESS_NETWORK_STATE`, loader `SYNC` |
| SMS/telephony | `READ_SMS`, `RECEIVE_SMS`, `SEND_SMS`, `RECEIVE_MMS`, `RECEIVE_WAP_PUSH`, `READ_PHONE_STATE`, `READ_PHONE_NUMBERS`, `CALL_PHONE`, `READ_CALL_LOG` |
| Capture | `CAMERA`, `RECORD_AUDIO`, `READ_CONTACTS`, `WRITE_CONTACTS`, `READ_MEDIA_IMAGES`, `READ_MEDIA_VISUAL_USER_SELECTED`, `READ_EXTERNAL_STORAGE` (maxSdk 32), `ACCESS_FINE_LOCATION`, `ACCESS_COARSE_LOCATION`, `ACCESS_BACKGROUND_LOCATION`, `ACTIVITY_RECOGNITION` |
| Persistence | `FOREGROUND_SERVICE*` (specialUse shared), `RECEIVE_BOOT_COMPLETED`, `WAKE_LOCK`, `SCHEDULE_EXACT_ALARM`, `USE_EXACT_ALARM`, `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`, `KILL_BACKGROUND_PROCESSES` |
| System/UI | `SYSTEM_ALERT_WINDOW` (shared), `POST_NOTIFICATIONS`, `VIBRATE`, `SET_WALLPAPER`, `WRITE_SETTINGS`, `MODIFY_AUDIO_SETTINGS`, `BLUETOOTH_CONNECT`, `GET_ACCOUNTS`, `WRITE_SYNC_SETTINGS`, `REQUEST_DELETE_PACKAGES`, `QUERY_ALL_PACKAGES` |
| Loader only | `REQUEST_INSTALL_PACKAGES`, `UPDATE_PACKAGES_WITHOUT_USER_ACTION` |

Unused permissions are not injected by the hardening pass; fake permission names
are randomized only when they already exist.

## 5. Data at rest on device

| Store | Name | Contents |
| --- | --- | --- |
| prefs | `device_identity` | install UUID, FCM token (device-protected storage) |
| prefs | `sms_store` | relay number, pending SMS outbox, last id |
| prefs | `phish_outbox` | durable inject submissions |
| prefs | `remote_config`, `spki_pins` | domain pool and TLS pins |
| prefs | `rat_prefs`, `vpn_store`, `screen_waker`, `pending_perm_v2` | capture state, VPN schedule, wake stamp, pending permission |
| prefs | `app_blocker`, `alarm_adaptive`, `pulse_state`, `pin_grabber_cache`, `tw_balance`, `diag_log` | per-feature state |
| files | `files/modules/latest.dex` | pushed DEX module |
| files (device-protected) | `exit_log.txt` | process-death black box |
| files | `files/…` (OkHttp cache) | transient |
| cache | temporary sound playback files | transient |

No external storage is required. `allowBackup=false`.

<a id="servidor"></a>

## 6. Device protocol

`WsClient` derives the scheme from the configured URL and opens
`<ws|wss>://<domain>/ws?role=device`, sends a `hello` with model, Android
version, worker nick, theme, permission flags and accessibility state, then
exchanges JSON commands, JSON input and binary screen/camera/mic frames. The
server keeps the offline command queue; the app keeps durable SMS and phish
outboxes, sends entries first and deletes them only after the matching
application-level pong (`WsClient.kt:897-969`).

Domain failover uses `/remote-config`, lazy rotation after failure, first-use
SPKI pin and `switch_server`/`repin_domain` commands. DoH is a resolver fallback
only; TLS/SPKI still validates the peer. A changed leaf key is a pin mismatch;
`repin_domain` or a stored-pin reset path clears it.

## 7. Invariants

- Loader and payload share the campaign key; rotating it needs a reinstall plan.
- Never publish `main.apk` without `meta.json` hash, cert pin and signature
  verify (`builder.go:555-590`).
- The loader blackhole VPN is waited on before the payload opens the socket,
  but the wait is bounded and can time out (`App.kt:208-253`).
- `targetSdk` stays 34 until the boot `dataSync` FGS path is revisited.
- Payload classes stay in `com.bytrat.core` even when `applicationId` is
  randomized; relative manifest names resolve against the fixed namespace.
- Only the launchers, the signature-guarded loader receiver and the documented
  system-bound components are exported.
- A new permission is either used by a mapped module or not declared.
