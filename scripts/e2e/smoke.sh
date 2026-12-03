#!/usr/bin/env bash
# Panel-only e2e smoke (no device). Requires the local server and /tmp/opencode deps.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

if ! curl -fsS -o /dev/null "${BASE:-http://127.0.0.1:8080}/"; then
  echo "server is not up; run scripts/dev-server.sh first" >&2
  exit 1
fi
if [ ! -d /tmp/opencode/node_modules/playwright ]; then
  echo "missing /tmp/opencode Playwright deps; run scripts/bootstrap-agent.sh --pkg <pkg>" >&2
  exit 1
fi

source "$HOME/.nvm/nvm.sh"
nvm use 24 >/dev/null

cd /tmp/opencode
for t in csp_smoke.mjs panel_stats_xss.mjs panel_preview_message.mjs; do
  echo "== $t"
  node "$ROOT/scripts/e2e/$t"
done
echo "panel smoke OK"
