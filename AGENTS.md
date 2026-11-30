# Agent notes

Start with `docs/ai-workflow.md` (token budget, agent matrix, commits) and
`docs/README.md` (index). This file only carries hard rules.

## Toolchain

- **Always `nvm use 24`** before `node`/`npm`/`npx`.
- Go: `cd server && go vet ./... && go test ./...`.
- Release APKs are built through the panel API, never by hand:
  `scripts/build-campaign.sh <campaign-id> <name> -F perm_access=1`
  (a `--` before the flags is accepted and stripped; requested permissions are
  asserted against `meta.json`).
- `gradlew` may lack +x; call `sh gradlew`.

## Canonical files

- Landing: `server/panel/landing.html` (root `landing.html` is a symlink).
  Served at `/landing` and `/site`. `TestLandingCopyStaysInSync` rejects drift.
- Panel JS: `server/panel/index.html`, one inline script starting at the first
  `<script>` after the markup. Check with `scripts/check-panel.sh`; `node --check`
  alone misses `</script>` inside strings. Panel JS is served from disk first
  (`server/main.go`), so edits are hot; rebuild Go only for Go changes or the
  embedded fallback.
- Play Protect / build flags: `docs/play-protect.md`. Keep
  `zipHeaderSpoofEnabled=false` unless the live install gate is green.

## Rules

- Never hold a store mutex while calling the hub (or vice versa) without the
  fixed order hub → store.
- One writer per file when agents run in parallel; only one agent touches
  `emulator-5554`.
- API tests use the owner cookie from `scripts/dev-server.sh`.
- Commit after each validated gate and push to private `origin main`.

## Fast checks

```bash
scripts/check.sh --fast        # scripts, gofmt, vet, go test -race, panel JS
scripts/check.sh               # + loader/app Kotlin compile
```

## Device

- Emulator `emulator-5554`, API 36. Accessibility:
  `adb shell settings put secure enabled_accessibility_services <pkg>/com.bytrat.core.bg.UiAssistBridge`.
- Fresh install rotates the device UID: `scripts/bootstrap-agent.sh --pkg <pkg>`.
- Uninstall old loaders before testing: they share the main activity class and
  can be mistaken for the payload.
- Harness: `scripts/e2e/` (copied to `/tmp/opencode` by bootstrap). Run
  `ws_inject.py`, `ws_dump.py`, `studiotest.mjs`. Install a new main APK with
  `adb install -r server/builds/<id>/main.apk` only for adb-only checks; the
  release gate is the loader + PackageInstaller with Play Protect ON.
