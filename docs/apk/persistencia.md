---
tags: [apk, persistence, canonical]
status: active
updated: 2026-12-03
---

# Persistence layers

Persistence here is redundancy, not immortality. Each layer covers a specific
death: process kill, recents swipe, Doze, reboot, OEM cleaner, network loss or
user uninstall. No layer survives a determined user with force-stop plus
uninstall.

## 1. Layers

| # | Layer | Code | Trigger | Covers | Cost |
| --- | --- | --- | --- | --- | --- |
| 1 | Command FGS | `bg/CommandControlService.kt` | app start, a11y connect, boot | LMK, recents swipe (`START_STICKY`) | persistent notification, wake lock |
| 2 | Sync FGS | `bg/SyncService.kt` | boot, watchdog, worker | recents swipe, task removal | persistent notification, 6 h cap |
| 3 | Pulse FGS | `bg/PulseService.kt` | restart cascade | short dead socket | short-service timeout |
| 4 | Silent audio | `bg/KeepAliveAudioService.kt` | keep-alive job | OEM music-app killers | audio focus |
| 5 | VPN heartbeat | `bg/vpn/MainVpnService.kt` | VPN consent + tick | Doze, cached trimming | key icon, tunnel |
| 6 | A11y anchor | `bg/KeepAliveActivity.kt` | a11y connect | no recents entry, no touch steal | 1×1 accessibility window |
| 7 | Boot receiver | `bg/BootReceiver.kt` | boot, unlock, package, screen, idle | reboot/update | battery |
| 8 | Reset receiver | `bg/ResetServicesReceiver.kt` | power, battery, SIM, BT, locale, storage | OEM state changes | battery |
| 9 | Revive receiver | `bg/ReviveReceiver.kt` | SMS, connectivity | process death | SMS/network dependency |
| 10 | Phone state | `bg/PhoneStateReceiver.kt` | incoming call | process death | signature permission |
| 11 | Watchdog | `bg/WatchdogReceiver.kt` | 5 min alarm | short kills | hourly screen wake |
| 12 | Daily wake | `bg/DailyWakeReceiver.kt` | 00:15/12:15 Moscow | night Doze | 2 wakes/day |
| 13 | Alarm chain | `bg/AlarmeReceiver.kt` | 10 min + 30/90 s | Doze | exact-alarm permission |
| 14 | JobScheduler | `bg/MyJobService.kt` | 15 min, with/without net | reboot/process death | system batching |
| 15 | Keep-alive job | `bg/KeepAliveJobService.kt` | 15 min | audio/keep-alive restart | system batching |
| 16 | WorkManager | `bg/RestartWorker.kt` | expedited/periodic | reboot | quota |
| 17 | Account sync | `bg/accounts/AccountSync.kt` | every 5 min | reboot | visible account |
| 18 | Motion/screen | `bg/MotionTrigger.kt`, `bg/ScreenWaker.kt` | movement, screen-on | deep sleep | sensor/battery |

FGS types are declared in the manifest: `specialUse` for command control,
`dataSync` for sync/sensors/audio, `remoteMessaging`, `shortService` for the
pulse, plus camera and microphone when those streams run. Location has a
declared permission but no service; reads are on-demand cached fixes. The payload keeps
`targetSdk 34` so boot can start a `dataSync` FGS; API 35 would forbid it before
the app is visible.

## 2. Schedules

| Path | Interval | Notes |
| --- | --- | --- |
| Sync tick | 1 min | drives the VPN scheduler only; WS has its own watchdog |
| Watchdog | 5 min | exact if permitted, inexact fallback |
| Night wake | 00:15 and 12:15 MSK | wakes the display only if it is off; other work always runs |
| Alarm chain | 10 min | nominal tick arms +30 s/+90 s satellites |
| JobScheduler | 15 min | one job with network, one without |
| Account sync | 5 min | manual sync on revive |
| VPN | 30 min day, 15 min night | reconnects only when enabled |
| Restart worker | periodic + expedited | last fallback |

## 3. What survives what

| Event | Result |
| --- | --- |
| Recents swipe | services recover via `onTaskRemoved`/`START_STICKY` |
| Process kill | job/alarm/watchdog/revive restart; `START_STICKY` for the command service |
| Doze | exact alarms, jobs, VPN adj and motion trigger compete with the OS |
| Reboot | payload boot receiver, persisted jobs, account sync; the loader is not auto-started |
| Payload uninstall | payload and loader are separate packages; the loader stays installed but is not auto-started |
| Force-stop | all alarms/jobs are cancelled until the user opens the app again |
| User uninstall with anti-uninstall off | each package is removed separately; the loader stays until removed too |
| User uninstall with anti-uninstall on | dialog cancelled while a11y is connected |
| App data clear | UUID, outboxes, pins and DEX are lost |

## 4. Anti-uninstall

`perms/AntiUninstall.kt` watches app-info and uninstall dialogs. It needs the
accessibility service and `ANTI_UNINSTALL=1`; when A11y is gone the dialog
proceeds. It yields to permission prompts (grant flow) and handles OEM dialogs
with localized danger words. It is off by default so test removal stays trivial.

## 5. Anti power-off and lock

`bg/AntiOff.kt` detects the power menu (AOSP/Samsung and related packages) and
sends tap → HOME → BACK within a cooldown. It does not intercept a long-press
power hardware cut or a battery pull. `bg/ScreenWaker.kt` wakes the screen from
the watchdog at most once per hour.

## 6. OEM matrix

| OEM | Specific aid | Source |
| --- | --- | --- |
| Xiaomi/Redmi/POCO | autostart page, MIUI a11y path, HyperOS detection | `BackgroundKeeper.kt`, `A11ySetupActivity.kt`, `HyperOsDetector.kt` |
| Samsung | One UI power-menu package set, battery screen | `AntiOff.kt`, `ROMCompatibility.kt` |
| Huawei/Honor, Oppo/Realme, Vivo | vendor battery/autostart intents | `ROMCompatibility.kt`, `BackgroundKeeper.kt` |
| AOSP/others | fall back to the system battery screen | `ROMCompatibility.kt` |

Manifest `meta-data` (`MIUI.FORCE_PERSIST`, `OPPO_PERSIST`, `HUAWEI_PERSIST`,
`SAMSUNG_PERSIST`) is a hint only; it does nothing on ROMs that ignore it.

## 7. Limits

- FCM is shipped but off without a Google service account. Huawei has no Play
  Services, so the local alarms, watchdog, jobs and revive receivers are the
  wake paths there.
- Doze and OEM cleaners can delay a job past its period; nothing guarantees a
  wake.
- The sync FGS has a 6 h `dataSync` budget on API 34; the watchdog attempts a
  restart on its next alarm.
- Battery-optimization exemption is a request, not a grant.
- The loader has no boot receiver; it only runs when opened or poked by the
  payload, and the payload can poke it only while the loader is installed.
