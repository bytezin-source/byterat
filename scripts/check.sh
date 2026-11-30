#!/usr/bin/env bash
# Repository gate. Use --fast to skip the Gradle compile.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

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

cd server
test -z "$(gofmt -l .)"
go vet ./...
go test -race ./...

cd "$ROOT"
scripts/check-panel.sh

if [ "${1:-}" != "--fast" ]; then
  sh gradlew :app:compileLoaderDebugKotlin :app:compileAppDebugKotlin -q
fi

echo "checks OK"
