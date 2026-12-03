#!/usr/bin/env bash
# Regenerate docs/code-index.md from docs/ai-map.json.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
python3 scripts/module-map.py index
