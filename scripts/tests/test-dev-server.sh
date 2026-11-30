#!/usr/bin/env bash
# C-26: pid file must identify the real process and a busy port must abort.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=scripts/dev-server-lib.sh
source "$ROOT/scripts/dev-server-lib.sh"

TMP="$(mktemp -d)"
cleanup() {
  [ -n "${FAKE_PID:-}" ] && kill "$FAKE_PID" 2>/dev/null || true
  [ -n "${HTTP_PID:-}" ] && kill "$HTTP_PID" 2>/dev/null || true
  rm -rf "$TMP"
}
trap cleanup EXIT

! pid_is_panel "" || { echo "empty pid accepted" >&2; exit 1; }
! pid_is_panel 999999 || { echo "dead pid accepted" >&2; exit 1; }

cp "$(command -v sleep)" "$TMP/panel-server"
"$TMP/panel-server" 30 &
FAKE_PID=$!
pid_is_panel "$FAKE_PID" || { echo "live panel-server rejected" >&2; exit 1; }

sleep 30 &
SLEEP_PID=$!
pid_is_panel "$SLEEP_PID" && { echo "generic sleep accepted" >&2; exit 1; }
kill "$SLEEP_PID"

PORT="$(python3 - <<'PY'
import socket
s = socket.socket()
s.bind(("127.0.0.1", 0))
print(s.getsockname()[1])
s.close()
PY
)"
python3 -m http.server "$PORT" --bind 127.0.0.1 >/dev/null 2>&1 &
HTTP_PID=$!
for _ in $(seq 1 20); do port_busy "http://127.0.0.1:$PORT" && break; sleep 0.1; done
port_busy "http://127.0.0.1:$PORT" || { echo "busy port not detected" >&2; exit 1; }
kill "$HTTP_PID"
wait "$HTTP_PID" 2>/dev/null || true
HTTP_PID=""
sleep 0.2
! port_busy "http://127.0.0.1:$PORT" || { echo "free port reported busy" >&2; exit 1; }

echo "dev-server helpers OK"
