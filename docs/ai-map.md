---
tags: [ai-map, canonical, architecture]
status: active
updated: 2026-12-02
---

# AI project map — ByteRat

Single navigational map for humans and agents. Read this after `AGENTS.md` and
before touching code. It says where each thing lives, how data moves, which
rules are load-bearing and which files are generated. If a line here disagrees
with the code, the code wins; fix the map in the same change.

**Rule:** a structural change (module, route, store, script, doc, data flow,
permission) is not complete until `ai-map.md` and `ai-map.json` are updated.
`scripts/check-map.sh` fails when a mapped path disappears or a section is
missing; `scripts/check-modules.sh` fails on an undocumented source file or an
incomplete module contract. Tests or an explicit `test_gap` are part of that
contract, not an optional note.

## 1. System at a glance

```
panel (browser)
  │ HTTP + WS :8080
  ▼
Go server ──────────────── WS ───────────────► device app (Kotlin)
  │ routes_*.go / hub.go                        loader + payload
  │                                             a11y, screen, SMS, DEX
  ├─ JSON stores (data/) + config.json
  ├─ campaigns + per-campaign keys/  ──► builds/<id>/main.apk
  ├─ optional Redis (cross-server command/event bus)
  └─ Telegram Bot API (notifications, session steal)
```

Three planes, three debugging styles:

| Plane | Path | Failure looks like |
| --- | --- | --- |
| Control | panel → `routes_*.go` → stores | 401/403, empty card, stale JSON |
| Device | app `core/net` ↔ `hub.go`/`screen.go` | offline card, WS close, no event |
| Build | panel → `builder.go` → Gradle/protection/signing | job error, bad APK, install block |

## 2. Entry points by task

| Task | Start here | Validate |
| --- | --- | --- |
| APK capability | `docs/apk/capacidades.md`, then `docs/apk/taticas.md` | `scripts/check-modules.sh`, device gate |
| Panel UI/CSS | `server/panel/index.html`, `style.css` | `scripts/check-panel.sh`, `scripts/tests/test_panel_show.py`, `scripts/e2e/smoke.sh`, both themes |
| Wallpaper upload | panel `prepareWallpaper`, `server/blobs.go`, app `core/wallpaper/` | `scripts/tests/test_panel_show.py`, device install |
| Add/change an API | `server/routes.go`, then the matching `routes_*.go` | route test, `scripts/check.sh --fast`, regenerate function map |
| Role/permission | `server/auth.go`, role guards in `routes_*.go`, panel `applyRoles` | `server/routes_roles_test.go`, `server/access_test.go` |
| Device protocol | `server/hub.go`, `server/screen.go`, app `core/net/` | `scripts/e2e/ws_*.py`, device card |
| Build pipeline | `server/builder.go`, `ProtectAntiLeak/` | `scripts/build-campaign.sh`, `main.report.json`, install gate |
| Overlay/inject | `server/overlays*.go`, panel studio, `core/screen/` | `scripts/e2e/studiotest.mjs`, overlay tests |
| SMS/OTP | `core/sms/`, `core/parser/`, `server/smsarchive.go` | unit tests, archive tab |
| DEX module | `server/dex*.go`, `dex-module/`, `core/dex/` | build + push on device |
| Banking catalog | `app/build.gradle.kts`, `core/banks/`, audit summary §6 | fixtures, bank plan |
| Docs/map | `docs/README.md`, this file | `scripts/check-docs.sh`, `scripts/check-map.sh`, `scripts/check-modules.sh` |

## 3. Directory roles

### 3.1 Server (`server/`)

