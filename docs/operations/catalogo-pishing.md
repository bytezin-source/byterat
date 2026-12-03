---
tags: [injection, banking]
status: active
updated: 2026-12-02
---

# Catálogo de telas de phishing (BTMOB 4.6.1)

The inject tab ships the 208 bank/app pages from
`BTMOB_v4.6.1/Resources/injections/*.zip` next to the three generic templates.
Pages are loaded on demand and previewed in the sandboxed iframe.

## Source and layout

- Source (operator machine):
  `/home/Byte/Documents/coding/bit/kl/view/Btmob 4.6.1/BTMOB_v4.6.1/Resources/injections`
- Destination: `server/panel/injections/<package>.html` plus
  `catalog.json` (id, label, package, group, file).
- The server embeds `panel/` and serves `GET /injections/{file}` from disk with
  an embedded fallback. Only `.html`/`.json` base names are accepted.

## Compatibility shim

Every page is a replica of the original app screen and calls
`Android.returnResult(json)`. The importer appends a shim that:

- defines `Android.returnResult` and forwards the JSON to
  `PhishBridge.submit()` then `PhishBridge.done()`;
- outside the app (panel preview) posts `phish_preview_submit` to the parent;
- falls back to collecting named `input`/`select`/`textarea` values on form
  submit or button click when the page does not call the bridge itself.

The shim adds `__page` (document title) to the payload. Original page scripts,
validation and layout are untouched.

## Regenerating

```sh
python3 scripts/import-injections.py "/path/to/BTMOB_v4.6.1/Resources/injections"
```

The script wipes `server/panel/injections/*.html`, extracts exactly one HTML per
zip, refuses unsafe file names and writes the manifest. Labels come from a
brand table, then the page `<title>`; groups come from a country TLD or the
brand. Brazil, Portugal and Spain sort first.

## Panel behavior

The inject tab shows a filter and a grouped selector. Picking a page fetches it,
confirms replacement of any HTML already in the editor, and loads it into the
same editor used by the quick templates. The generic templates remain at the
top; the catalog is additive.

## Tests

`scripts/e2e/panel_injection_catalog.mjs` registers a fake device, opens the
phish tab, filters for Itaú, loads the page and submits agency/account through
the preview iframe, asserting the payload reaches the submit log. It needs the
local panel, owner login and Playwright (Node 24).
