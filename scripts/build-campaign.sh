#!/usr/bin/env bash
# Trigger a panel build and wait for the artifact. Never build releases by hand.
# Usage: scripts/build-campaign.sh <campaign-id> <name> [extra curl -F args...]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COOKIE="${COOKIE:-/tmp/opencode/cj.txt}"
BASE="${BASE:-http://127.0.0.1:8080}"
CAMPAIGN="${1:?campaign id}"
NAME="${2:?build name}"
shift 2

[ -s "$COOKIE" ] || { echo "missing owner cookie: $COOKIE" >&2; exit 1; }

resp="$(curl -s -b "$COOKIE" -F "name=$NAME" -F "campaign_id=$CAMPAIGN" "$@" "$BASE/api/build")"
id="$(printf '%s' "$resp" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("id",""))')"
[ -n "$id" ] || { echo "build not created: $resp" >&2; exit 1; }
echo "build $id"

status=""
for _ in $(seq 1 120); do
  out="$(curl -s -b "$COOKIE" "$BASE/api/build/status?id=$id")"
  status="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("status",""))' 2>/dev/null || true)"
  case "$status" in
    done)
      dir="$ROOT/server/builds/$id"
      echo "done: $dir"
      python3 - "$dir/main.report.json" <<'PY'
import json, sys
from pathlib import Path
p = Path(sys.argv[1])
if not p.exists():
    print("main.report.json missing")
else:
    d = json.loads(p.read_text())
    spoof = d.get("zip_header_spoof") or {}
    print("zip_header_spoof.enabled =", spoof.get("enabled"))
PY
      exit 0
      ;;
    failed)
      printf '%s\n' "$out" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("error")); print(d.get("log","")[-2000:])'
      exit 1
      ;;
  esac
  sleep 5
done

echo "build $id still running after 10 min" >&2
exit 2
