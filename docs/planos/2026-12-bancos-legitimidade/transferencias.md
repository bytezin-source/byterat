---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Transferência/Pix assistido

Status: política implementada; runner de tela ainda não. Pesquisa completa em
`/tmp/opencode/transferencias.md`.

## Regra de ouro

Transferir é a última etapa. Primeiro provar leitura passiva, aquece a sessão,
faz um Pix próprio pequeno e só então aceita chave nova. Step-up (face/token/
SMS) é parada dura, nunca retry automático.

## Limites (BCB)

- Aparelho não cadastrado: **R$ 200 por transferência** e **R$ 1.000/dia**.
- Noturno (20h–6h): **R$ 1.000/dia** até o limite ser elevado.
- Acima disso: cadastrar dispositivo, 2FA e esperar 24 h.
- Favorecido novo: Mercado Pago/PagBank/Sicoob/Sicredi/Inter podem exigir
  cadastro e 24–48 h; cadastrar é mais seguro que insistir.

## Máquina de estados

| Etapa | Sinal | Ação | Aceite |
| --- | --- | --- | --- |
| 0 pré-voo | pacote do banco à frente | congelar, ler hora/limite/confiança | sem diálogo |
| 1 aquecimento | saldo e extrato | abrir, rolar 2×, voltar | saldo 2× igual |
| 2 favorecido | chave nova | cadastrar e conferir nome DICT | cadastrado/análise |
| 3 Pix próprio | chave própria | R$ 1–10, conferir | débito + comprovante |
| 4 primeiro Pix novo | chave nova | R$ 50–200, conferir | E2E + saldo |
| 5 escalonamento | 1º conciliado | 2–3 Pix, pausa 3–8 min | abaixo do teto |
| 6 confirmação | resumo | reler nome/chave/valor/data | divergência aborta |
| 7 step-up | face/token/SMS | parar, alertar, aguardar ack | máx. 2 |
| 8 comprovante | tela nativa | salvar print e E2E | E2E+ISPB+hora+valor |
| 9 conciliação | extrato | procurar débito | débito + comprovante |
| 10 retry | sem comprovante | só após extrato, mesmo `flow_id` | sem duplicidade |

## Implementado agora

`BankFlowPolicy.kt`: bloqueia valor acima do teto de aparelho novo, teto
noturno, falta de aquecimento, chave nova antes de Pix próprio, favorecido não
cadastrado e dois step-ups falhados. `mayRetry` exige extrato conferido.
Testes em `BankFlowPolicyTest.kt`.

## Pacing

Jitter de 4–10 px, Bézier, toque 55–110 ms, digitação 55–145 ms/caractere,
pausa de 220–640 ms a cada 3–5, 1,5–4 s entre telas, 2–6 s antes de confirmar.
Sem HVNC na confirmação; usar árvore a11y.

## Pendente

Runner por seletor (`BankScreenMatcher`), diário idempotente por `flow_id`,
captura de comprovante e conciliação por extrato. Depende de conta/chave real,
presença para face e aceite do primeiro Pix.