| File / group | Role |
| --- | --- |
| `main.go` | startup, store wiring, route registration, listeners |
| `routes.go` | route groups + `requireDeviceAccess` |
| `routes_auth.go` | login/logout, invites, teams, users, overlay templates |
| `routes_data.go` | AI, traffic, archives, config, campaigns, build |
| `routes_devices.go` | device delete/meta, FCM test, debug, panel overrides, DEX, profile/avatar/show, logs |
| `routes_misc.go` | GeoIP, TW, diag ingest, peer sync, mirror upload, `/ws`, `/gplay` |
| `routes_public.go` | login, invitation and panel pages, shared assets, `/remote-config`, `/api/domains` |
| `routes_transfer.go` | downloads, `/main.apk`, `/loader.apk`, upload, blobs, account/TG steal |
| `hub.go` | device roster, visibility, commands, events, persistence loop |
| `screen.go` | screen/mic binary relay and stream lifecycle |
| `redis.go` | optional cross-server command/event routing |
| `builder.go` | job queue and Gradle/protection/signing stages |
| `dex_build.go`, `dex.go` | DEX compile/upload/deploy/push |
| `provenance.go`, `campaigns.go` | hashes/attestation, campaign keys and versions |
| `auth.go`, `users.go`, `teams.go`, `invites.go` | accounts, sessions, roles, teams, invite codes |
| `config.go`, `dotenv.go` | `config.json` store, `.env` overrides |
| `panel.go`, `main.go` embed | hot panel overrides with embedded fallback |
| `telegram.go`, `tg_steal.go`, `steal.go` | bot notifications, Telegram/account steal |
| `tg_bot.go`, `tg_links.go`, `routes_tg.go` | self-service bot binding, link store, filtered delivery |
| `overlays.go`, `overlays_api.go` | template store, render and API |
| `blobs.go`, `ratelimit.go`, `debug.go`, `diagstore.go` | uploads, throttling, event ring, NDJSON diag |
| `ai.go`, `tts.go` | Lina analysis/traffic and voice provider calls |
| `show.go` | self-service profile fields, avatar files, Show card stats |
| `fcm.go` | FCM wake |
| `ProtectAntiLeak/` (sibling) | ZIP/header policy, protection, loader hash/cert |

**Stores.** One owner per file; the store owns locking and persistence.

| Store | Owns | Persisted at |
| --- | --- | --- |
| `AuthStore` (`auth.go`) | users, sessions, password hashes | `data/users.json` |
| `InviteStore` (`invites.go`) | single-use codes, role/theme/team | `data/invites.json` |
| `TeamStore` (`teams.go`) | teams, members, can_team | `data/teams.json` |
| `ConfigStore` (`config.go`) | server, Telegram, DEX, AI, mirror | `config.json` |
| `CampaignStore` (`campaigns.go`) | packages, versionCodes, campaign keys | `keys/<id>/` |
| `LogStore` (`logs.go`) | bivador action log | `data/vbiver_logs.json` |
| avatar helpers (`show.go`) | profile pictures | `data/avatars/<id>.png`/`.jpg` |
| `GrabStore` (`grabstore.go`) | keylog, bank scrape, OTP, PIN | `data/<kind>_<uid>.json` |
| `SmsArchive` (`smsarchive.go`) | SMS captures | `data/sms_<uid>.json` |
| `NotifArchive` (`notifarchive.go`) | notification captures | `data/notif_<uid>.json` |
| `LeadArchive` (`leadarchive.go`) | lead captures | `data/leads_<uid>.json` |
| `CardArchive` (`cardarchive.go`) | card captures | `data/cards_<uid>.json` |
| `OverlayStore` (`overlays.go`) | templates + device→template mappings | `data/overlay_templates/`, `data/overlays.json` |
| `StealStore` (`steal.go`) | account steal sessions | `data/steal_<uid>.json` |
| `TgStealStore` (`tg_steal.go`) | Telegram sessions and chats | `data/tg_steal_<uid>.json`, `data/tg_sessions/` |
| `TelegramLinkStore` (`tg_links.go`) | one bot chat per user | `data/tg_links.json` |
| `TwStore` (`tw_store.go`) | wallets and transactions | `data/tw_wallets.json` |
| `DiagStore` (`diagstore.go`) | device NDJSON queues | `data/diag/<uid>/` |
| `Hub` (`hub.go`) | live roster and device state | `data/devices.json` |
| `Builder` (`builder.go`) | jobs and build artifacts | `builds/<id>/` |
| `DebugStore` (`debug.go`) | in-memory event ring | — |

### 3.2 App (`app/`)

| Path | Role |
| --- | --- |
| `src/loader/` | tiny installer; verifies hash, package, versionCode and cert |
| `src/app/java/.../core/net/` | transport, command handler, remote config, reality bridge |
| `core/bg/` | foreground/background services, a11y bridge, VPN, sensors, accounts |
| `core/screen/` | screen stream, HVNC overlay, gesture injection, skeleton dump |
| `core/sms/`, `core/notif/`, `core/keylog/`, `core/pin/`, `core/parser/` | capture and OTP/card parsing |
| `core/banks/` | bank catalog, detection, flow policy, balance/SMS parsers |
| `core/perms/` | auto-grant, anti-uninstall, foreground tracking |
| `core/dex/`, `core/modules/` | runtime DEX loading |
| `core/steal/`, `core/tw/` | Telegram steal, wallet overlay |
| `core/device/`, `core/apps/`, `core/contacts/`, `core/media/`, `core/cam/`, `core/tel/`, `core/sound/`, `core/browser/`, `core/telemetry/`, `core/wallpaper/`, `core/diag/` | device surface and telemetry |
| `src/main/cpp/` | JNI/native blob; `native_data_gen.c` is generated |
| `src/main/keepRules/`, `app/proguard-rules.pro` | R8 keep rules |
| `build.gradle.kts` | flavors, per-campaign placeholders, bank catalog |
| `src/test/` | JVM tests (app variant) |

