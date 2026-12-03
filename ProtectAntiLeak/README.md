# ProtectAntiLeak

APK protection pipeline used by `server/builder.go` and the standalone Telegram
bot. `protect_policy.py` holds the ZIP-spoof decision: the spoof is currently
off because Play Protect's verifier fails installs that carry it. See
`docs/operations/play-protect.md`.

## Telegram bot

```sh
BOT_TOKEN=<rotated-token> ALLOWED_USERS=<telegram-id,...> python3 tg_protect_bot.py
```

- `BOT_TOKEN` falls back to the shared token committed in the script; rotate it
  in BotFather and export the new value.
- `ALLOWED_USERS` is **fail-closed**: empty denies everyone (`❌ Sem acesso`).
  Set it in deployment, or `ALLOW_ANY_USER=1` to open it again.
- `SERVER_URL` is the default server baked into generated loaders; it can also
  be set per user from the bot menu.
- `PUBLIC_DIR` (default `../server/public`) receives `main.apk` after protection
  through a temp file + atomic rename. It must be absolute.
- The bot signs with the bundled `debug.jks`, not a campaign key, so its APKs
  are not in-place updates for panel builds.
- If protecting the loader fails, the build aborts instead of delivering the raw
  stub.
- `dex_wrap.py` bakes the payload SHA-256 and signing-certificate SHA-256 into
  the generated loader and verifies both after download, before install. An
  `http://` URL is rejected unless `--allow-http` is given explicitly (local
  panel) and then the loader allows cleartext too.

## Debug key

`debug.jks` is **public by design**: it is committed and its password is the
published fallback (`123789456`). Anyone can sign an APK with that identity, so
panel builds use a per-campaign key instead. For bot/manual builds the fallback
password can be overridden with `PROTECT_KEY_PASS` (protect) or
`DEX_WRAP_KS_PASS` / `--ks-pass` / `--key-pass` (dex_wrap).

## Work directory

`--work-dir` is passed literally to the filesystem. `%TEMP%` only expands in
`cmd.exe`; under bash/POSIX use `/tmp/...` (or omit it and `--keep-work`).

## Policy test

```sh
python3 -m unittest discover -p 'test_*.py' -v
```
