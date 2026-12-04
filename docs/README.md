---
tags: [index]
status: active
updated: 2026-12-03
---

# Docs index

The tree is organized by question, not by date. Pick a path and stop when the
answer is enough.

## Start here

1. `../AGENTS.md` — hard rules and fast checks.
2. `ai-map.md` — architecture and file roles; update it with structure.
3. `ai-workflow.md` — token budgets, definition of done, agents.
4. `documentation-guide.md` — doc types, lifecycle and gates.

## APK

Read `apk/README.md` first; it has the role-based order.

| Doc | Status |
| --- | --- |
| `apk/README.md` | canonical — scope, orientation, version snapshot |
| `apk/arquitetura.md` | canonical — layers, trust, components, permissions, data |
| `apk/capacidades.md` | canonical — function inventory by domain |
| `apk/taticas.md` | canonical — tactics, modes, preconditions, playbooks |
| `apk/persistencia.md` | canonical — recovery layers, schedules, limits |
| `apk/bibliotecas.md` | canonical — toolchain, libraries, hardening |
| `apk/operacao.md` | canonical — field checklist, limits, detection, removal |
| `apk/superficie-exportada.md` | canonical — exported components and guards |
| `apk/funcoes-do-produto.legacy.md` | superseded — flat 2026-12 inventory |

## Architecture and code

| Doc | Status |
| --- | --- |
| `ai-map.md` / `ai-map.json` | canonical — navigation, module contracts, commands |
| `code-index.md` | generated — file→module index and tests |
| `code-plan.md` | canonical — hotspot split order and acceptance gates |
| `function-map.md` / `.json` | generated — routes, symbols, app packages |
| `backlog.md` | active — ordered work queue |

## Operations

| Doc | Status |
| --- | --- |
| `operations/play-protect.md` | canonical — install block, bisect, spoof decision |
| `operations/campanhas.md` | canonical — keys, updates, backup |
| `operations/injecao.md` | canonical — overlay protocol and importer |
| `operations/catalogo-pishing.md` | canonical — BTMOB catalog and regeneration |
| `operations/sms-br.md` | canonical — SMS/OTP capture and limits |
| `operations/eventos-confiaveis.md` | canonical — outbox `oid`, high-water, event time |
| `operations/proveniencia-build.md` | canonical — commit/APK hashes and publication check |
| `operations/tarefas-bancos-br.md` | backlog — BR coverage and fixtures |
| `operations/root-stack.md` | reference — optional KernelSU tier |
| `operations/update-plan.md` | active — release, rollout, rollback |
| `operations/dados.md` | canonical — persistent stores, keys, retention, safe updates |
| `operations/telegram.md` | canonical — self-service chat binding, filtered delivery, revoke |
| `operations/novidades.md` | active — panel version rule and plain-language release log |
| `operations/lina.md` | active — Lina provider, key, hour limit, test switch |
| `operations/voz.md` | active — TTS limits, voices, endpoints |

## Plans and reports

| Doc | Status |
| --- | --- |
| `planos/README.md` | index — active plans |
| `planos/2026-12-bancos-legitimidade/` | active — legitimacy, modes, bank matrix |
| `planos/2026-12-multi-app-perfis/` | active — multi-app profiles |
| `planos/2026-12-consolidacao/` | active — operator approved the order |
| `planos/2026-12-reliability-0.2.2/` | draft — 0.2.2 plan, awaiting approval |
| `reports/2026-11-audit-summary.md` | reference — audit digest and open IDs |
| `reports/2026-12-03-bytepass-lessons.md` | historical — reusable bypass lessons after service removal |

## Reference

| Doc | Status |
| --- | --- |
| `decisions/0001-docs-language-and-map.md` | accepted ADR |
| `samples/` | sample inputs |
| `prints/` | UI/onboarding captures |
| `_templates/` | ADR, plan and report skeletons |
| `../server/README.md` | server setup, API, security |
| `../scripts/e2e/README.md` | device harness |

## Reading paths

| Need | Path |
| --- | --- |
| Operate a device | `apk/taticas.md` → `apk/operacao.md` |
| Understand the APK | `apk/arquitetura.md` → `apk/capacidades.md` |
| Audit exports | `apk/superficie-exportada.md` → `apk/taticas.md` |
| Release | `apk/bibliotecas.md` → `operations/play-protect.md` |
| Change code | `ai-map.md` §2 → the mapped doc → `ai-workflow.md` |
| Write docs | `documentation-guide.md` |

## Conventions

- One canonical file per subject; links, not copies.
- UI strings and operator replies in pt-BR; everything else English.
- Docs need frontmatter and an index entry.
- A structural change updates `ai-map.md`/`.json` and `scripts/check-map.sh`
  stays green.
