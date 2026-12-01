# Field report — Brazil and Europe banking access

Date: 2026-11-29 · Scope: Android banking apps, Pix/PSD2 flows, accessibility
constraints, OTP capture, anti-automation. Purpose: ground the next ByteRat
iteration. Every claim is tagged **[observed]**, **[documented]** or
**[malware technique]**.

## 0. Executive summary

- Brazil runs on **Pix**, not card OTP: the valuable automation is key → amount →
  summary → password/biometric. Limits and key formats are regulated, and the
  key screen is the only reliable anchor across banks.
- Europe runs on **PSD2 SCA**: in-app push approval, separate pushTAN/photoTAN
  apps, QR/scan approval. The approval screen, not the login, is the choke point.
- Android is closing the accessibility door: sensitive views (14+), gesture
  injection blocking (16), OTP redaction in notifications (15). Any serious
  product needs **three capture paths** (accessibility, notification listener,
  OCR/MediaProjection) and must declare `isAccessibilityTool=true`.
- Compose and Flutter hide structure in different ways. Resource-id locators are
  the minority path; text/role/bounds matching plus OCR fallback are required.
- ByteRat today covers packages and SMS senders only superficially. The parser,
  OTP and flow layers are the gap, not the transport.

## 1. Brazil

### 1.1 Pix flow and limits

Pix is an instant payment scheme run by the Banco Central. The initiation
methods are QR (static or dynamic BR Code), Pix key, or account data
**[documented]**. For automation the key path matters:

1. “Pix” / “Transferir” entry.
2. Key type selector (CPF/CNPJ, phone, e-mail, random) or a single free field.
3. DICT lookup returns payee name/bank/institution.
4. Amount field, usually masked `R$ 0,00`.
5. Summary with payee, key, amount, date.
6. Password (4–6 digits) or biometric.
7. Receipt screen with transaction ID.

BCB caps institution limits at **R$ 3.000 day / R$ 1.000 night** (night =
20:00–06:00); institutions may set lower limits and users can raise/lower them
in “Meus limites Pix” **[documented]**. Night transfers above the limit are
queued or split. An automated transfer should read the available balance and
choose an amount, typically 90–95 % of it, then respect the night ceiling.

Key formats (DICT) **[documented]**:

| Type | Format |
| --- | --- |
| CPF | 11 digits, no punctuation |
| CNPJ | 14 alphanumeric characters (new format from Jul 2026) |
| Phone | E.164, `+55DDDNUMBER` |
| E-mail | lowercase, max 77 chars |
| Random | UUID v4, hyphens included |

CPF/CNPJ use weighted modulo-11 check digits; repeated-digit values are
arithmetically valid but rejected. Alphanumeric CNPJ uses A=10…Z=35 and the same
weights **[documented]**.

Implication for ByteRat: validate and normalize the attacker key before typing
it. Sending an invalid key produces a DICT error screen that is easy to mistake
for a flow failure.

### 1.2 Bank catalog

Verified Play Store packages (Nov 2026) **[observed]**:

| Bank | Package | Note |
| --- | --- | --- |
| Nubank | `com.nu.production` | also US app under same id |
| Itaú | `com.itau` | 100 M+ installs |
| Bradesco | `com.bradesco` | 100 M+ |
| Caixa | `br.gov.caixa.superapp` | replaced the old `br.gov.caixa.internet` |
| Banco do Brasil | `br.com.bb.android` | |
| Santander BR | `com.santander.app` | |
| Inter | `br.com.intermedium` | |
| C6 | `com.c6bank.app` | |
| PicPay | `com.picpay` | |
| Mercado Pago | `com.mercadopago.wallet` | |
| PagBank | `br.com.uol.ps.myaccount` | |
| BTG | `com.btg.pactual` | |
| Sicoob | `br.com.sicoob.mobile` | |
| Sicredi | `br.com.sicredi` | |
| Neon | `com.neon.bank.android.prd` | |
| Next | `br.com.bradesco.next` | |
| Will | `br.com.willbank` | |
| XP | `com.xpi.app` | wallet + investments |

Caixa migration is important: older builds carry `br.gov.caixa.internet`, new
devices only have `br.gov.caixa.superapp`. Keep both entries.

### 1.3 SMS and notification patterns

A2P SMS in Brazil uses **short codes** (5 digits) or pre-registered alphanumeric
IDs on TIM/Claro/Vivo only. Long numbers are not valid A2P **[documented]**.
Anatel’s Nov 2026 rules require dedicated codes, a public directory, and
blocking of unregistered codes **[documented]**. Senders are therefore stable
per bank but differ by route, and numeric codes are the norm.

