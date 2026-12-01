# Panel, build tooling and protection audit — 2026-11-30

Read-only audit of `server/panel/**`, `ProtectAntiLeak/**`, `build.go`,
`scripts/**`, generated files and docs. The running server and emulator were not
touched. Findings are for later application; nothing was fixed.

Severity: **P0** exploit/data loss · **P1** likely bug/security · **P2**
edge/robustness · **P3** cleanup.

## Findings

### P-01 (P1) — `scripts/build-campaign.sh` silently drops every extra curl flag

`scripts/build-campaign.sh:18` builds the request as
`curl ... "$@" "$BASE/api/build"`. The documented call passes `--` before the
extra `-F` flags, so curl treats `-F`/`perm_access=1` as URLs, not form fields.
Evidence: build `20261130-120528-515ea488` was created with
`-- -F perm_access=1 -F perm_overlay=1 ...` and `meta.json` recorded every
permission as `false`.

Impact: operators believe a build has accessibility/overlay/notification and the
APK ships without them. Fix: strip a leading `--` from `$@` (or document calls
without it) and assert the requested form fields in `meta.json` before returning
success. Test: shell test with a fake curl that prints argv.

### P-02 (P2) — generated `native_data_gen.c` is tracked but every compile rewrites it with placeholders

`app/src/main/cpp/native_data_gen.c` is committed with the last campaign values,
but `preBuild` regenerates it. `scripts/check.sh` and any bare Gradle compile
therefore leave the tree with `https://CHANGE-ME.example.com` / `com.bytrat.app`
(observed after the app audit compile). Panel builds pass `-PSERVER_URL` and
`-PAPP_PKG`, so the panel path is correct, but a later `git commit -a` can bake
the placeholders.

Fix: stop tracking the file (add to `.gitignore`; `preBuild` always generates
it), or add a post-check restore and a guard test that greps for `CHANGE-ME`.
Never hand-edit it.

### P-03 (P2) — legacy `build.go` is dead and cannot compile

(Deleted in `cf66222`; this text is historical.)

`go build build.go` fails with undefined `Handler`; the file also calls
`prota/protect_apk.py`, which does not exist (`ProtectAntiLeak/` is the real
path) and uses a fixed `ProtectAntiLeak/debug.jks`. The panel builder is the only
working pipeline, so the legacy file invites drift (it needed a separate
`--no-zip-header-spoof` patch in this session).

Fix: delete `build.go`/`patch.go` or move them to `legacy/` with a README and a
compile check; keep one pipeline.

### P-04 (P2) — panel has no campaign delete/rename despite the API

`server/panel/index.html` can create and select campaigns, but there is no
`DELETE /api/campaigns/{id}` or rename control. Cleaning a test environment
requires curl. Fix: add a danger action with confirmation and the existing
`CampaignBusy` 409 handling surfaced to the operator.

### P-05 (P2) — CSP only declares `frame-ancestors`/`base-uri`/`object-src`

`server/main.go:85`. The panel is one large inline script and imports Leaflet
from cdnjs, so a strict policy needs a nonce/hash or `'unsafe-inline'` plus the
CDN allowlist. As written, an injected `<script src=...>` or event handler runs.
`esc()` coverage is good (SMS, notifications, contacts, invites, AI output,
device fields), so this is defense-in-depth, not an active hole.

Fix: add `script-src 'self' 'unsafe-inline' https://cdnjs.cloudflare.com`,
`style-src 'self' 'unsafe-inline'`, `img-src 'self' data: blob:`, `connect-src
'self' ws: wss:`, `frame-src 'self'`, `form-action 'self'`. Removing inline
handlers for a nonce is a larger refactor.

### P-06 (P2) — preview `postMessage` accepts any origin/source

`index.html:12982` (was 12805) accepts `phish_preview_submit` and writes the JSON into a
`textContent` box. Data is not executed, but any framed page or opener can spoof
the preview log. Fix: verify `e.source === injectPreviewFrame.contentWindow`
(and `e.origin === location.origin`), then ignore the rest.

