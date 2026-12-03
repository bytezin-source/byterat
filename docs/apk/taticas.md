---
tags: [apk, tactics, canonical]
status: active
updated: 2026-12-03
---

# Tactics and modes

A tactic is a capability plus its pretext, preconditions and failure mode. The
same command can be safe in one mode and noisy in another; the mode table is
part of the tactic, not a preference.

## 1. Delivery and pretext

| Tactic | Mechanism | Precondition | Artifact / signal | Limit |
| --- | --- | --- | --- | --- |
| Sideload with store optics | loader installs through `PackageInstaller`, `PACKAGE_SOURCE_STORE` | unknown-sources consent + VPN consent | install dialog attributed to a store | Android may still show the installer sheet on first install |
| Campaign branding | label, launcher icon, round icon, overlay avatar | campaign fields | icon and name match the pretext | a bad 512 px icon is obvious on the launcher |
| Fake store fallback | `KeyAccessActivity` → `FakeStoreActivity` | no `WEBVIEW_URL`, theme not `trustwallet` | “Aguarde 12 horas” cards for games/VPN | buttons are cosmetic; only the key screen gates |
| Access key | `KeyAccessPolicy` | `ACCESS_KEY` optional | wrong key stays in the field | empty key accepts anything non-empty |
| Trust Wallet decoy | local `tw_main.html`, TW badge on onboarding | `UI_THEME=trustwallet` | wallet balance, history, address book | no real chain calls; panel pushes values |
| Campaign WebView | `WebViewActivity` | `WEBVIEW_URL` | arbitrary http/https page with campaign chrome | cleartext still follows the network security config |
| Language match | `LANG=pt/en/eg/ar` | build field | UI in the victim’s language | `ru` falls back to pt at runtime |
| Play Protect recovery | open Play Protect home/security settings and retry | install blocked | “Abrir Play Protect” then “Já pausei — tentar de novo” | operator must pause verification manually |

## 2. Permission acquisition

| Tactic | Mechanism | Precondition | Signal | Limit |
| --- | --- | --- | --- | --- |
| SMS role | `RoleManager` request for default SMS | Android 10+ | system role dialog | user can keep the old default |
| Accessibility | three-step screen, MIUI/restricted-settings hints, deep link | `PERM_ACCESS` | service appears in Settings | force-stop clears it; OEM may hide restricted settings |
| Notification listener | onboarding card + system list | `PERM_NOTIF` | notification access granted | not available on some OEM profiles |
| Overlay | `SYSTEM_ALERT_WINDOW` request | `PERM_OVERLAY` | “display over other apps” | not required for a11y overlay path |
| Battery/autostart | `BackgroundKeeper`, vendor intents | always in background step | battery unrestricted, autostart on | OEM screens vary; MIUI opens a different page |
| VPN consent | loader step and `MainVpnService` | manual flow; `AUTO_GRANT` can skip the step | key icon while tunnel is up | user can revoke; scheduler waits for consent |
| Location | runtime permission | `PERM_LOCATION` | location step | coarse is enough for a fix |
| Auto-grant | `AutoGrantHandler` clicks system dialogs | `AUTO_GRANT` | steps self-complete | yields to anti-uninstall on purpose |

Typical order is accessibility → SMS → background → VPN → location → overlay,
with the decoy only after every required step. `AUTO_GRANT` hides cards already
satisfied and can skip the VPN step; manual steps still surface. A skipped step
shows “Pendente” and the CTA stays on that card.

## 3. Persistence and evasion

