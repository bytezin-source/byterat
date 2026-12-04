---
tags: [planning, architecture, canonical]
status: active
updated: 2026-12-02
---

# Code structure plan

Goal: make the hotspots reviewable without a big-bang rewrite. Every phase is
behavior-preserving, gated and reversible. Feature work does not ride along.

## 1. Rules

- One phase per change; no feature work mixed in.
- Before starting: `scripts/check.sh --fast` green. After: same gate plus the
  phase gate in §5.
- Move code, don't rewrite it. Keep symbols, routes, JSON shapes and tests.
- Regenerate `docs/function-map.md` and update `docs/ai-map.md` when a file is
  added, removed or changes owner.
- If a phase needs a behavior change, stop and split that change out first.
- Never raise a cap to fit a move; a move that grows a file is the wrong move.

## 2. Current pressure

| File | Lines | Cap | Why it hurts |
| --- | ---: | ---: | --- |
| `server/panel/index.html` | 13,223 | 14,400 | one large inline script holds every tab; merge conflicts and context cost |
| `server/panel/style.css` | 12,186 | 12,600 | base, screen and both themes in one file |
| `server/hub.go` | 3,645 | 3,800 | roster, commands, presence and persistence interleaved |
| `server/builder.go` | 1,248 | 1,350 | overlay, Gradle, protection, signing and mirror in one flow |

The caps are a few percent above current size (`scripts/check-size.sh`). They
exist to force a split plan before growth, not to bless the current size.

## 3. Target boundaries

### 3.1 Panel script (`index.html` → `panel/js/*.js`)

Split along the existing section markers, keeping classic scripts and load
order (no bundler, no framework):

| File | Owns |
| --- | --- |
| `js/core.js` | state, fetch helpers, routing, WS, toasts, `applyRoles` |
| `js/devices.js` | device list/cards, commands, screen viewer, skeleton |
| `js/build.js` | build form, campaigns, progress |
| `js/settings.js` | config form, theme switch, DEX, invites |
| `js/team.js`, `js/users.js`, `js/logs.js`, `js/stats.js` | their tabs |
| `js/studio.js` | overlay studio, selector capture, preview |

Rules: globals live only in `core.js` and are listed at its top; tab files read
them but never redefine them. `main.go` must serve the new files (extend
`panelAllowed` or a static route) and the embedded fallback must still work.
`scripts/panel_js.py` keeps extracting the inline bootstrap; each file is
checked with `node --check`.

**Acceptance:** `check-panel`, `scripts/e2e/smoke.sh`, both themes screenshot,
no console errors on each tab.

### 3.2 Styles (`style.css` → base/screen/themes)

| File | Owns |
| --- | --- |
| `css/base.css` | reset, variables, layout, cards, forms, buttons |
| `css/screen.css` | VNC canvas, HUD, resize, skeleton |
| `css/theme-skeet.css` | green palette only |
| `css/theme-crimson.css` | red palette only |

Load in that order. Theme values may not leak into base/screen; a third theme
value is still forbidden.

**Acceptance:** both themes screenshot, `check-panel`, no missing selectors
(compare computed styles on the main tabs).

### 3.3 Hub (`hub.go` → session/commands/presence)

| File | Owns |
| --- | --- |
| `hub_session.go` | register/unregister, hello, device connect/disconnect |
| `hub_commands.go` | UI command parsing, command routing, wake/FCM |
| `hub_presence.go` | roster snapshot, visibility, events, persistence loop |
| `hub.go` | struct, constructor, shared helpers only |

Keep the **hub → store** lock order. Move methods verbatim; do not change
locking while moving. Run the race tests after every file move.

**Acceptance:** `go test -race ./...`, `ws_inject.py`, `ws_dump.py`, device card
online/offline, one command round trip.

### 3.4 Builder (`builder.go` → stages)

| File | Owns |
| --- | --- |
| `builder_build.go` | job run, Gradle invocation, APK discovery |
| `builder_overlay.go` | overlay/resource preparation, identity, avatar |
| `builder_sign.go` | protection, zipalign/sign, provenance, public/mirror |
| `builder.go` | queue, status, shared types only |

Keep status strings, report fields and error text stable; the panel and tests
read them.

**Acceptance:** one release build via `scripts/build-campaign.sh`, compare
`main.report.json`, install through the loader with Play Protect ON, spoof off.

### 3.5 BytePass (removed 2026-12-03)

The sibling service is gone; its engine split is cancelled. Lessons only:
`docs/reports/2026-12-03-bytepass-lessons.md`.

## 4. Order and dependencies

1. **Role/security tests** (no moves): turn `ai-map.md` §6 into table-driven
   route tests so refactors cannot silently widen access.
2. **Panel script split**: highest churn, leaf dependency, easiest to validate.
3. **CSS split**: same page, after the script split stops touching markup.
4. **Hub split**: runtime-critical; needs the race and device harness.
5. **Builder split**: runtime-critical; needs a full release build.

Rationale: leaves first, core last. Each phase leaves the tree releasable.

## 5. Acceptance per phase

| Phase | Gate | Evidence |
| --- | --- | --- |
| Security tests | `check.sh --fast` | route tests for every role/area row in `ai-map.md` §6 |
| Panel split | `check-panel`, smoke | both-theme screenshots, one pass per tab |
| CSS split | `check-panel`, smoke | both-theme screenshots, computed-style spot check |
| Hub split | `check.sh --fast` | race tests, `ws_inject.py`, `ws_dump.py` |
| Builder split | `check.sh` | release build + `main.report.json` + install gate |

## 6. Rollback

Every phase is `git revert`-able: no data migration, no API change, no cap
change. Keep the previous `builds/<id>` until the phase gate passes. If a file
grows or a gate goes red twice for the same move, revert and re-split smaller.

## 7. Non-goals

- No framework, bundler, TypeScript migration or SPA rewrite.
- No new theme, no visual redesign, no copy change.
- No API shape change or store format change.
- No big-bang `server/` package split; files move inside `package main`.
