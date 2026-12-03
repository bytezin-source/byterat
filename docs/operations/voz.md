---
tags: [operations, voice, tts]
status: active
updated: 2026-12-03
---

# Voice (TTS)

The **Voz** tab turns short text into an MP3 through Venice. The provider model
is `tts-kokoro` but the UI only offers **Feminina** and **Masculina**.

English by project rule; UI copy is pt-BR.

## Limits

- 50 words per request (400 above that), 400 characters in the textarea.
- 15 successful generations per user per day; the counter is in memory keyed by
  user and local date, so a restart resets it. The page shows the remaining
  count and the 16th call returns 429.
- Only successful provider calls consume the quota.

## Voices and key

- `feminina` → `pf_dora`, `masculina` → `pm_alex` (pt-BR Kokoro voices).
- Key resolution is the same as Lina: `VENICE_API_KEY` from the environment,
  then `config.ai_key`.
- Audio is returned as `audio/mpeg`; the panel plays it from a blob URL and
  revokes the previous one.

## Endpoints

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| `GET` | `/api/tts` | — | `{used,left,daily}` |
| `POST` | `/api/tts` | `{text,voice}` | MP3 bytes |

Any session may call both. There is no server-side file retention.

## Verify

```bash
cd server && go test -race -run 'Tts' ./...
```

Tests cover voice mapping, the 15th/16th call, the word limit and the status
counter through a fake provider.

## Failure modes

- **400 key**: set `VENICE_API_KEY`.
- **429**: daily limit; resets at local midnight or on restart.
- **502**: provider error; the message is shown in the tab.
