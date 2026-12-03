#!/usr/bin/env bash
# Print function-map hits for a term: symbol, route or file. Cheap first lookup.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

TERM="${1:-}"
if [ -z "$TERM" ]; then
  echo "usage: scripts/context.sh <term>" >&2
  exit 2
fi

matches="$(grep -in -- "$TERM" docs/function-map.md | head -30 || true)"
if [ -z "$matches" ]; then
  echo "no map hit for '$TERM'; falling back to filenames"
  find server app scripts -type f \( -name '*.go' -o -name '*.kt' -o -name '*.js' -o -name '*.mjs' \) -iname "*${TERM}*" | head -20
  exit 0
fi

echo "$matches"
echo
echo "next: sed -n '<line-20>,<line+40>p' <file>"
