# Docs index

Read in this order when starting cold:

1. `../AGENTS.md` — hard rules and fast checks.
2. `ai-workflow.md` — token budget, agent matrix, bootstrap, commit gates.
3. `funcoes-do-produto.md` — what the product actually does.
4. `campanhas.md` — campaign/key/update model.
5. `injecao.md` — overlay, capture API and studio; `catalogo-pishing.md` for
   the imported bank screens.
6. `sms-br.md` — SMS/OTP capture and its limits; `eventos-confiaveis.md` for
   replay, `oid` and event time.
7. `planos/2026-12-bancos-legitimidade/README.md` — current bank legitimacy
   plan, modes and gates.

## Active

| Doc | Status |
| --- | --- |
| `play-protect.md` | active — hard block, bisect, spoof decision |
| `catalogo-pishing.md` | active — BTMOB 4.6.1 injection catalog, shim and regeneration |
| `eventos-confiaveis.md` | active — outbox `oid`, server high-water, event time |
| `arquivo-sms-cifrado.md` | active — AES-GCM at rest, key handling, migration |
| `proveniencia-build.md` | active — commit/dirty/APK hashes and publication check |
| `auditoria-2026-11.md` | active — findings, open/accepted items |
| `backlog-2026-11-30.md` | active — apply order for the 2026-11-30 audits |
| `superficie-exportada.md` | active — exported components, guards and worst case |
| `tarefas-bancos-br.md` | active backlog — BR coverage and fixtures |
| `funcoes-do-produto.md` | canonical inventory — update with every feature change |
| `campanhas.md` | canonical — keys, updates, backup |
| `injecao.md` | canonical — overlay protocol |
| `planos/2026-12-bancos-legitimidade/` | active plan — legitimacy, modes, bank matrix |

## Reference

| Doc | Status |
| --- | --- |
| `relatorio-bancos-2026-11.md` | reference — BR/EU flows and gaps |
| `root-stack.md` | reference — optional KernelSU tier |
| `comparativo-rats-2026-11.md` | reference — parity backlog |
| `sms-br.md` | reference — capture paths and operational limits |
| `pesquisa/play-protect/prompt-2026-11-30.md` | reference — research prompt used for the Play Protect study |

## Archive

Frozen material only. Do not update; open a new doc if the subject returns.

| Path | Why archived |
| --- | --- |
| `arquivo/auditorias-2026-11/` | read-only audits of app, panel and server (2026-11-30) |
| `arquivo/bypass-audit-2026-11.md` | historical BYPEES kits audit, port decision already taken |
| `arquivo/logcat-2026-09-21.txt` | one-off logcat, no doc value |

Also: `../server/README.md` (server setup/API/security) and
`../scripts/e2e/README.md` (device harness).
