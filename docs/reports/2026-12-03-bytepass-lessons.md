---
tags: [report, build, history, canonical]
status: historical-summary
date: 2026-12-03
updated: 2026-12-03
---

# Prestige bypass lessons

The BytePass service was removed on 2026-12-03. This is the only surviving
record of what it tried; the feature left with the service.

## Kept

- **V2-only signing for ByteRat payloads.** V1 signing breaks on the encrypted
  asset entries the loader needs; `apksigner` must run with V1 off.
- **ZIP normalization is mandatory.** Flags and names must be normalized before
  any rewrite, and removed duplicate entries restored afterwards. Use the `zip`
  CLI, not Python `zipfile`, on APKs with encrypted entries.
- **Package rename pins components first.** Rewrite `android:name` and
  `android:targetActivity` relative names to absolute before swapping the
  manifest package, otherwise DEX classes still resolve under the old package.
- **Pump uses a real ELF.** Append one random-named `.so` under `lib/{arm,
  arm64,x86,x86_64}` with `zip -D`; a fake ELF header makes the stub crash.
  The service targeted 30 MB of inflated size per artifact.
- **`assets/.tp` carries the target package** so the installer gate can detect
  completion. Without it the gate reopened the installer forever.
- **The shell key is a decoy.** `olx_cert.jks` (alias/password `androiddebugkey`
  /`android`) only matches the shell signature; it was never a secret.

## Dropped

- BT/DPT payload path: the DEX protector emitted an APK without a manifest on
  ByteRat's encrypted zip, and `zip -d` corrupted it further. The final path
  skipped DPT and only pumped.
- ZIP local-header spoof (`0xFF49` fake method): Play Protect failed the install
  session, so the flag stayed off (see `docs/operations/play-protect.md`).
- The fake Play Store overlay, playv2 shell rebuild, presets, internal auth
  routes, worker, Flask site, database and systemd unit.

## Result

With the service stopped, a campaign build finishes at `loader.apk` /
`main.apk`. Play Protect acceptance is handled separately by block 6 and does
not depend on this service.
