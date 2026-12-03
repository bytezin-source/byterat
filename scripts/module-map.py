#!/usr/bin/env python3
"""Enforce the module contract in docs/ai-map.json and render docs/code-index.md.

Every source file must belong to one module entry. Each entry needs a role, a
doc anchor, invariants, a verify command and either tests or a test_gap. This is
the machine half of the “document and test each module” rule.
"""

from __future__ import annotations

import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
MAP = ROOT / "docs/ai-map.json"
INDEX = ROOT / "docs/code-index.md"

SOURCE_ROOTS = (
    "server",
    "app/src",
    "ProtectAntiLeak",
    "dex-module/src",
    "scripts",
    "buildSrc/src",
    "gradle",
)
SOURCE_EXT = {".go", ".kt", ".java", ".c", ".cpp", ".h", ".xml", ".html",
              ".css", ".js", ".mjs", ".py", ".sh", ".kts", ".properties", ".so"}
IGNORE_PARTS = {"__pycache__", "build", ".gradle", ".cxx", "node_modules"}
IGNORE_NAMES = {"native_data_gen.c", "native_data_gen.h"}
ROOT_FILES = {"build.gradle.kts", "settings.gradle.kts", "gradlew", "gradlew.bat"}
EXTRA_FILES = {"server/assets", "server/static", "sounds"}
REQUIRED = ("role", "doc", "invariants", "verify")


def fail(problems: list[str]) -> None:
    print("module map problems:")
    print("\n".join(problems[:80]))
    sys.exit(1)


def anchor_ok(path: pathlib.Path, anchor: str) -> bool:
    text = path.read_text(errors="replace")
    if f'id="{anchor}"' in text or f"{{#{anchor}}}" in text:
        return True
    for line in text.splitlines():
        if line.startswith("#"):
            slug = re.sub(r"[^a-z0-9 -]", "", line.lstrip("#").strip().lower())
            slug = slug.replace(" ", "-")
            if slug == anchor:
                return True
    return False


def module_files(entry: dict) -> list[pathlib.Path]:
    out: list[pathlib.Path] = []
    for raw in entry.get("paths", []):
        path = ROOT / raw
        if path.is_file():
            out.append(path)
        elif path.is_dir():
            for item in path.rglob("*"):
                if item.is_file() and is_source(item):
                    out.append(item)
    return out


def is_source(path: pathlib.Path) -> bool:
    if path.name in IGNORE_NAMES:
        return False
    if any(part in IGNORE_PARTS for part in path.parts):
        return False
    return path.suffix in SOURCE_EXT


def covered(path: pathlib.Path, entries: list[dict]) -> bool:
    rel = path.relative_to(ROOT).as_posix()
    for entry in entries:
        for raw in entry.get("paths", []):
            base = raw.rstrip("/")
            if rel == base or rel.startswith(base + "/"):
                return True
    return False


def load() -> dict:
    try:
        return json.loads(MAP.read_text())
    except json.JSONDecodeError as exc:
        fail([f"ai-map.json: invalid JSON: {exc}"])


def validate(data: dict) -> list[dict]:
    problems: list[str] = []
    if data.get("schema") != 3:
        problems.append("ai-map.json: schema must be 3")
    entries = data.get("modules") or []
    if not entries:
        problems.append("ai-map.json: empty modules")
        fail(problems)

    seen: set[str] = set()
    for i, entry in enumerate(entries):
        tag = f"modules[{i}]"
        for key in REQUIRED:
            if key not in entry or not entry[key]:
                problems.append(f"{tag}: missing {key}")
        paths = entry.get("paths") or []
        if not paths:
            problems.append(f"{tag}: no paths")
        tests = entry.get("tests") or []
        if not tests and not entry.get("test_gap"):
            problems.append(f"{tag}: no tests and no test_gap")
        for raw in paths:
            if raw in seen:
                problems.append(f"{tag}: duplicate path {raw}")
            seen.add(raw)
            path = ROOT / raw
            if not path.exists():
                problems.append(f"{tag}: path missing {raw}")
            elif path.is_dir() and not module_files(entry):
                # Empty package directories are allowed; see core/modules.
                if not entry.get("allow_empty"):
                    problems.append(f"{tag}: directory has no source {raw}")
        for raw in tests:
            if not (ROOT / raw).exists():
                problems.append(f"{tag}: test missing {raw}")
        doc = entry.get("doc", "")
        if doc:
            doc_path, _, anchor = doc.partition("#")
            full = ROOT / doc_path
            if not full.exists():
                problems.append(f"{tag}: doc missing {doc_path}")
            elif anchor and not anchor_ok(full, anchor):
                problems.append(f"{tag}: doc anchor missing #{anchor} in {doc_path}")

    # Every source file must be covered.
    candidates: list[pathlib.Path] = []
    for raw in SOURCE_ROOTS:
        base = ROOT / raw
        if not base.exists():
            continue
        for item in base.rglob("*"):
            if item.is_file() and is_source(item):
                candidates.append(item)
    for raw in ROOT_FILES:
        item = ROOT / raw
        if item.exists():
            candidates.append(item)
    for raw in EXTRA_FILES:
        base = ROOT / raw
        if base.is_dir():
            for item in base.rglob("*"):
                if item.is_file():
                    candidates.append(item)

    for item in candidates:
        if not covered(item, entries):
            problems.append(f"unmapped source: {item.relative_to(ROOT)}")

    return problems


def render(data: dict) -> str:
    lines = [
        "---",
        "tags: [map, generated]",
        "status: generated",
        "updated: 2026-12-03",
        "---",
        "",
        "# Code index",
        "",
        "Generated from `ai-map.json` by `scripts/gen-code-index.sh`; do not edit.",
        "Every source file in the mapped roots appears under exactly one module.",
        "",
        "| Module | Role | Doc | Files | Tests / gap | Verify |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    for entry in data["modules"]:
        role = entry["role"].replace("|", "\\|")
        doc = entry["doc"]
        href = doc[len("docs/"):] if doc.startswith("docs/") else doc
        doc_cell = f"[{doc.split('#')[0].split('/')[-1]}]({href})" if doc else "—"
        files = "<br>".join(f"`{p}`" for p in entry["paths"])
        if entry.get("tests"):
            proof = "<br>".join(f"`{t}`" for t in entry["tests"])
        else:
            proof = "gap: " + entry.get("test_gap", "none").replace("|", "\\|")
        verify = f"`{entry['verify']}`"
        lines.append(f"| {files} | {role} | {doc_cell} | {len(entry['paths'])} | {proof} | {verify} |")
    lines.append("")
    return "\n".join(lines)


def main() -> None:
    if len(sys.argv) != 2 or sys.argv[1] not in {"check", "index"}:
        print("usage: module-map.py check|index")
        sys.exit(2)
    data = load()
    problems = validate(data)
    if problems:
        fail(problems)
    expected = render(data)
    if sys.argv[1] == "index":
        INDEX.write_text(expected)
        print(f"wrote {INDEX.relative_to(ROOT)}")
        return
    if not INDEX.exists():
        fail([f"{INDEX.relative_to(ROOT)} missing; run scripts/gen-code-index.sh"])
    if INDEX.read_text() != expected:
        fail(["docs/code-index.md is stale; run scripts/gen-code-index.sh"])
    print(f"module map OK ({len(data['modules'])} modules)")


if __name__ == "__main__":
    main()
