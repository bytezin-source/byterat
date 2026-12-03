# ByteRat — control panel server

HTTP + WebSocket server for the panel: authentication, devices, APK builds, DEX
module, SMS/notifications, bank captures, Telegram and TrustWallet screens.

## Files

Start from `../docs/ai-map.md` and `../docs/function-map.md`; do not open the
whole directory. Groups:

| Group | Files |
| --- | --- |
| Startup/routes | `main.go`, `routes*.go` |
| Device hub | `hub.go`, `screen.go`, `redis.go` |
| Builds/signing | `builder.go`, `campaigns.go`, `provenance.go`, `dex*.go` |
| Stores/archives | `auth.go`, `users.go`, `teams.go`, `grabstore.go`, `*archive.go`, `overlays.go`, `steal*.go` |
| Panel UI | `panel/`, `static/` |
| Runtime state | `data/` (users, invites, keys), `keys/` |
| Generated | `builds/`, `public/`, `uploads/`, `data/diag/`, `data/modules/` |

Plugin-like one-offs live in `scripts/legacy/`; runtime Python helpers
(`tg_steal.py`, `tg_config.json`) stay here because Go invokes them by path.

## Requirements

- Go 1.26 or newer.
- To build APKs: JDK 17+, Android SDK (`ANDROID_HOME` or `local.properties`) and
  Python 3 with the dependencies of `ProtectAntiLeak/`.
- Optional: Redis (multi-server mode), Telegram bot token. FCM is disabled until a key is added.

The server itself runs on Linux and Windows. On Windows Gradle is called through
`cmd /c gradlew.bat`; on Linux/macOS the `gradlew` script runs through `sh`.

## Quick start

```bash
cd server
go build -o panel-server .
./panel-server
```

Open `http://localhost:8080`. The server listens on `:8080` and uses
`http://localhost:8080` as the public URL by default.

On the first run the server creates `config.json`, `data/`, `builds/`,
`uploads/`, `public/`, `panel/`, `data/modules/` and the mirror key.

## Access and session

The panel requires a login. `DEV_AUTO_LOGIN=true` in `.env` grants owner access
without a password — convenient on `localhost`, risky behind a tunnel because
every visitor arrives from `127.0.0.1` and becomes owner.

```bash
DEV_AUTO_LOGIN=false
```

Login lives at `/login`, with a `session` cookie (HttpOnly, SameSite=Lax, 30
days, `Secure` when the request is HTTPS or carries
`X-Forwarded-Proto: https`). `POST /api/logout` ends the session. Failed logins
are throttled per IP+login (6 failures per 10 minutes).

The panel WebSocket uses the same session and checks the `Origin` against the
public URL, mirror domains and localhost to block cross-site socket hijacking.
Without a session only the device channel (`/ws?role=device`) stays open.

## Owner account

- Login: `owner`
- File: `data/users.json`
- Hash: bcrypt (cost 12)

On the first run without any owner, the password comes from `OWNER_PASSWORD`.
When the variable is absent, a random password is generated and printed once in
the log. There is no fixed password in the source.

To rotate the password, generate a new hash and replace `pass_hash`:

```bash
cd server
mkdir -p /tmp/hashpw && cd /tmp/hashpw
go mod init hashpw >/dev/null 2>&1
go get golang.org/x/crypto/bcrypt >/dev/null 2>&1
cat > main.go <<'EOF'
package main

import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	h, err := bcrypt.GenerateFromPassword([]byte(os.Args[1]), 12)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(h))
}
EOF
go run . 'NEW-STRONG-PASSWORD'
```

Copy the hash into the `owner` record in `data/users.json`, restart the server
and confirm the login. Do not edit the file while the server is running.

## Configuration (`config.json` and `.env`)

`.env` (inside `server/`) is read at start and overrides `PUBLIC_URL` and
`LISTEN`. Use `PUBLIC_URL` for the tunnel URL and avoid editing the same field
in both places:

```bash
cp .env.example .env
$EDITOR .env
```

