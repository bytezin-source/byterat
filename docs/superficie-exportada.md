# Superfície exportada

Status: ativo — inventário e justificativa de todo componente `exported="true"`.
Última revisão: 2026-11-30. São 17 componentes (15 no payload, 2 no loader).

Escopo: `app/src/app/AndroidManifest.xml` (payload) e
`app/src/loader/AndroidManifest.xml` (loader). O par `exported` + guarda é o
contrato; qualquer componente novo com `exported="true"` precisa entrar nesta
tabela antes do merge.

## Regra

- O padrão é `exported="false"`. Só abre para fora quando o launcher, o sistema
  ou o framework de contas/JobScheduler exigem.
- Receivers de broadcast de sistema continuam exportados para receber os
  broadcasts protegidos, mas isso também os torna endereçáveis por intent
  explícito de qualquer app. Onde existe permissão de sistema, ela é a guarda.
- Activity exportada não recebe dado estruturado: só booleanos e strings
  sanitizadas em `IntentGuards.kt` (`cleanPkg`, `cleanUrl`).
- `PhishActivity` e `WebViewActivity` são `exported="false"` hoje, mas
  sanitizam os extras mesmo assim (`phish_pkg`, `extra_url`) para sobreviver a
  uma futura abertura ou a um `PendingIntent`.

## Payload (`app/src/app/AndroidManifest.xml`)

| Componente | Tipo | Por que precisa ficar exportado | Quem chama | Guarda | Pior caso |
| --- | --- | --- | --- | --- | --- |
| `.MainActivity` | activity | Filtro `MAIN/LAUNCHER` e alvo de `ACTION_SEND`/`SENDTO` com esquema `sms` (compartilhar para o app) | Launcher e folha de compartilhamento do sistema; qualquer app por intent explícito | Nenhuma. Extra `open_permissions` é booleano e só vale em instância nova | Abre o onboarding; no máximo adianta o fluxo de permissões |
| `.sms.SmsReceiver` | receiver | Recebe `SMS_DELIVER` no lugar do app de SMS padrão | Framework de telefonia | `android.permission.BROADCAST_SMS` (assinatura, só sistema) | Entrega SMS/OTP forjado pelo sistema; app comum não alcança |
| `.sms.MmsReceiver` | receiver | Recebe `WAP_PUSH_DELIVER` de MMS | Framework de telefonia | `android.permission.BROADCAST_WAP_PUSH` (assinatura, só sistema) | Idem MMS |
| `.sms.HeadlessSmsSendService` | service | Responder por mensagem (`RESPOND_VIA_MESSAGE`) sem UI | Sistema/telefonia | `android.permission.SEND_RESPOND_VIA_MESSAGE` (assinatura) | Envia SMS de resposta, sem estado privilegiado novo |
| `.bg.BootReceiver` | receiver | Eventos de boot, update, unlock, tela e pacote; inclui `PACKAGE_ADDED/REMOVED` | Sistema; qualquer app por intent explícito (ação custom cai no `else`) | Nenhuma | Cascata de restart: FGS, jobs, alarmes, VPN e WorkManager |
| `.bg.ResetServicesReceiver` | receiver | Eventos de energia, bateria, armazenamento, locale, SIM, bluetooth e headset | Sistema; qualquer app por intent explícito | Nenhuma | Mesma cascata de restart |
| `.bg.PhoneStateReceiver` | receiver | `PHONE_STATE_CHANGED` / `PHONE_STATE` como gatilho de recuperação | Sistema; qualquer app que tenha `READ_PHONE_STATE` | `android.permission.READ_PHONE_STATE` (permissão perigosa, concedível a apps comuns) | Cascata de restart por app com a permissão |
| `.bg.ReviveReceiver` | receiver | `SMS_RECEIVED` e `CONNECTIVITY_CHANGE` como último ponto de recuperação | Sistema; qualquer app por intent explícito | Nenhuma | Cascata de restart (no `CONNECTIVITY_CHANGE`, só se houver rede) |
| `.bg.MyJobService` | service | Job persistido do JobScheduler | Sistema | `android.permission.BIND_JOB_SERVICE` (assinatura) | Executa o job agendado; app comum não faz bind |
| `.bg.KeepAliveJobService` | service | Job persistido de 15 min para o keep-alive | Sistema | `android.permission.BIND_JOB_SERVICE` (assinatura) | Idem |
| `.bg.accounts.AuthenticatorService` | service | `AccountAuthenticator` do `AccountManager` | Framework de contas; qualquer app pode fazer bind explícito | Nenhuma (stub sem operação privilegiada) | Binder do autenticador é criado; aquece o processo |
| `.bg.accounts.SyncAdapterService` | service | `SyncAdapter` periódico do framework | Framework de sync; qualquer app pode fazer bind e pedir sync | Nenhuma | `onPerformSync` dispara a cascata de restart |
| `.A11ySetupActivity` | activity | É o `android:settingsActivity` do `a11y_config.xml`: o sistema precisa abri-la ao configurar o serviço | Configurações do sistema (acessibilidade); qualquer app por intent explícito | Nenhuma | Abre a tela de instruções e habilita o componente de acessibilidade; nenhuma permissão é concedida sozinha |
| `.perms.NotifyService` | service | `NotificationListenerService` | Sistema | `android.permission.BIND_NOTIFICATION_LISTENER_SERVICE` (assinatura) | Recebe o stream de notificações já autorizado |
| `.bg.UiAssistBridge` | service | `AccessibilityService` | Sistema | `android.permission.BIND_ACCESSIBILITY_SERVICE` (assinatura) | Controla a árvore de UI já autorizada |

