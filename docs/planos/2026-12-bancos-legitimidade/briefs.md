---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Briefs dos agentes

Regras comuns: somente leitura, nada de commit, nada de edição. Toda afirmação
leva `arquivo:linha` ou URL. O que não foi verificado é marcado
`não verificado` — nunca inferido como fato. Saída máxima de 700 palavras.

Fonte primária dos testes de campo: stream NDJSON de `log-diagnostico.md`
(pacote, `rid`, bounds, árvore, erros, marcadores). O agente acompanha o stream
ao vivo e pede telas; print isolado não basta.

## Agente 1 — detecção bancária (pesquisa)

Objetivo: ranking de sinais que o antifraude de cada banco consegue observar,
com peso esperado, como testar e falso positivo.

Bancos: Itaú (âncora), Nubank, Bradesco, Santander, Caixa, BB, Inter, C6,
PicPay, Mercado Pago, PagBank, Sicoob, Sicredi, BTG, XP, Neon, Safira, Banrisul.
Se algum não tiver SDK conhecido, marcar e seguir.

Eixos: device binding, Play Integrity, inventário de apps, acessibilidade,
overlay/MediaProjection, VPN/IP/geo, TLS/JA3, timing, comportamento de sessão,
limite de transferência, cooloff de dispositivo/favorecido novo.

Entrega: tabela sinal → banco → peso (alto/médio/baixo) → como testar →
falso positivo. Separar `confirmado`, `provável` e `folclore`.
Não lê código do produto.

## Agente 2 — superfície e cartão (código)

Objetivo: listar divergências entre o que o KL mostra e o app real, por banco,
com Itaú como âncora. Cobre `view/vida/.../projeto_bypass` e `android-rat`,
telas falsas, `block_screens_logos`, overlays, teclado, keylog, captura de
credencial, comprovante, tempos, transições, fontes, safe area e status bar.

Inclui auditoria explícita de cartão de crédito: onde detecta campo, o que
extrai (número, validade, CVV, titular), por teclado/overlay/clipboard/notificação,
onde grava e o que se perde. Dizer se a captura é automática ou depende do
operador. Testar negativos (CNPJ, boleto, conta, telefone), Luhn, dois cartões
na mesma sessão e leitura passiva sem foco. Comparar com `cartao.md`.

Entrega: tabela severidade → divergência → evidência nos dois lados →
correção mínima. Separar `quebra` de `estética`.
Não opina sobre política de ADV.

## Agente 3 — saldo e recursos bancários (vida → ByteRat)

Rodando em background. Escopo restrito a `view/vida` e à comparação com
`byterat/ByteRat`.

Entrega: mapa da função de saldo (arquivo → tabela → bancos cobertos), tabela
recurso → vida → ByteRat → esforço → risco, 5 itens que valem portar e 3 que
não valem, lacunas por banco. Diz `não encontrado` quando for o caso.

## Ordem

1 e 3 em paralelo. 2 entra depois que o módulo Itaú estiver localizado.
Eu consolido no relatório final e marco o que é gate.
