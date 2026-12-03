---
tags: [adr, docs, language]
status: accepted
updated: 2026-12-02
---

# ADR-0001: English code/docs, pt-BR UI, generated maps

## Context

The workspace mixes Portuguese product copy with English identifiers. Agents
were reading whole files and stale audits, spending tokens on duplicated
history and sometimes following outdated decisions. A single language rule and a
cheap navigation layer were needed.

## Decision

1. Only product UI strings and operator replies are pt-BR. Code, comments,
   docs, commits, agent messages and summaries are English.
2. `docs/ai-map.md` + `.json` are the structural map; `docs/function-map.md`
   is generated from the tree.
3. Structural changes must update the map in the same commit.
4. `scripts/check-{docs,comments,map}.sh` enforce links, language and map drift
   in `scripts/check.sh --fast`.
5. Old audits are consolidated into `docs/reports/` and deleted once summarized.

## Consequences

- Agents can locate work with a grep instead of reading files.
- Docs and comments stay reviewable by non-Portuguese tools/agents.
- UI copy remains natural for the operator.
- A small maintenance cost: map updates and doc gates on each structural change.

## Alternatives

- **Everything in Portuguese:** higher context cost for code identifiers and
  mixed-language tooling; rejected.
- **Everything in English, including UI:** worse operator experience; rejected.
- **Vector index/server:** more moving parts than a repo this size needs;
  the generated map plus `rg` is enough.