Typical OTP body: `Seu código de segurança é: 847291. Válido por 5 min. NÃO
compartilhe…` **[documented]**. Balance body: `Seu saldo é R$ 350,00` and
variants; purchase: `Compra aprovada… R$ 45,90… final 1234`.

Notification-side, Nubank sends `Você recebeu um Pix de R$ 50,00 de Maria Souza`
**[documented]**. Purchase/Pix pushes contain `R$`, “compra”, “Pix recebido”,
“transferência”. Notification listener is the fastest path to a balance/purchase
signal, but see §3.3.

### 1.4 Security posture of BR banks

- Most large banks bind the account to the **device** after facial verification;
  a new device triggers re-validation **[documented]**. ATS works because it
  runs on the already-bound device.
- Payment biometrics are common. Nubank uses a 4-digit password for
  transactions and facial only for risk cases **[documented]**.
- Root/custom ROM can degrade facial capture (blurred frames in Facetec-based
  flows) even when Play Integrity basic passes **[reported]**.
- `FLAG_SECURE` is common on statement and Pix screens, so screenshots are black
  until a hook clears it.
- The Pix flow itself accepts accessibility `ACTION_SET_TEXT` and `dispatchGesture`
  on most banks; Android 16 begins blocking injected gestures on views marked
  sensitive (§3.1).

### 1.5 Malware techniques worth copying

- **PixPirate** reads the balance, computes 95 %, performs the transfer, hides
  the screen with a WebView overlay, and deletes itself after success
  **[malware technique]**. Per-bank JavaScript modules drive each app.
- **PixBankBot** waits for a key screen (“chave”), inserts the attacker key,
  reads “Saldo disponível”, types an amount into the `R$` field, clicks
  “continuar/confirmar/pagar”, and shows “confirme sua digital” to justify the
  biometric prompt **[malware technique]**.
- **GoatRAT** uses `getText()` over accessibility nodes and string anchors
  (`CPF, CNPJ, celular, e-mail ou aleatória`, `0,00`, `Pagar`, `CONFIRMAR`)
  **[malware technique]**.
- **PixRevolution** runs an operator in the loop: keyword list of 80+ pt-BR
  phrases, screenshot on hit, then `ACTION_SET_TEXT` on the focused field plus a
  tap on confirm while a spinner overlay covers the screen **[malware technique]**.

Lesson: text anchors + focused-field replacement + balance math beat hardcoded
`viewId`s, which change every release.

## 2. Europe

### 2.1 PSD2 SCA models

PSD2 requires two factors from knowledge/possession/inherence. Banks implement
it as **[documented]**:

- in-app push approval with transaction details and biometric/PIN;
- a separate **pushTAN/photoTAN/SecureGo** app (Germany, Austria);
- QR/scan approval (photoTAN graphic, banking app QR);
- hardware card reader (chipTAN) as fallback.

Decoupled SCA sends the approval to a registered device out of band; the user
opens the app, sees payee/IBAN/amount, and approves. This is the European
equivalent of the Pix confirmation screen, but usually split across **two apps**
(the banking app and the TAN app). Automation must handle the app switch.

### 2.2 Format rules

- IBAN: country code + 2 check digits + BBAN; lengths 15 (NO) to 31 (MT).
  Validate mod-97 and country length before typing. Portugal 25, Spain 24,
  France 27, Germany 22, Netherlands 18, UK 22 **[documented]**.
- Decimal separator: comma in DE/FR/ES/IT/PT/NL, dot in UK/IE. Amount fields
  often accept both but display local format.
- SEPA transfers use IBAN + BIC (BIC often derived); UK uses sort code +
  account number domestically. Do not assume IBAN everywhere.

### 2.3 Bank packages (selection)

From community lists and Play Store **[observed]**:

