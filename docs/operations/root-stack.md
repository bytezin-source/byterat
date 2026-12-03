---
tags: [device, root]
status: active
updated: 2026-12-02
---

# Optional root stack for banking apps

The APK baseline is **no root**. Everything below is Tier 3: it improves screens
the accessibility service cannot reach (TLS-pinned, `FLAG_SECURE`, custom canvas)
but adds detection surface. Treat it as a per-device choice, never a requirement.

Reference versions at the time of writing (Nov 2026): KernelSU **v3.3.1**,
Vector **v2.2**, Enable Screenshot **v5.0.1**. Pin versions per fleet; module
APIs churn.

## 1. When it is worth it

| Symptom | Root value |
| --- | --- |
| Bank blocks screenshots (`FLAG_SECURE`) | High — only a platform hook clears it. |
| Compose/Flutter UI without `viewId`s | Medium — OCR/overlay still works, but hooks help. |
| TLS pinning blocks the WebView overlay | Medium — certificate pin bypass, not a full proxy. |
| App refuses to run when rooted | Negative unless hidden well. |

If the target bank opens fine and the accessibility tree is readable, skip root.

## 2. Stack

1. **Bootloader** — unlock once. On Android 13+ device integrity needs a locked
   bootloader **or** a valid keybox; an unlocked bootloader alone fails
   `MEETS_DEVICE_INTEGRITY` on many builds.
2. **KernelSU v3.3.1** (or KernelSU-Next) — kernel-based `su`, per-app grants.
   Magisk remains an alternative where a patched kernel is unavailable.
3. **Zygisk Next** — Zygisk API for KernelSU.
4. **Shamiko** — denylist enforcement without Magisk’s built-in hide.
5. **Play Integrity Fix** (PIF) — spoofs a working fingerprint. Needs a
   `pif.json` matching the device’s security patch; expect periodic breakage.
6. **HideMyApplist (HMA)** — hides root/manager packages from the target app.
7. **Vector v2.2** — LSPosed-compatible hook framework.
8. **Enable Screenshot v5.0.1** — clears `FLAG_SECURE` for selected packages only.

Do not install “all-in-one” packs. Every extra module is a fingerprint.

## 3. Recommended sequence

```text
unlock bootloader -> flash patched boot -> install KernelSU app
-> Zygisk Next -> Shamiko -> PIF -> HMA -> Vector -> Enable Screenshot
-> hide manager + modules from the bank package
-> reboot -> Play Integrity check -> open bank
```

Configure per package, not globally:

- HMA template with the bank package, hiding KernelSU, Vector, PIF and HMA.
- Enable Screenshot template with the bank package only.
- Shamiko denylist: bank package + Play Store + Play Services.
- Vector scope: only the target package, only the modules needed.

## 4. `FLAG_SECURE` without a module

`ProtectAntiLeak/` ships a small Xposed hook (`DisableFlagSecure`) that clears the
flag at window level:

```java
@XposedHook
void handleLoadPackage(LoadPackageParam lpparam) {
    if (!lpparam.packageName.equals(TARGET)) return;
    findAndHookMethod(Window.class, "setFlags", int.class, int.class, ...);
}
```

It is narrower than Enable Screenshot and easier to audit. Use it when only one
bank needs capture and the module ecosystem is not desired.

`FLAG_SECURE` is not the only blocker: some banks render in a `SurfaceView` or
use secure surfaces in Compose. If the frame comes back black, the hook missed
the path; fall back to the accessibility overlay.

## 5. Detection trade-offs

- Root hides well only while the bootloader/keybox story holds. A failed
  Play Integrity check usually appears as “device not supported”, not a crash.
- PIF fingerprints rotate. Budget a monthly check and keep a non-root fallback
  device for support.
- Do not hide the accessibility service from the bank: it is the primary
  capture path. Hiding it can break the overlay.
- Battery optimizations and OEM killers matter more than root for long
  sessions; whitelist the app and the loader.

## 6. Known limits

- **No guaranteed integrity pass.** Android 13+ with unlocked bootloader and no
  keybox fails strong integrity; some banks accept basic integrity only.
- KernelSU and Magisk hide differently; instructions are not interchangeable.
- OTA updates overwrite the patched boot image. Re-patch after every OTA or
  disable updates.
- Some banking apps ship their own root check in native code and ignore
  denylists. Nothing on the userspace side fixes that reliably.

## 7. Rollback

1. Remove the bank from HMA/Shamiko templates.
2. Uninstall Vector modules and Vector.
3. Uninstall PIF, HMA, Enable Screenshot, Zygisk Next.
4. Uninstall KernelSU manager, then restore the stock boot image.
5. Re-lock the bootloader **only** with a full stock image; locking a patched
   boot bricks the device.
