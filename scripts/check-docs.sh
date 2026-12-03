#!/usr/bin/env bash
# Documentation gate: links resolve, canonical docs carry status/updated frontmatter.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

python3 - <<'EOF'
import pathlib
import re
import sys

root = pathlib.Path('.').resolve()
docs = root / 'docs'
problems = []

LINK = re.compile(r'\[[^\]]*\]\(([^)#]+)(?:#[^)]*)?\)')
STATUS = {'active', 'draft', 'historical-summary', 'generated', 'superseded',
          'accepted', 'proposed'}
DATE = re.compile(r'^\d{4}-\d{2}-\d{2}$')
REQUIRED = [docs / 'ai-map.md', docs / 'reports/2026-11-audit-summary.md',
            docs / 'documentation-guide.md', docs / 'ai-workflow.md',
            docs / 'decisions/0001-docs-language-and-map.md',
            docs / 'apk/README.md', docs / 'apk/capacidades.md',
            docs / 'code-index.md']
index = (docs / 'README.md').read_text(errors='replace')

for path in docs.rglob('*.md'):
    if '_templates' in path.parts:
        continue
    text = path.read_text(errors='replace')
    for target in LINK.findall(text):
        if target.startswith(('http://', 'https://', 'mailto:')):
            continue
        target = target.split(' ')[0]
        if not (path.parent / target).resolve().exists():
            problems.append(f'{path}: broken link -> {target}')
    head = text.split('---', 2)
    if len(head) < 3:
        problems.append(f'{path}: missing frontmatter')
    else:
        status = re.search(r'^status:\s*(\S+)', head[1], re.M)
        updated = re.search(r'^updated:\s*(\S+)', head[1], re.M)
        if not status or status.group(1) not in STATUS:
            problems.append(f'{path}: missing or invalid status')
        if not updated or not DATE.match(updated.group(1)):
            problems.append(f'{path}: missing or invalid updated date')
    if path.parent == docs and path.name != 'README.md' and path.name not in index:
        problems.append(f'{path}: not listed in docs/README.md')
    if path.parent.name == 'reports' and len(text.splitlines()) > 300:
        problems.append(f'{path}: report over 300 lines, compress it')

for path in REQUIRED:
    if not path.exists():
        problems.append(f'{path}: required doc missing')

for agents in (root / 'AGENTS.md', root.parent / 'AGENTS.md'):
    text = agents.read_text(errors='replace').lower()
    if 'english' not in text:
        problems.append(f'{agents}: missing language rule')
    if 'ai-map.md' not in text:
        problems.append(f'{agents}: missing ai-map reference')

if problems:
    print('doc problems:')
    print('\n'.join(problems[:60]))
    sys.exit(1)
print('docs OK')
EOF
