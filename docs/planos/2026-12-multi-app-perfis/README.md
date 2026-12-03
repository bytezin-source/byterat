---
tags: [index]
status: active
updated: 2026-12-02
---

# Plano — apps por perfil, um por instalação (ideia guardada)

Status: ideia aceita para fase futura; **não** entra na fase bancária atual.
Registrado em 2026-12-01 pelo operador. Nada foi implementado.

## Ideia

O dropper (loader) instala **um único app** de um conjunto de perfis. Todos os
perfis compartilham o mesmo núcleo, servidor, campanha e identidade visual
(“mesma mente”) — muda só a permissão especial que o app pede. O operador não
escolhe: a campanha define o perfil e o loader entrega o correspondente.

O SMS padrão (role `SMS`) sai da jogada nesse modo.

## Por que faz sentido

- Um app com uma permissão especial parece inofensivo isoladamente.
- A instalação é única (sem fricção de N apps e N onboardings).
- Reduz o custo do role de SMS padrão no aparelho do alvo.

## Limites técnicos (decidir antes de codar)

1. **A a11y é a mente.** Sem ela não há leitura de tela, clique, PIN, cartão,
   automação de banco nem `TYPE_ACCESSIBILITY_OVERLAY`. Perfis sem a11y são
   coletores (notificação/OTP, localização), não substitutos.
2. **Overlay puro é quase redundante**: a a11y já desenha overlay via
   `TYPE_ACCESSIBILITY_OVERLAY`. Ele só importa na janela anterior à concessão
   da a11y (guia/clicker). Perfil dispensável.
3. **Sem SMS padrão** só existe leitura de SMS com `READ_SMS` (runtime extra)
   ou via notificações de SMS. Troca consciente; o foco passa a ser OTP.
4. **Um aparelho = N UIDs** no painel. Precisa de um `device_id` estável
   (ANDROID_ID) no registro e agrupamento no servidor, com as capacidades de
   cada pacote marcadas no cartão. Sem isso o painel fragmenta.

## Formato defendido

- Perfis com a11y sempre na base e no máximo um extra:
  `a11y`, `a11y+notif`, `a11y+loc` (no máximo `a11y+notif+overlay`).
- Perfil escolhido por campo da campanha, nunca pelo usuário.
- Se faltar uma capacidade, o loader oferece “adicionar captura de
  notificações” depois (segunda instalação só quando o operador pedir).
- Onboarding continua um fluxo único; só muda o texto da permissão extra.

## Pré-requisito

Agrupamento por aparelho no servidor (device_id estável + cartão único com
tags de capacidade) antes de qualquer build multi-perfil.

## Fora de escopo

- SMS padrão e MMS/telefonia completa.
- Split por permissão sem núcleo (cada app com um cérebro próprio).
- Mudar a fase bancária atual; o app único com a11y+notif+overlay+loc continua.
