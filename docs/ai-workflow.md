# AI workflow — token budget, agents and validation

Read this before opening large files or dispatching agents. The goal is to spend
context on decisions, not on re-discovery.

## Token discipline

- Search first: `rg -n "symbol" <dir>` or `grep -n`. Read a ±30 line window, not
  the file. `server/panel/index.html` and `landing.html` are >1 MB.
- Prefer scripts over pasted output. Pipe long output through `tail -n 40` and
  save the full log to `/tmp/opencode/`.
- One question per shell command. Do not chain `echo ====;` sections; the
  harness already renders blocks.
- Reuse canonical commands from `scripts/`; do not rebuild one-off pipelines.
- Summarize tool output in your own words for the user. Never paste a 300-line
  log unless it is evidence for a failure.
- When a file must be fully reviewed, delegate it to one agent with a bounded
  question and ask for `file:line` findings, not the file content.

## When to use agents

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
  `docs/play-protect.md`; keep `zipHeaderSpoofEnabled=false` until a safe
  variant is proven. The loader shows “Abrir Play Protect” on verification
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
| Go | `cd server && gofmt -l . && go vet ./... && go test -race ./...` |
| Loader/app compile | `sh gradlew :app:compileLoaderDebugKotlin` and the app variant used |
| Panel JS | `scripts/check-panel.sh` (extract + `node --check` + Playwright load) |
| Landing | `go test ./...` (sync test) + axe/overflow if copy changed |
| Build | build via `scripts/build-campaign.sh`, inspect `main.report.json`, install through loader with Play Protect ON |
| Device flow | `scripts/e2e/ws_inject.py`, `ws_dump.py`, `studiotest.mjs` |

## Commits

- Commit after each validated gate, not at the end of a batch.
- Prefixes: `feat:`, `fix:`, `docs:`, `test:`, `chore:`. Say what changed and
  why in one line; no “wip”.
- Never commit `server/builds/`, `server/data/`, `*.log` or binaries.
  `dist/` and `dist.zip` are tracked: regenerate them only from a landing
  source change and commit together.
- Push every commit to `origin main`. The repo is private.