## Loader (`app/src/loader/AndroidManifest.xml`)

| Componente | Tipo | Por que precisa ficar exportado | Quem chama | Guarda | Pior caso |
| --- | --- | --- | --- | --- | --- |
| `com.bytrat.core.MainActivity` | activity | Filtro `MAIN/LAUNCHER`; o app some do launcher se fechar | Launcher; qualquer app por intent explícito | Nenhuma. Nenhum extra é lido | Abre o instalador; pode abrir o payload já instalado |
| `com.bytrat.core.SyncReceiver` | receiver | Gatilho de verificação/upgrade do payload | Payload; qualquer artefato assinado com a mesma chave da campanha | `${applicationId}.permission.SYNC`, `protectionLevel="signature"` | Dispara a checagem de update (download/instalação só com APK assinado e hash conferido) |

## O que continua chamável por qualquer app

Estes componentes aceitam intent explícito sem permissão de sistema:

- `MainActivity` do payload e do loader: abrem UI com extras já sanitizados
  (booleano no payload, nenhum no loader).
- `BootReceiver`, `ResetServicesReceiver` e `ReviveReceiver`: qualquer app pode
  enviar uma ação custom e provocar a cascata de restart/FGS/jobs/alarmes.
  É o pior caso real da superfície: custo de bateria/processo, sem execução de
  código arbitrário.
- `AuthenticatorService` e `SyncAdapterService`: bind de serviço e, no adapter,
  um sync forçado — de novo a cascata de restart.
- `A11ySetupActivity`: abre a tela de ativação; útil para um atacante simular o
  fluxo, mas sem conceder acessibilidade sozinha.
- `PhoneStateReceiver`: idem receivers acima, para apps que já detêm
  `READ_PHONE_STATE`.

O resto (SMS/MMS, jobs, notificações, acessibilidade) fica atrás de permissões
de assinatura do sistema.

## Por que não fechar tudo com permissão de assinatura

- `MainActivity` (payload e loader): a permissão de assinatura da campanha não
  é detida pelo launcher do aparelho. Exigi-la na activity faz o ícone sumir ou
  falhar no toque. Fechar exige `signatureOrSystem` e ainda assim cobre mal
  launchers de fabricante; a mitigação correta é sanitizar os extras.
- `A11ySetupActivity`: é aberta por `Settings.ACTION_ACCESSIBILITY_SETTINGS`
  via `settingsActivity`; as Configurações do sistema não têm a assinatura da
  campanha, então uma permissão `signature` quebraria o retorno do fluxo de
  acessibilidade.
- `SyncReceiver` do loader já é `signature`: só o payload (mesma chave) o
  alcança.

## Manutenção

- Extra novo em activity exportada: string → `cleanPkg`/`cleanUrl`; qualquer
  outro tipo → validar e limitar antes do uso. Preferir booleano.
- Componente novo exportado entra na tabela com a guarda; se a guarda for
  “nenhuma”, o pior caso precisa estar escrito.
- Alterar `AndroidManifest.xml` só quando a guarda exigir; a sanitização de
  borda não muda o manifesto.
