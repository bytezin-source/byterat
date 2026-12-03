---
tags: [operations, data, canonical]
status: active
updated: 2026-12-03
---

# Data stores — persistence, keys and safe updates

Static audit of every persistent store the ByteRat server reads or writes. The
server was not started and nothing was decrypted. Paths are relative to
`server/` (the server's working directory). The old BytePass service was
removed in December 2026, so its `data/` is not part of this map.

Confidence rules used below:

- **Verified** — reader and writer were read, and the on-disk shape matched the
  code.
- **Code-only** — no live file exists yet; shape comes from the Go struct.
- **UNVERIFIED** — the format belongs to a dependency and was not proven here.

Never confuse "code-only" with "optional": every one of these paths is created
on first use and must be handled by updates and backups.

Store IDs (`Dxx`) are stable references for review and tests. Coverage is 37
registered stores (D01–D37); D14 expands to four per-device file kinds and D27b
is in-memory only. The requested `server/sms.key` is really
`server/data/sms.key` (D21); there is no `server/sms.key` on disk.

## 1. Register — identity, config and control

| ID | Path | Format | Writer | Reader | Identity | Scope | Secret/PII | Retention | Enc | Atomic | Risk |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| D01 | `data/users.json` | JSON array of `User` | `AuthStore.saveLocked` `auth.go:100-109` | `load` `auth.go:84-98`; login/`GetByToken` `auth.go:158-186,246-266` | `id` (8-byte hex), unique `login` | owner writes; owner/admin list | **S/PII** bcrypt hashes, logins, nicks | none; owner cannot be deleted `auth.go:353-355` | none | per-store `RWMutex`, `.tmp`+rename, no fsync | high on corruption |
| D02 | `data/devices.json` | JSON array of `Device` (capitalized Go keys, see schema) | `Hub.saveDevicesLocked`/`saveDevicesLoop` `hub.go:624-657` | `loadDevicesFromDisk` `hub.go:586-618` | `Uid` (client-supplied, sanitized) | owner/admin; worker only matching `WorkerNick`; `HiddenFrom` excludes user IDs `hub.go:2771-2803` | **PII-critical** phone, IP, accounts, FCM token, captures | roster cap 20 000 with eviction `hub.go:579-581,888-911`; device delete removes entry | none | async, single coalesced writer, `.tmp`+rename, no fsync | high |
| D03 | `data/invites.json` | JSON array of `Invite` | `InviteStore.saveLocked` `invites.go:65-74` | `load` `invites.go:50-63`; public info/accept `invites.go:364-478` | `code` (`brt-` + 64-bit random) | owner only; accept is public | **S** activation codes; creator user ID | deleted rows removed; expired rows retained | none | store mutex, `.tmp`+rename | medium |
| D04 | `data/teams.json` | JSON array of `Team` | `TeamStore.saveLocked` `teams.go:53-59` | `load` `teams.go:38-51`; membership reads `teams.go:68-103` | `id` (8-byte hex) | `can_team` owners, members | PII (member IDs, names) | no team delete; member removal only `teams.go:150-180` | none | store mutex, `.tmp`+rename | medium |
| D05 | `data/banned.json` | JSON array of UID strings | `Hub.saveBannedLocked` `hub.go:977-992` | `loadBanned` `hub.go:964-976`; hello check `hub.go:1627-1630` | device UID | global | internal | **unbounded**, no unban API | none | hub mutex, `.tmp`+rename | medium |
| D06 | `data/overlays.json` | JSON array of `OverlayMapping` | `OverlayStore.persistMappingsLocked` `overlays.go:130-134` | `load` `overlays.go:91-100`; `Find`/`EnabledFor` | mapping `id`; unique `uid`+`pkg` | owner/admin (`overlays_api.go:14-21`) | internal (bank targets) | unlimited; template delete only disables rows `overlays.go:227-251` | none | store mutex, `.tmp`+rename, 0644 | low |
| D07 | `data/overlay_templates/index.json` + `<id>.html` | JSON index array + raw HTML | `persistTemplatesLocked` / `writeFileAtomic` `overlays.go:111-128,161-196` | `load` `overlays.go:79-90`; `GetTemplate` `overlays.go:147-158` | template `id` (8-byte hex) | owner/admin | internal (fake login pages) | cap 300 templates, 12 MB each `overlays.go:31-32`; delete removes HTML `overlays.go:236-238` | none | `.tmp`+rename, 0644 | low |
| D22 | `keys/<campaign>/campaign.json` + `release.jks` | JSON `Campaign` + JKS keystore | `CampaignStore.saveLocked` `campaigns.go:314-325`; `generateCampaignKey` `campaigns.go:184-220` | `NewCampaignStore` scan `campaigns.go:65-83`; signing paths `campaigns.go:143-145` | campaign `id` (`camp_` + hex) | owner/admin create/delete; worker may create via route `routes_data.go:158-179` | **S-critical**: private key + plaintext `key_pass` `campaigns.go:29,208-210` | delete removes whole dir `campaigns.go:240-252`; `keys/` and campaign dir 0755 | keystore protected by `key_pass`; JSON/keystore mode 0600 (`campaigns.go:196-197`) | mutex, `.tmp`+rename; no backup copy | critical |
| D23 | `config.json` | JSON `Config` | `ConfigStore.saveLocked` `config.go:222-234`; API `routes_data.go:221-247` | `NewConfigStore` `config.go:62-91`; `Get` everywhere | singleton | owner owns all; admin gets a pinned subset `routes_data.go:226-236` | **S-critical/PII** bot token, AI/mirror/module keys, Redis creds, fallback number `config.go:14-55` | none | none | mutex, `.tmp`+rename+`chmod 0600`, no fsync | high on corruption |
| D24 | `config.json.bak` | older `Config` subset: `public_url`, `listen`, `telegram{bot_token,owner_id,chat_id,send_info,only_owner}` only | manual/older server; chmod at start, not written at runtime | **never read by code** | singleton | owner | **S** may contain an old Telegram bot token | static | none | none; chmod 0600 `main.go:131-135` | low |
| D25 | `notified.json` | JSON array of UID strings | `Hub.saveNotifiedLocked` `hub.go:946-961` | `loadNotified` `hub.go:933-945` | device UID | global | internal | unbounded; deleted devices stay | none | hub mutex, `.tmp`+rename, 0644 | low |
| D26 | `tg_config.json` | JSON `{api_id:number, api_hash:string}` | manual only; chmod at start `main.go:131-135` | `tgCheckConfig` `tg_steal.go:507-524`; `tg_steal.py` `load_config` | singleton | server-wide Telegram API app | **S** `api_hash` | static; no UI and no server write code | none | none; chmod 0600 | medium |
| D28 | `uploads/**` | binary blobs (`blob-<24hex>.<ext>`), `avatar-*` temp | `handleBlobUpload` `blobs.go:103-189`; avatar temp `routes_data.go:318` | public `/api/blob/{id}` `blobs.go:192-232`; builder reads avatar | random 12-byte hex / random temp | public blobs; avatar build-scoped | public content | blobs capped at 20, oldest pruned `blobs.go:16-18,80-96`; avatar removed after build `builder.go:710`; abandoned avatars not pruned | none | blobs direct create; avatar temp+delete | low |
| D29 | `public/**` (`main.apk`, `loader.apk`, `provenance.json`) | binary/JSON latest build | `copyFile` from builder `builder.go:677-686,1102-1127` | public routes `routes_transfer.go:58-82` | fixed names | public | **PII** worker nick in `meta.json` is only in builds; public files expose build identity | keeps only latest; not pruned | none | tmp+fsync+rename, 0644 | low |
| D30 | `.env` | dotenv `KEY=VALUE` | manual; chmod at start `main.go:131-135` | `loadDotEnv` `dotenv.go:10-41` | key names | deployment/owner | **S** `OWNER_PASSWORD` (used only on first owner) | static | none | none; chmod 0600 | medium |
| D31 | `service_account.json` or `*-firebase-adminsdk-*.json` | Google service-account JSON | manual | `FcmSender` credential lookup `fcm.go:33-57` | `client_email`/project | server-wide | **S** private key | static | none | none; perms UNVERIFIED | medium |
| D32 | `certs/**` | autocert cache (host key + certs) | `autocert.DirCache` `main.go:236` | TLS listener | host name | deployment | **S** TLS private key | managed by autocert | TLS key material | library-managed | medium |
| D33 | `panel/{index.html,style.css,login.html,login.css,invite.html}` overrides | text files | `handlePanelUpload` `panel.go:50-127` | static file serving; disk wins | fixed name | owner/admin | public UI | delete restores embedded file `panel.go:130-152` | none | unique temp+fsync+rename 0644 `panel.go:92-119` | low |

## 2. Register — device captures, wallets and sessions

Device-keyed rows in this section are reachable through `requireDeviceAccess`
(`routes.go:30-42`): owner/admin see all, a worker sees devices whose stored
`WorkerNick` equals its `Nick`, and `HiddenFrom` subtracts a user. Trafegadores
see no device data. The TW wallet reads are public; logs use the team policy.

| ID | Path | Format | Writer | Reader | Identity / AAD | Secret/PII | Retention | Enc | Atomic | Risk |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| D08 | `data/tw_wallets.json` | JSON `twDisk` map+wrapper, see schema | `Register/Credit/Withdraw/SetAddress/AddTx` `tw_store.go:97-216` | `GetBalance/ListWallets/TxHistory` `tw_store.go:136-243`; public reads `routes_misc.go:74-193` | map key `device_id` | **PII/financial** addresses, balances, tx history | wallets 20 000 evicted by oldest `updated_at`; txs 5000 `tw_store.go:37,116-133,211-214`; no device-delete cleanup | none | store mutex, `.tmp`+rename, 0600 | medium |
| D09 | `data/vbiver_logs.json` | JSON array of `VbiverLog` | `LogStore.Add` `logs.go:57-65` | `List` `logs.go:83-93`; handler `logs.go:95-126` | log `id`; actor `vbiver_id` | PII (actor/device nicks, actions) | 30 days and 5000 records `logs.go:67-81`; no device-delete cleanup | none | store mutex, `.tmp`+rename, 0600 | low |
| D10 | `data/sms_<uid>.json` | AES-GCM envelope `{"v","n","ct"}`; legacy plaintext array accepted | `SmsArchive.save` `smsarchive.go:249-271`; append from `hub.go:2598-2618` | `load` `smsarchive.go:198-234`; route `routes_data.go:65-75` | filename UID; **AAD = uid** `smsarchive.go:46-52,155` | **PII-critical** SMS text, sender, OTP | cap 2000 `smsarchive.go:19,280-282`; device delete | **AES-256-GCM**, random 96-bit nonce, key `data/sms.key` | per-uid mutex, `.tmp`+rename, no fsync; quarantine on unreadable `smsarchive.go:236-247` | medium |
| D11 | `data/cards_<uid>.json` | same envelope; legacy plaintext array accepted | `CardArchive.saveLocked` `cardarchive.go:187-209` | `loadLocked` `cardarchive.go:158-185`; route `routes_data.go:104-114` | filename UID; **AAD = `cards:<uid>`** `cardarchive.go:49` | **S-critical** PAN, CVV, expiry, holder | cap 50 newest `cardarchive.go:11,123-125`; device delete | **AES-256-GCM**, same key, distinct AAD | process mutex+cache, `.tmp`+rename; **no quarantine** | high |
| D12 | `data/leads_<uid>.json` | JSON array of `LeadRecord` **plaintext** | `LeadArchive.saveLocked` `leadarchive.go:67-78`; append `hub.go:2567-2578` | `loadLocked` `leadarchive.go:51-65`; route `routes_data.go:91-101` | filename UID | **PII-critical** arbitrary form fields | cap 500 `leadarchive.go:21,34-36`; device delete | none | process mutex+cache, `.tmp`+rename | high |
| D13 | `data/notif_<uid>.json` | JSON array of `NotifRecord` **plaintext** | `NotifArchive.save` `notifarchive.go:60-71`; append `hub.go:2024-2037` | `load` `notifarchive.go:48-58`; route `routes_data.go:78-88` | filename UID | **PII-critical** notification title/text, OTP | cap 500 `notifarchive.go:10-13,88-103`; device delete | none | per-uid mutex, `.tmp`+rename | high |
| D14 | `data/{keylog,pins,otps,banksc}_<uid>.json` | JSON array; encrypted envelope when key available, **silent plaintext fallback** | `GrabStore.writeGrabJSONEnc` `grabstore.go:107-126`; saves `grabstore.go:158-167,180-189,202-211,237-245` | `readGrabJSON` `grabstore.go:128-145`; routes `routes_data.go:119-140` (+bank events) | filename UID+kind; **AAD = `<kind>:<uid>`** `grabstore.go:89` | **S/PII-critical** keystrokes, PINs, OTPs, cards/balances | caps: keylog 1000, PIN 100, OTP 200, banksc 100 `grabstore.go:10-15`; device delete | AES-256-GCM with same key, fallback plaintext `grabstore.go:107-120` | per-key ordered async queue, `.tmp`+rename | high |
| D15 | `data/steal_<uid>.json` | JSON array of `StealSession` **plaintext** | `saveSession` `steal.go:654-675` | `LoadHistory` `steal.go:200-208` | UID; session `id` inside | **S-critical** Google password, auth cookies | 100 sessions `steal.go:668-670`; no device-delete cleanup | none | global `saveMu`, read-modify-write, `.tmp`+rename | high |
| D16 | `data/tg_steal_<uid>.json` | JSON array of `TgStealSession` **plaintext** | `save` `tg_steal.go:282-318` | `LoadHistory`/`OwnsSession` `tg_steal.go:202-232` | UID; session `id` inside | **S-critical** Telegram session string, phone, chats | 100 sessions `tg_steal.go:309-311`; no device-delete cleanup | none | global `saveMu`, read-modify-write, `.tmp`+rename | high |
| D17 | `data/tg_sessions/<id>.session` (+ `bc_upload_*`) | Pyrogram SQLite session; temp upload copy | Pyrogram `Client(session_path)` `tg_steal.py:54-57`; broadcast temp `routes_transfer.go:286-300` | `Session-file`, `get-code`, dump/broadcast `routes_transfer.go:215-283` | session ID = `TgStealSession.ID`; UID checked via `OwnsSession` | **S-critical** authorised Telegram login | **none**; no device-delete cleanup; temp removed after broadcast | none | library-managed SQLite; dir 0700 `tg_steal.go:551-552`; file mode **UNVERIFIED** | high |
| D19 | `data/diag/<uid>/<session>.ndjson`, rotated `.1..3`, pulled files | raw NDJSON append; binary files | `writeDiagLine`/`SaveChunk` `diagstore.go:128-144,239-285` | manual/ops; `DeleteDevice` | UID dir + sanitized session/file `diagstore.go:73-86` | **PII** events, route context, pulled files | 64 MB rotate x3 `diagstore.go:19-23,158-168`; files >7d pruned on first queue use `diagstore.go:104-117`; device delete `diagstore.go:296-298` | none | ordered goroutine + `O_APPEND`; full-file pull overwrite | medium |
| D20 | `data/diag/server-YYYYMMDD.jsonl` | NDJSON route log | `RouteLog.Append` `diagstore.go:313-350` | manual/ops | day | **PII** IP, login, role, redacted query `diagstore.go:367-378` | **none** | none | mutex, `O_APPEND` | medium |

## 3. Register — build, binary and Telegram-link stores

| ID | Path | Format | Writer | Reader | Identity | Scope | Secret/PII | Retention | Enc | Atomic | Risk |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| D18 | `data/modules/latest.dex` | DEX binary (`dex\n` magic) | upload `dex.go:61-73`; build `dex_build.go:131-145` | `loadDexBase64`; broadcast | singleton | owner/admin deploy | internal (compiled code/strings) | no delete route; last upload wins | none | mutex, `.tmp`+rename, 0644 | low |
| D21 | `data/sms.key` | 32 raw random bytes | `loadSmsKey` create/quarantine `smsarchive.go:79-133` | `readSmsKey` `smsarchive.go:135-144` | installation singleton | server-wide | **S-critical** archive key | permanent; bad size quarantined as `sms.key.corrupt-*` and regenerated | raw key, no header/version | `O_EXCL` temp + `fsync` + rename, 0600, key mutex | critical |
| D27 | `builds/<id>/{main.apk,loader.apk,meta.json,provenance.json}` | APKs + JSON | job build/write `builder.go:340-357,613-634`; mirror `routes_misc.go:289-375` | `/download/{id}/{file}` `routes_transfer.go:14-56` | job `id` = timestamp+4 hex `builder.go:231` | owner/admin, job worker (status); downloads public | **PII** worker nick/name in meta; provenance tree hashes | builds pruned to 50 oldest by name `builder.go:1228-1247`; mirror also prunes | none | `copyFile` tmp+fsync+rename for public copy; meta direct 0644; provenance 0600 | low |
| D27b | in-memory build jobs | `Job` struct + log ring | `Submit` `builder.go:218-236` | status `routes_data.go:412-440` | job ID | owner/admin or same worker | worker nick, webview URL | memory only; **lost on restart** | none | mutex | medium |
| D34 | `../app/src/app/google-services.json` | Google Firebase client JSON | `registerFirebasePackage` `campaigns.go:356-401` | Gradle build | `client_info.android_client_info.package_name` | build tree, not server state | public-ish project IDs | one client per campaign; delete removes it `campaigns.go:404-445` | none | `.tmp`+rename, 0644 | low |
| D35 | `../dex-module/src/main/java/com/bytrat/core/module/MainModule.kt`, `../local.properties`, `../app/src/overlay/res/**` | Kotlin source, properties, generated XML/PNG | `buildDex` `dex_build.go:89-94`; build `builder.go:456-461,693-828` | Gradle / DEX module | fixed paths | build tree; overlay dir is gitignored | none (SDK path) | last panel source/build wins; overlay wiped each build; `MainModule.kt` overwritten by every DEX build | none | direct writes, mostly 0644; no temp | medium: local edits lost |
| D36 | `data/tg_links.json` | JSON array of `TelegramLink` | `Bind/UnbindUser/UnbindChat/Touch` `tg_links.go:72-145` | `load` `tg_links.go:39-53`; `Get/List` `tg_links.go:118-136`; owner list/revoke `routes_tg.go:58-90` | unique `user_id` and `chat_id` | own link; owner lists/revokes all; flow in `docs/operations/telegram.md` | **PII** chat ID, username, user ID | no cap; user delete unbinds and `/start` re-checks the account `tg_bot.go:203`; save errors are returned | `tg_links_test.go` | store mutex, `.tmp`+rename, 0600 | medium |
| D37 | `data/avatars/<userID>.png` or `.jpg` | raw image, max 2 MB | `handleAvatarUpload` `show.go:118-180`; preset `handlePresetAvatar` `show.go:190-232` | `handleAvatar` `show.go:182-200`; card/profile `<img src>` | filename = 8-byte user ID + sniffed extension | own upload; any logged-in user may fetch | **PII** profile photo | one file per user, replaced on upload and removed on user delete | none | `data/avatars/` create + unique `avatar-*` temp + rename; no fsync, no chmod | low |

## 4. Schemas

These are wire/disk shapes derived from the Go structs. `?` marks `omitempty`.
Go's `time.Time` is RFC3339Nano; absent tags mean the Go field name is the JSON
key.

### D01 `User` (`auth.go:31-45`)

```json
{"id":"string","login":"string","pass_hash":"bcrypt","role":"owner|admin|worker|vbiver|trafer","nick":"string","created_at":0,"created_by?":"string","can_team?":true,"team_id?":"string","avatar?":"<id>.png|jpg","phrase?":"string","amount_cents?":0,"prev_nicks?":["old-nick"],"currency?":"BRL|USD|EUR"}
```

`avatar` stores only the filename on disk; the profile API expands it to
`/api/avatars/<id>?v=<mtime>` and the bytes live in D37. `amount_cents` is an
integer to avoid float drift. Empty `currency` means the panel shows BRL.
`prev_nicks` keeps devices whose APK baked the previous display name visible
after a rename; it is capped at 10 entries.

Sessions live only in memory (`auth.go:43-46`); a restart logs everyone out.
The TTS daily counter is memory-only too (`tts.go:36-58`) and resets on restart
or local date change.

### D02 `Device` (`hub.go:208-271`)

```json
{"Uid":"string","Name":"string","Number":"string","FcmToken":"string","WorkerNick":"string","Online":false,"Since":"time","LastSeen":"time","Battery":0,"Net":"string","Signal":0,"AndroidVer":0,"Banks":[],"Balances":[],"Apps":[],"Accounts":[],"SmsCount":0,"ContactsCount":0,"sms_ack?":0,"phish_ack?":0,"Pins":[],"Keylog":[],"Otps":[],"BankScrapes":[],"ai_analysis?":"string","FgApp":"string","FgPackage":"string","UiTheme":"string","AutoGrant":false,"PermAccess":false,"A11y":false,"Ip":"string","PingMs":0,"AppUsage":[],"InfoReceived":false,"screen_on":false,"screen_stats":{"total_on_time_sec":0,"on_count":0,"last_state_change":0,"recent_sessions?":[]},"device_state":"string","custom_name?":"string","hidden_from?":[],"first_seen?":"time"}
```

`AiLastAnalyzeAt`, `RemoteServer`, `conn` and `wmu` are not persisted. Nested
records: `PinRecord{at,rx_at?,pin,pkg}`, `KeylogRecord{at,rx_at?,pkg,field,text}`,
`OtpRecord{at,rx_at?,code,pkg,field,origin?}`,
`BankScrapeRecord{at,rx_at?,pkg,client_name?,accounts,cards?,transactions?}`,
`BankCard{number,expiry,balance?,cvv,pan?,holder?,brand?,partial?}`.

### D03 `Invite` (`invites.go:18-30`)

```json
{"code":"brt-XXXXXXXX-XXXXXXXX","role":"string","theme?":"string","note":"string","max_uses":0,"used_count":0,"expires_at":0,"created_at":0,"created_by":"string","active":true,"team_id?":"string"}
```

The store accepts six theme values (`invites.go:95`) although the panel now has
only `skeet` and `crimson`.

### D04 `Team` (`teams.go:15-21`)

```json
{"id":"string","name":"string","owner_id":"user-id","member_ids":["user-id"],"created_at":0}
```

### D05 / D25 `banned.json` / `notified.json`

```json
["device-uid", "..."]
```

No objects, no timestamps. `notified.json` is mode 0644; the others are 0600.

### D06 `OverlayMapping` (`overlays.go:50-60`)

```json
{"id":"string","uid":"string","pkg":"string","template_id":"string","mode":"once|always","enabled":true,"submitted_at":"time","last_shown_at":"time","created_at":"time"}
```

`time.Time` is emitted even with `omitempty`; cleared marks are
`"0001-01-01T00:00:00Z"`, not absent.

### D07 `OverlayTemplate` (`overlays.go:40-48`) — index only; HTML is a sibling file

```json
{"id":"string","name":"string","bank?":"string","country?":"string","package?":"string","size":0,"updated_at":"time"}
```

### D08 `tw_wallets.json` (`tw_store.go:47-51`)

```json
{"wallets":{"<device_id>":{"device_id":"string","sol_address":"string","usdt_address":"string","sol":0.0,"usd":0.0,"usdt":0.0,"updated_at":0}},"txs":[{"id":0,"device_id":"string","token":"sol|usdt","delta":0.0,"reason":"string","created_at":0}],"next_tx":1}
```

Wallet key is the map key (device ID). `usd` is derived as `sol * 165.43`
(`tw_store.go:32-33,154`), not an independent balance. Wallet cap 20 000
(`tw_store.go:37`), transaction cap 5000 (`tw_store.go:212-214`).

### D09 `VbiverLog` (`logs.go:13-23`)

```json
{"id":"string","vbiver_id":"user-id","vbiver_nick":"string","device_id":"uid","device_name":"string","action":"view|cmd_*","detail?":"string","at":0}
```

### D10 `SmsRecord` / envelope (`smsarchive.go:35-52`)

```json
{"v":1,"n":"base64 nonce","ct":"base64 ciphertext"}
```

Plaintext inside is `[{"at":"RFC3339","rx_at?":"RFC3339","event":"sms_in|sms_relayed|sms_device","from?":"string","text?":"string","via?":"string","msg_id?":"string","deleted?":true}]`.

### D11 `CardRecord` (`cardarchive.go:16-31`)

```json
[{"at":"RFC3339","rx_at?":"RFC3339","pkg?":"string","bank?":"string","pan?":"string","masked":"string","last4":"string","brand?":"string","expiry?":"string","cvv?":"string","holder?":"string","partial?":true,"hash":"sha256|border-label","origin?":"string"}]
```

### D12 `LeadRecord` (`leadarchive.go:9-14`)

```json
[{"at":"RFC3339","rx_at?":"RFC3339","pkg?":"string","fields":{"label":"value"}}]
```

### D13 `NotifRecord` (`notifarchive.go:16-23`)

```json
[{"at":"RFC3339","rx_at?":"RFC3339","pkg?":"string","app?":"string","title?":"string","text?":"string"}]
```

### D14 grab kinds

- `keylog_<uid>.json`: `[{at,rx_at?,pkg,field,text}]`
- `pins_<uid>.json`: `[{at,rx_at?,pin,pkg}]`
- `otps_<uid>.json`: `[{at,rx_at?,code,pkg,field,origin?}]`
- `banksc_<uid>.json`: `[{at,rx_at?,pkg,client_name?,accounts:[{name,balance}],cards:[...],transactions:[{merchant,amount,date?}]}]`

### D15 `StealSession` (`steal.go:37-58`)

```json
[{"id":"string","uid":"string","email":"string","status":"pending|running|waiting_device|changing_pass|done|failed|cancelled","steps":[],"pass?":"string","cookies?":[{"name":"string","value":"string","domain":"string"}],"error?":"string","started_at":"time","ended_at?":"time"}]
```

### D16 `TgStealSession` (`tg_steal.go:28-49`)

```json
[{"id":"string","uid":"string","status":"running|wait_phone|wait_code|done|failed|cancelled","steps":[],"phone?":"string","fallback_phone?":"string","session?":"string","chats?":{},"error?":"string","hvnc":false,"started_at":"time","dump_progress?":"string","ended_at?":"time"}]
```

### D20 route-log line (`diagstore.go:331-346`)

```json
{"t":"RFC3339Nano","route":"/api/...","meth":"GET","status":200,"ms":0,"ip":"string","user?":"login","role?":"role","query?":"redacted"}
```

### D22 `Campaign` (`campaigns.go:24-37`)

```json
{"id":"camp_*","name":"string","package":"string","key_alias":"string","key_pass":"string","cert_sha256":"string","created_at":0,"created_by":"string","next_version_code":0,"loader_package?":"string","last_built_at?":0,"build_count":0}
```

### D23 `Config` (`config.go:14-55`)

```json
{"public_url":"string","listen":":8080","telegram":{"bot_token":"string","send_info":false,"fallback_number":"string"},"module_key?":"string","use_dex":false,"ai_key":"string","domains?":[],"redis_url?":"string","mirror_key?":"string","peer_synced?":true,"diag_log?":true}
```

### D24 `config.json.bak` (legacy subset)

```json
{"public_url":"string","listen":":8080","telegram":{"bot_token":"string","owner_id":"string","chat_id":"string","send_info":false,"only_owner":false}}
```

No `fallback_number`, module/mirror/Redis keys or build fields. It is not read
and not refreshed. The live `config.json` no longer carries the old
`telegram.owner_id`, `chat_id` and `only_owner` keys either; the Go
`TelegramConfig` (`config.go:14-18`) only has token, `send_info` and
`fallback_number`. Legacy single-chat delivery was replaced by `tg_links.json`,
where each user binds a private chat with `/start <code>`.

### D25 `notified.json`

```json
["device-uid","..."]
```

### D26 `tg_config.json`

```json
{"api_id":123456,"api_hash":"32-hex-ish string"}
```

### D27 build `meta.json` (`builder.go:613-632`)

```json
{"sha256":"string","name":"string","worker_nick":"string","built_at":"RFC3339","version_code":0,"campaign_id":"string","campaign_name":"string","package":"string","cert_sha256":"string","avatar_used":false,"avatar_name":"string","avatar_size":0,"perms":{"notif":false,"access":false,"overlay":false,"location":false,"auto_grant":false,"anti_uninstall":false,"net_rescue":false},"ui_theme":"","webview_url":"","provenance":{}}
```

### D27 `provenance.json` (`provenance.go:43-59`)

```json
{"schema_version":1,"commit":"string","dirty":false,"status_sha256":"string","generated_sha256":"string","diff_sha256":"string","protect_policy_sha256":"string","go_version":"string","built_at":"string","version_code":"string","loader_sha256":"string","main_sha256":"string","loader_manifest_sha256":"string","main_manifest_sha256":"string","cert_sha256":"string"}
```

Unknown values are the literal `"unknown"` (`provenance.go:25-27`).

### D37 avatar file (`show.go`)

No header: the extension is chosen by magic sniffing (`image/png` or
`image/jpeg`), and the upload is also passed through `image.DecodeConfig`.
The six built-in presets (`static/assets/rat-1.png`…`rat-6.png`) are copied
through the same store helper, so a preset and a custom photo behave alike.
Bodies above 2 MB are rejected before writing. A failed upload leaves a single
`avatar-*` temp file only if the process dies between create and rename.

### D36 `TelegramLink` (`tg_links.go:16-22`)

```json
[{"user_id":"user-id","chat_id":"telegram-chat-id","username?":"string","bound_at":0,"last_delivery?":0}]
```

`chat_id` is stored as a string even though Telegram sends an integer. The
short-lived `/start` codes are memory-only (`tg_links.go:155-202`), so a restart
invalidates them; that is intentional.

### Binary layouts

| ID | Layout |
| --- | --- |
| D17 | Pyrogram SQLite file created at `data/tg_sessions/<id>` + `.session`; table schema/version **UNVERIFIED** |
| D18 | standard DEX; first 4 bytes `dex\n`; cap 4 MB (`dex.go:20,52-56`) |
| D21 | 32 raw bytes, no magic/version |
| D22 | JKS keystore, alias = campaign ID; encrypted private key under `key_pass` |
| D31 | Google service-account JSON (external schema): `type`, `project_id`, `private_key_id`, `private_key`, `client_email`, `client_id`, `token_uri` |
| D32 | autocert cache files (external layout), host private key + certificate |
| D34 | Google `google-services.json` (external schema): `project_info`, `client[]`, `configuration_version`; server clones `client[0]` (`campaigns.go:371-392`) |
| D35 | Plain Kotlin/properties/XML/PNG build inputs; no metadata schema |

## 5. Relations and delete behavior

There are no foreign keys. Relations are by convention and stale rows are not
cleaned automatically.

| From | To | Meaning | On target delete |
| --- | --- | --- | --- |
| `users.team_id` | `teams.id` | membership mirror | member removal clears it `teams.go:342`; user delete does not |
| `teams.owner_id` | `users.id` | team owner | **not recomputed**; stale owner if user deleted |
| `teams.member_ids[]` | `users.id` | members | `auth.DeleteUser` caller removes member IDs `users.go:190-192` |
| `invites.created_by` | `users.id` | creator | stale |
| `invites.team_id` | `teams.id` | team-bound invite | stale |
| `logs.vbiver_id` / `vbiver_nick` | `users.id` / nick | actor | stale |
| `tg_links.user_id` | `users.id` | bot delivery target | cleared on user delete `users.go:197`; sender also skips a missing user |
| `data/avatars/<userID>.*` | `users.id` | profile photo | removed on user delete `users.go:202` (`removeAvatar`) |
| `users.id` | `devices.Uid` (computed) | access: owner/admin all, worker only `WorkerNick == Nick`, `HiddenFrom` denies, trafer none `hub.go:2771-2803` | device delete removes the device; user delete leaves stale `WorkerNick`/`HiddenFrom` |
| `devices.WorkerNick` | `users.nick` / `users.prev_nicks[]` | worker visibility | rename rewrites live values; prev_nicks is capped at 10 |
| `devices.HiddenFrom[]` | `users.id` | explicit deny | stale IDs if user deleted |
| `devices.Uid` | `sms_/cards_/leads_/notif_/grab/steal_/tg_steal_` suffix | capture ownership | only grab/sms/notif/lead/card/diag are deleted in `hub.go:3440-3455`; steal/TG/overlays/TW remain |
| `data/tg_sessions/<id>` | `tg_steal_<uid>.json.id` | live Telegram auth | never deleted |
| `overlays.json.template_id` | `overlay_templates/<id>.html` | inject source | row kept, `enabled=false` `overlays.go:243-247` |
| `overlays.json.uid` | `devices.Uid` | target | never deleted |
| `tw_wallets.wallets.key` | `devices.Uid` | wallet | never deleted |
| `banned.json` / `notified.json` | `devices.Uid` | lifecycle flags | banned survives forever; notified survives |
| `builds/<id>` | `campaigns.id` | build campaign | build dir survives campaign delete |
| `builds/<id>/meta.json.campaign_id` | `campaigns.id` | provenance link | stale |
| `tg_steal_<uid>.id` | `data/tg_sessions/<id>` | session reference | orphan file |
| `data/modules/latest.dex` | none | global payload | last upload wins |
| `config.json.telegram.bot_token` | `tg_links.json` | bot that accepts `/start <code>` binds | token change resets the poll; links stay |
| `config.json` | all stores | global settings | singleton |

Delete matrix verified:

| Action | Clears |
| --- | --- |
| Device delete `hub.go:3416-3456` | roster, pending, remote, grab, sms, notif, lead, diag, card, adds permanent ban |
| Device delete does **not** clear | overlays mappings, TW wallet/tx, steal history, TG history, TG session files, notified flag |
| User delete `users.go:174-198` | user record, team membership, live UI sockets |
| User delete does **not** clear | `HiddenFrom`, team ownership, `created_by`, logs, invite history, `tg_links` |
| Team delete | **no delete API**; only member removal `teams.go:321-345` |
| Campaign delete `campaigns.go:240-252` | keystore + metadata + Firebase client entry; built APKs remain |
| Template delete `overlays.go:227-251` | HTML, index row; mappings disabled |

## 6. Encryption and key lifecycle

| Store | Algorithm | AAD | Key source | Failure behavior |
| --- | --- | --- | --- | --- |
| SMS (D10) | AES-256-GCM, 96-bit random nonce, base64 envelope `v=1` `smsarchive.go:146-188` | UID | `data/sms.key` | unreadable file quarantined to `.corrupt-<ns>`, load returns empty `smsarchive.go:236-247` |
| Cards (D11) | same primitive `cardarchive.go:187-209` | `cards:<uid>` | same key | load returns nil, **no quarantine**; next upsert overwrites |
| Grabs (D14) | same primitive `grabstore.go:107-126` | `<kind>:<uid>` | same key | if key unavailable or encrypt fails, plaintext is written silently |
| Everything else | none | n/a | n/a | plaintext JSON/binary |

Naming trap: the request lists `leads_`, `notif_`, `steal_` and `tg_steal_`
among "encrypted archives", but only `sms_` and `cards_` are actually
encrypted. The other four are plaintext at rest.

Key facts:

- The key is exactly 32 random bytes (`smsarchive.go:21,104-107`), mode 0600,
  created with `O_EXCL`, `Sync` and rename (`smsarchive.go:108-131`).
- There is **no key version, key ID or multi-key ring**. A wrong-length file is
  moved to `sms.key.corrupt-<ns>` and replaced (`smsarchive.go:94-100`). Rotating
  the key makes every existing SMS/card/grab archive unreadable.
- AAD binds ciphertext to its file purpose and UID: copying `cards_a.json` over
  `cards_b.json` fails authentication, and cards cannot be swapped with SMS.
- `data/users.json`, `config.json`, `tg_config.json`, `campaign.json`,
  steal/TG histories, wallet data, `tg_links.json` and TG sessions have **no
  at-rest encryption**. Whole-backup encryption is the only protection.
- Campaign `key_pass` is stored next to `release.jks`; stealing the directory is
  equivalent to stealing the signing identity (`campaigns.go:208-210`).
- Config secrets are stripped from admin responses but present in owner
  responses and on disk (`routes_data.go:46-57`).

## 7. Atomicity, locking and process model

| Pattern | Where | Verdict |
| --- | --- | --- |
| `<path>.tmp` + `os.Rename` | users, invites, teams, config, devices, banned, notified, logs, archives, TW, overlays, campaigns, modules, app-services, builds/provenance | atomic replacement **within one process**, but the temp name is fixed and there is **no `flock`** |
| Per-store/per-UID mutex or queue | most stores; hub mutex; grab queue; diag queue | prevents in-process races only |
| fsync | SMS key `smsarchive.go:119`, panel upload `panel.go:100-105`, `copyFile` `builder.go:1116-1123` | most stores do **not** fsync, so a power loss can leave an empty/old file |
| Single coalesced roster writer | `saveRunning`/`saveAgain` `hub.go:624-657` | prevents overlapping roster writes in one process |
| Read-modify-write | TG/steal histories, overlay mappings, TW whole map | protected by `saveMu`/store mutex; last process wins |
| No graceful shutdown | `main.go:240-256` | pending async saves can be lost on SIGTERM/SIGKILL |

**Rule:** exactly one server process per `server/` directory. Two processes (or
an agent editing a file while the server runs) can rename an older `.tmp` over a
newer file. `devices.json` is rebuilt from memory, so an offline edit is lost on
the next save (`docs/ai-workflow.md` hygiene note). `config.json.bak` is never
read, so copying it over `config.json` while the server runs is also
last-writer-wins. Leftover `.tmp` siblings are normally ignored; only
`devices.json.tmp` is read as a corrupt-roster fallback (`hub.go:598-603`).

## 8. Retention and cleanup

| Store | Cap / TTL | Enforced by | Gap |
| --- | --- | --- | --- |
| SMS | 2000 | `smsarchive.go:19,280-282` | per device; oldest dropped |
| Notifications | 500 | `notifarchive.go:10-13,88-103` | per device |
| Leads | 500 | `leadarchive.go:21,34-36` | per device |
| Cards | 50 | `cardarchive.go:11,123-125` | per device |
| Keylog / PIN / OTP / banksc | 1000 / 100 / 200 / 100 | `grabstore.go:10-15,162-164,184-186,206-208,240-242` | per device, on save |
| Vbiver logs | 30 days and 5000 | `logs.go:67-81` | pruned on add/load |
| TW wallets / tx | 20 000 / 5000 | `tw_store.go:37,117-129,212-214` | wallet eviction recomputed per insert |
| TG/steal history | 100 sessions each | `tg_steal.go:309-311`, `steal.go:668-670` | no delete on device removal |
| Devices | 20 000 | eviction `hub.go:881-893` | eviction not persisted until next save |
| Banned | none | — | grows forever, no unban |
| Notified | none | — | deleted devices stay |
| TG links | none | — | user delete unbinds; owner can revoke |
| Overlay templates | 300 / 12 MB each | `overlays.go:31-32,177-180` | no per-device mapping cap |
| Builds | 50 newest names | `builder.go:1228-1247`; mirror `routes_misc.go:367` | `scripts/clean.sh:9-13` keeps only newest; public/ is separate |
| Uploaded blobs | 20 | `blobs.go:16-18,80-96` | avatar temps of abandoned builds are not globbed |
| Profile avatars | one per user | upload replaces, user delete removes | crash-left `avatar-*` temps are not globbed |
| `prev_nicks` | 10 per user | `auth.go:389-393` | oldest dropped |
| Diag device files | 64 MB x3 + 7 days | `diagstore.go:19-23,97-117,158-168` | prune runs only when the queue is created |
| Diag route logs | none | — | never pruned |
| Module DEX | one file | overwrite | no delete route |
| Sessions (HTTP) | 30 days in memory | `auth.go:174-183` | process restart clears all |

`scripts/clean.sh` removes build directories except the newest, `app/build`,
`build`, `.gradle`, `dist.zip`, `__pycache__`, server binaries and truncates
`server.log`; it does **not** touch `data/`, `uploads/`, `public/` or `keys/`.

## 9. Backup and restore

State that must be backed up (with the server stopped):

| Priority | Paths | Why |
| --- | --- | --- |
| Critical | `data/users.json`, `data/invites.json`, `data/teams.json`, `data/banned.json`, `config.json`, `keys/` | accounts, activations, access, signing identity |
| Critical | `data/sms.key` | without it every captured SMS/card/grab is unreadable |
| Critical | `.env` | `OWNER_PASSWORD` and deployment overrides |
| High | `data/sms_*`, `data/cards_*`, `data/leads_*`, `data/notif_*`, `data/{keylog,pins,otps,banksc}_*` | captures |
| High | `data/steal_*`, `data/tg_steal_*`, `data/tg_sessions/` | live account takeover material |
| High | `service_account.json`, `certs/` | FCM and TLS private keys |
| Medium | `data/overlays.json`, `data/overlay_templates/`, `data/tw_wallets.json`, `data/devices.json`, `notified.json`, `data/vbiver_logs.json`, `data/tg_links.json`, `tg_config.json`, `data/avatars/` | operator state, profile photos and external API credentials |
| Low | `panel/`, `uploads/`, `config.json.bak`, `../app/src/app/google-services.json` | UI overrides, stale config, Firebase client |
| Low | `../dex-module/src/main/java/com/bytrat/core/module/MainModule.kt`, `../local.properties`, `../app/src/overlay/res/**` | mutated build-tree inputs |

Per-store priority (IDs from §1–3):

| Priority | IDs | Note |
| --- | --- | --- |
| Critical | D01, D03, D04, D05, D21, D22, D23, D30 | accounts, access, archive key, signing key, config, owner password |
| High | D10–D17, D31, D32 | captures, live account material, service-account/TLS keys |
| Medium | D02, D06, D07, D08, D09, D19, D25, D26, D36, D37 | operator state/profile photos; D19 only when debugging |
| Low | D18, D24, D27, D28, D29, D33, D34, D35 | rebuildable artifacts and UI overrides |

D27b (build jobs) has no backup; it is memory only. Never include `builds/`,
`public/` or `data/diag/` in a long-term backup unless debugging; they are large
and regenerable.

Restore order:

1. Stop the server (no hot restore).
2. Restore `data/sms.key` and verify it is 32 bytes and 0600 **before** any
   `sms_*`, `cards_*` or grab file.
3. Restore `users.json`, `config.json`, `keys/` and the remaining `data/` files.
4. Reapply modes: directories 0700 where the server uses them, secret files
   0600; `keys/*/release.jks` 0600.
5. Start once and check: owner login, one SMS archive loads, one card loads, a
   campaign lists with its cert SHA-256, `tg_links.json` lists, and devices
   repopulate only from real hellos.
6. Keep the previous backup until the checks pass.

The canonical recipe is in `server/README.md:228-240` (`tar` of `config.json
data panel keys`, encrypted with `age` or OpenSSL). Backups contain the private
signing key and all PII. The recipe omits root-level `notified.json` and
`tg_config.json`; add them explicitly.

## 10. Safe update checklist

Use for any change that adds, removes or reshapes a store, or changes a key.

- [ ] Stop the server before schema/state surgery; announce it.
- [ ] Back up as in §9 and record the backup path.
- [ ] Update the Go struct **and** every loader with a legacy branch; never
      silently drop unknown fields.
- [ ] Add a quarantine (`.corrupt-<ns>`) before the first overwrite of an
      unreadable file.
- [ ] Keep envelope `v` and `AAD` stable; a new version needs dual-read and a
      documented migration.
- [ ] Never regenerate `sms.key` without re-encrypting SMS/cards/grabs, and
      never restore archives without their key.
- [ ] Add or update caps and a delete path for every new per-device file.
- [ ] Clean every relation in §5 on device/user/campaign delete; orphan cleanup
      is part of the change, not a follow-up.
- [ ] Create new secret files 0600 and directories 0700; non-secret HTML may be
      0644.
- [ ] Use one writer and a unique temp name per new store; add `fsync` if the
      data is state (not runtime).
- [ ] Update `docs/ai-map.json` stores/module entry, this doc and the generated
      code index; run `scripts/check-modules.sh` and `scripts/check-map.sh`.
- [ ] Add a store test with `t.TempDir()` covering legacy, corrupt, cap and
      delete paths; run `cd server && gofmt -l . && go vet ./... && go test ./...`.
- [ ] If the field appears in the panel, validate `skeet` and `crimson`.
- [ ] Re-run the backup/restore smoke in a scratch copy before production.

## 11. Mismatches, legacy shapes and gaps

### Code vs disk

- At audit time `data/` held a small test state: 3 panel users, 1 device and
  empty `invites.json`, `banned.json`, `vbiver_logs.json`, `notified.json`.
  `data/teams.json`, `overlays.json`, `tw_wallets.json`, `tg_links.json` and
  `tg_sessions/` did not exist yet; `data/modules/`, `data/diag/` and an empty
  `data/overlay_templates/` did. This is normal lazy creation, not evidence of
  disuse; volatile counts will differ later.
- `devices.json` uses capitalized Go field names (`Uid`, `FcmToken`, `Since`,
  `HiddenFrom` only when tagged, ...) while panel/API payloads use lowercase
  names. External scripts that assume snake_case will misread it.
- `config.json.bak` is chmodded at startup (`main.go:131-135`) but never read
  and never refreshed; it is a manual artifact, not an automatic rollback.
- `tg_config.json` has no API or server writer: it is hand-created, and every
  Telegram steal fails after the check at `tg_steal.go:566` until it exists.
- `config.json.bak` still has the old `telegram.owner_id`, `chat_id` and
  `only_owner` keys; the live file and the struct (`config.go:14-18`) do not.
  Single-chat delivery is superseded by D36.
- The requested `server/sms.key` does not exist; the live key is
  `data/sms.key`. `server/server_build_id.txt` is also present but no Go code
  reads or writes it.
- `ai-map.md` says GrabStore owns "SMS grabs"; SMS lives in `SmsArchive`
  (`smsarchive.go`), while `grabstore.go` owns keylog/PIN/OTP/bank scrape.
- `invites.go:95` accepts `default`, `skeet`, `cyber`, `terminal`, `crimson`
  and `midnight`, but only `skeet`/`crimson` exist in the panel.
- A mirror `PUT /api/mirror/{id}/main.apk` with `X-Build-Name` writes a partial
  `meta.json` containing only `name` when the real meta has not arrived
  (`routes_misc.go:349-366`); mirrored builds can lack hashes and campaign data.
- The module map lists no owner for `banned.json`, `notified.json`,
  `data/modules/`, `data/diag/server-*.jsonl`, `tg_sessions/` or
  `tg_links.json`; the store table in `ai-map.md` stops at the devices/archive
  stores. The `data` array in `ai-map.json` also lacks `notified.json`,
  `tg_config.json`, `tg_links.json`, `overlays.json`, `tw_wallets.json`,
  `vbiver_logs.json` and the per-UID archives.

### Corruption and legacy handling

- `users.json`: a JSON error is ignored on load; `ensureOwner` then provisions a
  new owner and the next save replaces the file. Existing accounts are lost
  (`auth.go:84-98,111-145`).
- `config.json`: a JSON error falls back to defaults and the next save
  overwrites (`config.go:86-89`).
- `invites.json`, `teams.json`, `vbiver_logs.json`, `overlays.json`,
  `tw_wallets.json`, `tg_links.json`: parse errors load an empty/partial set with
  no quarantine; the next save truncates the old content. `tg_links.verify()` is
  never called, so a hand-edited duplicate `chat_id` is not detected.
- `cards_*` accepts legacy plaintext and encryption by first byte, but does not
  quarantine a decrypt failure; unlike SMS it can overwrite the ciphertext with
  an empty archive.
- `devices.json` is the only store with corrupt-file preservation and `.tmp`
  recovery (`hub.go:593-604`); `sms.key` is the only key with quarantine.

### Key and secret handling

- One installation key covers SMS, cards and grabs. Losing or rotating it breaks
  all of them; there is no key ID/version.
- Grabs fall back to plaintext on any key/encrypt error without a marker.
- Leads, notifications, steal/TG histories, wallet data, `campaign.json` and
  `config.json` are plaintext at rest.
- `tg_sessions/*.session` is a complete Telegram login and has no retention or
  device-delete cleanup; its file mode is set by Pyrogram, not by this code
  (**UNVERIFIED**).

### Lifecycle and access

- Device delete leaves overlay mappings, TW wallets/transactions, steal and TG
  history, TG sessions and the notified flag (`hub.go:3416-3456`).
- User delete leaves `HiddenFrom` IDs, team ownership, invite creator IDs and
  the `tg_links` binding (`users.go:174-198`, `teams.go:167-181`).
- There is no team delete and no unban endpoint; both sets grow monotonically.
- Worker visibility trusts `WorkerNick` sent by the device on hello
  (`hub.go:1652-1654`); a device can claim another worker's nick and become
  visible to that worker. Hidden-from still applies on top.
- TW balance/history are public and keyed only by the self-declared `did`
  (`routes_misc.go:75-107`).
- The device roster is unauthenticated by design; UIDs are client-supplied and
  bounded only by the 20 000 cap.

### Operational

- No `flock`, no multi-process guard, no graceful drain; fixed `.tmp` names are
  a collision point for a second process or a manual editor.
- No fsync on nearly every store; a power cut can produce an empty or stale
  file, and several loaders then treat it as "no data".
- Diag route logs are never pruned and contain IP/login/role.
- Abandoned `avatar-*` files survive a crash before `build()` starts; only
  `blob-*` is pruned.
- A panel DEX build overwrites `dex-module/.../MainModule.kt` with no backup,
  and every APK build rewrites `local.properties`; manual edits to either are
  lost without a warning.
- The DEX has no delete route, so a stale payload ships to every device after
  `use_dex` is re-enabled.
- `data/` is gitignored as a whole: disk is the only copy of users, teams,
  invites, key and captures. A checkout does not restore them.
- Source `server/panel-server` is a 49 MB build binary in the tree; it is
  generated, not a store, but it shadows the Go build during audits.

## 12. Verification commands

```bash
# Store tests (no server start). Some Hub tests use the live data/ dir and
# rewrite data/devices.json (+ .tmp); use a scratch copy if the roster matters.
cd server && go test ./... -run 'Auth|Invite|Team|Device|Archive|Sms|Card|Lead|Notif|Grab|Tw|Diag|Overlay|Campaign|Config|Hub|Telegram'

# Shape/permission smoke on a stopped copy
stat -c '%a %s %n' data/users.json data/sms.key config.json keys/*/release.jks
python3 - <<'PY'
import json,glob
for p in glob.glob('data/*.json'):
    json.load(open(p))
print('json ok')
PY

# Gates after the doc/change
../scripts/check-modules.sh
../scripts/check-map.sh
../scripts/check-docs.sh
```
