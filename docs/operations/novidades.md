---
tags: [operations, panel, changelog]
status: active
updated: 2026-12-03
---

# Panel release notes (“Novidades”)

The panel carries a visible version and a plain-language release log. The
current version sits in the sidebar brand (`v0.1`); the log is the **Novidades**
tab for every role.

English by project rule; the entries themselves are pt-BR UI copy.

## Rule

Every important commit is an update:

1. ask the operator how big the bump is and pick the closest band:
   small fix/polish → `0.1.1`–`0.1.3`; medium change → `0.1.4`–`0.1.7`;
   large milestone → `0.2.0` or higher;
2. prepend one `PANEL_VERSIONS` entry with version, date, short title and one
   bullet per user-visible change;
3. keep entries readable: no internal names (`hub`, `store`, `env`), no line
   numbers, no “refactor”;
4. the newest entry drives the sidebar badge and gets the `Atual` tag;
5. screenshot both themes and run `scripts/check-panel.sh` before finishing.

Small internal fixes may ride along with the next entry; never leave the badge
ahead of the highest entry.

## Where

- `server/panel/index.html`: `PANEL_VERSIONS`, `loadNews`, page `#news`, nav
  item **Novidades**, badges `#brandVer` and `.news-badge`.
- `server/panel/style.css`: `.news-*` and `.brand-ver`.

## Current

`v0.1.6` (2026-12-03) removes the extra build service: the form no longer has
the prestige bypass, and the normal installer/APK stay. `v0.1.5` carried Lina,
the voice tab and the lighter screen view; `v0.1` covered direct login,
self-service Telegram binding and clean accounts.