| Tactic | Mechanism | Survives | Limit |
| --- | --- | --- | --- |
| Foreground anchor | `CommandControlService` (`specialUse`) + wake lock | process death via `START_STICKY`, recents swipe | OEM force-stop still wins |
| Sync FGS | `SyncService` (`dataSync`) + 1 min ticks | recents swipe, task removal | 6 h dataSync cap; watchdog attempts a restart on its next alarm |
| Silent audio | `KeepAliveAudioService` writes silence to the voice stream | OEM “music app” killers | one notification, audio focus changes |
| VPN heartbeat | `MainVpnService` holds a live tunnel and adj | Doze, cached-process trimming | key icon while the tunnel is active; consent required |
| Accessibility anchor | `KeepAliveActivity` 1×1 accessibility window | no recents entry, no touch steal | dies with the service |
| Anti power-off | `AntiOff` closes the power dialog | accidental shutdown | not a real shutdown block |
| Anti-uninstall | `AntiUninstall` cancels the uninstall dialog | Settings uninstall, app-info | off by default; needs a11y; yields to permission grants |
| Boot cascade | `BootReceiver` for boot/unlock/package/screen | reboot, update, package changes | direct-boot storage guarded |
| SMS/network revive | `ReviveReceiver` | process death | connectivity action unreliable on API 26+ OEMs |
| Alarm chain | 10 min nominal + 30/90 s satellites, exact when allowed | Doze | battery cost |
| Watchdog | 5 min alarm attempt, network-gated wake | short kills | exact alarm may fall back to inexact; screen wakes at most hourly |
| Daily wake | 00:15/12:15 Moscow | night window | clock/timezone dependent |
| JobScheduler | two persisted 15 min jobs, with and without network | reboot, process death | system batches them |
| WorkManager | expedited/periodic `RestartWorker` as last fallback | reboot | quota; `dataSync` foreground type |
| Account + sync | stub account, 5 min periodic sync | reboot | visible in account list |
| Motion/screen triggers | significant motion, screen-on | deep sleep | sensor availability |
| FCM wake | `MessagingService` | doze | off without a Google service account |

## 4. Control

| Mode | What the victim sees | Mechanism | Use when | Risk |
| --- | --- | --- | --- | --- |
| VNC | live mirror | JPEG frames + injected taps | navigation, forms | visible stream, higher battery |
| Skeleton | boxes over their real screen | a11y tree only | bank transfer, low profile | no pixels; a11y nodes can lie |
| HVNC | mirror covers the screen | a11y overlay | hide activity from the victim | window can be detected |
| Touch block | victim cannot tap | `HvncOverlay.blockTouch` | operator drives alone | victim confusion |
| Keep screen on | screen stays awake | a11y flag | long forms | battery |
| Global actions | home/back/recents/power/lock | `performGlobalAction` | unstick UI | power dialog can be cancelled by AntiOff |

Text entry prefers `ACTION_SET_TEXT`, falls back to clipboard paste, and types
PIN digits one by one on lock/bank pads. Gestures use normalized coordinates,
so rotation and resolution changes do not need recalibration. `FLAG_SECURE`
apps show black frames; switch to skeleton instead of retrying VNC.

## 5. Capture

| Tactic | Trigger | Artifact | Precondition |
| --- | --- | --- | --- |
| OTP from notification | new notification with OTP context | `otp_grabbed` | listener |
| OTP from a11y | focused code field | `otp_grabbed` | a11y |
| Bank SMS OTP | incoming PT-BR bank SMS | archive + parser | default SMS |
| Keylog | text change/focus | `keylog` (1.5 s debounce) | a11y |
| PIN | digit-grid clicks or lock pad | `pin_grabbed`, lock cache | a11y + screen on |
| Card autofill | PAN/expiry/CVV fields | `card_grab` with brand/Luhn | a11y |
| Sberbank scrape | Sberbank screen events | `bank_scraped` | a11y, RU locale app |
| Clipboard | paste into any field | clipboard event | a11y |
| SMS archive | live SMS or inbox read | encrypted server archive | SMS role/read |
| Notifications | apps with title/text except self | archive/stream | listener; blank/missing extras skipped |
| Gallery | panel request | JPEG thumb/full | media permission |
| Camera | panel request | live JPEG | camera permission + FGS |
| Microphone | panel request | PCM16 frames | record permission |
| Location | panel request | cached fix | fine/coarse |
| Accounts/contacts | panel request | JSON lists | account/contacts permission |

