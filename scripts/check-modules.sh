#!/usr/bin/env bash
# Fail when a source file is outside the module map or a module lacks its contract.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
python3 scripts/module-map.py check
