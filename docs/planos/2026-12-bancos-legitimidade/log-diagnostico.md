---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Log diagnóstico completo — celular real e avaliação ao vivo

Cenário: aparelho **real**, o operador executa o fluxo no banco e o agente avalia
em tempo real, coleta `resource-id` de todos os campos, erros, diálogos e a
árvore, e transforma isso no dicionário por banco. Sem UI nova no painel.

Status: **implementado** em 2026-12-01. Falta o gate em aparelho real.
Nenhum front end; recuperação por arquivo e stream.

## Regras

- **Desligado por padrão.** Sem flag, custo zero: nenhum arquivo, nenhum evento.
- Ligar/desligar por dispositivo via `POST /api/diag` (atalho
  `scripts/diag.sh`); override global em `server/config.json`
  (`"diag_log": false`).
- Sem aba, contador ou badge. O painel continua idêntico.
- Redação padrão: PAN `411111******1111`, CVV `***`, senha `***`, OTP `***`.
  `action: full` grava cru.
- Só logar o pacote em primeiro plano e os pacotes do catálogo; não varrer o
  aparelho inteiro.
- Rotação 10 MB × 5 por dispositivo. Snapshot de árvore no máximo 1×/s.

## Dois caminhos de recuperação

1. **Stream (principal, aparelho real):** `diag_stream on` envia NDJSON em lotes
   de 64 KB por WS autenticado; o servidor anexa em
   `data/diag/<uid>/<sessao>.ndjson` e o agente lê com `tail -f`. Funciona com o
   celular em 4G, sem cabo.
2. **Pacote (fechamento):** `diag_pull` zipa a sessão e envia para
   `data/diag/<uid>/pull.zip`; se houver cabo, `adb pull` da pasta
   `files/diag/` também serve.

## O que logar (NDJSON, um objeto por linha)

Device, em `files/diag/<uid>-<sessao>.ndjson`:

```json
{"t":"2026-12-02T14:03:11.412-03:00","kind":"a11y","pkg":"com.itau","ev":2048,
 "cls":"android.widget.EditText","rid":"com.itau:id/agencia",
 "hint":"Agência","desc":"","text":"1234","masked":false,
 "bounds":[40,820,680,900],"editable":true,"password":false,
 "visible":true,"path":"0/1/3/2","win":42}
```

Campos por nó, quando existirem: `pkg`, `cls`, `rid`, `hint`, `desc`, `text`,
`bounds`, `clickable`, `focusable`, `editable`, `password`, `checkable`,
`visible`, `enabled`, `path`, `win`.

| `kind` | Conteúdo |
| --- | --- |
| `a11y` | evento bruto: tipo, pacote, classe, rid, texto, bounds, flags |
| `tree` | snapshot completo da janela ativa (throttle 1/s) |
| `win` | mudança de janela: id, tipo, camada, título |
| `fg` | app em primeiro plano (pacote + activity) |
| `mark` | marcador manual `diag_mark <label>` |
| `error` | diálogo de erro, código, texto exibido, exceção e stack |
| `shot` | print sob demanda `diag_shot <label>` (PNG em `shots/`) |
| `shot` (auto) | print em cada clique/foco/troca de tela, com a região tocada — bancos escondem `resource-id` |
| `clip` | clipboard: tamanho, hash, valor em `full` |
| `gesture` | toque/gesto: coordenadas, duração, `injected` |
| `overlay` | decisão de mapa: pacote, template, ação |
| `lead` | o que o `lead_grab` emitiu, com máscara |
| `crash` | `uncaughtException`: thread, exceção, stack, tela atual |
| `diag` | início/fim, versão, campanha, modelo, API, bateria, rede |

Servidor, em `data/diag/server-YYYYMMDD.jsonl`: rota, método, status, latência,
uid, campanha, papel, tipo de WS e erros. Em `full`, payload.

## Comandos

Todos por API (sem UI): `POST /api/diag` com `device_id`, `action` e `label`
quando aplicável. Atalho local: `scripts/diag.sh <device-id> <ação> [label]`.

- `on` / `off` / `full` / `masked`.
- `stream_on` / `stream_off`.
- `mark <label>` — marcador com horário.
- `shot <label>` — print do momento.
- `pull` — fecha a sessão e envia o zip.
- `status` — ligado/desligado, bytes, sessão, última linha.

Override global em `server/config.json`: `"diag_log": true` liga no connect e
grava rotas em `data/diag/server-YYYYMMDD.jsonl`.

## Fluxo de teste (celular real)

1. Instalar, `scripts/diag.sh <uid> on` + `... stream_on`.
2. `scripts/diag.sh <uid> mark <banco>_inicio` antes de abrir o banco.
3. Navegar devagar; marcar `_login`, `_saldo`, `_pix`, `_cartao`,
   `_comprovante`. Em erro, `scripts/diag.sh <uid> shot <banco>_erro`.
4. O agente acompanha o stream e pede telas específicas.
5. `... off`, `... pull`, `adb pull` se houver cabo.
6. Dicionário por banco sai do NDJSON: `rid`, bounds, classe e ordem.

## Aceite

- Desligado: pasta não cresce, nada no stream.
- Ligado: 100% dos nós com `rid`, bounds e caminho na tela de teste.
- Erro de teste gera `kind:"error"` com texto, código e stack.
- Print sob demanda sai legível e com label; clique/foco gera print com região.
- Bancos sem `resource-id`: print + bounds + texto/desc permitem reconstruir a tela.
- PAN/CVV/senha mascarados no padrão; `full` mostra cru.
- Stream reconecta após queda de rede sem duplicar linha.
- Rotação respeitada; nenhum ANR com árvore grande.
- Zero mudança visual no painel.

## Não fazer

- `logcat` como fonte (truncamento e ruído) — só como anexo de crash.
- Gravar em `data/` sem rotação.
- URL pública para os arquivos.
- Logar pacotes fora do catálogo em `tree`.
