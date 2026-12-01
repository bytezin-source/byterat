#!/usr/bin/env bash
# Diagnostic log control without panel UI.
# Usage: scripts/diag.sh <device-id> on|off|full|masked|stream_on|stream_off|status|snapshot|pull
#        scripts/diag.sh <device-id> mark|shot <label>
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8080}"
COOKIE="${COOKIE:-/tmp/opencode/cj.txt}"
OWNER_LOGIN="${OWNER_LOGIN:-owner}"
OWNER_PASSWORD="${OWNER_PASSWORD:-ODiqabGRKIk9Q*GTD2E6OHkC}"

uid="${1:-}"
action="${2:-}"
label="${3:-}"
if [ -z "$uid" ] || [ -z "$action" ]; then
  sed -n '2,5p' "$0" >&2
  exit 2
fi
if [ "$action" = "mark" ] || [ "$action" = "shot" ]; then
  if [ -z "$label" ]; then echo "label obrigatório para $action" >&2; exit 2; fi
fi

mkdir -p "$(dirname "$COOKIE")"
curl -fsS -c "$COOKIE" -H 'Content-Type: application/json' \
  -d "{\"login\":\"$OWNER_LOGIN\",\"password\":\"$OWNER_PASSWORD\"}" \
  "$BASE/api/login" >/dev/null

body="$(python3 - "$uid" "$action" "$label" <<'PY'
import json, sys
print(json.dumps({"device_id": sys.argv[1], "action": sys.argv[2], "label": sys.argv[3]}))
PY
)"

curl -fsS -b "$COOKIE" -H 'Content-Type: application/json' -d "$body" "$BASE/api/diag"
echo
