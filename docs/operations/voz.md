---
tags: [operations, voice, tts]
status: active
updated: 2026-12-03
---

# Voice (TTS)

The **Áudio** tab turns short text into an MP3 through Venice. The provider
model is `tts-kokoro` but the UI only offers **Feminina** and **Masculina**.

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

## Audio file playback (device)

Same tab, independent from TTS. The operator picks a local audio file, the panel
uploads it to `/api/upload` and sends `play_sound` with the returned URL and a
`loop` flag. Without `loop` the device plays once and releases itself; with
`loop` it repeats, holds a partial wake lock and keeps playing with the screen
off until `stop_sound`. Common containers (mp3, m4a, mp4, ogg, wav, aac, flac)
are accepted; codec support is the device's.

`stop_sound` is idempotent and also ends an active one-shot. Playback is one
track at a time: a new `play_sound` cancels and deletes the previous download
and temp file.
