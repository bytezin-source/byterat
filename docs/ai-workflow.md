---
tags: [agents, workflow]
status: active
updated: 2026-12-02
---

# AI workflow — token budget, agents and validation

Read this before opening large files or dispatching agents. The goal is to spend
context on decisions, not on re-discovery. Lookup recipes and budgets live in
this file; routes/symbols in `function-map.md` (grep it).

## Token discipline

- Search first: `rg -n "symbol" <dir>` or `grep -n`. Read a ±30 line window, not
  the file. `server/panel/index.html` is >1 MB.
- Prefer scripts over pasted output. Pipe long output through `tail -n 40` and
  save the full log to `/tmp/opencode/`.
- One question per shell command. Do not chain `echo ====;` sections; the
  harness already renders blocks.
- Reuse canonical commands from `scripts/`; do not rebuild one-off pipelines.
- Summarize tool output in your own words for the user. Never paste a 300-line
  log unless it is evidence for a failure.
- When a file must be fully reviewed, delegate it to one agent with a bounded
  question and ask for `file:line` findings, not the file content.

### Budgets

Read the smallest layer that answers the question and stop as soon as you can act.

| Layer | Cost | Use when |
| --- | --- | --- |
| Task restatement | < 80 tokens | always |
| `AGENTS.md` | ~600 | first touch in a scope |
| Function map grep | < 400 | locating a route/symbol |
| `ai-map.md` section | < 800 | understanding a flow |
| Source slice (`sed -n`) | 1–2k | editing |
| Full file | 5–40k | only for a rewrite |

### Recipes

**Bug fix:** reproduce → grep the error string → read the handler plus one store
→ add a failing test → fix → run the narrow test, then `scripts/check.sh --fast`.

**New route:** read the matching `routes_*.go` section → reuse the auth wrapper
and `writeJSON` → test with `httptest` → regenerate `function-map`.

**UI change:** find the tab marker with `rg -n 'Aba|Tab' panel/index.html` →
read that block only → validate with `scripts/check-panel.sh` and the e2e panel
smoke. Check both themes when CSS is touched.

**Build/protection:** read `docs/operations/play-protect.md` and
`server/builder.go` around the stage → keep the acceptance gates.

**Docs:** pick the Diátaxis quadrant in `docs/documentation-guide.md`; extend a
canonical doc instead of creating another file.

**New module/file:** add the path to the owning `modules[]` entry → fill role,
invariants, tests and verify → run the verify → regenerate `code-index.md`.

### Hygiene

- Prefer `rg -n` over listing directories.
- Record section line ranges in task notes for files over 1k lines.
- After a compaction, re-read `AGENTS.md` and the map hit; line numbers drift.
- Delete or update a stale doc in the change that invalidates it.
- `devices.json` is rewritten from the hub's in-memory roster; stop the server
  before clearing device state, or the old list comes back.

### Module contract (rigid)

Every source file must sit under a `modules[].paths` entry in
`docs/ai-map.json`. Each entry needs a role, a doc anchor, invariants, a verify
command and either tests or a written `test_gap`. `scripts/check-modules.sh`
fails otherwise; `docs/code-index.md` is generated from the same data.

A code change is not done until:

1. the module entry still describes the code;
2. a test was added or the existing one still passes;
3. the module `verify` command ran;
4. `scripts/check-modules.sh` is green.

A new file outside every mapped path fails the fast gate. Add the path to the
right module instead of creating a drive-by module.

## Agents and skills

**No Codex and no new subagents (operator, 2026-12-03).** Do implementation and
review directly; load the matching skill before starting. The matrix below
stays for when subagents return.

### Skills instead of an external model

- Load the skill that matches the area (Go, UI, security, docs) before editing.
- List the exact files and invariants first; a broad pass still roams the repo.
- Force `file:line` in notes and `[]` for absent tests.
- Write `uncertain` instead of prose when the code cannot confirm it.
- For binaries, read text dumps (`aapt`, manifest); no tool can inspect an APK
  by reading it.
- Frame inventories statically, not as an operational manual.

Two passes beat one: pass 1 lists modules and gaps, pass 2 fills only the gaps
with citations. Verify by hand; a plausible answer can still be wrong.

## Agent matrix (paused, for when subagents return)

| Situation | Agents | Mode |
| --- | --- | --- |
| Single-file fix, known path | 0 | direct |
| Unknown area / broad search | 1 explore | foreground |
| Static review + live device test | 2, disjoint scopes | background |
| Two independent subsystems (Go + Android) | 2 | background |
| Three or more streams | 2, then queue the third | ask first |

Rules: one writer per file; only one agent touches `emulator-5554`; give each
agent its own output file under `/tmp/opencode/`; background only when the work
is independent. Do not poll — continue with non-overlapping work.

Handoff template: goal, exact scope (files/commands), non-goals, evidence to
collect, output path, and whether the agent may edit. Review-only agents must
not edit. Test agents must leave the device in a clean state.

## Bootstrap (once per wiped `/tmp`)

```bash
scripts/bootstrap-agent.sh --pkg com.postoteste.app
```

It installs Node/Python test deps in `/tmp/opencode`, copies the harness from
`scripts/e2e/`, discovers the online device UID and writes `devuid.txt`. The
canonical harness lives in the repo; `/tmp` is disposable.

