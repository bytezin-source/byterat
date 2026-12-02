# ByteRat E2E harness

This directory is canonical; `scripts/bootstrap-agent.sh` copies the scripts to
`/tmp/opencode` and writes the current device uid. Do not edit `/tmp` copies.
The harness drives the local server at `http://127.0.0.1:8080` and
`emulator-5554`. It never modifies repository files.

## Files

| File | Purpose |
| --- | --- |
| `ws_inject.py` | Owner login, panel WebSocket, `overlay_start` on a package, waits for `phish_data`, prints it, always sends `overlay_stop`. |
| `ws_dump.py` | Sends `dump_tree` and prints the returned `tree_dump` JSON. |
| `studiotest.mjs` | Playwright: login, open the device Phishing tab, open the studio, capture/recapture, click a node, assert the selector; optional axe-core audit. |
| `panel_scroll.mjs` | Wheel bursts must scroll both directions via `scroll` commands and leave taps working (Settings). |
| `panel_keylog_scroll.mjs` | A keylog re-render keeps the row being read in place and still follows at the top. |
| `lockscreen_pin.mjs` | Lockscreen flow: no overlay before the pad, swipe inside the pad forwarded, PIN emitted once. |
| `panel_notif_seed.mjs` | A failed curtain read, an empty one and an imported one are shown differently. |

`devuid.txt` is runtime-only (`/tmp/opencode/devuid.txt`): a fresh install
rotates the uid, so re-run bootstrap for the installed package.

## Prerequisites

```bash
scripts/bootstrap-agent.sh --pkg com.postoteste.app
adb devices -l                     # emulator-5554 must be "device"

# Accessibility service must be enabled and bound for the installed package:
adb shell settings put secure enabled_accessibility_services \
  com.postoteste.app/com.bytrat.core.bg.UiAssistBridge
adb shell settings put secure accessibility_enabled 1
adb shell dumpsys accessibility | grep -E 'Bound services|Enabled services'
```

`ws_inject.py` / `ws_dump.py` read `OWNER_PASSWORD` from the environment, then
`server/.env`, then fall back to `owner` / `ODiqabGRKIk9Q*GTD2E6OHkC`. The
current `.env` has no `OWNER_PASSWORD`, so the fallback is used. Login is
rate-limited after 6 bad attempts (10 min).

Python needs `websocket-client` (already installed):

```bash
python3 -c 'import websocket; print(websocket.__version__)'   # 1.9.2
# if missing: python3 -m pip install --user websocket-client
```

Playwright is installed in `/tmp/opencode/node_modules` (1.65.1) and uses the
cached Chromium at `~/.cache/ms-playwright/chromium-1255`. Node 24 is required:

```bash
cd /tmp/opencode
source ~/.nvm/nvm.sh && nvm use 24
```

## 1. Tree dump (no UI prep needed)

```bash
python3 /tmp/opencode/ws_dump.py --no-shot > /tmp/opencode/dump.json
echo EXIT=$?
python3 - <<'PY'
import json
d = json.load(open('/tmp/opencode/dump.json'))
def walk(n):
    return 1 + sum(walk(c) for c in n.get('c', []))
print(d['event'], d.get('pkg'), d.get('screen_w'), d.get('screen_h'))
print('nodes:', walk(d['tree']))
PY
```

Expected (captured over the Settings homepage):

```
EXIT=0
tree_dump com.android.settings 1080 2400
nodes: 73
```

stderr:

```
[ws_dump] uid=496906f7-3121-4965-8df6-d9dff447592f
[ws_dump] dump_tree sent
```

Without `--no-shot`, stdout also carries `shot` (base64 JPEG, often 80–250 KB).
`--pretty` indents the JSON. Exit `3` means the device answered
`{"ok":false,"error":"a11y_unavailable"}`.

## 2. Inject E2E (default target: `com.android.settings`)

```bash
python3 /tmp/opencode/ws_inject.py
echo EXIT=$?
```

Expected:

```
[ws_inject] uid=496906f7-3121-4965-8df6-d9dff447592f pkg=com.android.settings nonce=...
[ws_inject] launched com.android.settings
[ws_inject] foreground: com.android.settings
[ws_inject] connecting ws://127.0.0.1:8080/ws?role=ui
[ws_inject] device online: x299 fg=com.android.settings a11y=True
[ws_inject] overlay_start sent
{"active": true, "event": "phish_state", "id": "496906f7-...", "pkg": "", "shown": false, "type": "event"}
{"active": true, "event": "phish_state", "id": "496906f7-...", "pkg": "com.android.settings", "shown": true, "type": "event"}
{"data": {"harness": "ws_inject", "nonce": "...", "password": "senha-teste", "pkg": "com.android.settings", "ts": ..., "user": "123456"}, "event": "phish_data", "id": "496906f7-...", "pkg": "com.android.settings", "type": "event"}
[ws_inject] overlay stopped
{"event": "harness_done", ..., "phish_data": true, "overlay_stopped": true}
EXIT=0
```

The built-in page auto-calls `PhishBridge.submit(...)` with a nonce; the script
fails unless that exact nonce comes back. `--html-file` skips the nonce check
and accepts any JSON object from the custom page. `overlay_stop` runs in
`finally`, on timeout and on Ctrl-C. Before connecting, the script polls
`mCurrentFocus` (dismissing an IME with BACK and using `--activity-clear-top`
for Settings) until the target is really in front.

