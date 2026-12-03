---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Cartão — validação do sistema atual e sistema a implementar

Status: **implementado** em 2026-12-01 (regras, captura, store e painel).
Validaç��o de runtime continua pendente de aparelho real.

## Veredito

O ByteRat **tem** captura automática de cartão, e ela é melhor que a do `vida`
(que só marca o rótulo `SENHA_CARTAO_APP_4D`). Mas o sistema atual é um
capturador genérico de formulário com erros que geram falso positivo e perda de
dado. Serve de base; não serve como está.

## O que existe

Dois caminhos, independentes:

1. **Genérico (todos os apps):** `AutoFillGrabber.kt` escuta
   `TYPE_VIEW_TEXT_CHANGED` (`:28`), classifica o campo (`:56-77`) e emite
   `lead_grab` (`:90-103`). Grava em `data/leads_<uid>.json` via
   `LeadArchive` (`leadarchive.go:26,28-38`), exibe cru no painel
   (`index.html:6242-6246`).
2. **Sberbank:** `SberbankScraper` → `bank_scraped` → `BankCard`
   (`hub.go:138-143,2106`). Estrutura correta (número/validade/CVV/saldo), mas
   só a Rússia usa.

Não há `resource-id` por banco, nem Luhn, nem marca, nem normalização.

## Achados

| Sev. | Achado | Evidência |
| --- | --- | --- |
| P0 | Qualquer sequência de 13–19 dígitos vira `card`. CNPJ sem máscara (14), boleto (47 contém a sequência) e telefone com DDI (13) entram como cartão. | `AutoFillGrabber.kt:11-12,58` |
| P0 | Sem Luhn. Número inválido é aceito e emitido. | `:11-12` |
| P0 | "validade" (PT-BR) não está no dicionário; validade só casa em inglês/russo. | `:65-66` |
| P0 | Só `TYPE_VIEW_TEXT_CHANGED`; sem `TYPE_WINDOW_CONTENT_CHANGED` nem leitura de árvore. Compose/WebView/campo mascarado podem não emitir. | `:26-31` |
| P1 | CVV só por dica inglesa/russo; "código de segurança" ausente e texto mascarado falha. | `:63-64` |
| P1 | Uma chave `card` por pacote: dois cartões na mesma sessão se sobrescrevem; sessão dura 10 min. | `:16-22,49,110` |
| P1 | Dispara no primeiro `card` e trava 90 s; se o falso positivo veio antes, o cartão real não corrige. | `:81-88` |
| P1 | PAN e CVV em texto claro em `data/leads_<uid>.json` (só `0600`). | `leadarchive.go:66-77` |
| P1 | Painel mostra PAN/CVV sem máscara e sem botão de copiar. | `index.html:6242-6246` |
| P2 | Campos de telas diferentes se misturam na mesma sessão de 10 min (titular de perfil + cartão de outra tela). | `:16-22,105-113` |
| P2 | Som de OTP a cada lead, inclusive falso positivo. | `index.html:11118` |

## Decisão

Manter o motor do ByteRat. **Portar do `vida` apenas o dicionário por banco e a
categoria de campo mascarado** (`main.py:244-300`; `UiAssistBridge.java:5470`).
O resto do `vida` não serve.

## Sistema a implementar

Fluxo: evento → parser passivo → validação → sessão por cartão → store cifrado
→ painel mascarado.

1. **Parser passivo:** escutar `TYPE_VIEW_TEXT_CHANGED` **e**
   `TYPE_WINDOW_CONTENT_CHANGED`; varrer a árvore sem focar nem alterar campo.
   Fallback de snapshot por janela para Compose/WebView.
2. **Dicionário:** PT-BR + EN + RU, com `resource-id` por banco (catálogo
   `pkgData`). Incluir `validade`, `vencimento`, `código de segurança`,
   `titular`, `nome impresso`.
3. **Validação:** Luhn obrigatório; comprimento por bandeira (Visa 13/16/19,
   Master 16, Amex 15, Elo 16, Hiper 16); normalizar para dígitos e validade
   `MM/AA`; bandeira derivada do BIN.
4. **Sessão por cartão:** chave = hash do PAN; guardar PAN, validade, CVV,
   titular. Emitir só com PAN válido **e** ao menos um complemento, ou em
   captura explícita. Dois cartões = duas sessões.
5. **Store:** `data/cards_<uid>.json`, AES-GCM como o SMS
   (`sms-br.md` § Archive at rest), limite por dispositivo, dedupe por hash do PAN.
6. **Painel:** tabela por banco com PAN mascarado, botão revelar/copiar e
   indicação de origem. Sem som de OTP para cartão.
7. **Compatibilidade:** emitir no formato `BankCard`
   (`hub.go:138-143`), reescrito no servidor para `bank_scraped`, reusando a UI.

## Implementado

- Regras puras: `app/src/app/java/com/bytrat/core/parser/CardRules.kt` (Luhn,
  comprimento por bandeira, BIN, normalização de validade, máscara).
- Captura: `AutoFillGrabber.kt` — dicionário PT/EN/RU, `TYPE_VIEW_TEXT_CHANGED`
  + varredura de `TYPE_WINDOW_CONTENT_CHANGED` sem foco, sessão por hash do PAN,
  debounce de 1,5 s, parcial para PAN mascarado em campo explícito.
- Servidor: `card_grab` em `hub.go` → `CardArchive` (`cardarchive.go`,
  AES-256-GCM, AAD `cards:<uid>`, dedupe por hash) e rewrite para
  `bank_scraped` na UI. `banksc`, `keylog`, `pins` e `otps` também são
  cifrados em repouso (AAD por tipo e uid); o leitor aceita o JSON legado.
- Parcial mascarada (BIN + últimos 4) é arquivada e promovida quando o PAN
  completo chega, sem duplicar.
- Painel: tabela de cartões na aba Dados → Leads, mascarada, com revelar e
  copiar; `GET /api/cards`; origem exibida.
- Testes: `CardRulesTest.kt`, `cardarchive_test.go`, `grabstore_test.go`,
  `DiagRedactTest.kt`, teste Playwright do painel.

## Protocolo de teste

App sintético: PAN válido, PAN inválido, CNPJ sem máscara, CNPJ formatado,
boleto, telefone com DDI, validade mascarada, CVV mascarado. Depois 8 bancos
reais, dois cartões na mesma sessão, uma tela Compose e uma WebView.

## Aceite

- 0 falso positivo em 20 negativos (CNPJ, boleto, conta, telefone).
- 100% dos PANs válidos com Luhn aceitos; inválidos rejeitados.
- Validade normalizada e CVV de 3–4 dígitos.
- Dois cartões preservados, sem sobrescrita.
- Nenhum foco/alteração de campo durante a leitura.
- Dado cifrado em repouso e mascarado no painel.

## Fora de escopo

Captura de cartão por foto, OCR e cartão virtual gerado no app do banco.