| Field | Description |
| --- | --- |
| `listen` | Listen address (default `:8080`; use `:443` for automatic HTTPS). |
| `public_url` | URL baked into APKs and used in links. May come from `PUBLIC_URL`. |
| `telegram` | `bot_token`, `owner_id`, `chat_id`, `send_info`, `only_owner`, `fallback_number`. |
| `module_key` | Fixed key for `POST /api/dex/deploy` via `X-Module-Key`. Empty disables it. |
| `use_dex` | Enables DEX module delivery to devices. |
| `ai_key` | NeAI API key used for SMS analysis and suggestions. |
| `domains` | Mirror server list returned by `GET /remote-config`. |
| `redis_url` | `redis://:pass@host:6379/0` or `rediss://`. Empty = single instance. |
| `mirror_key` | Generated automatically; authenticates `PUT /api/mirror`. |

In `.env`: `PUBLIC_URL`, `LISTEN`, `DEV_AUTO_LOGIN` and `OWNER_PASSWORD`. Only the
first two also exist in `config.json`; the others are environment-only.

`GET /api/config` is owner/admin only; admins receive the config without
Telegram, AI and internal keys, and their saves keep the owner's values.
Changes made through `POST /api/config` apply without a restart and require
owner/admin. Secrets are stored in plain text; the server writes `config.json`
with `0600` and fixes the permission on every save.

## API and WebSocket authentication

- Pages and APIs use the `session` cookie.
- APIs under `RequireJSON` return `401 {"error":"não autenticado"}`.
- `GET /ws?role=ui` requires a session.
- `GET /ws?role=device` is open; the device identifies itself in the `hello`
  message.
- `POST /api/dex/deploy` accepts `X-Module-Key` instead of a session.
- `GET /remote-config` is public so a device can discover mirrors.
- Panel responses send `X-Frame-Options: DENY`, CSP `frame-ancestors 'none'`,
  `nosniff`, `Referrer-Policy: same-origin` and HSTS on TLS. Mutations check
  `Origin`/`Sec-Fetch-Site`; forwarded IP headers are trusted only from a
  loopback/private proxy.

## APK build

`POST /api/build` (multipart) accepts:

- `campaign_id` — campaign that signs and defines the package (required). Create
  it with `POST /api/campaigns`; key and package are fixed forever.
- `name` — display name (1–50 characters).
- `worker_nick` — build owner.
- `avatar` (or `icon`, `file`, `avatar_file`) — PNG/JPG up to 2 MB.
- `weight_mb` — padding from 1 to 65 MB.
- When the spoof is on (currently off), protection appends fake central
  records inside the EOCD comment. The ZIP local-header spoof on high-signal entries
  is implemented but **off by default**: Play Protect's verifier rejects it, so
  builds pass `--no-zip-header-spoof` (`zipHeaderSpoofEnabled = false` in
  `builder.go`). The Windows `build_protect.bat` passes the flag too.
  See `docs/operations/play-protect.md`.
- `ui_theme` — empty or `trustwallet`.
- `webview_url` — URL opened after “Concluído”; empty disables it.
- `lang` — `pt`, `en`, `eg`, `ar` or `ru` (default `pt`).
- `perm_notif`, `perm_access`, `perm_overlay`, `perm_location`, `auto_grant` —
  presence enables the matching permission.

Track it through `GET /api/build/status`; files land in `builds/<id>/` and are
served by `GET /download/{id}/{file}`.

Campaigns:

- `GET /api/campaigns` — list without the key password (id, package, fingerprint,
  counters). The password stays only in `keys/<id>/campaign.json`.
- `POST /api/campaigns` — `{"name":"...","package":"..."}`; an empty package is
  generated. Creates the RSA 4096 key in `keys/<id>/`.
- `PATCH /api/campaigns/<id>` — renames only (API; the panel has delete but no
  rename control).
- `DELETE /api/campaigns/<id>` — removes campaign and key; already published
  builds stay downloadable.

Operator flow and details in `../docs/operations/campanhas.md`.

## Signing

