#!/usr/bin/env bash
# Restore the disposable test environment after /tmp is wiped.
# Usage: scripts/bootstrap-agent.sh [--pkg <installed-package>] [--uid <uid>]
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PKG="com.postoteste.app"
UID_ARG=""

while [ $# -gt 0 ]; do
  case "$1" in
    --pkg) PKG="${2:?}"; shift 2 ;;
    --uid) UID_ARG="${2:?}"; shift 2 ;;
    *) echo "unknown arg: $1" >&2; exit 2 ;;
  esac
done

command -v adb >/dev/null || { echo "adb not in PATH" >&2; exit 1; }
# Capture first: grep -q closes the pipe early and adb can die with SIGPIPE,
# which pipefail turns into a false failure.
DEVICES="$(adb devices)"
case "$DEVICES" in
  *"emulator-5554"$'\t'"device"*) ;;
  *) echo "emulator-5554 is not connected" >&2; exit 1 ;;
esac

export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
# shellcheck disable=SC1091
source "$NVM_DIR/nvm.sh"
nvm use 24 >/dev/null

mkdir -p /tmp/opencode
cd /tmp/opencode

# Versions are pinned so the harness does not change under the operator.
if [ ! -d node_modules/playwright ]; then
  npm i --silent playwright@1.65.1 axe-core@4.11.0 ws@8.23.1
fi
python3 -c 'import websocket' 2>/dev/null || \
  python3 -m pip install --user --quiet websocket-client==1.9.2

cp "$ROOT"/scripts/e2e/ws_inject.py "$ROOT"/scripts/e2e/ws_dump.py \
  "$ROOT"/scripts/e2e/studiotest.mjs /tmp/opencode/
chmod +x /tmp/opencode/ws_inject.py /tmp/opencode/ws_dump.py

if [ -z "$UID_ARG" ]; then
  UID_ARG="$(python3 - "$ROOT/server/data/devices.json" <<'PY'
import json, sys
from pathlib import Path

path = Path(sys.argv[1])
if not path.exists():
    sys.exit(0)
devices = json.loads(path.read_text())
online = [d for d in devices if d.get("Online")]
pool = online or devices
if pool:
    print(max(pool, key=lambda d: d.get("Since", "")).get("Uid", ""))
PY
)"
fi

if [ -z "$UID_ARG" ]; then
  echo "could not discover a device uid; pass --uid" >&2
  exit 1
fi
printf '%s\n' "$UID_ARG" > /tmp/opencode/devuid.txt

echo "harness ready"
echo "uid: $UID_ARG"
echo "pkg: $PKG"
echo "next: adb shell am start -n \$(adb shell cmd package resolve-activity --brief "$PKG" | tail -1)"
