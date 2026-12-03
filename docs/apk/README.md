---
tags: [apk, canonical, inventory]
status: active
updated: 2026-12-03
---

# ByteRat APK map

Static inventory of the APK as the tree builds it on 2026-12-03. Nothing here
was obtained by running the payload; every claim points to a file or to an
existing document. The code wins over this map: fix the map in the same change
that invalidates it.

Scope: `app/` (loader and payload), the native blob, the bank catalog, the
build/protection pipeline and the device side of the server protocol. The Go
panel is covered only where it enables an APK capability.

## Read by role

| Role | Order | Why |
| --- | --- | --- |
| Operator | `taticas.md` → `operacao.md` → `capacidades.md` | what can be done, when it fails, how to check |
| Android engineer | `arquitetura.md` → `capacidades.md` → `bibliotecas.md` | build boundaries, code paths, toolchain |
| Security auditor | `superficie-exportada.md` → `taticas.md` → `operacao.md` | trust boundary, persistence, detection |
| Build/release | `arquitetura.md` → `bibliotecas.md` → `../operations/play-protect.md` | artifacts, signing, install gate |

## 30-second orientation

| Item | Value |
| --- | --- |
| Product | private Android RAT split into loader + payload + Go panel + protection pipeline |
| Payload package | campaign-defined (`APP_PKG`), fixed namespace `com.bytrat.core` |
| Loader package | `com.` + random 10-char `applicationId` suffix per campaign; class namespace stays fixed |
| Flavors | `loader` (installer, ~small) and `app` (payload); never installed by hand |
| SDK | `minSdk 30` (Android 11+), `targetSdk 34` on purpose, `compileSdk 36.1` |
| ABIs | bundled REALITY libs are `arm64-v8a`/`armeabi-v7a`; no ABI filter on `cc_native` |
| Transport | WSS `/ws?role=device`; VLESS/REALITY native library loaded but experimental |
| Signing | per-campaign RSA-4096 key; loader pins package, minimum version and cert; APK SHA-256 comes from `meta.json` |
| Isolation | one campaign = one package + key + monotonic `versionCode`; rebuild updates in place |
| Install path | loader → `PackageInstaller` with `PACKAGE_SOURCE_STORE`, blackhole VPN during stage 2 |
| Themes | default and `trustwallet` decoy; panel itself only `skeet`/`crimson` |
| UI languages | `pt`, `en`, `eg`, `ar`; `ru` is accepted by the build but falls back to `pt` |

## Documents

| Doc | Contents |
| --- | --- |
| `arquitetura.md` | layers, flavors, signing chain, components, permissions, data at rest |
| `capacidades.md` | function inventory by domain, with code paths and panel support |
| `taticas.md` | tactics and modes: preconditions, mechanism, artifacts, limits |
| `persistencia.md` | recovery layers, schedules, FGS types and what survives what |
| `bibliotecas.md` | SDK/NDK, dependencies with versions, native libs, R8, hardening |
| `operacao.md` | field checklist, known limits, detection/removal, glossary |
| `superficie-exportada.md` | every exported component, guard and worst case |
| `funcoes-do-produto.legacy.md` | superseded flat inventory kept for diffing |

## Rules for this section

- One subject per file; extend the file that owns it instead of adding a dated
  variant.
- Every module under `app/`, `ProtectAntiLeak/`, `dex-module/` and the matching
  server files must have an entry in `../ai-map.json` with role, invariants,
  tests or a documented `test_gap`, and a verify command.
  `scripts/check-modules.sh` enforces coverage.
- A capability change updates `capacidades.md`, the tactic row and the module
  entry in the same commit.
- Keep pt-BR only for on-screen strings; this section is English.
- Build flags and install behavior: `../operations/play-protect.md` is
  canonical. Do not duplicate its bisect table here.

## Version snapshot

- `versionName = 1.0.<versionCode>`, `versionCode` from the campaign.
- AGP 9.2.1, Kotlin 2.2.21, Gradle wrapper in `gradle/wrapper/`.
- NDK 27.2.12479018, CMake 3.22.1, page size 16 KB.
- Protection pipeline `ProtectAntiLeak/protect_apk.py`; ZIP header spoof off.
- Bank catalog: 208 imported BTMOB 4.6.1 screens plus the in-tree catalog in
  `app/build.gradle.kts`.

## What this map is not

- Not a tutorial for installing Android tooling.
- Not a copy of `../ai-map.md`; that map is for code navigation, this one is for
  the APK as an artifact.
- Not proof that a device honors a path. Paths marked “device gate” need a live
  run; zero devices were online when this snapshot was written.