### P-07 (P2) — docs still describe the ZIP header spoof as active

- `docs/funcoes-do-produto.md:45` lists it as a current feature.
- `server/README.md:144` says it “also corrupts” headers and that the flag
  disables it, implying default-on.
- `docs/play-protect.md:58` still says the flag was appended to both calls,
  while `builder.go` now uses `zipHeaderSpoofArgs()`.

Fix: state “implemented, disabled by default (`zipHeaderSpoofEnabled=false`)”
and point to the Play Protect gate. Update the audit entry at
`docs/auditoria-2026-11.md:68` with the regression.

### P-13 (P1) — the Telegram protection bot still enables the ZIP header spoof

`ProtectAntiLeak/tg_protect_bot.py:386-397` and `:403-414` build the protect
command without `--no-zip-header-spoof`. Any APK produced by the bot will hit the
same Play Protect hard block fixed in the panel builder. It also hardcodes
`BOT_TOKEN` (`:23`) and uses an optional allowlist (`ALLOWED_USERS`; empty means
any Telegram user), and accepts an arbitrary host `PUBLIC_DIR` (`:519`).

Fix: add the flag (or a shared policy module), document the token rotation and
set `ALLOWED_USERS` in deployment. Test: assert the argv contains the flag.

### P-14 (P2) — bot allows any user when `ALLOWED_USERS` is empty

`tg_protect_bot.py:63-64,149`. With the token public in the repo and no env
allowlist, anyone who finds the bot can run builds that write into the host
`public/` path. Fix: fail closed (require at least one id) or document it as
intentional for a private bot.

### P-08 (P3) — every static asset is served with `no-store`

`server/main.go:73` applies `Cache-Control: no-store` to all `serveFile` calls:
panel CSS/JS/images and landing assets re-download on every visit. Fix: no-store
for HTML/API, `public, max-age=300` (or hashed names) for immutable assets and
builds.

### P-09 (P3) — Leaflet is a hard CDN dependency

`index.html:17` loads Leaflet from cdnjs; an offline panel or blocked CDN loses
the geo map. Fix: vendor the 45 KB minified JS into `server/panel/assets` or
degrade to a coordinate list when `L` is undefined.

### P-10 (P3) — invite PNG falls back to a fake code

`invite.html:1614` renders `BRT-VIP-INVITE` when the field is empty, producing a
shareable-looking pass that does not exist. Fix: render a “no code” state or
keep the previous code visible until the input is valid.

### P-11 (P3) — `data-lat`/`data-lon` are interpolated without `esc`

`index.html:2569` uses raw `locData.lat/lon`; GPS coordinates usually parse as
numbers, but the device payload is not typed server-side. If a string ever
arrives, a quote breaks the attribute. Fix: `esc(String(locData.lat))` or
`Number(...)` before interpolation.

### P-12 (P3) — secrets are committed in a private repo without a note

`server/config.json` carries `ai_key` and `mirror_key`; `server/keys/**` carries
campaign private keys and `key_pass` plaintext. Correct for a private repo, but
undocumented if it ever becomes public. Fix: a short “what is secret” section in
`server/README.md` and an encrypted backup note (`docs/campanhas.md`).

## Strong points

- `esc()` is the default in every device/SMS/notification/contact/invite/AI
  render path checked; no unescaped server string reached `innerHTML`.
- Cookies are `HttpOnly`, `SameSite=Lax`, `Secure` on TLS; mutations check
  `Origin`/`Sec-Fetch-Site`.
- Uploads sniff magic bytes, rewrite extensions and are size-capped; builds are
  signed and verified with fingerprint/identity checks.
- The build queue is serialized by one worker; delete checks `CampaignBusy`;
  campaign packages are validated and reserved prefixes rejected.
- ZIP spoof is now documented at the function, the builder constant and the
  dedicated doc.

## Count

P1: 2 · P2: 7 · P3: 5 · P0: 0.