Package override (proven with the clock app):

```bash
python3 /tmp/opencode/ws_inject.py com.google.android.deskclock
```

Other flags: `--no-launch` (do not run adb; the target must already be in front),
`--timeout SECONDS`, `--uid`, `--html-file PATH`, `--serial`.

## 3. Capture-studio Playwright flow

```bash
cd /tmp/opencode
source ~/.nvm/nvm.sh && nvm use 24
node studiotest.mjs
echo EXIT=$?
```

The script brings Settings to the foreground and polls `mCurrentFocus` before
every capture (the device app can pop itself forward), retries up to three times
if a capture lands on the wrong package, logs into `/login`, opens the device
card → Phishing tab → `Estúdio`, waits for tree boxes, selects a node (prefers
`resource-id`, then text, then `content-desc`), asserts a well-formed selector,
clicks `Recapturar`, repeats, and audits the modal with axe-core.

Expected (screenshot may be absent on a recapture; the tree/selector is the
assertion):

```
[studiotest] launched com.android.settings
[studiotest] first capture rendered 35 boxes
[studiotest] selector: com.android.settings resource-id="com.android.settings:id/settings_homepage_container"
[studiotest] recapture rendered 35 boxes
[studiotest] warning: no screenshot (FLAG_SECURE or capture failed)
[studiotest] axe violations: [{"id":"color-contrast","impact":"serious","nodes":1},{"id":"scrollable-region-focusable","impact":"serious","nodes":1}]
{
  "ok": true,
  "uid": "496906f7-3121-4965-8df6-d9dff447592f",
  "pkg": "com.android.settings",
  "boxes": 35,
  "selector": "com.android.settings resource-id=\"...\"",
  "screenshot": false,
  "axe_serious": 2
}
[studiotest] studio closed
EXIT=0
```

Failure writes `/tmp/opencode/studiotest-failure.png`. `--strict-axe` fails on
serious/critical axe findings; `--no-launch`, `--pkg <pkg>` and `BYTERAT_BASE`
are supported.

## Protocol (from current code)

- `POST /api/login` `{"login":"owner","password":"..."}` sets an HttpOnly
  `session` cookie (`server/users.go:56`).
- Panel socket: `GET /ws?role=ui` with that cookie and an allowed `Origin`
  (`localhost`/`127.0.0.1` pass) — `server/routes_misc.go:277`,
  `server/hub.go:2333` and `:2343`.
- Commands from the panel: `{"type":"cmd","uid":<uid>,"action":...}`. The server
  strips `uid` and forwards only to that device (`hub.go:2454-2560`).
- Inject: `{"action":"overlay_start","pkgs":[pkg],"html":...,"mode":"manual"}` —
  `panel/index.html:9850`; app side `CommandHandler.kt:210` →
  `PhishOverlayManager.start`.
- Dump: `{"action":"dump_tree"}` (`panel/index.html:9240`) →
  `CommandHandler.kt:738`; reply `event:"tree_dump"`.
- Submit: `PhishBridge.submit(json)` → `event:"phish_data"` with `pkg` and a
  parsed `data` object (`PhishOverlayWindow.kt:96`, `PhishActivity.kt:148`).
- Stop: `{"action":"overlay_stop"}` (`panel/index.html:9858`); the app answers
  `phish_state active:false`.

## Caveats

- **Run the device flows one at a time.** `ws_dump.py`, `ws_inject.py` and
  `studiotest.mjs` all change the device foreground/capture surface; concurrent
  runs can capture the wrong package or eat each other's `tree_dump`.
- **Foreground matters.** `overlay_start` only shows while a listed package is
  in front; transient packages (keyboard, system UI, `com.android.*` installer)
  are ignored. `ws_inject.py` opens Settings first and warns if the foreground
  differs. `--no-launch` relies on the target already being visible.
- **Accessibility.** `dump_tree` and the overlay need the service bound. If
  `a11y` is false or the studio shows `a11y_unavailable`, re-run the
  `settings put secure` commands and bring the app forward again. A momentary
  `a11y=None/false` right after an app switch has been observed; retry.
- `tree_dump.shot` is absent on `FLAG_SECURE` screens; the tree/selector still
  work. The studio leaves `#studioInfo` at `Capturando…` after a successful
  capture — wait on `#studioBoxes`, not on the text.
- Studio boxes overlap; a coordinate click can land on a parent/child with a
  weaker (class/bounds) selector. The test clicks the DOM node directly.
- **Device app owns a VPN.** It is the same app that serves the accessibility
  service (`com.postoteste.app/...UiAssistBridge`). After an app restart the WS
  can drop and DNS through its `tun0` briefly fails. If the device stays offline
  (`device ... not online in panel snapshot`), force-stop and reopen the app:
  `adb shell am force-stop v.ny.svuzg && adb shell am force-stop com.postoteste.app`,
  then `adb shell monkey -p com.postoteste.app -c android.intent.category.LAUNCHER 1`
  and wait for `device registered` in the server log. Force-stopping the service
  package clears the accessibility setting, so re-run the two
  `settings put secure` commands from Prerequisites afterwards.
- `overlay_stop` emits `phish_state active:false`, not another `phish_data`.
  The server also marks a matching saved automation as submitted.
- Every owner panel socket receives broadcast events; an open browser tab may
  show the same `phish_state`/`phish_data` frames.
- Generic packages launch with `monkey`; packages without a launcher need
  manual opening plus `--no-launch`.
