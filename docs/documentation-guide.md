---
tags: [docs, guide, canonical]
status: active
updated: 2026-12-02
---

# Documentation guide

Docs exist to give an agent or engineer the smallest correct context. Stale or
duplicated docs are worse than none: an agent reads them on every request and
acts on the lie.

Sources distilled here: the AGENTS.md progressive-disclosure guide
(`aihero.dev/a-complete-guide-to-agents-md`), Claude-Mem’s progressive-disclosure
layers (`docs.claude-mem.ai/progressive-disclosure`), the Diátaxis framework
(`diataxis.fr`) and Aider’s repository-map design (`aider.chat/2023/10/22/repomap.html`).

## 1. Language split

- Product UI strings and operator replies: **pt-BR**.
- Everything else: **English** — docs, code comments, identifiers, commits,
  agent messages.

## 2. Pick the Diátaxis quadrant

| Quadrant | Use for | In this repo |
| --- | --- | --- |
| Tutorial | first successful run | `README.md` quick start |
| How-to | a concrete task | `campanhas.md`, `play-protect.md` |
| Reference | lookup, no narrative | `function-map.md`, `ai-map.json` |
| Explanation | why, trade-offs | `ai-map.md`, ADRs, audit summary |

Do not mix quadrants in one file. A how-to that explains architecture becomes
unreadable at both jobs.

## 3. Progressive disclosure

Order information by retrieval cost:

1. `AGENTS.md` — hard rules only (one screen).
2. Project map — navigation, not bodies.
3. Function map — signatures and locations.
4. Source slice — only the lines around the symbol.
5. Full files/tests — last resort.

Every layer must let the reader stop early. `docs/ai-workflow.md` defines the
token budgets.

## 4. Single source of truth

- One canonical file per subject; everything else links to it.
- Generated maps (`function-map.md`, `ai-map.json` module list,
  `code-index.md`) are never hand-edited. `ai-map.json` is hand-owned but the
  module blocks are the contract; `code-index.md` is rendered from it.
- Every source module has a doc anchor in `ai-map.json`; the prose lives in the
  owning APK/operations doc, not in the JSON.
- Decisions go to `docs/decisions/` as ADRs; don’t bury them in a how-to.
- History goes to `docs/reports/`; don’t keep five superseded audits.
- UI strings live in the UI; docs quote them, they don’t own them.

## 5. Frontmatter and lifecycle

Canonical docs start with:

```yaml
---
tags: [area]
status: active | draft | historical-summary | generated | superseded
updated: YYYY-MM-DD
---
```

Statuses: `draft` → `active` → `historical-summary`/`superseded` → delete.
Delete instead of archiving when the summary already exists. A doc with no
review date is presumed stale after 60 days.

## 6. Code comments

- English, short, why-focused.
- Explain constraints, invariants, platform quirks and failure modes.
- Do not restate the next line; do not keep commented-out code.
- Quote pt-BR only when referencing an on-screen string.
- `scripts/check-comments.sh` fails on Portuguese comments, except quoted UI.

## 7. Token budget

| Doc | Soft cap |
| --- | --- |
| `AGENTS.md` per scope | 80 lines |
| Index/README | 60 lines |
| How-to | 150 lines |
| APK map file | 220 lines |
| ADR | 60 lines |
| Report | 300 lines; split by year after that |

If a doc exceeds the cap, move detail to a reference file and link it.

## 8. Review and gates

`scripts/check-docs.sh` runs in `scripts/check.sh --fast` and rejects:

- broken relative links,
- canonical docs without `status`/`updated`,
- AGENTS files without the language rule or map reference.

`scripts/check-modules.sh` is the second half: every source file needs a module
entry with role, invariants, tests/gap and verify. A doc rename or move updates
the module anchors in the same change.

Run it after any doc change. When a fact changes, update the canonical doc in
the same commit as the code.

## 9. Anti-patterns

- Two docs describing the same flow with different details.
- A “current” doc that still says “will be implemented”.
- Copying a whole audit instead of summarizing decisions and open items.
- Long code excerpts in docs; link the symbol in `function-map.md` instead.
- A map that lists files but not roles or invariants.
