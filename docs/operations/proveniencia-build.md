---
tags: [build]
status: active
updated: 2026-12-02
---

# Proveniência de build

`provenance.json` (schema 1) acompanha cada build e liga o APK publicado ao
estado da árvore que o gerou. Ele existe porque um commit fixo no `HEAD` não
prova o conteúdo do APK: cache do Gradle, overlay, `local.properties`, arquivos
não commitados e o próprio `ProtectAntiLeak/protect_policy.py` mudam sem alterar
o commit.

O par de atestação é **`meta.json` + `provenance.json`**. O `meta.json` descreve
o artefato entregue (nome, pacote, `version_code`, `cert_sha256`, SHA-256 do
`main.apk`); o `provenance.json` descreve a entrada do build. `meta.provenance`
repete o objeto para quem só baixa o `meta.json`. Um arquivo sem o outro, ou com
campos `unknown`, não é prova de nada.

## Campos

| Campo | O que prova | O que não prova |
| --- | --- | --- |
| `schema_version` | versão do contrato JSON; hoje `1` | que o produtor é confiável |
| `commit` | `git rev-parse HEAD` no início da coleta | que o APK saiu desse commit; `unknown` = sem repositório legível |
| `dirty` | `git status --porcelain` não estava vazio | quais arquivos mudaram nem o conteúdo deles |
| `status_sha256` | hash da saída literal do `status`, já sem o contador de build | conteúdo de arquivos não rastreados (só nomes/estado) |
| `generated_sha256` | hash das linhas escondidas do `status` (contador de campanha) | que o contador é o único arquivo gerado no futuro |
| `diff_sha256` | hash de `git diff --binary HEAD` (só rastreados, sem o contador) | arquivos novos não rastreados; o diff em si não vai no JSON |
| `protect_policy_sha256` | versão exata do `ProtectAntiLeak/protect_policy.py` | que o script rodou sem erros ou foi o único protetor |
| `go_version` | runtime Go do servidor | versão do JDK, Android SDK ou Gradle |
| `built_at` | instante UTC (RFC3339) da coleta | hora do início do Gradle |
| `version_code` | `versionCode` solicitado ao Gradle | que o APK final o contém (a checagem é separada) |
| `loader_sha256` / `main_sha256` | hash do artefato já protegido e assinado | que o arquivo baixado é idêntico (compare você mesmo) |
| `loader_manifest_sha256` / `main_manifest_sha256` | hash de `AndroidManifest.xml` extraído do APK | assinatura ou identidade do pacote |
| `cert_sha256` | fingerprint SHA-256 do certificado da campanha | que o APK foi assinado com ele (use `apksigner verify`) |

Hashers de APK e manifesto usam o arquivo final em `builds/<id>/`. O manifesto é
lido com `unzip -p` (diretamente da central directory), sem extração.

Qualquer fonte ilegível vira `unknown` e **não aborta o build**. `commit` e os
hashes git também viram `unknown` quando o diretório não é repositório.

O caminho `server/keys/*/campaign.json` é reescrito pelo próprio builder
(contador de versão/build). Para não marcar toda árvore limpa como suja, as
linhas dele saem do `status`/`diff` e vão para `generated_sha256`. Excluir um
arquivo gerado novo dessa lista exige mudar `provenanceGeneratedPathspec`.

## Política de árvore suja

Build local com `dirty=true` é permitido e útil para testar. Antes de entregar
o APK a terceiros, o build deve ter `dirty=false` e `commit` diferente de
`unknown`: só assim o hash do diff é o do hash vazio e a reprodução pelo commit
faz sentido.

Se o build sujo for inevitável, guarde junto o `git diff --binary HEAD` aplicado
sobre o commit; o `diff_sha256` permite conferir que o patch usado é o mesmo.
Arquivos não rastreados precisam ser copiados à parte — eles não entram no diff.

## Como baixar

Autenticado, pelo mesmo caminho dos APKs:

```bash
curl -fsS -b cookies.txt \
  https://<servidor>/download/<build-id>/provenance.json -o provenance.json
curl -fsS -b cookies.txt \
  https://<servidor>/download/<build-id>/meta.json -o meta.json
curl -fsS -b cookies.txt \
  https://<servidor>/download/<build-id>/main.apk -o main.apk
```

O `provenance.json` do último build também fica em `server/public/provenance.json`,
ao lado de `public/main.apk` e `public/loader.apk`.

## Verificação

1. Confira que `meta.provenance` e `provenance.json` são iguais e que
   `meta.sha256 == provenance.main_sha256`.
2. `sha256sum main.apk` deve bater com `main_sha256`; `sha256sum loader.apk`
   deve bater com `loader_sha256`.
3. O hash do manifesto usa a central directory, não `unzip` (nomes longos da
   proteção quebram o binário). Use
   `python3 -c 'import hashlib,zipfile,sys; print(hashlib.sha256(zipfile.ZipFile(sys.argv[1]).read("AndroidManifest.xml")).hexdigest())' main.apk`
   e compare com `main_manifest_sha256`; repita para o loader.
4. `apksigner verify --min-sdk-version 26 --print-certs main.apk` deve passar e
   o fingerprint SHA-256 do certificado deve bater com `cert_sha256` e com o
   certificado esperado da campanha.
5. Com o repositório no `commit` indicado, os artefatos gerados pelo build
   (`server/keys/` e `app/src/app/google-services.json`) ficam fora dos hashes.
   `git status --porcelain | grep -vE 'server/keys/|app/src/app/google-services.json' | sha256sum`
   deve bater com `status_sha256` (vazio quando `dirty=false`) e
   `git diff --binary HEAD -- . ':(exclude)server/keys/*/campaign.json' ':(exclude)server/keys/*/release.jks' ':(exclude)app/src/app/google-services.json' | sha256sum`
   com `diff_sha256`.
6. `sha256sum ProtectAntiLeak/protect_policy.py` deve bater com
   `protect_policy_sha256`.

Passos 5 e 6 só são conclusivos quando o repositório e a política são os
originais; um hash confere integridade, não autoria. A assinatura do APK é
verificada separadamente pelo build e pelo passo 4 — o `provenance.json` não é
assinado.
