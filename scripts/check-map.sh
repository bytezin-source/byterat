#!/usr/bin/env bash
# Validate docs/ai-map.json: mapped paths exist, required sections are present
# and the Markdown map mentions every route group and store in the JSON.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

python3 - <<'EOF'
import json
import pathlib
import sys

root = pathlib.Path('.')
problems = []

try:
    data = json.loads((root / 'docs/ai-map.json').read_text())
except json.JSONDecodeError as exc:
    print(f'ai-map: invalid JSON: {exc}')
    sys.exit(1)

required_json = ('entrypoints', 'routes', 'stores', 'modules', 'data',
                 'roles', 'commands', 'invariants')
for key in required_json:
    if not data.get(key):
        problems.append(f'ai-map.json: missing or empty "{key}"')

# Every mapped source file must exist.
for item in data.get('entrypoints', {}).values():
    if not (root / item).exists():
        problems.append(f'ai-map.json: entrypoint missing: {item}')

for section in ('routes', 'stores'):
    for item in data.get(section, []):
        path = item.get('file') if section == 'routes' else item.get('file')
        if not path:
            problems.append(f'ai-map.json: {section} item without file')
        elif not (root / path).exists():
            problems.append(f'ai-map.json: {section} path missing: {path}')
        elif section == 'stores' and not item.get('owns'):
            problems.append(f'ai-map.json: store without owns: {path}')

for item in data.get('modules', []):
    paths = item.get('paths') or ([item['path']] if item.get('path') else [])
    if not paths:
        problems.append('ai-map.json: module without paths')
    for path in paths:
        if not (root / path).exists():
            problems.append(f'ai-map.json: module path missing: {path}')
    for key in ('role', 'doc', 'invariants', 'verify'):
        if not item.get(key):
            problems.append(f'ai-map.json: module without {key}: {paths[:1]}')
    if not item.get('tests') and not item.get('test_gap'):
        problems.append(f'ai-map.json: module without tests or test_gap: {paths[:1]}')

for item in data.get('data', []):
    if item.get('class') not in ('state', 'runtime', 'generated'):
        problems.append(f'ai-map.json: bad data class: {item}')
    if not item.get('path'):
        problems.append(f'ai-map.json: data item without path')

for role in ('owner', 'admin', 'worker', 'vbiver', 'trafer'):
    if role not in data.get('roles', {}):
        problems.append(f'ai-map.json: missing role: {role}')

# The Markdown map must keep its numbered sections.
text = (root / 'docs/ai-map.md').read_text()
for number, title in enumerate((
        'System at a glance', 'Entry points by task', 'Directory roles',
        'Data flows', 'Invariants and danger zones', 'Roles and permissions',
        'Docs and verification', 'Update protocol'), start=1):
    heading = f'## {number}. {title}'
    if heading not in text:
        problems.append(f'ai-map.md: missing section "{heading}"')

# Route groups and stores listed in JSON must be visible in the Markdown.
for section in ('routes', 'stores'):
    for item in data.get(section, []):
        name = pathlib.Path(item['file']).name
        if name not in text:
            problems.append(f'ai-map.md: {section} file not mentioned: {name}')

if problems:
    print('ai-map problems:')
    print('\n'.join(problems[:60]))
    sys.exit(1)
print('ai-map OK')
EOF
