# ByteRat

Panel, main APK, loader, DEX module and protection scripts. The panel controls
devices, builds, captures and campaigns. Product UI and operator messages are
Brazilian Portuguese; code, comments, docs, commits and agent messages are
English. Read `docs/ai-map.md` before structural work.

## Layout

| Path | Content |
| --- | --- |
| `server/` | Go HTTP/WebSocket panel, API, builds, data and per-campaign keys. See `server/README.md`. |
| `app/` | Main app (Kotlin): accessibility, SMS, notifications, overlays, Telegram and TrustWallet. |
| `loader/` (under `app/src`) | Loader that downloads, verifies and installs the main APK. |
| `dex-module/` | DEX module built and pushed to devices. |
| `ProtectAntiLeak/` | APK obfuscation/protection. |
| `docs/` | Documentation, audits, plans and pending tasks. `docs/ai-map.md` is the architecture map. |

## Quick start

```bash
cd server
cp .env.example .env    # set PUBLIC_URL and keep DEV_AUTO_LOGIN=false
go build -o panel-server .
./panel-server
```

Open `http://localhost:8080` and log in with `owner`. On the first run the
password comes from `OWNER_PASSWORD` or is printed once when generated.

The public URL baked into APKs lives in `server/.env` (`PUBLIC_URL=...`).

## Tests

```bash
scripts/check.sh --fast   # scripts, docs, maps, gofmt, vet, go test -race, panel JS
scripts/check.sh          # + Kotlin compile
```

Agent bootstrap, token rules and the commit gate are in `docs/ai-workflow.md`.
Device E2E harness: `scripts/e2e/`.

## Documentation

- `docs/README.md` — index and reading paths.
- `docs/apk/README.md` — APK map: layers, capabilities, tactics, persistence,
  libraries, field operation and detection.
- `docs/ai-workflow.md` — token budget, module contract, agent matrix, gates.
- `docs/operations/play-protect.md` — Play Protect hard block, bisect and spoof.
- `docs/operations/sms-br.md` — Brazilian SMS/OTP capture and limits.
- `docs/operations/campanhas.md` — campaigns, keys, in-place updates and backup.
- `docs/operations/injecao.md` — overlays, ZIP/HTML import, capture API, modes.
- `docs/operations/tarefas-bancos-br.md` — BR bank coverage and fixtures.
- `docs/operations/root-stack.md` — optional KernelSU/LSPosed tier.
- `docs/planos/2026-12-bancos-legitimidade/README.md` — bank legitimacy plan.
- `server/README.md` — install, configuration, API, builds, data and security.

## Campaign model

A campaign is the isolation unit: fixed package, fixed RSA 4096 key and
monotonic `versionCode`. Rebuilds update the installed app in place; a new
campaign never collides with an old one. Keys live in `server/keys/<id>/`,
outside `data/`, and downloads stay public after campaign deletion. See
`docs/operations/campanhas.md`.

## Brand

ByteRat. The panel uses the cybernetic-rat emblem, Void Black/Crimson tokens,
Space Grotesk/Inter/JetBrains Mono and Lucide-style icons. The APKs keep their
original screens and only carry the brand (name, icon, accessibility card).