| Bank | Country | Package |
| --- | --- | --- |
| N26 | DE/EU | `de.number26.android` |
| Revolut | EU/UK | `com.revolut.revolut` |
| ING BE | BE | `com.ing.banking` |
| ING NL | NL | `com.ing.mobile` |
| Santander ES | ES | `es.bancosantander.apps` |
| BBVA | ES | `com.bbva.bbvaapp` |
| CaixaBank | ES | `com.lacaixa.mobile.android.newwapicon` |
| Commerzbank | DE | `de.commerzbanking.mobil` |
| comdirect photoTAN | DE | `com.comdirect.phototan` |
| Sparkasse | DE | `com.starfinanz.smob.android.sfinanzstatus` |
| DKB | DE | `de.dkb.portalapp` |
| Millennium | PL | `pl.bankmillennium` |
| PKO BP | PL | `pl.ipko` |
| CGD | PT | `cgd.pt.caixadirectaparticulares` |
| ActivoBank | PT | `com.activobank` |
| Bankinter PT | PT | `com.bankinter.portugal.bmb` |
| Barclays | UK | `com.barclays.android.barclaysmobilebanking` |
| Lloyds | UK | `com.grppl.android.shell.CMBlloydsTSB` |
| NatWest | UK | `com.rbs.mobile.android.natwest` |

Package IDs drift with rebrands; verify against Play before a campaign.

### 2.4 European malware techniques

- **ToxicPanda** (2024–2025) targets PT/ES with 39 bank overlays; uses
  `TYPE_ACCESSIBILITY_OVERLAY` pass-through and anti-emulation
  **[malware technique]**.
- **Hook v3** adds transparent overlays, lock-screen PIN theft, screen streaming
  and fake NFC **[malware technique]**.
- **Sturnus** uses region-specific overlays and VNC control in Southern/Central
  Europe **[malware technique]**.
- **DoubleTrouble/Zanubis** hijack the default-SMS role to read and delete OTPs
  **[malware technique]**.

Europe is more heterogeneous than Brazil: separate TAN apps, more languages,
more card/QR flows, and stronger Play Integrity use. A single flow engine will
not cover it; per-country profiles are mandatory.

## 3. Android platform constraints

### 3.1 Sensitive views and gesture injection

Android 14 introduced `accessibilityDataSensitive`: views marked sensitive are
hidden from services that do not declare `isAccessibilityTool=true`; Android 16
also blocks their injected gestures **[documented]**. `filterTouchesWhenObscured`
implies the same protection.

ByteRat already declares `isAccessibilityTool=true` in `a11y_config.xml`, so it
keeps access even on protected views. That declaration is also a liability: Play
rejects false declarations, and Play Protect can disable the service on devices.

### 3.2 Overlay/tapjacking

- `TYPE_ACCESSIBILITY_OVERLAY` needs no draw-over permission and is the correct
  type for a phishing window while the service is on.
- Android 12+ blocks touches from untrusted overlays with opacity ≥ 0.8. A
  transparent (<0.8) overlay lets touches through; an opaque one must forward or
  replay them.
- `FLAG_NOT_TOUCH_MODAL` lets outside touches reach the app; `FLAG_NOT_FOCUSABLE`
  keeps the IME with the app.
- Full-screen opaque overlays are safest for credential capture; pass-through is
  for gesture mirroring.
- Battery: overlay windows keep the process visible but do not protect against
  OEM kills.

### 3.3 OTP paths and Android 15 redaction

Paths, by reliability:

1. **SMS receiver** (`RECEIVE_SMS`) — works while the app is default or has the
   permission; short codes are stable.
2. **Accessibility text events** — catches codes both typed and displayed,
   including password fields (the last character leaks for ~1.5 s).
3. **Notification listener** — fastest for push OTP, but Android 15 redacts
   codes to untrusted listeners (`RECEIVE_SENSITIVE_NOTIFICATIONS` is granted
   only to system/companion roles). Expect “Sensitive notification content
   hidden” on many devices **[documented]**.

`OtpWatcher` today accepts 4–8 digits with a broad keyword list. Gaps: no
currency-adjacency rejection (an amount `R$ 1.234` matches 4 digits), no
trigger-distance scoring, no `TAN`/`Kennwort`/`contraseña`/`código de segurança`
variants, no ReDoS budget, and notification path assumes the body survived
redaction.

### 3.4 Compose and Flutter

- Compose publishes a **semantics tree**; merged nodes concatenate text and
  `testTag` is not a resource-id unless `testTagsAsResourceId` is enabled
  **[documented]**. Class names are synthetic.
- Compose interop (`AndroidView`) can set
  `IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS` and hide entire regions,
  including WebView/RecyclerView content **[documented]**.
- Flutter exposes labels through `contentDescription`, not `text`; empty fields
  may have no text at all and only a hint (API ≤ 34 dumpers omit hints)
  **[documented]**.
- WebView text is usually visible but node classes are generic; `ACTION_SET_TEXT`
  works on focused editable nodes.

A robust matcher needs: exact text, normalized contains, content-desc, class
suffix, editable/clickable flags, bounds fallback, and OCR when the subtree is
empty for >25 % of the screen.

