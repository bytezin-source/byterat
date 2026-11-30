# ProtectAntiLeak

APK protection pipeline used by `server/builder.go` and the standalone Telegram
bot. `protect_policy.py` holds the ZIP-spoof decision: the spoof is currently
off because Play Protect's verifier fails installs that carry it. See
`docs/play-protect.md`.

## Telegram bot

```sh
BOT_TOKEN=<rotated-token> ALLOWED_USERS=<telegram-id,...> python3 tg_protect_bot.py
```

- `BOT_TOKEN` falls back to the shared token committed in the script; rotate it
  in BotFather and export the new value.
- `ALLOWED_USERS` is optional and **empty means any Telegram user can build**.
  Set it in deployment (the bot logs a warning otherwise).
- `SERVER_URL` is the default server baked into generated loaders; it can also
  be set per user from the bot menu.
- `PUBLIC_DIR` (default `../server/public`) receives `main.apk` after protection.

## Policy test

```sh
python3 -m unittest test_protect_policy -v
```
