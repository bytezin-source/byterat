#!/usr/bin/env bash
# Repository gate.
#   scripts/check.sh --fast   scripts, docs, map, module map, gofmt, vet, race tests, panel JS
#   scripts/check.sh          --fast + coverage floor + Kotlin compile
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

MODE="full"
if [ "${1:-}" = "--fast" ]; then
  MODE="fast"
fi

for f in scripts/*.sh scripts/*.py scripts/tests/*.sh scripts/e2e/*.py ProtectAntiLeak/*.py; do
  case "$f" in
    *.sh) bash -n "$f" ;;
    *.py) python3 -m py_compile "$f" ;;
  esac
done

for t in scripts/tests/*.sh; do
  bash "$t"
done
(cd ProtectAntiLeak && python3 -m unittest discover -p 'test_*.py' -q)
python3 scripts/tests/test_panel_extract.py -q
python3 scripts/tests/test_import_injections.py -q

scripts/check-map.sh
scripts/check-modules.sh
scripts/check-docs.sh
scripts/check-comments.sh
scripts/check-size.sh
python3 scripts/gen-function-map.py --check

cd server
test -z "$(gofmt -l .)"
go vet ./...
if [ "$MODE" = "full" ]; then
  go test -race -coverprofile=/tmp/opencode/cover.out ./... >/dev/null
  COVER="$(go tool cover -func=/tmp/opencode/cover.out | tail -1 | awk '{print $3}' | tr -d '%')"
  awk -v c="$COVER" 'BEGIN { if (c+0 < 30) { print "coverage " c "% below 30%"; exit 1 } }'
  echo "coverage: $COVER%"
else
  go test -race ./...
fi

cd "$ROOT"
scripts/check-panel.sh

if [ "$MODE" = "full" ]; then
  sh gradlew :app:compileLoaderDebugKotlin :app:compileAppDebugKotlin -q
fi

echo "checks OK"
