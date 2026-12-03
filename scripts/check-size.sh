#!/usr/bin/env bash
# Structure budget: hotspots must not grow unchecked. A cap raise needs a split plan.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

python3 - <<'PY'
import pathlib
import sys

# Cap is a few percent above current size; see docs/ai-workflow.md.
CAPS = {
    'server/panel/index.html': 14300,
    'server/panel/style.css': 12600,
    'server/panel/invite.html': 1800,
    'server/hub.go': 3800,
    'server/builder.go': 1350,
}
over = []
for name, cap in CAPS.items():
    lines = sum(1 for _ in pathlib.Path(name).open(errors='replace'))
    if lines > cap:
        over.append(f'{name}: {lines} > {cap}')
if over:
    print('structure budget exceeded:')
    print('\n'.join(over))
    print('Split the file or raise the cap with a plan in docs/ai-workflow.md.')
    sys.exit(1)
print('size OK')
PY
