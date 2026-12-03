---
tags: [operations, telegram]
status: active
updated: 2026-12-03
---

# Telegram bot — self-service chat binding

The bot sends new-device notices to **panel users**, not to a fixed chat. Every
user binds a private chat to their own account with a single-use code; the
owner is not in the path.

English by project rule; panel strings quoted below stay Portuguese.

## User flow (Perfil)

The bind card is on `Perfil`, visible to every role:

1. The user opens **Avisos no Telegram** and clicks **Gerar meu código**.
2. The panel shows an 8-byte hex code (10-minute TTL) and a link to the bot.
3. The user opens the bot and sends `/start <code>`.
4. The panel polls `GET /api/telegram/link` every 3 s and flips to the bound
   state without a reload.
5. **Desvincular chat** or `/stop` removes the link. A new code can be issued
   immediately.

The card also has a **Copiar** button for the `/start <code>` command, so the
user does not have to retype anything. A wrong or expired code gets a generic
answer; the panel code can be regenerated.

## Owner flow (Ajustes)

The token is the only secret a human must handle, and it is owner-only:

1. Talk to [@BotFather](https://t.me/BotFather), `/newbot`, copy the token.
2. Paste it in **Ajustes → Bot do Telegram**, keep **Enviar dados** on and
   **Salvar**.
3. Bind the owner's own chat from **Perfil**; role `owner` receives every
   device, so no special ID field exists.
4. **Ajustes → Chats vinculados** lists login, chat, bind time and last
   delivery, with **Revogar**.

`GET /api/config` accepts owner and admin, but only the owner receives the
Telegram block; for the admin the server zeroes it. Operators never see the
token.

## Delivery rules

`TelegramSender.SendInfo(uid, text)` builds recipients on every send:

- every link whose user still exists and is either `owner` or passes
  `hub.DeviceAccess(user, uid)`;
- chats are deduplicated by chat ID;
- each target is revalidated at dispatch (link version, account, access), so a
  revoke during the queue does not deliver;
- a successful send records `last_delivery` only when the chat is still the
  user's current link;
- no-op when `send_info` is off or the token is empty.

There is no global chat and no `only_owner` switch anymore; visibility is the
same policy the panel uses.

## Data and endpoints

`data/tg_links.json` is a 0600 JSON array of `TelegramLink`
(`user_id`, `chat_id`, `username`, `bound_at`, `last_delivery`), written with
`.tmp` + rename. One link per user and per chat: a rebind atomically drops both
old sides. Bind codes live in memory only and die on restart, which is fine for
a 10-minute window; `/stop`, panel unbind and owner revoke also drop the user's
pending codes. `/start` works only in a private chat and must be exactly
`/start <code>` (or `/start@<this bot> <code>`); extra words and other bots are
ignored.

| Method | Path | Role |
| --- | --- | --- |
| `POST` | `/api/telegram/link` | any session; issues own code |
| `GET` | `/api/telegram/link` | any session; own status |
| `DELETE` | `/api/telegram/link` | any session; own unbind |
| `GET` | `/api/telegram/links` | owner; all links |
| `DELETE` | `/api/telegram/links/{userID}` | owner; revoke |

The bot long-polls `getUpdates` (25 s, `allowed_updates=message`), strips a
`@bot` suffix, answers `/start` and `/stop`, and re-reads the token each cycle.
A token change resets the offset and clears the cached `getMe` username before
fetching the new one; removing the token clears it too, and so does the panel
link.

## Failure modes

- **No reply to `/start`**: token empty/wrong (check the panel, then the Bot API
  `getMe`), or the bot process is not running.
- **Code always invalid**: it expired, was already consumed, or the server
  restarted after it was issued; generate a new one.
- **Bound but silent**: `Enviar dados` off, token changed, or the user lost
  access to that device. Check **Ajustes → Chats vinculados**.
- **Save error on bind/revoke**: the reply says so; the change is live in memory
  but a restart can revert it, so repeat the action.
- **Chat bound to the wrong user**: rebind with a fresh code; the old user side
  is replaced.
- **Duplicate manual `chat_id` in the JSON**: `verify()` documents the invariant
  but is not called at load.
- **Bot kicked/blocked**: Telegram answers 403; delivery keeps failing for that
  chat until the user starts the bot again.

## Verify

```bash
cd server && go test -race -run 'Telegram' ./...
bash scripts/check-panel.sh
```

Manual gate: issue a code, send `/start <code>`, confirm the card flips, trigger
a test device event and confirm only allowed chats receive it, then revoke.
