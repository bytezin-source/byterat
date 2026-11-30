#!/usr/bin/env bash
# Build, (re)start and authenticate against the local panel server.
# Usage: scripts/dev-server.sh [--no-build]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PID_FILE="${PID_FILE:-/tmp/opencode/server.pid}"
LOG_FILE="${LOG_FILE:-/tmp/opencode/server.log}"
COOKIE="${COOKIE:-/tmp/opencode/cj.txt}"
BASE="${BASE:-http://127.0.0.1:8080}"
OWNER_LOGIN="${OWNER_LOGIN:-owner}"
OWNER_PASSWORD="${OWNER_PASSWORD:-ODiqabGRKIk9Q*GTD2E6OHkC}"

# shellcheck source=scripts/dev-server-lib.sh
source "$ROOT/scripts/dev-server-lib.sh"

cd "$ROOT/server"

if [ "${1:-}" != "--no-build" ]; then
  go build -o panel-server .
fi

if [ -f "$PID_FILE" ]; then
  pid="$(cat "$PID_FILE")"
  if pid_is_panel "$pid"; then
    kill "$pid"
    sleep 1
  elif kill -0 "$pid" 2>/dev/null; then
    echo "pid $pid do arquivo não é o panel-server; mantendo" >&2
  else
    echo "pid file obsoleto ($pid); removendo" >&2
    rm -f "$PID_FILE"
  fi
fi

if port_busy "$BASE"; then
  echo "porta ocupada por outro processo em $BASE; pare-o antes" >&2
  exit 1
fi

mkdir -p /tmp/opencode
nohup ./panel-server >"$LOG_FILE" 2>&1 &
echo $! >"$PID_FILE"

for _ in $(seq 1 20); do
  if curl -s -o /dev/null "$BASE/"; then break; fi
  sleep 0.5
done

curl -s -c "$COOKIE" -H 'Content-Type: application/json' \
  -d "{\"login\":\"$OWNER_LOGIN\",\"password\":\"$OWNER_PASSWORD\"}" \
  "$BASE/api/login" | grep -q '"ok":true'

echo "server pid $(cat "$PID_FILE"), log $LOG_FILE, cookie $COOKIE"