## Environment

- Server: `scripts/dev-server.sh` builds and restarts on `:8080`, logs in and
  writes `/tmp/opencode/cj.txt`. Health: `curl -s -o /dev/null -w '%{http_code}'
  http://127.0.0.1:8080/`.
- Tunnel: port **8080**, public visibility. The APK bakes `PUBLIC_URL`; a new
  tunnel host requires updating `server/.env` and rebuilding.
- Emulator: `emulator-5554`, API 36. Install loader first, then let the loader
  install main. `adb install` bypasses Play Protect and is not a valid gate.
- Node: `nvm use 24` before any `node`/`npm`/`npx`.

## Known traps

- **Fresh install rotates the device UID.** Re-run bootstrap or update
  `/tmp/opencode/devuid.txt`; old SMS/OTP data stays under the old uid.
- **Multiple loaders installed** share `com.bytrat.core.MainActivity` and the
  campaign cert. The loader may mistake another loader for main. Uninstall old
  loaders before testing a new build.
- **Play Protect** hard-blocks when ZIP header spoof is on. Read
  `docs/operations/play-protect.md`; keep `zipHeaderSpoofEnabled=false` until a
  safe variant is proven. The loader shows “Abrir Play Protect” on verification
  failure.
- **VPN + devtunnel**: on a fresh start DNS can fail under VPN. The app falls
  back to the physical network; wait for `ws_open` before testing.
- **Force-stop clears accessibility.** Re-run the two `settings put secure`
  commands and check `dumpsys accessibility`.
- Studio capture needs the target foreground and a bound a11y service; boxes
  overlap, so click DOM nodes instead of coordinates.
- JVM tests run on the app variant (`:app:testAppDebugUnitTest`). The loader
  variant cannot compile the app-only tests (e.g. `SmsOtpParserTest`), so use
  `:app:compileLoaderDebugKotlin` for the loader.

## Validation gates (green before commit)

| Area | Command / evidence |
| --- | --- |
| Module map | `scripts/check-modules.sh` + `scripts/gen-code-index.sh` when paths change |
| Go | `cd server && gofmt -l . && go vet ./... && go test -race ./...` |
| Loader/app compile | `sh gradlew :app:compileLoaderDebugKotlin` and the app variant used |
| Panel JS | `scripts/check-panel.sh` (extract + `node --check`); DOM smoke via `scripts/e2e/smoke.sh` |
| Build | build via `scripts/build-campaign.sh`, inspect `main.report.json`, install through loader with Play Protect ON |
| Device flow | `scripts/e2e/ws_inject.py`, `ws_dump.py`, `studiotest.mjs` |

## Definition of done

A change is done only when all rows for its class pass. Evidence is a command
output or a screenshot path, not "looks fine".

| Class | Required evidence |
| --- | --- |
| Docs only | `scripts/check-docs.sh`, `scripts/check-comments.sh`, index/map if structural |
| Any code | module entry updated, its verify command, `scripts/check-modules.sh` |
| Panel UI/CSS | `scripts/check-panel.sh`, `/tmp/opencode` screenshot in **both** themes (Node via `nvm use 24`), e2e panel smoke |
| Server API | `scripts/check.sh --fast`, route test, map update |
| Payload/Kotlin | full `scripts/check.sh`, device gate with Play Protect ON |
| Structure (move/split) | map + function map regenerated, no size cap exceeded, imports/tests green |

Review checklist before handing off:

- [ ] One concern per change; no drive-by renames.
- [ ] The touched module entry still describes the code and its tests/gap.
- [ ] New UI works with `skeet` and `crimson`; no third theme value.
- [ ] Panel change asks the operator for the size (small/medium/large), then
      bumps `PANEL_VERSIONS` and prepends a readable **Novidades** entry
      (`docs/operations/novidades.md`).
- [ ] New/changed comment says **why**, in English.
- [ ] PT-BR only in UI strings and the operator reply.
- [ ] No new top-level doc when an existing canonical one fits.
- [ ] Generated files not hand-edited; state files untouched.
- [ ] `scripts/check.sh --fast` green, or the failing command quoted.

## Structure budgets

`scripts/check-size.sh` fails when a hotspot grows past its cap. A cap raise is
allowed only with a split plan in the same change. Split order, file boundaries
and acceptance gates: `docs/code-plan.md`.

| File | Cap (lines) | Split direction |
| --- | --- | --- |
| `server/panel/index.html` | 14400 | panel JS by tab/feature (raised for the 0.1.8.5 FPS control; split plan in `docs/code-plan.md` §3.1) |
| `server/panel/style.css` | 12600 | base / screen / theme files (raised for the 0.1.8.5 glass background; split plan in `docs/code-plan.md` §3.2) |
| `server/hub.go` | 3800 | hub session / commands / presence |
| `server/builder.go` | 1350 | build stages |

## Commits

- Commit after each validated gate, not at the end of a batch.
- Prefixes: `feat:`, `fix:`, `docs:`, `test:`, `chore:`. Say what changed and
  why in one line; no “wip”.
- Never commit `server/builds/`, `server/data/`, `*.log` or binaries.
- Push every commit to `origin main`. The repo is private.
