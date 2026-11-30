# Arquivo SMS cifrado em repouso

O arquivo `data/sms_<uid>.json` guarda SMS capturados e era JSON puro em modo
0600. Uma cópia do diretório `data/` — backup, snapshot de VM, disco removido —
entregava todo o conteúdo em texto claro. Agora cada arquivo é cifrado com
AES-256-GCM antes de tocar o disco.

## Modelo de ameaça

Protege contra leitura casual ou cópia do disco/backup sem o processo do
servidor. Não protege contra:

- processo comprometido ou usuário do SO com acesso ao `data/` (a chave fica ao
  lado dos arquivos);
- memória do processo, onde o texto claro existe durante `load`/`save`;
- painel ou transporte: o painel recebe SMS em claro e depende de TLS no proxy;
- backup que inclua `data/sms.key` junto com os arquivos (aí a cifra não ajuda).

É cifra em repouso, não gestão de segredos.

## Chave e formato

- Chave aleatória de 32 bytes em `data/sms.key`, criada na primeira gravação com
  `O_CREATE|O_EXCL|O_WRONLY` e modo 0600. Criação e leitura são serializadas por
  mutex: arquivos concorrentes usam a mesma chave.
- Envelope JSON versionado: `{"v":1,"n":"<nonce b64>","ct":"<ciphertext b64>"}`.
  O AAD é o `uid`, então copiar o ciphertext para outro arquivo de dispositivo
  falha a autenticação.
- Gravação sempre cifrada, em `.tmp` 0600 seguido de `rename`.
- A variável de pacote `smsKeyPath` permite redirecionar a chave em testes.

## Migração

`load` aceita os dois formatos: começa com `{` → decifra (falha devolve arquivo
vazio, sem panic); começa com `[` → JSON legado em claro. O primeiro `Append`
ou `Seed` regrava o arquivo inteiro cifrado. Não há migração em massa: arquivos
sem novo evento continuam em claro até o próximo SMS. Para forçar a migração de
todos, basta um `Append` em cada dispositivo ou um script que leia e regrave via
API.

## Limitações

- **Rotação não implementada.** Trocar a chave torna todos os arquivos
  existentes ilegíveis. Para rotacionar: pare o servidor, mova
  `data/sms_*.json` para fora, remova `data/sms.key` e suba de novo.
- **Perda da chave = arquivos ilegíveis.** Não existe recuperação criptográfica;
  o envelope não carrega a chave.
- Excluir um dispositivo (`DeleteDevice`) apaga só o arquivo dele; a chave é
  global e permanece.

## Recuperação após perda da chave

Para recomeçar sem os arquivos antigos:

```bash
systemctl stop bytrat        # ou o supervisor usado
mkdir -p data/sms_orfaos
mv data/sms_*.json data/sms_orfaos/
rm -f data/sms.key
systemctl start bytrat
```

A próxima gravação cria uma chave nova. Os arquivos órfãos só voltam a abrir se
a chave antiga for recuperada de backup e restaurada em `data/sms.key` (0600)
com o servidor parado; sem isso, mantenha-os apenas como registro histórico.

Faça backup de `data/sms.key` junto com os arquivos, com o mesmo cuidado de
permissão (0600, dono do processo).
