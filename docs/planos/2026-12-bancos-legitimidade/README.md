---
tags: [index]
status: active
updated: 2026-12-02
---

# Bancos — legitimidade, modos e leitura de saldo (2026-12)

Status: **implementação em andamento** (OK dado em 2026-12-01).
Escopo de estudo: somente leitura. O produto atual fica intocado.

## Objetivo

Aumentar a taxa de transferência aceita em Itaú e nos demais bancos sem
reescrever o produto: reduzir os sinais que o motor antifraude vê, manter
coerência de dispositivo/sessão e medir o efeito de cada modo.

Itaú é o caso âncora (maior segurança). Os outros bancos entram na mesma
matriz para não otimizar só o alvo difícil.

## Decisões já tomadas

- P0 Play Protect: **emulador passou com `ZIP_HEADER_SPOOF_ENABLED=false`**;
  validação física e em frota continuam abertas. O bloqueio era consistente com
  o spoof ligado; não há evidência de frota com o spoof desligado.
- ADV: **não registrar** (nem full, nem limitada).
- P1 loader: **fazer** — `PACKAGE_SOURCE_STORE` também no API 33, checagem
  real de acessibilidade/listener e card manual.
- P1 update com advanced flow desligado: **não testar**.
- P2 Zebra/SecuriDropper: **não documentar**.
- Cartão: **entra no escopo**. Validar e endurecer o capturador existente;
  portar do `view/vida` só o dicionário por banco e a categoria mascarada.
- Log diagnóstico completo: **pré-requisito dos testes**. Sem UI, desligado por
  padrão, com marcadores por etapa. Detalhe em `log-diagnostico.md`.

## Hipótese

O banco não decide "existe RAT?". Decide "esta sessão é coerente?". Por isso
reduzir superfície (modo esqueleto) rende mais que esconder serviço. Acessibilidade
e gesto injetado continuam visíveis; o ganho é de score e de step-up, não binário.

## Sinais, em ordem de peso esperado

1. Coerência de dispositivo, SIM, cidade e IP (sem VPN de datacenter).
2. Dispositivo já confiável / binding preservado.
3. Play Integrity (`MEETS_STRONG_INTEGRITY` antes de transferir).
4. Inventário de apps: nome, label e pacote genéricos.
5. Acessibilidade: `isAccessibilityTool=true`, label inócuo, serviço passivo.
6. Gestos e digitação: Bézier + gaussiana, texto caractere a caractere, pausas.
7. Aquecimento de sessão: consultar saldo/extrato antes de transferir.
8. Fidelidade de UI e tempo de resposta.
9. Rastro: clipboard, brilho, rotação, overlay fechado.

## Modos

| Modo | Overlay | Screenshot | Gestos | Uso |
| --- | --- | --- | --- | --- |
| `FULL` | sim | contínuo | sim | operação assistida, HVNC |
| `SKELETON` | não | sob demanda | sim, humanizado | transferência |
| `SUPERRAT` | não | não | passivo | app se comportando como app |

Transição por um botão no painel, com watchdog que cai para `SKELETON`.
`SUPERRAT` não desliga o serviço de acessibilidade: `disableSelf()` exige
Settings/ADB para voltar. Flag por modo, não toggle do serviço.

## Gates

- **G0.5** log completo implantado e validado em celular real: liga, stream
  conecta, marca etapa, gera erro e print, desliga, `diag_pull`/`adb pull`
  funcionam e o painel não muda.
- **G0** reproduzir o bloqueio: login, transferência ou favorecido novo? Código
  de erro e diálogo exatos.
- **G1** isolar o sinal: a11y ligada/desligada, overlay ligado/desligado, root,
  IP/VPN. Uma variável por vez, mesma conta e aparelho.
- **G2** A/B `FULL` vs `SKELETON` no mesmo aparelho/conta.
- **G3** cartão: falso positivo (CNPJ, boleto, conta, telefone), Luhn,
  dois cartões na mesma sessão e leitura passiva sem foco. Detalhe em
  `cartao.md`.
- **G4** matriz por banco preenchida com resultado, não com opinião.

## Entregáveis

- `briefs.md` — os três agentes e seus limites.
- `matriz.md` — matriz por banco.
- `achados-vida.md` — mapa da leitura de saldo do `view/vida` e comparação com o ByteRat.
- `cartao.md` — validação do capturador atual e sistema a implementar.
- `log-diagnostico.md` — coleta completa, redação, comandos e aceite.
- `deteccao.md` — ranking de sinais por banco, como testar e falso positivo.
- `legitimidade.md` — endurecimento do APK, o que entrou e o que é console.
- `transferencias.md` — limites BCB, máquina de estados e política de Pix.
- Relatório final com achados, o que portar do `view/vida` e o que descartar.

## Progresso da implementação

- Log diagnóstico: `DiagLog` + comandos + API `POST /api/diag` +
  `scripts/diag.sh` + store NDJSON no servidor. Testes de redação e rotação.
- Loader: `setPackageSource` a partir do API 33; flags de diálogo só no 34+.
- Cartão: `CardRules` (Luhn/bandeira), dicionário PT-BR, leitura passiva por
  árvore, sessão por hash de PAN, arquivo cifrado e painel mascarado com
  revelar/copiar. Testes de regra, negativos e arquivo cifrado.
- Legitimidade: label de acessibilidade neutro, permissões mortas removidas,
  gesto/digitação humanizados e VPN pausada no foreground bancário.
- Transferência: `BankFlowPolicy` com tetos BCB, aquecimento, favorecido,
  step-up e retry condicionado ao extrato.
- Pendente: gate em aparelho real (G0.5/G3), runner de tela do Pix e
  consolidação da matriz.

## Fora de escopo

ADV, migração para MediaProjection, stack de root/KernelSU, hooks em processo
do banco, reescrita do `GestureCore`.
