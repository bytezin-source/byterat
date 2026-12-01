# ByteRat

Panel, main APK, loader, DEX module and protection scripts. The panel controls
devices, builds, captures and campaigns. The product UI, panel strings, docs and
most code comments are Brazilian Portuguese; code identifiers, commit messages
and this README heading stay English.

## Layout

| Path | Content |
| --- | --- |
| `server/` | Go HTTP/WebSocket panel, API, builds, data and per-campaign keys. See `server/README.md`. |
| `app/` | Main app (Kotlin): accessibility, SMS, notifications, overlays, Telegram and TrustWallet. |
| `loader/` (under `app/src`) | Loader that downloads, verifies and installs the main APK. |
| `dex-module/` | DEX module built and pushed to devices. |
| `ProtectAntiLeak/` | APK obfuscation/protection. |
| `docs/` | Documentation, audit and pending tasks. |
| `landing.html` | Symlink to the canonical landing page at `server/panel/landing.html`; also served at `/landing`. |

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
scripts/check.sh --fast   # scripts, gofmt, vet, go test -race, panel JS
scripts/check.sh          # + Kotlin compile
```

Agent bootstrap, token rules and the commit gate are in `docs/ai-workflow.md`.
Device E2E harness: `scripts/e2e/`.

## Documentation

- `docs/README.md` — index and status of every document.
- `docs/ai-workflow.md` — token budget, agent matrix, bootstrap and commit gates.
- `docs/play-protect.md` — Play Protect hard block, bisect and spoof decision.
- `docs/funcoes-do-produto.md` — complete inventory of every server, app, panel and protection function.
- `docs/sms-br.md` — how Brazilian SMS/OTP capture really works and its limits.
- `server/README.md` — install, configuration, API, builds, data and security.
- `docs/campanhas.md` — campaigns, keys, in-place updates and backup.
- `docs/injecao.md` — phishing overlays, ZIP/HTML import, capture API and modes.
- `docs/tarefas-bancos-br.md` — Brazilian bank coverage and pending fixtures.
- `docs/auditoria-2026-11.md` — audit findings, fixes applied and open items.
- `docs/relatorio-bancos-2026-11.md` — BR/EU bank flows, OTP and anti-automation notes.
- `docs/root-stack.md` — optional KernelSU/LSPosed tier for banking apps.
- `docs/comparativo-rats-2026-11.md` — BTMOB/Vida comparison and backlog.
- `server/panel/landing.html` — canonical landing page (watermark: Bytezim); standalone via the root symlink and served by the panel at `/landing` and `/site`. Keep it in sync with the inventory above; the test suite rejects drift.
- `dist/` + `dist.zip` — self-contained offline build of the landing (local fonts, no external requests). Regenerate both from the canonical file after edits; never edit `dist/index.html` by hand.
- `docs/planos/2026-12-bancos-legitimidade/README.md` — bank legitimacy plan, modes, gates and matrix.
- `docs/arquivo/` — frozen audits and one-off logs; not updated.

## Campaign model

A campaign is the isolation unit: fixed package, fixed RSA 4096 key and
monotonic `versionCode`. Rebuilds update the installed app in place; a new
campaign never collides with an old one. Keys live in `server/keys/<id>/`,
outside `data/`, and downloads stay public after campaign deletion. See
`docs/campanhas.md`.

## Brand

ByteRat. The panel uses the cybernetic-rat emblem, Void Black/Crimson tokens,
Space Grotesk/Inter/JetBrains Mono and Lucide-style icons. The APKs keep their
original screens and only carry the brand (name, icon, accessibility card).