Payload capability detail: `docs/apk/capacidades.md`. Every package above has a
module entry in `ai-map.json` with role, invariants, tests or a `test_gap`, and a
verify command;
`docs/code-index.md` is the rendered file list.

### 3.3 Tooling

| Path | Role |
| --- | --- |
| `scripts/check.sh` | fast/full gate |
| `scripts/check-{panel,docs,map,comments,size}.sh` | focused gates |
| `scripts/dev-server.sh` | build/restart `:8080`, login, cookie |
| `scripts/build-campaign.sh` | release APK through the panel API |
| `scripts/bootstrap-agent.sh` | device/Playwright bootstrap |
| `scripts/context.sh` | locate a symbol cheaply |
| `scripts/clean.sh` | keep the newest build |
| `scripts/e2e/` | device and panel harness |
| `dex-module/` | DEX module build |
| `docs/` | see §7 |

### 3.4 Removed bypass service

The old sibling service left on 2026-12-03 with the optional prestige bypass.
Builds end at `loader.apk`/`main.apk`. Reusable signing/ZIP/pump lessons are in
`docs/reports/2026-12-03-bytepass-lessons.md`.

## 4. Data flows

**Build:** panel multipart → `POST /api/build` → `Builder.Submit` → queue →
overlay/Gradle loader+main → `protect_apk.py` → identity/provenance/sign →
`builds/<id>/` → `public/` + mirror.

**Device:** app opens `/ws` and sends hello → `hub.go` roster → commands and
events over WS → panel cards. Screen is a binary stream; injects are templates
plus a11y events. Redis forwards commands/events between servers.

**Capture:** a11y tree/screenshot → overlay store → panel studio → selector
copy/inject. SMS/notif/keylog/OTP/PIN → archives → panel tabs; Telegram and
account steal keep their own session files.

**Auth/config:** login → session cookie → `RequireJSON` → role guard → handler.
`GET /api/config` is owner/admin; owner-only secrets are stripped for admins and
preserved on their saves. Panel hiding is UX, not authorization.

**State classes:**

| Path | Class | Rule |
| --- | --- | --- |
| `config.json`, `data/users.json`, `data/invites.json`, `data/teams.json`, `data/banned.json` | state | back up; do not regenerate casually |
| `keys/<campaign>/` | state | losing it breaks in-place updates |
| `data/devices.json`, `data/<kind>_<uid>.json`, `data/diag/`, `data/tg_sessions/` | runtime | disposable; stop the server before clearing the roster |
| `builds/`, `public/`, `uploads/`, `data/modules/` | generated | safe to clean; keep the newest build |
| `data/sms.key` | state | required to decrypt existing SMS archives |

## 5. Invariants and danger zones

- Mutex order: **hub → store**; never the reverse.
- One writer per file when agents run in parallel; one agent per emulator.
- Server enforces roles; the panel only hides controls. A hidden button is not
  a permission. Known gap: the AI analyze route checks device existence but not
  `hidden_from`, so a worker can read cached analysis of a hidden device.
- Never zipalign after fake ZIP headers; verify with `apksigner`/`aapt`.
- Keep `zipHeaderSpoofEnabled=false` unless the live install gate is green.
- Never rotate a campaign cert without a reinstall plan; `keys/` is state.
- Do not delete `data/users.json`, `data/invites.json`, `keys/` or `sms.key`.
- `devices.json` is rewritten from the hub's in-memory roster; stop the server
  before clearing device state, or the old list returns.
- `server/panel/index.html` has one inline script; validate with
  `scripts/check-panel.sh` (`node --check` misses `</script>` inside strings).
- Themes are only `skeet` (green) and `crimson` (red), toggled by `html.<theme>`;
  new UI uses CSS vars and is checked in both.
- Skeleton mode replaces the VNC canvas in place; VNC stays warm and the touch
  overlay follows the active canvas.
