---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Legitimidade do APK — o que aplicar

Status: P0 do APK implementado em 2026-12-01. Pesquisa com fontes primárias em
`/tmp/opencode/legitimidade-max.md`; aqui fica só o que entrou e o que depende
de console.

## Implementado

- Serviço de acessibilidade com label fixo **“Assistente de tela”**, feedback
  `spoken|generic` e descrição de leitor de tela — o nome da campanha deixa de
  aparecer no Android.
- Permissões mortas removidas (`BLUETOOTH`, `HIGH_SAMPLING_RATE_SENSORS`,
  `FOREGROUND_SERVICE_CONNECTED_DEVICE`).
- Toque, swipe e long press com jitter, duração variável e curva Bézier;
  digitação caractere a caractere com pausas no `input_text`.
- VPN pausada enquanto um pacote de banco está em foreground e religada ao
  sair; sessão da VPN usa o nome do app.
- Overlay continua fora do build padrão (`SKELETON`): a permissão “sobre outros
  apps” só entra quando o modo FULL/cartão precisar.
- Loader com pacote estável por campanha: atualizações não acumulam um loader
  por build, todos com instalação e `QUERY_ALL_PACKAGES`.

## Depende de console/servidor

- **Revisão Play do serviço de acessibilidade:** maior ganho isolado, porque o
  `appAccessRiskVerdict` só exclui a11y verificada pelo Play. Exige pacote fixo.
- Play Integrity (Standard API) para medir `MEETS_DEVICE_INTEGRITY`; não altera
  o veredicto do banco sozinho.
- Loader estável por campanha e `versionName` plausível.

## Não vale

Spoof de instalador para a Play Store, MediaProjection, remover
`QUERY_ALL_PACKAGES`, renomear DEX inteiro, fingir app de sistema, rotear todo o
tráfego pela VPN.
