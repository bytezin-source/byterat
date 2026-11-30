#!/usr/bin/env bash
# Repository gate. Use --fast to skip the Gradle compile.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

for f in scripts/*.sh scripts/e2e/*.py; do
  case "$f" in
    *.sh) bash -n "$f" ;;
    *.py) python3 -m py_compile "$f" ;;
  esac
done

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
