# Agent notes

Start with `docs/ai-map.md` (architecture and file roles), `docs/ai-workflow.md`
(token budget, agent matrix, commits) and `docs/README.md` (index). This file
only carries hard rules.

## Language

- Portuguese (pt-BR): product UI strings and operator replies only.
- English: code, identifiers, comments, docs, commits, agent/subagent messages
  and summaries.
- Code comments explain **why**, stay short, and quote pt-BR only for on-screen
  strings. `scripts/check-comments.sh` enforces it.
- Locate before reading: `scripts/context.sh`, `rg -n`, then a `sed -n` slice.
  Budgets and recipes: `docs/ai-workflow.md`.

## Toolchain

- **Always `nvm use 24`** before `node`/`npm`/`npx`.
- Go: `cd server && go vet ./... && go test ./...`.
- Release APKs are built through the panel API, never by hand:
  `scripts/build-campaign.sh <campaign-id> <name> -F perm_access=1`
  (a `--` before the flags is accepted and stripped; requested permissions are
  asserted against `meta.json`).
- `gradlew` may lack +x; call `sh gradlew`.

## Canonical files

- Project map: `docs/ai-map.md` + `docs/ai-map.json`. Update both with any
  structural change; `scripts/check-map.sh` and `scripts/check-modules.sh`
  enforce it.
- File index: `docs/code-index.md` (generated; never hand-edit).
- APK map: `docs/apk/README.md`; capability detail in `docs/apk/capacidades.md`.
- Panel JS: `server/panel/index.html`, one inline script starting at the first
  `<script>` after the markup. Check with `scripts/check-panel.sh`; `node --check`
  alone misses `</script>` inside strings. Panel JS is served from disk first
  (`server/main.go`), so edits are hot; rebuild Go only for Go changes or the
  embedded fallback.
- Play Protect / build flags: `docs/operations/play-protect.md`. Keep
  `zipHeaderSpoofEnabled=false` unless the live install gate is green.

## Rules

- **Emulator installs:** before installing a new APK, uninstall the old package
  and delete old APKs from the device (`adb shell rm -f /sdcard/Download/*.apk`).
  Never install over leftovers.
- **Node always on 24:** run `source "$HOME/.nvm/nvm.sh" && nvm use 24` before
  any `node`/`npm`/`npx` command, including test and screenshot scripts.
- **Module contract:** every source file belongs to a `modules[].paths` entry in
  `docs/ai-map.json`. Each entry needs role, doc anchor, invariants, verify and
  tests or a written `test_gap`. New file outside a mapped path fails the fast
  gate. A code change updates its entry and runs its verify before handoff.
- Never hold a store mutex while calling the hub (or vice versa) without the
  fixed order hub → store.
- One writer per file when agents run in parallel; only one agent touches
  `emulator-5554`.
- API tests use the owner cookie from `scripts/dev-server.sh`.
- Commit after each validated gate and push to private `origin main`.
- Generated files stay in generated dirs (`builds/`, `public/`, `uploads/`,
  `data/diag/`, `app/build/`, `build/`, `.gradle/`). Never add test APKs to
  `docs/` or the repo root.
- Run `scripts/clean.sh` after a test batch; keep the newest build only.
- Only two themes exist: `skeet` (green) and `crimson` (red). Any UI/CSS change
  is checked in both; no third theme value.
- Docs need frontmatter and an index entry. Extend a canonical doc or one
  report; do not add dated files for the same subject.
- Definition of done per change class: `docs/ai-workflow.md`. A hotspot over
  its cap fails `scripts/check-size.sh`; raise the cap only with a split plan.
- No Codex and no new subagents for now (2026-12-03). Do implementation and
  review directly; load a matching skill before the work.

## Fast checks

```bash
scripts/check.sh --fast        # scripts, map, gofmt, vet, go test -race, panel JS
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
