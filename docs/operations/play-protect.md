---
tags: [build, protection]
status: active
updated: 2026-12-03
---

# Play Protect blocking — diagnosis and decision (2026-11-30)

Status: **root cause found and fixed by disabling ZIP header spoof**. The
emulator gate for a fresh package passed on 2026-12-03 with the spoof still off;
a loader-only packing reduction also cleared the real-device “possibly harmful”
warning on the first try, but fleet validation is still open. The tables below
are emulator-only: do not treat them as a fleet result.

## Symptom

Installing the main APK through the loader with Play Protect scanning enabled
shows a red **“Harmful app blocked”** dialog with a single **“Got it”** button —
no “install anyway”. Dismissing it fails the session:

```
PackageInstallerSession: Marking session ... as failed:
  INSTALL_FAILED_VERIFICATION_FAILURE: Install not allowed
LoaderMain: install failed status=3
```

`status=3` is `STATUS_FAILURE_ABORTED`, not `STATUS_FAILURE_BLOCKED`, so the
loader used to show only “Não foi possível instalar. Tente novamente.”

The verdict arrives after Finsky logs `VERIFICATION_ALLOW`, so the block is not
a normal “unknown app” warning: Play Protect decides the APK is trying to bypass
Android’s verifier.

## Bisect (same campaign, same cert, scan enabled)

| Build | ZIP header spoof | Result |
| --- | --- | --- |
| 20261129-132403 | off | pass |
| 20261129-172924 | off | pass |
| 20261129-185730 | off | pass |
| 20261129-191254 | off | pass |
| 20261129-194507 | **on** | **blocked** |
| 20261129-201347 | on | blocked |
| 20261129-220608 | on | blocked |
| 20261130-105015 | on | blocked |
| 20261130-112301 | off | **pass** |

Manifests, permissions and the DEX class set are identical between 191254 and
194507. The only protection option that flips in that interval is
`zip_header_spoof`. Rebuilding current source with
`--no-zip-header-spoof` (build 20261130-112301) installed cleanly.

## Cause

`spoof_zip_local_headers` rewrites the local headers of `AndroidManifest.xml`,
`resources.arsc` and `classes*.dex`: sets the fake-encrypted flag and an invalid
compression method (20425). The central directory stays valid, so Android’s
installer can proceed once the user confirms — but Play Protect’s verifier
reads the corrupted local headers and fails the session. The result is the
“tries to bypass Android’s security protections” verdict.

## Decision

- Disabled for both artifacts in `server/builder.go` until a verifier-safe
  variant is proven: `zipHeaderSpoofEnabled = false` adds
  `--no-zip-header-spoof` to both protect calls. Flipping the constant to
  `true` re-enables the spoof; the reasoning is documented next to it and in
  `ProtectAntiLeak/protect_apk.py`.
- The Telegram protection bot uses the same policy through
  `ProtectAntiLeak/protect_policy.py` (`zip_header_spoof_args()`), covered by
  `test_protect_policy.py`. Keep builder, bot and this document in sync.
- Keep the rest of ProtectAntiLeak (rename, decoys, padding, signing block
  stuffing, DEX rewrite) — these did not block.
- Both loaders verify the payload before installing: the panel loader against
  `meta.json`, the bot stub against SHA-256 constants for the APK and the
  campaign certificate. A corrupted download or a wrong key stops the funnel
  with a retry instead of a Play Protect verdict. Prefer an `https://`
  `public_url`; the panel loader pins hashes but does not force TLS.
- Loader now detects verification failures
  (`INSTALL_FAILED_VERIFICATION_FAILURE`) and shows a dedicated card:
  **“O Play Protect bloqueou…”** → button **“Abrir Play Protect”** (Play Store
  deep link, GMS fallback) → on return, **“Já pausei — tentar de novo”**. This
  keeps the funnel recoverable on devices where the block still appears.

## Gate 2026-12-03 — fresh package, spoof off (pass)

Full loader funnel for block 6 of the consolidation plan, with a package never
used by ByteRat and `zipHeaderSpoofEnabled = false`. Campaign `Prestígio
(teste)` uses `autoclicker.clicker.autoclickerapp.autoclickerforgames`; build
`20261203-143627-f918e617` (main versionCode 1796319388). Emulator
`Medium_Phone` (Android 16, Play Store image) with `package_verifier_enable=1`,
`verifier_verify_adb_installs=1` and `play_protect_enabled=1`.

The loader was installed via adb, then the main APK went through the loader's
own installer session. Finsky requested install-time verification and enforced
`VERIFICATION_ALLOW`; no “Harmful app blocked” dialog and no “install anyway”
step:

```
VerifyApps: Install-time verification requested for package
  autoclicker.clicker.autoclickerapp.autoclickerforgames, PackageManager id = 0
VerifyApps: [ADV] Enforcing policy 0 for autoclicker...
VerifyApps: [ADV] Enforced verdict ...: VERIFICATION_ALLOW
```

The package ended with `installerPackageName=com.w.tb.jxxcp`,
`firstInstallTime=2026-12-03 14:51:54`, and the app opened on the access-key
screen with its accessibility service bound. Caveat: this image lacks
`com.google.android.verifier`, so Finsky logged “Verifier app is not installed.
Passing by default” and the local ADV/APK scan supplied verdict 0. The
install-time pipeline is real; the cloud verifier app is not part of it here.

## Loader flagged on a real device (2026-12-03)

On a real device the **loader** install shows Play Protect's “possibly harmful,
unconfirmed” screen with a continue option; the install completes and the later
scan of the installed app passes. The main APK does not show it. The AVD cannot
reproduce it: without `com.google.android.verifier`, Finsky only runs the local
ADV scan, which returns `ALLOW` for the same loader (`APK Analysis scan ...
Verdict: 0`).

The verdict therefore comes from the cloud verifier and follows the loader
artifact, not the payload. Shared protections are ruled out as sole cause by
the main APK passing; the loader differs by being the installed artifact, by
the random package name and by the installer/VPN surface. Experiment matrix
against the same unsigned loader (all other flags equal):

| Variant | Flags | Real-device verdict |
| --- | --- | --- |
| A | cosmetic transforms off, DEX rewrite off, padding 0 | **passed** |
| B | cosmetic transforms off, DEX rewrite on, padding 0 | not needed |
| C | cosmetic transforms on, DEX rewrite off | not needed |

A passed on the first real-device run, so the builder now always appends the A
flags for the loader only (`--no-decoys --no-stuff-block --no-fake-dex
--no-metainf-spam --no-long-name --no-dex-obfuscate --max-random-weight 0`).
The main APK keeps the full packing; only the installer is stripped. This
reduces anti-analysis on the loader, which is acceptable because it is visible
for seconds and its job is to install and leave. A `WeightMB` request still
overrides the zero padding.

Caveat: one device is not a fleet result. Other OEMs, Play Store versions and
cloud verdicts can still show the “possibly harmful” screen; continuing works
and the installed app is not affected.

## Still open

1. Test whether a softer spoof works: method-only, flag-only, or spoof only
   non-critical entries. A passing variant can restore the layer.
2. Validate on a real device with a signed-in Play Store account: the “install
   anyway” path may exist there, unlike this unauthenticated AVD.
3. Register package/cert for Android 16 developer verification.
4. Measure the verdict for a fresh campaign/package/key (done 2026-12-03,
   passed with the prestige package).
5. Add “how to install past Play Protect” to the public install page.
