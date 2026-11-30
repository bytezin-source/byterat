#!/usr/bin/env node
/**
 * ByteRat panel capture-studio E2E.
 *
 * Flow (real panel selectors from server/panel/index.html):
 *   1. login page -> POST /api/login via the form
 *   2. open the device card and the Phishing top tab
 *   3. click [data-studio] (openStudio -> ws command dump_tree)
 *   4. wait for #studioBoxes boxes and click a node, asserting #studioSelector
 *   5. click #studioReload and confirm a second capture renders
 *   6. run axe-core against the open studio modal
 *
 * Requires the accessibility service. The target app (Settings by default) is
 * brought to the foreground and its focus is polled before every capture.
 *
 * Usage: nvm use 24 && node studiotest.mjs [--pkg com.android.settings]
 */
import { readFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from 'playwright';
import axe from 'axe-core';

const BASE = process.env.BYTERAT_BASE || 'http://127.0.0.1:8080';
const USER = 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = process.env.DEVUID || readFileSync(new URL('./devuid.txt', import.meta.url), 'utf8').trim();
const SERIAL = process.env.ADB_SERIAL || 'emulator-5554';
const argv = process.argv.slice(2);
const strictAxe = argv.includes('--strict-axe');
const noLaunch = argv.includes('--no-launch');
const pkgIdx = argv.indexOf('--pkg');
const PKG = pkgIdx >= 0 ? argv[pkgIdx + 1] : 'com.android.settings';

const log = (...a) => console.error('[studiotest]', ...a);

function adb(...args) {
  return execFileSync('adb', ['-s', SERIAL, ...args], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
}

function launchTarget() {
  if (noLaunch) return;
  adb('shell', 'pm', 'path', PKG);
  if (PKG === 'com.android.settings') {
    adb('shell', 'am', 'start', '-a', 'android.settings.SETTINGS', '--activity-clear-top');
  } else {
    adb('shell', 'monkey', '-p', PKG, '-c', 'android.intent.category.LAUNCHER', '1');
  }
}

function foregroundPkg() {
  try {
    const out = adb('shell', 'dumpsys', 'window');
    const m = out.match(/mCurrentFocus=Window\{\S+ \S+ ([\w.]+)\//);
    return m ? m[1] : '';
  } catch {
    return '';
  }
}

/** Poll until the target is focused; the device app can pop itself forward. */
async function ensureTarget(timeout = 20000) {
  if (noLaunch) return;
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    const fg = foregroundPkg();
    if (fg === PKG) return;
    if (fg.startsWith('com.google.android.inputmethod') ||
        fg.startsWith('com.android.inputmethod')) {
      try { adb('shell', 'input', 'keyevent', '4'); } catch {}
    }
    launchTarget();
    for (let i = 0; i < 10; i++) {
      await sleep(300);
      if (foregroundPkg() === PKG) return;
    }
  }
  throw new Error(`target ${PKG} is not foreground (current ${foregroundPkg() || 'unknown'})`);
}

async function nodes(page) {
  return page.evaluate(() =>
    eval('typeof studio !== "undefined" && studio.nodes ? studio.nodes : []'));
}

async function waitCapture(page, timeout = 20000) {
  await page.waitForFunction(
    () => document.querySelectorAll('#studioBoxes > div').length > 0,
    null, { timeout },
  );
  const list = await nodes(page);
  if (!list.length) throw new Error('capture produced no boxes');
  return list;
}

async function captureWithRetry(page, sent) {
  for (let attempt = 1; attempt <= 3; attempt++) {
    try {
      if (sent) await page.click('#studioReload');
      sent = true;
      const list = await waitCapture(page);
      const pkgs = new Set(list.map(n => n.pkg).filter(Boolean));
      if (pkgs.has(PKG)) return list;
      log(`capture ${attempt}: wrong package ${[...pkgs].join(', ') || 'none'}`);
      await ensureTarget();
      await sleep(500);
    } catch (err) {
      log(`capture ${attempt}: ${err.message}`);
      await ensureTarget();
      await sleep(500);
    }
  }
  throw new Error(`no capture of ${PKG} after 3 attempts`);
}

async function pickSelector(page) {
  // studio.nodes and the DOM boxes share the same order (drawStudioBoxes walks
  // studio.nodes). Prefer resource-id, then text, then content-desc; class/bounds
  // is the panel's last-resort selector.
  const list = await nodes(page);
  const ranked = list
    .map((n, i) => ({ i, n, rank: n.id ? 0 : n.txt ? 1 : n.dsc ? 2 : 3 }))
    .filter(x => x.rank < 3 && x.n.pkg === PKG)
    .sort((a, b) => a.rank - b.rank);
  const order = ranked.length ? ranked.map(x => x.i) : list.map((_, i) => i);
  for (const i of order) {
    // Direct DOM click: boxes overlap, so a coordinate click can land on a
    // parent/child with a weaker selector than the chosen node.
    await page.evaluate(
      idx => document.querySelectorAll('#studioBoxes > div')[idx].click(), i);
    const value = (await page.locator('#studioSelector').inputValue()).trim();
    if (!value) continue;
    if (!/^[\w.-]+\s+(resource-id|text|content-desc|class)=/.test(value)) {
      throw new Error(`malformed selector: ${value}`);
    }
    if (value.includes(PKG)) return value;
  }
  return (await page.locator('#studioSelector').inputValue()).trim();
}

let browser;
let page;
try {
  if (!noLaunch) {
    await ensureTarget();
    log(`launched ${PKG}`);
  }

  browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({ viewport: { width: 1440, height: 1100 } });
  page = await context.newPage();
  const consoleErrors = [];
  page.on('console', m => { if (m.type() === 'error') consoleErrors.push(m.text()); });
  page.on('pageerror', e => consoleErrors.push(String(e)));

  await page.goto(BASE + '/login', { waitUntil: 'domcontentloaded' });
  await page.fill('#login', USER);
  await page.fill('#password', PASSWORD);
  await page.click('#submitBtn');
  await page.waitForURL(BASE + '/', { timeout: 20000 });

  await page.waitForSelector(`[data-sms-toggle="${UID}"]`, { timeout: 25000 });
  await page.click(`[data-sms-toggle="${UID}"]`);
  await page.waitForSelector(`[data-ptab="${UID}:phish"]`, { timeout: 15000 });
  await page.click(`[data-ptab="${UID}:phish"]`);
  await page.waitForSelector(`[data-studio="${UID}"]`, { timeout: 15000 });

  await ensureTarget();
  await page.click(`[data-studio="${UID}"]`);
  const modal = page.locator('#studioModal');
  await modal.waitFor({ state: 'visible', timeout: 10000 });
  if ((await page.locator('#studioSub').textContent())?.trim() !== UID) {
    throw new Error('studio opened for the wrong device');
  }

  let list = await captureWithRetry(page, true);
  log(`first capture rendered ${list.length} boxes`);

  const selector = await pickSelector(page);
  if (!selector) throw new Error('empty selector after clicking a box');
  if (!selector.includes(PKG)) {
    throw new Error(`selector does not contain ${PKG}: ${selector}`);
  }
  log(`selector: ${selector}`);

  // Recapture uses the same protocol through #studioReload.
  await ensureTarget();
  list = await captureWithRetry(page, false);
  const second = await pickSelector(page);
  if (!second) throw new Error('empty selector after recapture');
  log(`recapture rendered ${list.length} boxes`);

  const shotOk = await page.evaluate(() => {
    const img = document.getElementById('studioShot');
    return !!(img && img.naturalWidth > 0);
  });
  if (!shotOk) log('warning: no screenshot (FLAG_SECURE or capture failed)');

  // Accessibility audit of the studio only; informational unless --strict-axe.
  await page.addScriptTag({ content: axe.source });
  const axeResult = await page.evaluate(async () => {
    const res = await window.axe.run(document.getElementById('studioModal'), {
      runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] },
    });
    return res.violations.map(v => ({ id: v.id, impact: v.impact, nodes: v.nodes.length }));
  });
  log(`axe violations: ${axeResult.length ? JSON.stringify(axeResult) : 'none'}`);
  const serious = axeResult.filter(v => v.impact === 'serious' || v.impact === 'critical');
  if (strictAxe && serious.length) {
    throw new Error(`axe serious/critical: ${JSON.stringify(serious)}`);
  }

  console.log(JSON.stringify({
    ok: true, uid: UID, pkg: PKG, boxes: list.length,
    selector, screenshot: shotOk, axe_serious: serious.length,
  }, null, 2));

  await page.locator('#studioModal').click({ position: { x: 4, y: 4 } });
  await modal.waitFor({ state: 'hidden', timeout: 5000 });
  log('studio closed');
} catch (err) {
  log('FAILED:', err?.stack || err);
  if (page) {
    try { await page.screenshot({ path: '/tmp/opencode/studiotest-failure.png', fullPage: true }); } catch {}
  }
  process.exitCode = 1;
} finally {
  if (browser) await browser.close();
}