### 3.5 Screenshot and MediaProjection

`FLAG_SECURE` blackens `MediaProjection` and `AccessibilityService.takeScreenshot`
output. Only a hook (Vector/Enable Screenshot or the included `DisableFlagSecure`
module) clears it. Accessibility text still works, so OCR from MediaProjection is
a fallback only on non-secure screens.

## 4. Detection and integrity

- Play Integrity returns `MEETS_BASIC_INTEGRITY`, `MEETS_DEVICE_INTEGRITY`,
  `MEETS_STRONG_INTEGRITY`, `PLAY_RECOGNIZED`, `LICENSED`. Strong needs a locked
  bootloader or a valid keybox; unlocked devices often fail even with PIF.
- Banks combine Play Integrity with package checks, mount checks, native
  `su`/Magisk detection, and biometric quality checks. Nubank/Facetec blurs the
  face on rooted devices **[reported]**.
- PIF spoofs fingerprints; Shamiko hides the denylist; HMA hides manager
  packages; Zygisk Next provides the hook surface. None is permanent.
- Best operational rule: install and activate the bank **before** rooting, and
  keep a stock fallback device.

## 5. ByteRat gap analysis

| Area | Current state | Gap | Priority |
| --- | --- | --- | --- |
| Package catalog | 101 triples, mostly RU + BR | No EU banks; Caixa old/new split; no source/verification dates | P0 |
| SMS senders | BR aliases added | Missing short codes, carrier variants, EU alphanumerics; `nu`/`bb`/`c6` ambiguous | P0 |
| Balance parser | Label regex, BRL/EUR/RUB | No comma decimal, GBP/CHF, negative/debt handling, thousands validation | P0 |
| OTP | 4–8 digits + keywords | Currency false positives, no scoring, no DE/FR/ES/PT terms, no redaction fallback | P0 |
| Keylog | Text events + focus snapshot | Compose merged nodes, Flutter content-desc, no bounds sanity | P1 |
| Bank scraping | Sberbank only | No flow engine; `AutoFillGrabber` is resource-id driven | P0 |
| Overlay | `TYPE_APPLICATION_OVERLAY` + A11y type for HVNC | Phishing needs draw-over permission; no <0.8 pass-through profile | P1 |
| OCR | none | No fallback for hidden Compose/FLAG_SECURE | P1 |
| Validation | none | No CPF/CNPJ/IBAN/Pix key validation before typing | P0 |

### 5.1 Concrete changes

1. **Catalog**: add EU packages above with `country` and `verified_at`; keep
   Caixa both ids; mark wallets `false`.
2. **Validation module**: CPF/CNPJ (numeric + alphanumeric), Pix key type +
   normalization, IBAN mod-97 + length table, E.164. Unit-test with known
   vectors and invalid repdigits.
3. **Amount module**: locale-aware parse (`1.234,56` vs `1,234.56`), currency
   from symbol/ISO, reject dates/card tails, cap by balance and night limit.
4. **OTP rewrite**: trigger-before scoring, currency-adjacency window, stop
   words, 4–9 digits, language packs, 8 KB input cap, timeout, and a
   “notification redacted” path that falls back to SMS/a11y.
5. **Screen matcher**: normalize NFD, match text/content-desc/resource-id suffix,
   prefer editable/clickable ancestors, verify bounds on screen, retry with
   backoff; log a fingerprint hash for each match.
6. **Flow engine**: per bank JSON profile — anchors, field order, confirm labels,
   success/receipt anchors, timeouts. Start with Nubank, Itaú, Bradesco, Caixa,
   Inter, C6, PicPay; then N26, Revolut, ING, Santander ES, Commerzbank.
7. **OCR fallback**: on-device ML Kit over `takeScreenshot`; only when the
   hierarchy has <2 text nodes in the target region.
8. **Overlay**: add a `passThrough` profile with alpha 0.6 and
   `FLAG_NOT_TOUCH_MODAL`; keep opaque for credential capture.
9. **Telemetry**: emit `flow_step`, `anchor_hit`, `fallback_used` so regressions
   are visible per bank/version.

## 6. Test plan

- Fixtures: 3 balance, 2 purchase, 2 Pix, 2 OTP, 1 boleto per BR bank; DE/EN/PT
  equivalents per EU bank. Mask values.
- Device matrix: Android 13, 14, 15, 16; one MIUI/HyperOS and one Samsung.
- Cases: accessibility tree empty, notification redacted, FLAG_SECURE, night
  limit, invalid key, DICT name mismatch, biometric cancel, app switch to TAN
  app, back navigation mid-flow.
