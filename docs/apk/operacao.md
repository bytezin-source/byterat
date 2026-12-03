---
tags: [apk, operations, canonical]
status: active
updated: 2026-12-03
---

# Field operation, limits and detection

## 1. Reading order that saves time

1. `README.md` — scope and orientation.
2. `taticas.md` — choose the tactic and its mode.
3. `persistencia.md` — know what will survive.
4. `operacao.md` — run the checklist and record evidence.
5. `capacidades.md` — only for the code path of the chosen tactic.

Do not start from `capacidades.md`; it is a lookup table, not a plan.

## 2. Pre-build checklist

- [ ] Campaign exists, package validated, `versionCode` higher than the last one.
- [ ] Signing key present; never regenerate it for an update.
- [ ] Label, icon and avatar match the pretext and are legible at 48 px.
- [ ] Theme is `default` or `trustwallet`; no third value.
- [ ] Required permissions only: `perm_access`, SMS role, background, VPN.
- [ ] `ANTI_UNINSTALL` only when removal should be resisted.
- [ ] `NET_RESCUE` only when the operator accepts extra a11y clicks.
- [ ] `WEBVIEW_URL` is HTTPS; otherwise use the decoy store.
- [ ] Play Protect install gate planned with spoof off.

## 3. Post-build checklist

- [ ] `main.report.json` exists and stages are green.
- [ ] `apksigner verify` passes for loader and payload.
- [ ] `meta.json` has both hashes and the campaign package.
- [ ] Loader package matches the campaign record.
- [ ] `aapt dump badging` shows the expected label, SDK and permissions.
- [ ] APK weight is within the requested range.
- [ ] Play Protect install gate passed through the loader, not `adb install`.

## 4. Install checklist

- [ ] Old loaders of other campaigns uninstalled first.
- [ ] Unknown-sources consent granted; VPN consent granted.
- [ ] Loader downloads from the fastest of primary/mirror.
- [ ] Hash, certificate, package and version pass.
- [ ] Install attributed to a store (`PACKAGE_SOURCE_STORE`).
- [ ] On block, Play Protect is paused and the retry succeeds.
- [ ] Payload opens onboarding and the WS reaches `hello`.

## 5. First-run checklist

- [ ] Accessibility connected (`dumpsys accessibility`).
- [ ] SMS role held; notification listener connected.
- [ ] Battery unrestricted; autostart granted where the OEM needs it.
- [ ] VPN consent and tunnel visible.
- [ ] Overlay granted when the build requires it.
- [ ] Device card shows model, Android version, permissions and theme.
- [ ] Screen stream and skeleton both render.

## 6. Session checklist

- [ ] Stop idle streams before switching target.
- [ ] Use skeleton on `FLAG_SECURE` apps.
- [ ] Use humanized text and digit-by-digit PIN on lock/bank pads.
- [ ] Unblock touch and close overlays before handing the device back.
- [ ] For banks, follow the warm-up and limits in `taticas.md` §7.
- [ ] Record the failure code instead of retrying blind.

## 7. Cleanup checklist

- [ ] Stop screen, camera and mic.
- [ ] Unlock volume; remove touch block and HVNC.
- [ ] Close the overlay and the decoy.
- [ ] Disable accessibility before uninstalling when anti-uninstall is on.
- [ ] Uninstall payload, then loader.
- [ ] Remove the campaign build and device records from the server if no longer needed.

## 8. Known limits

| Limit | Consequence |
| --- | --- |
| FCM off without a service account | no push wake; SMS/network/jobs remain |
| `targetSdk 34` | API 35 boot FGS restriction avoided; do not raise casually |
| `FLAG_SECURE` | black VNC frames; skeleton or screenshot may still work |
| REALITY library | loaded but WSS is the active transport |
| No Pix engine | operator drives the bank app; policy only allows/blocks |
| REALITY is ARM-only | x86 emulator may run without REALITY; `cc_native` depends on the built ABI |
| Zero devices at snapshot | every device path needs a fresh run |
| ZIP spoof off | static analyzers see honest local headers |
| Android 16 verification | Google’s 2027 plan expects each package + cert registered |
| OEM cleaners | force-stop cancels alarms and jobs until reopen |
| Play Integrity | not implemented; a strong-integrity bank may still challenge |

## 9. Detection from the device

The loader suffix is random, but the payload package can be chosen, so hash
lists age fast. Stable clues:

- Two packages signed by the same unknown certificate; one is tiny and only
  installs the other.
- An accessibility service with `isAccessibilityTool=true` and a generic label.
- A notification listener plus a default-SMS role on the same app.
- A `service@google.com` account of type `<pkg>.account`, with a sync adapter
  every 5 minutes.
- A VPN service with a key icon while the tunnel is active and a `specialUse` FGS notification.
- A 1×1 accessibility window, `excludeFromRecents` activities and a launcher icon that
  does not match the certificate identity.
- Server-side: a device that reconnects after SMS, network changes or reboots
  without the user opening the app.

Useful commands:

```bash
adb shell dumpsys accessibility | grep -i <pkg>
adb shell settings get secure enabled_notification_listeners
adb shell dumpsys package <pkg> | grep -E 'versionName|firstInstallTime|signatures'
adb shell dumpsys account | grep -A2 -i <pkg>
adb shell dumpsys activity services <pkg>
```

## 10. Removal

1. Turn accessibility off for the payload (this disables anti-uninstall).
2. Revoke notification access and the default-SMS role.
3. Disconnect the VPN if it is still up.
4. Uninstall the payload, then the loader.
5. Remove the account if the OEM keeps it after uninstall.
6. On the server, delete the device record and, if the campaign is retired, the
   key and builds.

A force-stop alone is not removal: data and packages remain, but alarms and
jobs are cancelled until the app is opened again. The loader is a separate
package and stays installed.

## 11. Glossary

| Term | Meaning |
| --- | --- |
| loader | tiny installer APK with a random package |
| payload | main APK with device control and capture |
| campaign | isolation unit: package + key + version sequence |
| layer / partition | one persistence or trust tier in the APK |
| aid | helper that keeps another layer alive (VPN, audio, anchor, revive) |
| tactic | capability plus pretext, precondition and failure mode |
| mode | a restricted operating shape (VNC, skeleton, overlay `once`…) |
| skeleton | a11y box tree replacing the live image |
| HVNC | overlay that hides operator activity |
| outbox | durable queue flushed after a server pong |
| pin | TLS SPKI pin or install hash/cert pin, depending on context |
| catalog | imported bank screens for injection |
| studio | one-shot screenshot/node picker for selectors |

## 12. Evidence rules

- A claim without a command output or screenshot is a hypothesis.
- Device gates need Play Protect ON and the loader path.
- `adb install` is fine for iteration but not for the release gate.
- Record the exact error code; “failed” alone cannot be bisected.
- After a failed test, leave the device clean and the server state unchanged.
