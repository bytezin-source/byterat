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

cd "$ROOT/server"

if [ "${1:-}" != "--no-build" ]; then
  go build -o panel-server .
fi

if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
  kill "$(cat "$PID_FILE")"
  sleep 1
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
