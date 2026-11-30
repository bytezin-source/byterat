#!/usr/bin/env bash
# Trigger a panel build and wait for the artifact. Never build releases by hand.
# Usage: scripts/build-campaign.sh <campaign-id> <name> [extra curl -F args...]
#
# Extra args are curl form fields; a leading `--` is accepted and stripped so
# both documented styles work (curl would otherwise treat `-F` as URLs):
#   scripts/build-campaign.sh <id> <name> -F perm_access=1
#   scripts/build-campaign.sh <id> <name> -- -F perm_access=1
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COOKIE="${COOKIE:-/tmp/opencode/cj.txt}"
BASE="${BASE:-http://127.0.0.1:8080}"
CAMPAIGN="${1:?campaign id}"
NAME="${2:?build name}"
shift 2

EXTRA=("$@")
if [ "${EXTRA[0]:-}" = "--" ]; then
  EXTRA=("${EXTRA[@]:1}")
fi

# Requested permission fields, checked against meta.json when the build ends.
WANT_PERMS=()
prev=""
for arg in "${EXTRA[@]}"; do
  if [ "$prev" = "-F" ]; then
    case "$arg" in
      perm_*=*|auto_grant=*)
        name="${arg%%=*}"
        case ",${arg#*=}," in
          *,1,*|*,true,*|*,yes,*) WANT_PERMS+=("$name") ;;
        esac
        ;;
    esac
  fi
  prev="$arg"
done

[ -s "$COOKIE" ] || { echo "missing owner cookie: $COOKIE" >&2; exit 1; }

resp="$(curl -s -b "$COOKIE" -F "name=$NAME" -F "campaign_id=$CAMPAIGN" "${EXTRA[@]}" "$BASE/api/build")"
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
      python3 - "$dir/main.report.json" "$dir/meta.json" "${WANT_PERMS[@]}" <<'PY'
import json, sys
from pathlib import Path

report, meta, want = Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3:]

if not report.exists():
    print("main.report.json missing")
else:
    d = json.loads(report.read_text())
    spoof = d.get("zip_header_spoof") or {}
    print("zip_header_spoof.enabled =", spoof.get("enabled"))

if want:
    perms = json.loads(meta.read_text()).get("perms") or {}
    missing = [w for w in want if not (perms.get(w.removeprefix("perm_")) or perms.get(w))]
    if missing:
        print("PERMISSOES NAO APLICADAS:", ", ".join(missing))
        sys.exit(1)
    print("perms ok:", ", ".join(want))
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