Every build is signed with v1 + v2 + v3 using the campaign key and checked with
`apksigner verify --min-sdk-version 21` before publication. If verification or
the certificate does not match, the build aborts. `aapt dump badging` also
confirms the package, `versionCode` and app label of both artifacts.
`versionCode` is monotonic per campaign and persisted before the build starts.

The published `meta.json` carries the APK SHA-256, package, versionCode and
certificate fingerprint. The loader requires all of them and verifies the
downloaded file before installing, so a mirror cannot serve a swapped APK.

## DEX module

A DEX module is a Kotlin plugin loaded at runtime by the app (`DexClassLoader`),
so routines can be fixed without rebuilding the APK. It cannot add manifest
permissions or activities and runs with the app's own permissions.

- `GET/POST /api/dex` — status and manual upload (max 4 MB).
- `GET/POST /api/dex/source` and `POST /api/dex/build` — Kotlin source and build.
- `POST /api/dex/deploy` — CI deploy by key.
- `POST /api/dex/push` — resend to devices.

A successful build is broadcast to online devices automatically; `use_dex`
controls whether devices receive it on connect. The settings card documents the
feature and ships two one-click examples (test notification and on-screen
toast) that compile and push. The result lives in `data/modules/latest.dex`.

## Data and backups

`data/` stores users, invites, teams, devices, SMS, notifications, keylogs,
captures, Telegram sessions and wallets. `keys/` stores signing keys: without
them devices reject updates. Back up with the server stopped:

```bash
tar czf - config.json data panel keys | age -p > backup-$(date +%F).tgz.age
```

The archive contains personal data and the private signing key (with its
password next to it). Without encryption, anyone with the `.tgz` can sign
updates. OpenSSL alternative:

```bash
tar czf - config.json data panel keys | openssl enc -aes-256-cbc -pbkdf2 -out backup-$(date +%F).tgz.enc
```

`scripts/clean.sh` keeps only the newest build. Device archives, `data/diag/`,
`builds/`, `public/` and `uploads/` are disposable; never delete `keys/`,
`data/users.json` or `data/invites.json`.

## Panel hot replacement

`GET/POST/DELETE /api/panel` lists, uploads and removes overrides in `panel/`
(`index.html`, `style.css`, `login.html`, `login.css`, `invite.html`). Disk wins
over embedded files; delete the override to return to the embedded copy.
Static brand assets are served from `/assets/`.

Panel JavaScript is checked with Node 24 (`nvm use 24`, then `node --check`);
older Node versions may reject syntax the panel already uses. See
`docs/operations/injecao.md` for the ZIP importer and the inject contract.

## Optional services

- **Telegram**: set `telegram.bot_token` and `owner_id`; new-device notifications
  and logs.
- **FCM (optional, off by default)**: place `service_account.json` next to the server or a
  `*-firebase-adminsdk-*.json` in `server/`/`app/`.
- **AI**: `ai_key` for device analysis and SMS suggestions.
- **Redis**: only needed for multiple servers; single mode does not use it.

## Troubleshooting

- **Port busy**: change `listen` or stop the old process.
- **Gradle build fails**: check JDK, `ANDROID_HOME`/`local.properties`, the
  `gradlew` execute bit and the job log.
- **`protect_apk.py` fails**: install `ProtectAntiLeak/` dependencies and make
  sure `python3` (the builder resolves `python3` then `python`) is on `PATH`.
- **Device does not connect**: validate `public_url`, firewall and
  `/remote-config`.
- **FCM disabled**: the default. The log reports a missing key; devices stay on the offline queue.
- **Session gone**: expired cookie or removed session; log in again.

## Security

- `DEV_AUTO_LOGIN` gives owner access to every visitor; on a VPS keep it `false`
  and use a strong password.
- Publish behind HTTPS (reverse proxy or `listen: ":443"` with a domain).
- Restrict `config.json`, `data/users.json` and backups.
- Review `domains` and `module_key` before exposing the server.
- `/api/upload` sniffs image/audio magic bytes, caps at 25 MB and serves blobs
  with `nosniff`; it is intentionally public because devices post sounds and
  wallpapers without a session.
