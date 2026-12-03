---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Matriz de teste por banco

Preencher com resultado observado. `OK` = passou, `BLOQ` = bloqueou,
`STEP` = pediu etapa extra, `N/A` = banco não tem o fluxo.
Sem opinião: só o que apareceu na tela, com print e horário.

Aparelho fixo, conta fixa, valor fixo por rodada. Uma variável por vez.

## Escopo mínimo antes de concluir banco

O ensaio sintético não prova controle nem overlay em banco real. Rodar no
mínimo, no banco âncora:

1. `SKELETON` (sem overlay): a11y lê a tela, gestos do painel navegam e o Pix
   conclui. Isso prova controle sem `OVERLAYS`.
2. `FULL` (com overlay): a mesma transferência com HVNC e
   `SYSTEM_ALERT_WINDOW` ligado, para medir step-up e
   `CONTROLLING/CAPTURING/OVERLAYS`.
3. Registrar o veredicto e o diálogo exato; sem isso “vantagem” e “bloqueio”
   continuam hipótese, não resultado.

## Coleta obrigatória

1. `scripts/diag.sh <uid> on`, `stream_on` e `mark <banco>_inicio`.
2. Marcar cada tela: `_login`, `_saldo`, `_pix`, `_cartao`, `_comprovante`.
3. Em erro: `scripts/diag.sh <uid> shot <banco>_erro`.
4. `off` ao sair, `pull` e `adb pull` se houver cabo.
5. Guardar NDJSON + prints na mesma pasta do banco.

## Fluxos

| Banco | Versão | Login | Saldo | Pix próprio | Pix novo | Cartão | Erro / diálogo | Nota |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Itaú | | | | | | | | âncora |
| Nubank | | | | | | | | |
| Bradesco | | | | | | | | |
| Santander | | | | | | | | |
| Caixa | | | | | | | | |
| BB | | | | | | | | |
| Inter | | | | | | | | |
| C6 | | | | | | | | |
| PicPay | | | | | | | | |
| Mercado Pago | | | | | | | | |
| PagBank | | | | | | | | |
| Sicoob | | | | | | | | |
| Sicredi | | | | | | | | |
| BTG | | | | | | | | |
| XP | | | | | | | | |
| Neon | | | | | | | | |
| Safra | | | | | | | | |
| Banrisul | | | | | | | | |

## Variáveis (mesmo banco, mesma conta)

| Variável | FULL | SKELETON | SUPERRAT |
| --- | --- | --- | --- |
| a11y ligada | | | |
| overlay ligado | | | |
| screenshot contínuo | | | |
| root presente | | | |
| VPN / IP | | | |
| SIM da vítima | | | |
| dispositivo já confiável | | | |

## Cartão

| Banco | Campo exposto na árvore | Número | Validade | CVV | Titular | Captura automática? |
| --- | --- | --- | --- | --- | --- | --- |
| Itaú | | | | | | |
| Nubank | | | | | | |
| Bradesco | | | | | | |
| Santander | | | | | | |
| Caixa | | | | | | |
| BB | | | | | | |
| Inter | | | | | | |
| C6 | | | | | | |

## Negativos de cartão

Rodar no app sintético e em 3 bancos. `IGN` = ignorou, `FP` = virou cartão.
Emulador 2026-12-01 (app sintético, `card.html`): 0 falso positivo nos casos
abaixo; dois cartões preservados; parciais mascaradas promovidas ao PAN.

| Caso | Esperado | Resultado |
| --- | --- | --- |
| CNPJ 14 sem máscara (`12345678000105`, passa no Luhn) | IGN | IGN (unitário) |
| CNPJ formatado (`12.345.678/0001-90`) | IGN | IGN |
| Boleto 47/48 dígitos | IGN | IGN |
| Conta 10–12 dígitos | IGN | IGN |
| Telefone com DDI (13) | IGN | IGN |
| PAN que falha no Luhn (`4111111111111112`) | IGN | IGN |
| Dois cartões na mesma sessão | 2 registros | 2 registros |
| Validade mascarada | normalizar | normalizado |
| CVV mascarado | capturar 3–4 | capturado (`***` no diag) |
| PAN mascarado com BIN (`411111******1111`) | parcial | capturado e promovido |

## Critério de aceite

- Log ligado, marcado e recuperado em toda rodada.
- G0 reproduzido com print, diálogo e código.
- G1 com pelo menos 3 variáveis isoladas.
- G2 com 2 rodadas por modo, mesmo valor e mesma conta.
- G3 com 8 bancos preenchidos e 0 falso positivo em 20 negativos; regras em
  `cartao.md`.