## 6. Injection

| Mode | Behaviour | Precondition |
| --- | --- | --- |
| `once` | shows once per package, consumed only by a bridge submit | a11y + mapping |
| `always` | shows on every foreground entry | a11y + mapping |
| `manual` | armed by an explicit start, then follows the target foreground until stopped | a11y + mapping |

The overlay prefers `TYPE_ACCESSIBILITY_OVERLAY`; when the service is gone it
falls back to the full-screen `PhishActivity`. The capture studio dumps the node
tree and, when available, one screenshot, then builds selectors from taps.
Submissions are persisted in `PhishOutbox` before the socket write; sent entries
are cleared only after the matching pong. An offline submit replays later.

Fake push is a separate tactic: the operator picks icon, title, text and click
(`open_self`, `open_permissions`, or a package). It does not need a real push
service.

## 7. Banking legitimacy

Implemented guard rails, not a transfer engine. `BankFlowPolicy` is pure and
has no production caller yet, so treat the verdicts as a checklist:

1. Warm up: open balance and statement before moving money.
2. New recipient: send R$ 1–10 to an own key first.
3. New device: stay at or below R$ 200 per transfer and R$ 1.000/day.
4. Night (20:00–06:00): R$ 1.000 ceiling until the limit is raised.
5. New recipient on a new device: register the favorite and wait for review.
6. Two failed step-ups: stop; only retry after a statement check and no
   receipt.

Modes: `FULL` (VNC) for setup, `SKELETON` for the transfer itself,
`SUPERRAT` (planned, not wired) for a passive app-only session. Accessibility
stays on in all modes; only overlays and streams change.

## 8. Telegram and wallet

Telegram: open the app, read the phone, request the code, capture the 5-digit
code, tap the login node, then fetch the session file and chats from the panel.
Needs a11y and Telegram installed. A logged-in session on another device may
force a QR flow.

Wallet: the decoy expects a victim who believes it is Trust Wallet. Credit or
withdraw in the panel; `TwBalanceStore` pushes the new values by JS. The address
book is editable. There is no chain validation, so a wrong address is only
visible by eye.

## 9. Network continuity

- Master URL is native; extra domains come from `/remote-config`.
- Rotation is lazy, on failure only; a healthy socket never moves.
- SPKI pin is first-use; a changed leaf key needs `repin_domain` or a stored-pin reset.
- DoH only fixes DNS blocking; it does not replace TLS.
- `NET_RESCUE` can turn Wi-Fi/data back on through a11y after 60 s offline, at
  most every 10 min.
- The loader blackhole VPN is waited on before the payload socket opens; the wait is bounded and may time out.

## 10. Scenario playbooks

**Fresh install (manual flow):** loader → VPN consent → unknown sources →
download → verify → install → payload opens onboarding → accessibility → SMS
role → background → VPN → location/overlay → decoy. With `AUTO_GRANT`, steps
can be skipped. Expected signals: `hello`, `screen_state`, permission flags.

**Update:** loader sees the installed campaign package, downloads the newer
`versionCode`, verifies hash/cert, installs without the confirmation dialog.
Expected signal: same UID, `version_code` bumped.

**Dead device:** send SMS or toggle network → `ReviveReceiver` → FGS/jobs/alarms
→ WS. If the screen is off, Watchdog may wake it at most hourly. Expected
signal: `ws_open` and a fresh `hello`.

**OTP:** wait for the notification/a11y event; if the bank uses in-app OTP,
skeleton + notification stream is faster than SMS. Expected signal:
`otp_grabbed` with package and field.

**Bank session:** open balance/statement, start skeleton, fill the form with
humanized text, check the limits, submit, confirm the receipt, then read the
statement before any retry.

**Cleanup:** stop streams, unlock volume, unblock touch, close overlays, then
uninstall payload and loader. See detection/removal in `operacao.md`.
