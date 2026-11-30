# Agent notes

## Toolchain

- **Always `nvm use 24` before any `node`/`npm`/`npx` command** (panel syntax
  checks, Playwright). The default Node 20 is only a fallback.
- Go: `cd server && go vet ./... && go test ./...`.
- Android JVM tests: `sh gradlew testAppDebugUnitTest`. Release APKs are built
  through the panel API, never by hand.
- `gradlew` may lack the execute bit; call it as `sh gradlew`.

## Panel

- `server/panel/index.html` is one inline script. Extract lines 1404..last
  `</script>` to a temp file, `node --check` it, and also load the real page in
  Playwright. `node --check` alone does not catch `</script>` inside strings.
- Panel JS changes do not need a server rebuild; the server serves the disk file.
  Go changes need `go build -o panel-server .` and a restart.
- Never hold a store mutex while calling into the hub (and vice versa) without a
  fixed order: hub → store.
- Test API flows with the owner session cookie, e.g. login via `POST /api/login`
  into a cookie jar; the panel WebSocket needs the same `session` cookie.

## Landing page

- Canonical file: `server/panel/landing.html`; `landing.html` at the root is a
  symlink. It is served at `/landing` and `/site` and is also standalone.
- Update it whenever `docs/funcoes-do-produto.md` changes. The watermark is
  "Bytezim"; keep the credit and `data-watermark`.
- `go test ./...` includes `TestLandingCopyStaysInSync`, so duplicated copies are
  rejected; edit the canonical file only.

## Verification

- Emulator: `emulator-5554`, production build, API 36. `pm clear` resets roles.
- Accessibility toggle:
  `adb shell settings put secure enabled_accessibility_services <pkg>/com.bytrat.core.bg.UiAssistBridge`.
- Inject E2E helper: `/tmp/opencode/ws_inject.py` (uid in `devuid.txt`), target
  `com.android.settings`. Confirm `phish_data` arrives and the overlay closes.
- Studio E2E: `/tmp/opencode/ws_dump.py` returns `tree_dump`; the panel flow is
  in `/tmp/opencode/studiotest.mjs`. Install a new main APK with
  `adb install -r server/builds/<id>/main.apk`, not only the loader.
