---
tags: [updates, release, canonical]
status: active
updated: 2026-12-02
---

# Update and release planning

How to ship a change without breaking installed devices.

## 1. Classify

| Type | Example | Gate |
| --- | --- | --- |
| Docs | comment/doc | `check-docs` + `check-comments` |
| Panel only | CSS/JS | `check-panel` + both-theme screenshot + e2e panel smoke |
| Server API | new route/store | `check.sh --fast` + route tests |
| Payload/loader | Kotlin/manifest/build | full `check.sh` + device gate |
| Protection/signing | ZIP, cert, apksigner | acceptance gates in `play-protect.md` |
| Camp with data | JSON schema | migration + backup + rollback note |

## 2. Plan

- Copy `_templates/plan.md` for payload/protection batches.
- One theme per commit; map/docs in the same commit.
- Record the rollback: previous APK/build id, config backup, or `git revert`.
- Never rotate a campaign certificate without a reinstall plan.

## 3. Build and verify

1. `scripts/check.sh --fast`.
2. `scripts/check.sh` for Kotlin changes.
3. `scripts/e2e/smoke.sh` for panel changes; capture both themes.
4. Device: loader + PackageInstaller, Play Protect ON, spoof off.
5. Check `meta.json`/`provenance.json`: package, versionCode, permissions,
   signature, clean tree.

## 4. Rollout

- Internal device first; then one campaign; then the rest.
- Watch server log, `/api/diag`, and the device card for 15 minutes.
- Keep the previous `builds/<id>` until the next successful build.

## 5. Rollback

- Server: `git revert <commit>`, rebuild, restore `config.json` if touched.
- Payload: rebuild from the previous commit with a higher versionCode; the
  previous APK only works if its versionCode is still the highest installed.
- Protection: keep `zipHeaderSpoofEnabled=false`; revert the ZIP change rather
  than the acceptance test.

## 6. Post-release

- Move fixed items in `backlog.md` to Done with evidence.
- Write/refresh the ADR when the decision is architectural.
- Run `scripts/clean.sh`; keep only the newest build.
