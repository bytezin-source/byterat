---
tags: [campaigns]
status: active
updated: 2026-12-02
---

# Campaigns

A campaign is one distribution wave: audience, pretext, name, package and
signing key. The per-build icon/avatar is uploaded with the build, not stored on
the campaign. Each campaign owns its own **package + key** pair, created once
and reused across every rebuild.

The rule is simple: Android only accepts an update when the package **and** the
signature are the same. Therefore:

| Action | Package | Key | Result |
| --- | --- | --- | --- |
| Rebuild inside the campaign | fixed | fixed | Updates in place, no uninstall |
| New campaign | new | new | Installs side by side with the others |

Changing key or package mid-campaign makes the device reject the update with
`INSTALL_FAILED_UPDATE_INCOMPATIBLE`. The panel therefore blocks editing those
two fields after creation.

## Operator flow

1. Open **Compilação**.
2. Under **Campanha**, pick an existing one or click **+ Nova campanha**.
3. Give it an internal name (e.g. `posto-alpha`) and, optionally, the package.
   Left blank, the server generates something plausible
   (`com.<word>.<word><number>`).
4. Fill app name, icon, theme, language, permissions and build.

The card below the selector shows the package, the first 16 fingerprint
characters, the build count and the next `versionCode`. Check before building:

- **package** must match the pretext;
- **fingerprint** must equal the previous build when this is an update.

## Server guarantees

- Generates a 30-year RSA 4096 key at creation time.
- Stores the key in `server/keys/<id>/release.jks` and the metadata in the
  neighbouring `campaign.json`, outside `data/`.
- Allocates a monotonic `versionCode` per campaign (never repeats, never goes
  back) and persists it before the build starts.
- Signs both APKs with the campaign key, using v1 + v2 + v3.
- Verifies signature and certificate after signing; aborts when any scheme is
  missing or the certificate does not match.
- Records `campaign_id`, package and fingerprint in the build `meta.json`, plus
  the APK SHA-256 used by the loader.

## What the loader pins

The panel loader reads `meta.json` and refuses to install unless the package,
`versionCode`, payload SHA-256 and certificate SHA-256 all match; both hashes
are checked before the install session, and the downloaded file is deleted on
failure with a retry. The Telegram bot's generated stub has no `meta.json`: the
two SHA-256 values are baked into the DEX as constants and checked after the
download and again right before install. The bot requires `https://` unless
`--allow-http` is passed for a local panel. The panel loader uses the configured
`public_url` as-is: prefer `https://`, since over `http://` the hashes still
catch corruption but a MITM can serve a different valid pair.

## Backup

`server/keys/` is as critical as `data/`. Without the key, devices that already
have the app no longer accept updates — only a reinstall.

```bash
tar czf - config.json data panel keys | age -p > backup-$(date +%F).tgz.age
```

The archive mixes personal data and signing material, so encrypt it. Keep a copy
off the machine. The password sits in `campaign.json`; whoever has the `.jks`
and the password can sign valid updates.

## Android Developer Verification

Since September 2026 Android 16 in pilot markets (Brazil included) requires
sideloaded APKs to be signed by a key registered with Google, with an advanced
flow to install unverified apps. Registration happens in Play Console with the
certificate fingerprint.

The panel exposes the full SHA-256 through the API (`GET /api/campaigns`).
Export the `.pem`:

```bash
keytool -export -rfc -keystore server/keys/<id>/release.jks \
  -alias <key_alias> -storepass '<key_pass>' -file campaign.pem
```

Register the `.pem` on the account and validate on an Android 16 device before
distributing at scale.

## Limits

- A campaign does not define the C2: the URL still comes from **Configurações →
  URL BASE**.
- Deleting a campaign does not delete published builds; it only blocks future
  builds.
- A new campaign does **not** update the previous one, even with the same name
  and icon.

## Anti-desinstalação

O guarda de desinstalação é opcional por build (`anti_uninstall`, desligado por
padrão). Ele usa o serviço de acessibilidade para cancelar o diálogo de
desinstalação do sistema enquanto o app está ativo. Ligue no painel (aba
Compilação) para campanhas em field; deixe desligado durante testes para poder
remover o app sem passar pelo guarda.

## Resgate de conexão e DNS

`net_rescue` (opcional, desligado) usa a acessibilidade para reabrir Wi-Fi/dados
quando o aparelho fica 60 s sem uplink, no máximo a cada 10 min, e sai do modo
avião antes. O cliente de API também tem fallback DoH por IP literal (1.1.1.1 e
8.8.8.8) quando o DNS do sistema falha; o pin SPKI continua validando o servidor.
