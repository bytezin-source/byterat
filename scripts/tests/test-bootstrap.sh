#!/usr/bin/env bash
# C-25/C-28: no grep -q on a live adb pipe; scripts are directly executable.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BOOT="$ROOT/scripts/bootstrap-agent.sh"

grep -q 'DEVICES="$(adb devices)"' "$BOOT" || {
  echo "bootstrap still pipes adb into grep -q" >&2
  exit 1
}
if grep -n 'adb devices |' "$BOOT" >/dev/null; then
  echo "bootstrap has an adb pipeline" >&2
  exit 1
fi
grep -q 'websocket-client==' "$BOOT" || { echo "websocket-client not pinned" >&2; exit 1; }
grep -q 'playwright@' "$BOOT" || { echo "playwright not pinned" >&2; exit 1; }

for f in "$ROOT"/ProtectAntiLeak/protect_apk.py \
         "$ROOT"/ProtectAntiLeak/dex_wrap.py \
         "$ROOT"/ProtectAntiLeak/tg_protect_bot.py; do
  [ -x "$f" ] || { echo "not executable: $f" >&2; exit 1; }
  head -1 "$f" | grep -qx '#!/usr/bin/env python3' || {
    echo "missing shebang: $f" >&2
    exit 1
  }
done

echo "bootstrap/shebang checks OK"
