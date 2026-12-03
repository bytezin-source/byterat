#!/usr/bin/env bash
# Flag Portuguese code comments. UI strings inside comments are allowed only when quoted.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

python3 - <<'EOF'
import pathlib
import re
import sys

ROOTS = ['server', 'app/src', 'ProtectAntiLeak', 'scripts']
WORDS = re.compile(
    r'(?<![\w-])(não|são|é|já|também|após|até|usuário|função|arquivo|tela|pacote|'
    r'campanha|servidor|banco|chave|senha|equipe|convite|aparelho|leitura|escrita|fila|'
    r'saída|entrada)(?![\w-])', re.I)
ACCENT = re.compile(r'[áàâãéêíóôõúç]', re.I)


def comments(path, text):
    suffix = path.suffix
    for number, line in enumerate(text.splitlines(), 1):
        stripped = line.lstrip()
        if suffix == '.html':
            parts = line.split('<!--', 1)
        elif suffix == '.smali':
            parts = line.split('#', 1) if stripped.startswith('#') else []
        elif suffix in ('.py', '.sh'):
            parts = line.split('#', 1) if stripped.startswith('#') else []
        elif suffix in ('.go', '.kt', '.js', '.mjs', '.css'):
            parts = re.split(r'(?<!:)//', line, maxsplit=1)
        else:
            continue
        if len(parts) == 2:
            yield number, parts[1]


hits = []
for root in ROOTS:
    for path in pathlib.Path(root).rglob('*'):
        if not path.is_file() or path.suffix not in ('.go', '.kt', '.js', '.mjs', '.css', '.py', '.sh', '.html', '.smali'):
            continue
        if 'node_modules' in path.parts or 'build' in path.parts:
            continue
        for number, comment in comments(path, path.read_text(errors='replace')):
            stripped = comment.strip()
            if not stripped:
                continue
            if ACCENT.search(stripped) or WORDS.search(stripped):
                hits.append(f'{path}:{number}: {stripped[:110]}')

if hits:
    print('Portuguese code comments found (translate to English):')
    print('\n'.join(hits[:80]))
    if len(hits) > 80:
        print(f'... {len(hits) - 80} more')
    sys.exit(1)
print('code comments OK')
EOF
