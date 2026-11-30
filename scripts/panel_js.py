#!/usr/bin/env python3
"""Extract the panel's single inline <script> for `node --check`.

A line equal to `</script>` inside a template literal (or string/comment) must
not end the extraction, so this scans JavaScript contexts instead of lines.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path


class PanelExtractError(RuntimeError):
    pass


def extract(path: Path) -> str:
    source = path.read_text(encoding="utf-8")
    start_tag = source.find("<script>")
    if start_tag < 0:
        raise PanelExtractError(f"marcador <script> não encontrado em {path}")
    start = start_tag + len("<script>")

    out: list[str] = []
    state = "code"
    escaped = False
    i = start
    def regex_allowed() -> bool:
        # Only the tail is needed; joining the whole output per character is
        # quadratic on a ~1 MB script.
        prev = "".join(out[-24:]).rstrip()
        if not prev:
            return True
        if prev[-1].isalnum() or prev[-1] in "_$)]":
            # `return /re/` is a regex, while `a / b` is division.
            return bool(re.search(
                r"(?:^|[^\w$])(?:return|typeof|case|delete|void|in|of|new|else|do|yield|await)$",
                prev,
            ))
        if prev[-1] == "/":
            return False
        return True

    while i < len(source):
        ch = source[i]
        if state == "code":
            if source.startswith("</script", i):
                return "".join(out)
            if ch == "/" and regex_allowed() and not source.startswith("//", i) \
                    and not source.startswith("/*", i):
                state = "regex"
            elif ch == "`":
                state = "template"
            elif ch == "'":
                state = "single"
            elif ch == '"':
                state = "double"
            elif ch == "/" and source.startswith("//", i):
                state = "line"
            elif ch == "/" and source.startswith("/*", i):
                state = "block"
            out.append(ch)
            i += 1
            continue
        if state == "line":
            out.append(ch)
            if ch == "\n":
                state = "code"
            i += 1
            continue
        if state == "block":
            if ch == "*" and source.startswith("*/", i):
                out.append("*/")
                state = "code"
                i += 2
                continue
            out.append(ch)
            i += 1
            continue
        if state == "regex":
            out.append(ch)
            if escaped:
                escaped = False
            elif ch == "\\":
                escaped = True
            elif ch == "[":
                state = "regex_class"
            elif ch == "/":
                state = "code"
            i += 1
            continue
        if state == "regex_class":
            out.append(ch)
            if escaped:
                escaped = False
            elif ch == "\\":
                escaped = True
            elif ch == "]":
                state = "regex"
            i += 1
            continue
        # string or template literal
        out.append(ch)
        if escaped:
            escaped = False
        elif ch == "\\":
            escaped = True
        elif (state == "template" and ch == "`") \
                or (state == "single" and ch == "'") \
                or (state == "double" and ch == '"'):
            state = "code"
        i += 1

    raise PanelExtractError(f"marcador </script> não encontrado em {path}")


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("uso: panel_js.py <index.html> <saida.js>", file=sys.stderr)
        return 2
    try:
        script = extract(Path(argv[0]))
    except (OSError, PanelExtractError) as exc:
        print(f"panel_js: {exc}", file=sys.stderr)
        return 1
    Path(argv[1]).write_text(script, encoding="utf-8")
    print(f"extracted {script.count(chr(10)) + 1} lines")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
