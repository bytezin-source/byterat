---
tags: [banking]
status: active
updated: 2026-12-02
---

# Brazilian bank coverage — status and pending work

Status: **partially implemented**. The catalog, SMS senders, accent-insensitive
matching and balance parser tests now exist; real fixtures and per-bank scrapers
are still missing.

## 1. Package catalog — done

File: `app/build.gradle.kts` (`pkgData`, `Triple(package, name, isBank)`).

- The main banks and wallets are listed (Nubank, Itaú, Bradesco, Caixa, Banco do
  Brasil, Santander, Inter, C6, PicPay, Mercado Pago, PagBank, BTG, Sicoob,
  Sicredi, Neon, Next, Will Bank, Original, Agibank, Pan, Digio, Sofisa, BV,
  Safra, BMG, Daycoval, Crefisa, Modal, BS2, Genial, Nomad, Wise, Revolut).
- Only banks are flagged `true`; wallets/utilities are `false`.
- `generateNativeData` rewrites `app/src/main/cpp/native_data_gen.c` (XOR blob
  `EP`) on build.

Keep the list current: banks rename packages, and regional banks matter.

## 2. SMS senders — done, needs real variants

File: `app/build.gradle.kts` (`senderData`) and
`app/src/app/java/com/bytrat/core/banks/BankDetector.kt` (`bankForSender`).

- Known alphabetic senders are mapped (`nubank`, `itau`, `bradesco`, `caixa`,
  `bb`, `santander`, `c6`, `picpay`, `mercadopago`, `pagbank`, `sicoob`,
  `sicredi`, `btg`, `xp`, `neon`, `agibank`, `bancopan`, `will`, `next`, `digio`,
  `sofisa`, `bv`, `safra`, `bmg`, `daycoval`, `crefisa`, `modal`, `bs2`,
  `genial`, `nomad`).
- `bankForSender` normalizes with NFD (accents removed), lowercase and trim, and
  strips a `+55` prefix, so `Banco Itaú`/`ITAU`/`Itaú` all match.
- The balance label must be present (`saldo`/`saldo disponível`), so “limite
  disponível” and “fatura” do not become balance.

### Pending: real fixtures

Collect and save in `docs/exemplos-sms-br.txt`, masking values:

- 1–3 balance SMS per bank, with the sender exactly as shown on the device
  (`Nubank`, `NU PAGAMENTOS`, shortcode etc.) and the message body.
- 1–2 non-balance messages per bank (approved purchase, invoice, limit, received
  Pix) to calibrate false positives.
- Bank priority order.

Variants differ by carrier and route; add every observed sender alias.

## 3. Balance parser — tested, calibration pending

File: `app/src/app/java/com/bytrat/core/banks/BalanceParser.kt`.
Regex: `app/build.gradle.kts` (`balanceRegex`).

- The regex captures `saldo|disponivel|balance|available|остаток|доступно|баланс`
  and values with thousands separators; the parser resolves `R$`, `€` and `₽`
  from the message.
- `BalanceParserTest` covers accents, accentless text, EUR/RUB and false
  positives.
- Pending: validate real messages (`Seu saldo é R$ 350,00`, negative balances,
  “saldo devedor”) and make sure credit limit is never captured as balance.

## 4. Account/card/transaction scraper — pending

Reference: `app/src/app/java/com/bytrat/core/parser/SberbankScraper.kt`.
Wiring: `App.kt` (`SberbankScraper.init`) and `UiAssistBridge.kt`.

- The current scraper only understands Sberbank screens.
- Add per-bank scrapers, or one generic scraper driven by `viewId` and pt-BR
  labels, capturing branch, account, card, expiry, CVV, holder, balance and
  history.
- Emit the existing `bank_scraped` event consumed by the server.
- Register the scraper in `UiAssistBridge` and `App`.

## 5. Phishing templates — pending

File: `server/panel/index.html` (`PHISH_INJECT_TEMPLATES` and
`PHISH_PUSH_PRESETS`).

- Create templates matching Brazilian bank identity (logo, colors, branch,
  account, password and card fields).
- Adjust push presets (title, text, package) per bank.
- Overlay and push are already generic and work with any package.

## 6. Tests

- Install the APK on a device with real bank SMS and check `banks`, `balances`
  and `bank_scraped` in the panel.
- Confirm no Russian bank stopped being detected.
- Check template layout on small and large screens.
