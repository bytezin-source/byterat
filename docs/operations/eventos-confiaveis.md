---
tags: [events]
status: active
updated: 2026-12-02
---

# Eventos confiáveis: outbox, oid e horário de origem (2026-11-30)

Status: **ativo**. Fecha o `at-least-once` deixado em aberto pelas correções
A-F01/A-F03 do backlog e fornece o carimbo de horário usado na correlação.

## Problema

O outbox durável guarda o evento antes do socket e só o apaga depois de um pong
de barreira. Se o processo morrer entre a leitura do lote pelo servidor e a
chegada do pong, o lote é reenviado e podia aparecer duplicado no painel. Sem
horário de origem, um evento atrasado também parecia ter acontecido no momento
do recebimento.

## Protocolo

Cada evento sai do outbox com três campos extras, injetados no momento do
envio por `OutboxEnvelope.decorate` (`app/.../bg/OutboxEnvelope.kt`):

```json
{"oid":1796058247123,"outbox":"sms","ts":1796058247123,"type":"event","event":"sms_in", ...}
```

- `oid`: id durável da entrada. É monotônico, semeado pelo relógio e persistido
  em `last_id` mesmo com a fila vazia (`DurableOutbox.allocateId`). Sobrevive a
  reinício do processo; reinício do app só colide se o relógio andar para trás,
  e o `floor` da fila cobre o caso.
- `outbox`: `sms` ou `phish`. Os marks são independentes por tipo.
- `ts`: mesmo valor de `oid`, em milissegundos Unix. É o instante de captura
  (enfileiramento), não o de recebimento.
- `rx_at`: adicionado pelo servidor, RFC3339. Sempre presente em eventos
  encaminhados ao painel.

Eventos sem `oid` (estado de tela, respostas de comando) passam sem dedupe.

## Servidor

`Hub.eventAlreadySeenLocked` compara `oid` com o high-water `SmsAck`/`PhishAck`
do dispositivo. `oid <= mark` é replay: o evento não é processado, não vai ao
painel e não entra no arquivo SMS. `oid > mark` avança o mark e é persistido em
`data/devices.json` junto com o dispositivo. O pong da barreira continua sendo
respondido, então o cliente apaga o lote mesmo quando a entrada é descartada.

Consequências:

- Duplicata por morte entre leitura e pong deixa de duplicar painel e arquivo.
- O mark viaja com o dispositivo e é removido junto com ele. Reinstalação gira
  o UID, então o mark antigo não atrapalha.
- Um cliente malicioso que reuse `oid` tem o evento descartado; um que pule
  ids não perde nada, porque a comparação é `<=`.
- Clientes antigos, sem `oid`, continuam aceitos.

`Hub.stampEventTime` normaliza `ts` (aceita 2000-01-01 até agora + 24 h), grava
`at` a partir dele e preenche `rx_at`. O arquivo SMS usa `date` do PDU quando
presente, depois `at`; `rx_at` fica no registro. O painel mostra um selo
`+N min` quando `rx_at - origem >= 60 s`.

## Limites

- O mark é um high-water: um lote que chegue fora de ordem dentro da mesma
  conexão ainda é aceito, porque o envio é sequencial e para no primeiro
  `send()` falso.
- Relógio do aparelho errado desloca o selo de atraso e o `at`; o `rx_at`
  permanece correto. `ts` fora da faixa é descartado, não corrigido.
- O dedupe do painel (`markOid`) é uma segunda camada apenas para o painel
  aberto; a fonte de verdade é o servidor.
- Redis entre servidores publica o evento bruto depois do dedupe local; um
  evento replicado por outro servidor não é reavaliado.
- O mark não prova entrega ao painel: prova que o servidor processou uma vez.
  Um painel offline continua dependendo do arquivo/recarga.

## Teste

- Unitário Kotlin: `DurableOutboxTest.idsStayMonotonicAcrossAReinitWithTheSameClock`
  e `OutboxEnvelopeTest`.
- Unitário Go: `TestEventAlreadySeenLockedIsPerKindHighWater`,
  `TestStampEventTime*`.
- Live: desligar Wi-Fi/dados, enviar formulário ou SMS, reconectar; conferir
  um único `phish_data`/`sms_in` e o selo de atraso no painel.
