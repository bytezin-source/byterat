---
tags: [operations, ai, lina]
status: active
updated: 2026-12-03
---

# Lina — panel assistant

Lina is the panel AI. It answers device summaries and traffic message drafts
through Venice. The panel never names the provider model.

English by project rule; UI strings and prompts are pt-BR.

## Key and provider

- `VENICE_API_KEY` in `server/.env` is the primary key; `loadDotEnv` applies it
  and the process wins over `config.json.ai_key`, which stays as fallback for
  servers without an env file.
- Text calls use `POST https://api.venice.ai/api/v1/chat/completions` with
  Bearer auth and the fixed model `deepseek-v4-1-flash-1017-uncensored`.
- Every call carries a system message fixing the identity: **the assistant is
  Lina and may never call itself anything else**, regardless of the model name.
  The UI also only says Lina.
- The AI card in **Ajustes** shows the fallback key field and the test switch;
  the config response hides `ai_key` from admins and zeroes it for them.

## Limits

- One fresh analysis per panel user per hour; owners bypass.
- The **Modo de teste (sem limite)** switch (`ai_no_limit`) skips the window.
- A failed provider call does not consume the hour.
- A cached device analysis (`dev.AiAnalysis`) returns immediately for everyone,
  before the limit, and is stamped with `AiLastAnalyzeAt`.
- Traffic drafts share the same per-user limiter.

## Flows

- `POST /api/ai_analyze` builds the prompt from device state, apps, accounts,
  banks and the latest 100 SMS; the result is cached on the device.
- `POST /api/ai_traffic` turns a conversation into three SMS drafts.
- Missing key returns 400 naming `VENICE_API_KEY`; provider failures return 502
  with a pt-BR error.

## Verify

```bash
cd server && go test -race -run 'Lina|Ai' ./...
```

Tests cover provider parsing, cache short-circuit, hour rejection, owner and
test-flag bypass, missing key, and the traffic call through a fake endpoint.

## Failure modes

- **400 key**: `.env` missing `VENICE_API_KEY` and config empty.
- **429**: hour window active; wait, use an owner, or turn the test switch on.
- **502**: provider timeout/HTTP error; retry after checking the key balance.