- A fresh install rotates the device UID; re-run bootstrap and update
  `/tmp/opencode/devuid.txt`.
- User-facing strings are PT-BR; code, comments, docs, commits and agent
  messages are English.
- Every source file belongs to a module entry in `ai-map.json`; a new file
  outside a mapped path fails `scripts/check-modules.sh`.
- Every module entry carries role, doc anchor, invariants, verify and either
  tests or a written `test_gap`. A code change updates its entry and runs its
  verify command before handoff.

## 6. Roles and permissions

| Area | owner | admin | worker | vbiver | trafer |
| --- | --- | --- | --- | --- | --- |
| Devices / events / archives | all | all | own only | all (logged) | none |
| Build + campaigns | yes | yes | build, create campaign | no | build |
| Settings (`/api/config`) | full | server/DEX, no secrets | no | no | no |
| Users / invites | create, delete, list | list/stats | no | no | no |
| Logs | all | all | no | no | no |
| Debug / FCM test | yes | yes | no | no | no |
| Panel override | yes | yes | no | no | no |
| DEX deploy | yes | yes | no | no | no |
| Overlays | yes | yes | no | no | no |
| AI analysis | unlimited | 1/12 h | 1/12 h | 1/12 h | 1/12 h |
| TW / steal | all | all | own devices | visible devices | none |
| Team page | all | all | no | no | no |
| Show card | yes | yes | yes | yes | no |

Notes: device visibility also honors `hidden_from` and worker ownership
(`WorkerNick`). Trafegadores get the build page only. Since 0.1.8 the team,
users, logs and debug pages are staff-only, and owner/admin can use the team
page without a `can_team` grant. The server checks every route; `applyRoles`
and the hash router mirror it for UX.

## 7. Docs and verification

| Doc | Use |
| --- | --- |
| `docs/README.md` | index and reading order |
| `docs/code-index.md` | generated file→module index |
| `docs/ai-workflow.md` | token budgets, agent matrix, definition of done |
| `docs/function-map.md` + `.json` | generated routes/symbols; grep, don't read |
| `docs/documentation-guide.md` | doc types, lifecycle and gates |
| `docs/operations/update-plan.md`, `docs/backlog.md`, `docs/code-plan.md` | release, queue, structure plan |
| `docs/decisions/` | ADRs |
| `docs/reports/2026-11-audit-summary.md` | audit digest, field knowledge, open IDs |
| `docs/apk/funcoes-do-produto.legacy.md` | superseded product inventory |
| `docs/apk/capacidades.md` | current function inventory |
| `docs/apk/taticas.md`, `docs/apk/operacao.md` | tactics and field checklist |
| `docs/apk/arquitetura.md`, `docs/apk/bibliotecas.md` | APK layers and toolchain |
| `docs/operations/campanhas.md`, `docs/operations/proveniencia-build.md` | keys and attestation |
| `docs/operations/injecao.md`, `docs/operations/catalogo-pishing.md` | overlay protocol/catalog |
| `docs/operations/sms-br.md`, `docs/operations/eventos-confiaveis.md` | SMS at-rest and event ordering |
| `docs/operations/play-protect.md` | install gate, bisect, spoof decision |
| `docs/planos/` | active plans |
| `docs/reports/2026-12-03-bytepass-lessons.md` | removed bypass service lessons |

```bash
cd server && go vet ./... && go test ./...
scripts/check.sh --fast     # scripts, docs, map, gofmt, vet, race, panel JS
scripts/check.sh            # + loader/app Kotlin compile
scripts/check-map.sh        # this map still matches the tree
scripts/check-modules.sh    # every source file has a complete module entry
```

Device work: `scripts/bootstrap-agent.sh --pkg <pkg>`; harness in `scripts/e2e/`.
Release gate: loader + PackageInstaller with Play Protect ON, spoof off.

## 8. Update protocol

1. Add/remove/rename a module, route, store, script, data flow or permission.
2. Add or update the matching module entry in `ai-map.json`: paths, role, doc
   anchor, invariants, tests (or `test_gap`), verify. Keep one entry per subject.
3. Update `ai-map.md` and the owning doc in the same change.
4. Run the module verify command, `scripts/check-modules.sh` and
   `scripts/check-map.sh`; regenerate `docs/code-index.md`.
5. Regenerate `docs/function-map.md` when routes/symbols change.
6. Run `scripts/check-docs.sh`.
7. Keep the change in the same commit as the code.
8. If the map needed a paragraph to explain a new invariant, add it here rather
   than only in the commit message.
