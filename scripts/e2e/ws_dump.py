#!/usr/bin/env python3
"""Request one accessibility tree dump from a ByteRat device.

Mirrors the panel capture studio:
  {"type":"cmd","uid":<uid>,"action":"dump_tree"}   (panel index.html:9240)
The app answers with {"type":"event","event":"tree_dump",...}
(CommandHandler.kt:738-796). The server forwards it untouched.

Stdout is the tree_dump JSON (compact by default; --pretty indents).
Exit 0 on a successful dump, 3 when the device reports a11y unavailable.
"""
from __future__ import annotations

import argparse
import http.cookiejar
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

import websocket

REPO = Path(os.environ.get(
    "BYTERAT_DIR",
    "/home/Byte/Documents/coding/bit/kl/thread_community_com_159_team_Android_Banking_Trojan_THREAD_20261116/ByteRat",
))
HERE = Path(__file__).resolve().parent
DEFAULT_PASSWORD = "ODiqabGRKIk9Q*GTD2E6OHkC"


def log(msg: str) -> None:
    print(f"[ws_dump] {msg}", file=sys.stderr, flush=True)


def owner_password() -> str:
    if os.environ.get("OWNER_PASSWORD"):
        return os.environ["OWNER_PASSWORD"]
    env = REPO / "server" / ".env"
    if env.is_file():
        for line in env.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if line.startswith("OWNER_PASSWORD=") and not line.startswith("#"):
                value = line.split("=", 1)[1].strip().strip('"').strip("'")
                if value:
                    return value
    return DEFAULT_PASSWORD


def login(base: str) -> str:
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))
    body = json.dumps({"login": "owner", "password": owner_password()}).encode()
    req = urllib.request.Request(
        base + "/api/login", data=body,
        headers={"Content-Type": "application/json"},
    )
    try:
        with opener.open(req, timeout=15) as res:
            data = json.loads(res.read() or b"{}")
    except urllib.error.HTTPError as exc:
        raise SystemExit(f"login failed: HTTP {exc.code} {exc.read()!r}") from exc
    except urllib.error.URLError as exc:
        raise SystemExit(f"server unreachable at {base}: {exc.reason}") from exc
    if not data.get("ok"):
        raise SystemExit(f"login rejected: {data}")
    cookie = "; ".join(f"{c.name}={c.value}" for c in jar)
    if "session=" not in cookie:
        raise SystemExit("login returned no session cookie")
    return cookie


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--uid", default=None, help="device uid (default: devuid.txt)")
    ap.add_argument("--uid-file", default=str(HERE / "devuid.txt"))
    ap.add_argument("--base", default="http://127.0.0.1:8080")
    ap.add_argument("--timeout", type=float, default=25.0)
    ap.add_argument("--pretty", action="store_true", help="indent the JSON output")
    ap.add_argument("--no-shot", action="store_true", help="drop the base64 JPEG field")
    args = ap.parse_args()

    uid = args.uid or Path(args.uid_file).read_text(encoding="utf-8").strip()
    if not uid:
        raise SystemExit(f"empty uid file: {args.uid_file}")

    log(f"uid={uid}")
    cookie = login(args.base)
    ws_url = args.base.replace("http://", "ws://", 1).replace("https://", "wss://", 1) + "/ws?role=ui"
    try:
        ws = websocket.create_connection(
            ws_url, cookie=cookie, origin=args.base,
            timeout=15, enable_multithread=True,
        )
    except Exception as exc:  # noqa: BLE001
        raise SystemExit(f"panel websocket failed: {exc}") from exc

    try:
        # Drain the initial device snapshot before sending the command.
        ws.settimeout(1.0)
        end = time.time() + 1.5
        while time.time() < end:
            try:
                ws.recv()
            except websocket.WebSocketTimeoutException:
                break
        ws.settimeout(args.timeout)
        ws.send(json.dumps({"type": "cmd", "uid": uid, "action": "dump_tree"}))
        log("dump_tree sent")

        end = time.time() + args.timeout
        while time.time() < end:
            try:
                msg = json.loads(ws.recv())
            except websocket.WebSocketTimeoutException:
                continue
            if msg.get("event") != "tree_dump":
                continue
            if msg.get("id") not in (None, uid) and msg.get("uid") not in (None, uid):
                continue
            if args.no_shot:
                msg.pop("shot", None)
            print(json.dumps(msg, ensure_ascii=args.pretty, indent=2 if args.pretty else None))
            if not msg.get("ok", True):
                log(f"dump failed: {msg.get('error')}")
                return 3
            return 0
        raise SystemExit(f"no tree_dump within {args.timeout:.0f}s")
    finally:
        ws.close()


if __name__ == "__main__":
    try:
        sys.exit(main())
    except KeyboardInterrupt:
        log("interrupted")
        sys.exit(130)
