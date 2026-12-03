# Changelog

## 2026-12-03

### Added

- Lina assistant on Venice (`VENICE_API_KEY`, fixed uncensored model) for device
  analysis and traffic drafts, with a strict Lina-only identity, one call/hour
  per user and an `ai_no_limit` test switch.
- **Voz** tab with 50-word limit, female/male pt-BR voices and 15 generations
  per user per day; model name stays hidden.
- Panel **Novidades** tab with a visible `v0.1` badge and a plain-language rule:
  every important commit bumps the version and prepends a readable entry.
- Self-service Telegram chat binding: single-use 10-minute code, `/start`/`/stop`,
  panel Perfil tutorial with copy button and live status, owner list with revoke,
  and delivery filtered by `DeviceAccess`.
- `server/tg_links.go`, `server/tg_bot.go`, `server/routes_tg.go`,
  `server/tg_links_test.go` and canonical `docs/operations/telegram.md`.
- APK map under `docs/apk/`: architecture, capabilities, tactics, persistence,
  libraries, field operation, exports and detection/removal.
- Module contract: every source file mapped in `docs/ai-map.json` with role,
  invariants, tests/`test_gap` and verify; `scripts/check-modules.sh` gate and
  generated `docs/code-index.md`.
- Consolidation plan `docs/planos/2026-12-consolidacao/` for landing removal,
  Telegram access, account reset, “Lina” AI, BytePass removal and Play Protect.

### Changed

- Docs reorganized into `apk/` and `operations/`; `funcoes-do-produto.md` is
  superseded by `apk/capacidades.md`.
- `scripts/check.sh --fast` now runs the module map gate.
- AI workflow: no Codex and no new subagents; work and review directly with
  the matching skill.

### Fixed

- Wallpaper change decodes a bounded bitmap, sets system and lock wallpaper and
  reports unsupported/permission failures.
- Screen viewer drops stale frames and uses a lighter 480px/50 JPEG so it does
  not queue behind device frames.
- APK map claims corrected against source: loader pins, DEX loading, 1×1 anchor,
  server-side offline queue, outbox pong semantics, shared permissions and
  package-removal behavior.

### Removed

- Removed the public landing page, its `/landing` and `/site` routes, and the
  standalone distribution.
- Panel 0.1.6 removes the sibling BytePass service, its engine, worker, database,
  systemd/env setup and the prestige-bypass option. Builds end at
  `loader.apk`/`main.apk`; reusable lessons are in
  `docs/reports/2026-12-03-bytepass-lessons.md`.

## 2026-12-02

### Added

- Prestige bypass from the panel Build tab: preset select, post-build BytePass
  call, progress and `bypass.apk` download. Internal key auth.
- `GET /api/bytepass/presets`, `POST /api/internal/bypass` (BytePass).
- Gate icon from the payload's own launcher icon.
- Project map (`docs/ai-map.md`), generated function map, context helper, doc and
  comment gates, size gate, clean scripts.
- BytePass gates (`scripts/check.sh`, docs/comments) and 12 ZIP/preset tests.
- Screenshot evidence for both themes under `/tmp/opencode/theme-*2.png`.

### Fixed

- Skeleton mode no longer halves the screen: it replaces the VNC canvas in
  place, VNC stays warm and the touch overlay follows the active canvas.
- Resize handle follows the active theme accent instead of hardcoded purple.
- ByteRat APK rejection by apktool: ZIP flag/65,535-byte name normalization and
  collision restoration (`classes.dex/`, `resources.arsc/`,
  `META-INF////.9.png`).
- Gate detected install by hardcoded package; now reads `assets/.tp`.
- Gate stayed on “finalizing”; success receiver closes the UI and opens the
  payload.

### Changed

- Language rule: pt-BR only for UI and operator replies; English everywhere else.
- Old audits consolidated into one compressed digest; `ai-context.md` folded
  into `ai-workflow.md`; SMS encryption folded into `sms-br.md`.
- Only two panel themes: `skeet` (green) and `crimson` (red); legacy values
  normalize to green.
- Generated artifacts pruned; clean scripts keep only the newest job/build.
- Settings page is owner/admin only. Telegram, Android 16 guidance and the AI
  key are owner-only cards; admins get the config without those secrets and
  their saves preserve the owner's values.
- Runtime state cleared: device roster, per-device archives, logs and generated
  APKs/jobs.
- Subagents paused by the operator; usage rules recorded for release.
