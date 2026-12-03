---
tags: [injection]
status: active
updated: 2026-12-02
---

# Injections (phishing overlays)

The device tab → **Injeção** subtab starts a full-screen HTML page over a chosen
app. The page is a normal `WebView` (`PhishActivity`) launched by the
accessibility service, with a native **✕** and BACK both dismissing it, so a
broken page can never trap the user.

## Targets

Tick one or more installed apps. Targets are matched by package name. The
overlay follows the target when it comes to the foreground:

| Mode | Behaviour |
| --- | --- |
| `once` | Shows once per package until the inject is stopped. |
| `always` | Shows every time a target comes back to the foreground. |
| `manual` | Shows on every entry and re-arms after ✕/submit; stop it in the panel. |

A 1.5 s grace period after ✕/submit prevents the target window from
re-opening the overlay immediately. Starting an inject while the target is
already in the foreground shows it right away.

## Content

Three ways to supply the page:

1. Paste HTML in the editor or click a template.
2. **Enviar arquivo** — pick a single `.html`/`.htm`. The page must be
   self-contained or use absolute URLs.
3. **Enviar .zip** — pick a ZIP containing `index.html` at the root or inside a
   single folder. CSS, JS, images, fonts and inline `style="url(...)"` are
   inlined as data URLs, so the result is one self-contained HTML string. The
   ZIP is read locally in the browser and never uploaded. Limits: 12 MB
   uncompressed, 400 files; `index.html` is required.

Not expanded by the ZIP importer: ES-module `import`, `<iframe>` documents,
CSS `@import`, and files referenced only from JavaScript. Keep those inline or
absolute when possible.

Drafts (targets, HTML, mode, push text) are stored per device in the panel's
`localStorage` and survive a reload. They are not sent to the server.
Runtime flags (active/shown/data) are not persisted.

## Server automations

Below the editor, **Automação no servidor** saves the current HTML as a named
template and maps packages to it. Unlike a one-off inject, a mapping belongs to
the server: it survives panel reload, server restart and a second operator, and
fires while the panel is closed.

- **Salvar HTML atual como template** stores the editor content.
- Ticking apps + **Criar para os apps marcados** creates one mapping per app.
- Modes: **Uma vez** (stops after a submission; use **Re-armar** to allow it
  again) and **A cada abertura**.
- The checkbox disables a mapping; **Remover** deletes it.
- The last template used can be re-opened with **Usar no editor**.

The server watches `foreground_app`, ignores keyboards/system UI, applies a 3 s
cooldown and sends `overlay_start` itself. `phish_data` marks the mapping as
submitted. Disabling the last mapping sends `overlay_stop`.

Storage: `data/overlay_templates/<id>.html` + `index.json`, mappings in
`data/overlays.json` (atomic writes). Owner/admin only.

API: `GET/POST /api/overlay-templates`, `GET/DELETE /api/overlay-templates/{id}`,
`GET/POST /api/devices/{uid}/overlays`, `PATCH/DELETE /api/overlays/{id}`.


## Capture API

The page talks to the app through `PhishBridge`:

```js
// Any JSON object; re-serialized by the app before the WebSocket envelope.
PhishBridge.submit(JSON.stringify({ user: '123', password: 'x' }));

// Close the overlay (same as ✕).
PhishBridge.done();
```

Submissions arrive in the panel as `phish_data` events with the target package
and are listed under the device. Malformed JSON is stored as `{ "raw": ... }`
instead of breaking the event.

## Capture studio

**Estúdio** next to the editor asks the device for a one-shot `dump_tree`: the
enriched accessibility tree (resource ids, full class, edit/password flags)
plus a JPEG of the current screen, capped at 720 px wide. The panel draws a
clickable box per node; clicking one fills a ready selector (`pkg` +
`resource-id`, `text` or `content-desc`, falling back to class/bounds) and
**Copiar seletor** copies it.

The tree and screenshot are captured over whatever is on screen when the
button is pressed. Open the target app first. The screenshot is blank on
`FLAG_SECURE` screens; the tree and selectors still work. The capture needs
the accessibility service and Android 11+ for the image. Nothing is stored on
the server: each press is one request.

## Preview

**Prévia** renders the HTML in an iframe inside the panel with a small shim for
`PhishBridge`, so forms can be tested without a device. **Copiar JSON** copies
the data currently captured in the preview.

## Checking the panel script

The panel is a single inline script; check it with Node 24:

```bash
nvm use 24
node --check panel_main.js
```
