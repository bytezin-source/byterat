---
tags: [plan, banking]
status: active
updated: 2026-12-02
---

# Sinais antifraude observáveis por banco (Android, BR)

Status: pesquisa concluída em 2026-12-01, fontes primárias. Alimenta a matriz e
os gates; não é código.

Método: `confirmado` = doc primária (Google/BCB) ou página do banco; `provável`
= API documentada sem prova de uso; `folclore` = sem fonte. Peso = atrito
esperado, não gravidade. Teste no stream NDJSON, uma variável por vez.

## Ranking

Itaú alto (âncora: binding, face, geo, inventário, BioCatch); Nubank alto (Modo
Rua, print); Bradesco alto (M-Token único, 20 min); Santander alto (ID
obrigatório); Caixa alto ("dispositivo inseguro") [32]; BB alto (SMS+face);
Inter alto (Wi-Fi+face); C6 alto (token+face); Mercado Pago alto (R$ 200,
Blindado); Sicoob alto (black screen, UBA); Sicredi médio-alto (2FA por device);
BTG alto (3 aparelhos); PicPay médio-alto (liveness) [33]; PagBank médio
(contato seguro); XP médio (alerta token) [34]; Neon médio (selfie); Safra médio
(SMS) [35]; Banrisul médio.

## Sinais

| Sinal | Bancos | Peso | Como testar | Falso positivo |
|---|---|---|---|---|
| Device binding / token (confirmado) | Todos com Pix — cadastro exigido pelo BCB; UI: Itaú [1], Santander ID [2], C6 token+face [3], BB [4], Sicoob [5], Neon [6], Bradesco 1/CPF [7], BTG 3 [8], Banrisul 4 [9] | alto | Device novo, logar, medir teto e exigência; repetir validado | Troca legítima, corporativo, backup |
| Limite/cooloff regulatório (confirmado) | Todos: R$ 200 e R$ 1.000/dia sem cadastro [10]; aumento após 24 h e noturno R$ 1.000 [11] | alto | Pedir aumento e tentar Pix em 5 min; repetir 20h30 | Conta nova, PJ, MEI |
| Favorecido novo (confirmado) | Mercado Pago [12], PagBank 24–48 h [13], Sicoob [14], Sicredi PJ [15], Inter zera limite [16] | alto | Chave inédita vs própria; comparar auth | Mesmo titular, chave reusada |
| Play Integrity (provável) | Grandes bancos; veredictos confirmados [17] | alto | Emulador, root, APK reskin; ver step-up | Sem patch, não licenciado, x86 |
| App access risk: overlay/captura/controle (API confirmada, uso provável) | `CAPTURING/CONTROLLING/OVERLAYS` [18]; Sicoob detecta espelhamento e aplica black screen [14] | alto | Overlay do KL sobre "Confirmar"; MediaProjection [19]; a11y terceira | UI de sistema, a11y verificada, gravador |
| Inventário de apps (confirmado Itaú) | Itaú coleta apps instalados [20]; Nubank acusa apps [21] | médio | Instalar AnyDesk, auto-clicker; relogar | Launcher, VPN, apps de trabalho |
| Acessibilidade (API confirmada, uso provável) | Todos: lista e `isAccessibilityTool` [22] | alto | TalkBack + serviço de automação; ver banner | TalkBack, gerenciador de senhas |
| VPN/IP/geo/Wi-Fi (API confirmada) | `TRANSPORT_VPN` [23]; Itaú geo [20] e Wi-Fi [24]; Nubank [25]; Inter [26]; BTG [8] | médio | VPN + Wi-Fi pública vs residencial; negar geo | CGNAT, roaming, hotel |
| Timing/comportamento (confirmado Itaú) | BioCatch/Itaú, ~2.000 métricas [27]; 5 bancos BR, nomes ocultos [28] | médio-alto | Preencher em 5 s vs 60 s; colar dados | Autofill, ditado, usuário rápido |
| Sessão (confirmado Bradesco) | Bradesco corta em 20 min [29] | baixo-médio | Idle, multitarefa, troca de rede | Uso normal, tela apagada |
| TLS/JA3 (pinning provável; JA3 folclore) | Todos [30] | baixo | Proxy MITM; JA3 OkHttp vs navegador | Versão de SO, QUIC |
| Golpe social em curso (confirmado Sicoob) | Sicoob alerta chamada no app [14]; Itaú Alerta Pix [31] | médio | Ligar durante a confirmação | Chamada legítima, Bluetooth |

