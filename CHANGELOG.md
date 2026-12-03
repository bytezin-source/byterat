# Changelog

## 2026-12-03

### 0.1.8.5 — Wallpaper fit, permission editing and theme for everyone

#### Added

- `PATCH /api/users/{id}` accepts `role` and/or `can_team`; owner and admins
  edit common users, only the owner edits another admin, and the owner row stays
  fixed. New `AuthStore.SetRole` and `TestUpdateUserPermissionMatrix`.
- Users table exposes the role select and team toggle to staff, with the delete
  action kept owner-only.
- Android 11+ notice on the build page and in the news entry.

#### Changed

- `minSdk` lowered 33 → 30 (Android 11+). The gallery uses
  `READ_EXTERNAL_STORAGE` (maxSdk 32) below Android 13, `getPhoneNumber` falls
  back to `SubscriptionInfo.number`, and the granular-scroll guard moved to 35.
- The wallpaper picker center-crops any photo to 1080x2340 and uploads a JPEG,
  so the launcher receives an image already matched to the screen; the preview
  uses a fixed 9:19.5 frame with `object-fit: cover`.
- The theme card moved from Settings to Profile and is available to every role;
  the sidebar toggle remains.
- Panel version `0.1.8.5`.

### 0.1.8 — Profile identity, staff-only pages and Show card

#### Added

- Panel **Show** tab for workers, vbivers and staff: aggregates the visible
  device count and most common bank (never SMS/OTP/PII), takes an earned amount
  in BRL/USD/EUR plus an optional catchphrase, and renders a downloadable
  1080x1350 ByteRat card with the profile photo in both themes.
- Self-service profile photo (PNG/JPEG magic sniff, 2 MB cap, decode check) and
  display-name/catchphrase editing; `data/avatars/<userID>.<ext>`.
- Six built-in rat avatars offered on the first login and from the profile
  camera button; a custom upload replaces them. Images are AnimeAPI-generated
  under `server/static/assets/rat-1.png`…`rat-6.png`.
- A session reminder points unbound accounts to the Telegram binding card.
- `PATCH /api/profile`, `POST /api/profile/avatar`,
  `POST /api/profile/avatar/preset`, `GET /api/avatars/{id}` and `GET /api/show`;
  avatar files are removed with the user.
- `server/show.go`, `server/show_test.go` and `scripts/tests/test_panel_show.py`.

#### Changed

- Team, Users, Logs and Debug are staff-only in the sidebar, the hash router and
  the API; a `can_team` worker no longer reaches logs. Owner/admin can manage a
  team without a `can_team` grant, and Debug now admits admins.
- Device map switched from the blocked `tile.openstreetmap.org` to the keyless
  Esri Dark Gray basemap with attribution (OSM hosts block the panel origin and CARTO now watermarks keyless requests).

#### Fixed

- OpenStreetMap "Access blocked / tile usage policy" made the map stay blank
  even though the device location arrived.

### 0.1.7 — Audio tab

#### Added

- Panel **Áudio** tab: upload an audio file, play once or loop until **Parar**;
  loop playback holds a partial wake lock so it survives the screen going off.
  TTS moved into the same tab; audio format list covers mp3/m4a/mp4/ogg/wav.
- Loader Play Protect warning fix under test on a real device: the loader now
  drops cosmetic packing (decoys, fake DEX names, META-INF spam, name bomb, DEX
  rewrite, padding) while the main APK keeps the full protection. The first
  real-device run passed; other devices can still show the "possibly harmful"
  screen, where continuing works.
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

#### Changed

- Docs reorganized into `apk/` and `operations/`; `funcoes-do-produto.md` is
  superseded by `apk/capacidades.md`.
- `scripts/check.sh --fast` now runs the module map gate.
- AI workflow: no Codex and no new subagents; work and review directly with
  the matching skill.

#### Fixed

- A superseded sound download no longer clears the playing state of the track
  that replaced it; the current-file check now runs under the player lock.
- The sound button no longer stays stuck on "Carregando…" when the device never
  answers; a 60 s timeout restores the button with an error.
- "Vazio arquivo" typo in the panel sound error and "não resposta" in the TTS
  timeout.
- Wallpaper change decodes a bounded bitmap, sets system and lock wallpaper and
  reports unsupported/permission failures.
- Screen viewer drops stale frames and uses a lighter 480px/50 JPEG so it does
  not queue behind device frames.
- APK map claims corrected against source: loader pins, DEX loading, 1×1 anchor,
  server-side offline queue, outbox pong semantics, shared permissions and
  package-removal behavior.

#### Removed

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