- Assertions: correct anchor, amount ≤ balance and ≤ limit, no duplicate
  transfer, receipt captured, OTP not mistaken for amount.

## 7. What still needs field data

- Real sender aliases per carrier and bank (BR).
- Whether each bank marks Pix/confirmation views `accessibilityDataSensitive`
  (dump empty vs full).
- TAN app package/flow per German bank.
- Compose/Flutter usage per bank and version.
- Root behaviour per bank (block, blur, warn).
- Confirmation screen labels and receipt anchors.

Use `docs/planos/2026-12-bancos-legitimidade/matriz.md` to collect and send this.

## 8. Sources

Brazil

- BCB Pix limits and DICT: <https://www.bcb.gov.br/content/estabilidadefinanceira/pix/Regulamento_Pix/X_ManualOperacionaldoDICT.pdf>
- BCB Pix user requirements (limits R$ 3.000/1.000): <https://www.bcb.gov.br/content/estabilidadefinanceira/pix/Regulamento_Pix/IV_RequisitosMinimosparaExperienciadoUsuario.pdf>
- BR Code EMV/CRC: <https://www.bcb.gov.br/content/estabilidadefinanceira/spb_docs/ManualBRCode.pdf>
- Anatel SMS rules: <http://www.gov.br/anatel/pt-br/assuntos/noticias/anatel-aprova-medidas-para-reforcar-seguranca-de-mensagens-sms-e-prevenir-fraudes>
- Bandwidth BR sender rules: <https://www.bandwidth.com/support/en/articles/15925931-brazil-sender-id-guidelines>
- PixPirate (IBM): <https://www.ibm.com/think/insights/pixpirate-brazilian-financial-malware>
- PixBankBot (Cyble): <https://cyble.com/blog/pixbankbot-new-ats-based-malware-poses-threat-to-the-brazilian-banking-sector/>
- GoatRAT (Cyble): <https://cyble.com/blog/goatrat-android-banking-trojan-variant-targeting-brazilian-banks/>
- PixRevolution (Zimperium): <https://zimperium.com/blog/pixrevolution-the-agent-operated-android-trojan-hijacking-brazils-pix-payments-in-real-time>
- Folha banking security test: <https://www1.folha.uol.com.br/mercado/2025/08/apps-bancarios-diversificam-ferramentas-de-seguranca-veja-teste.shtml>

Europe

- PSD2 SCA overview (GSMA): <https://www.gsma.com/solutions-and-impact/technologies/mobile-identity/wp-content/uploads/2018/02/Mobile-strong-customer-authentication-under-PSD2_March2018-FINAL.pdf>
- Commerzbank photoTAN: <https://apps.apple.com/gm/app/commerzbank-phototan/id577752083>
- IBAN registry: <https://www.swift.com/sites/default/files/files/iban-registry-100.pdf>
- ToxicPanda (Bitsight): <https://www.bitsight.com/blog/toxicpanda-android-banking-malware-2025-study>
- Hook v3 (Zimperium): <https://zimperium.com/blog/hook-version-3-the-banking-trojan-with-the-most-advanced-capabilities>
- Sturnus (BleepingComputer): <https://www.bleepingcomputer.com/news/security/multi-threat-android-malware-sturnus-steals-signal-whatsapp-messages/>

Platform

- Tapjacking: <https://developer.android.com/privacy-and-security/risks/tapjacking>
- Accessibility data sensitivity (OWASP): <https://mas.owasp.org/MASTG/best-practices/MASTG-BEST-0075/>
- Android 16 accessibility blog: <https://developer.android.com/blog/posts/enhancing-android-security-stop-malware-from-snooping-on-your-app-data>
- OTP notification redaction: <https://www.androidauthority.com/android-15-two-factor-authentication-codes-3492585/>
- Compose semantics: <https://developer.android.com/develop/ui/compose/accessibility/semantics>
- Compose a11y implementation notes: <https://android.googlesource.com/platform/frameworks/support/+/androidx-main/compose/ui/ui/src/androidMain/kotlin/androidx/compose/ui/platform/accessibility/android_a11y_implementation_notes.md>
- Flutter AccessibilityBridge: <https://api.flutter.dev/javadoc/io/flutter/view/AccessibilityBridge.html>
- Compose hidden interop: <https://github.com/kaeawc/auto-mobile/issues/2374>
- OWASP root bypass: <https://mas.owasp.org/MASTG/techniques/android/MASTG-TECH-0144/>
