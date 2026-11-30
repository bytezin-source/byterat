#!/usr/bin/env bash
# Syntax-check the panel's inline script. Full DOM load still needs Playwright.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/server/panel/index.html"
TMP="${TMPDIR:-/tmp/opencode}/panel_check.js"

mkdir -p "$(dirname "$TMP")"
python3 - "$SRC" "$TMP" <<'PY'
import sys
from pathlib import Path

lines = Path(sys.argv[1]).read_text().splitlines()
start = next(i for i, line in enumerate(lines) if line.strip() == "<script>")
end = next(i for i in range(start + 1, len(lines)) if lines[i].strip() == "</script>")
Path(sys.argv[2]).write_text("\n".join(lines[start + 1:end]))
print(f"extracted {end - start - 1} lines")
PY

export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
# shellcheck disable=SC1091
source "$NVM_DIR/nvm.sh"
nvm use 24 >/dev/null
node --check "$TMP"
echo "panel script OK"
