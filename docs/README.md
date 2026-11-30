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

## Status notes

| Doc | Status |
| --- | --- |
| `play-protect.md` | active — hard block, bisect, spoof decision |
| `catalogo-pishing.md` | active — BTMOB 4.6.1 injection catalog, shim and regeneration |
| `eventos-confiaveis.md` | active — outbox `oid`, server high-water, event time |
| `arquivo-sms-cifrado.md` | active — AES-GCM at rest, key handling, migration |
| `proveniencia-build.md` | active — commit/dirty/APK hashes and publication check |
| `auditoria-2026-11.md` | active — findings, open/accepted items |
| `backlog-2026-11-30.md` | active — apply order for the 2026-11-30 audits |
| `auditoria-servidor-2026-11-30.md` | frozen — read-only server audit, P0-P3 |
| `auditoria-app-2026-11-30.md` | frozen — read-only app audit, P0-P3 |
| `auditoria-painel-2026-11-30.md` | frozen — read-only panel/tooling audit, P0-P3 |
| `tarefas-bancos-br.md` | active backlog — BR coverage and fixtures |
| `relatorio-bancos-2026-11.md` | reference — BR/EU flows and gaps |
| `root-stack.md` | reference — optional KernelSU tier |
| `superficie-exportada.md` | active — exported components, guards and worst case |
| `comparativo-rats-2026-11.md` | reference — parity backlog |
| `bypass-audit-2026-11.md` | historical — BYPEES kits audit |
| `sms-br.md` | reference — capture paths and operational limits |
| `funcoes-do-produto.md` | canonical inventory — update with every feature change |
| `campanhas.md` | canonical — keys, updates, backup |
| `injecao.md` | canonical — overlay protocol |

Also: `../server/README.md` (server setup/API/security) and
`../scripts/e2e/README.md` (device harness).