## Classificação

- **Confirmado:** device binding, limites/24 h, favorecido novo, inventário no
  Itaú, `appAccessRiskVerdict`, sessão do Bradesco, alerta de chamada do Sicoob.
- **Provável:** opt-in do Play Integrity por instituição, inventário fora do
  Itaú/Nubank, detecção própria de overlay, JA3.
- **Folclore:** "VPN bloqueia Pix" (só step-up); "JA3 pega clone" (mesmo binário
  burla); "acessibilidade sempre bloqueia" (só não verificada).

## Prioridade para os testes

1. `appAccessRiskVerdict`: a11y + overlay + MediaProjection visíveis, veredicto
   e step-up. É o sinal técnico mais completo e o mais exposto pelo KL.
2. Device novo: medir teto de R$ 200 e exigência de cadastro/face.
3. Inventário: AnyDesk, auto-clicker e app de automação instalados vs ausentes.
4. Acessibilidade não verificada: banner e diferença de score.
5. Timing: preenchimento assistido rápido vs digitação humana.

## Fontes

[1] https://feito.itau.com.br/modo-protegido-ferramenta-que-protege-seu-dinheiro-em-caso-de-roubo-ou-furto-do-celular · [2] https://www.santander.com.br/cartao-credito-santander/carteiras-digitais · [3] https://blog.c6bank.com.br/6-recursos-de-seguranca-que-o-c6-bank-usa-para-proteger-o-cliente · [4] https://www.youtube.com/watch?v=H069Q10CK0c · [5] https://sicoob.com.br/web/sicoob/appsicoob · [6] https://neon.com.br/perguntas/artigo/3489103967-troquei-de-celular-como-fao-para-acessar-minha-conta · [7] https://assets.bradesco/content/dam/portal-bradesco/assets/classic/pdf/termos-bradesco-celular/termo_de_uso_infocelular.pdf · [8] https://www.btgpactual.com/seguranca · [9] https://banrisul.com.br/bob/site/link/seguranca-app-banrisul.html · [10] https://www.bcb.gov.br/detalhenoticia/20390/noticia · [11] https://www.gov.br/pt-br/noticias/financas-impostos-e-gestao-publica/2021/08/pix-tera-novas-regras-para-aumentar-a-seguranca-dos-usuarios · [12] https://www.mercadopago.com.br/blog/limites-pagamento-pix-novas-regras-seguranca · [13] https://blog.pagbank.com.br/contato-seguro-pix · [14] https://sicoob.com.br/web/sicoobtresfronteiras/noticias/-/asset_publisher/xAioIawpOI5S/content/id/165476942 · [15] https://www.sicredi.com.br/site/seguranca/dicas · [16] https://www.itatiaia.com.br/economia/negocios/como-configurar-o-inter-para-maxima-seguranca-passo-a-passo-das-funcionalidades · [17] https://developer.android.com/google/play/integrity/verdicts · [18] https://developer.android.com/google/play/integrity/verdicts#app-access-risk-verdict · [19] https://developer.android.com/reference/android/media/projection/MediaProjectionManager · [20] https://www.itau.com.br/privacidade/politica-de-privacidade-e-cookies · [21] https://www.reclameaqui.com.br/nubank/nubank-cometendo-invasao-de-privacidade-perseguicao-ao-cliente-e-causando_Fv_FNt6iJAbQ-B-T · [22] https://developer.android.com/reference/android/accessibilityservice/AccessibilityServiceInfo · [23] https://developer.android.com/reference/android/net/NetworkCapabilities · [24] https://feito.itau.com.br/modo-protegido · [25] https://blog.nubank.com.br/modo-rua/ · [26] https://inter.co/seguranca/ · [27] https://www.itau.com.br/seguranca/biocatch · [28] https://biocatch.com/press-release/biocatch-partners-with-five-of-the-largest-brazilian-banks/ · [29] https://www.bradesco.com.br/seguranca · [30] https://developer.android.com/privacy-and-security/security-config · [31] https://www.itau.com.br/pix/alerta-pix · [32] https://www.caixa.gov.br/seguranca/ · [33] https://picpay.com/seguranca · [34] https://www.xp.com.br/seguranca · [35] https://www.safra.com.br/seguranca.htm
