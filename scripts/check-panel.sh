#!/usr/bin/env bash
# Syntax-check the panel's inline script. Full DOM load still needs Playwright.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/server/panel/index.html"
TMP_DIR="${TMPDIR:-/tmp/opencode}"
mkdir -p "$TMP_DIR"
TMP="$(mktemp "$TMP_DIR/panel_check.XXXXXX.js")"
trap 'rm -f "$TMP"' EXIT

python3 "$ROOT/scripts/panel_js.py" "$SRC" "$TMP"

export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
if [ -s "$NVM_DIR/nvm.sh" ]; then
  # shellcheck disable=SC1091
  source "$NVM_DIR/nvm.sh"
  nvm use 24 >/dev/null
fi
node --check "$TMP"
echo "panel script OK"
