#!/usr/bin/env node
/**
 * Regression: panel wheel scrolling must not wedge gesture injection.
 *
 * Old behaviour: every wheel event fired a synthetic swipe; bursts cancelled the
 * gesture in flight and later swipes silently failed while still logging
 * "injected:true". Now wheel events are coalesced into the `scroll` command,
 * which uses ACTION_SCROLL_* on the node under the pointer (swipe is only the
 * fallback), and GestureInjector serializes any remaining gestures.
 *
 * Flow: fresh Settings screen -> open the viewer -> wheel burst down/up -> assert
 * both directions moved the list and `scroll` commands were used -> click a tile
 * through the viewer to prove the injector is still alive.
 */
import { createRequire } from 'node:module';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BYTERAT_BASE || 'http://127.0.0.1:8080';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = process.env.DEVUID || readFileSync('/tmp/opencode/devuid.txt', 'utf8').trim();
const ADB = ['-s', process.env.ADB_SERIAL || 'emulator-5554'];

function adb(...args) {
  return execFileSync('adb', [...ADB, 'shell', ...args], { encoding: 'utf8' });
}

function texts() {
  adb('uiautomator', 'dump', '/sdcard/u.xml');
  const xml = adb('cat', '/sdcard/u.xml');
  return [...xml.matchAll(/text="([^"]+)"/g)].map((m) => m[1]).filter((t) => t !== 'Search Settings');
}

function boundsOf(label) {
  const xml = adb('cat', '/sdcard/u.xml');
  const escaped = label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp('text="' + escaped + '"[^>]*bounds="\\[(\\d+),(\\d+)\\]\\[(\\d+),(\\d+)\\]"');
  const m = xml.match(re);
  if (!m) return null;
  const [, l, t, r, b] = m.map(Number);
  return { x: (l + r) / 2, y: (t + b) / 2 };
}

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  adb('am', 'force-stop', 'com.android.settings');
  adb('am', 'start', '-a', 'android.settings.SETTINGS');
  await sleep(2500);

  const login = await context.request.post(BASE + '/api/login', {
    data: { login: 'owner', password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  const page = await context.newPage();
  page.on('pageerror', (e) => fail('page error: ' + e.message));
  await page.addInitScript(() => {
    window.__sent = [];
    const send = WebSocket.prototype.send;
    WebSocket.prototype.send = function (data) {
      try { window.__sent.push(JSON.parse(data)); } catch (_) {}
      return send.call(this, data);
    };
  });
  await page.goto(BASE + '/#devices');
  await page.waitForSelector('[data-sms-toggle="' + UID + '"]', { timeout: 20000 });
  await page.click('[data-sms-toggle="' + UID + '"]');
  await page.waitForSelector('[data-screen="' + UID + '"]', { state: 'attached', timeout: 15000 });
  await page.evaluate((uid) => document.querySelector('[data-screen="' + uid + '"]').click(), UID);
  await page.waitForSelector('#screenOverlay:not([hidden])', { timeout: 10000 });
  await sleep(3500);

  const box = await page.locator('#screenCanvas').boundingBox();
  if (!box) throw new Error('screen canvas missing');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);

  const before = await texts();
  for (let i = 0; i < 10; i++) { await page.mouse.wheel(0, 120); await sleep(40); }
  await sleep(2200);
  const afterDown = await texts();
  if (before.join('|') === afterDown.join('|')) fail('wheel down did not move the list');

  for (let i = 0; i < 10; i++) { await page.mouse.wheel(0, -120); await sleep(40); }
  await sleep(2200);
  const afterUp = await texts();
  if (afterDown.join('|') === afterUp.join('|')) fail('wheel up did not move the list back');

  const sent = await page.evaluate(() => window.__sent);
  const scrolls = sent.filter((m) => m.action === 'scroll').length;
  if (!scrolls) fail('no scroll command was sent by the wheel handler');

  // The viewer must still deliver taps after the burst (the old wedge left the
  // service reporting injected:true with nothing moving).
  let target = null;
  for (let i = 0; i < 4 && !target; i++) {
    await texts();
    for (const label of ['Network &amp; internet', 'Connected devices', 'Apps', 'Notifications', 'Battery']) {
      target = boundsOf(label);
      if (target) break;
    }
    if (!target) {
      for (let j = 0; j < 4; j++) { await page.mouse.wheel(0, -120); await sleep(60); }
      await sleep(900);
    }
  }
  if (!target) {
    fail('no tappable Settings row visible after scrolling: ' + afterUp.join(' | '));
  } else {
    await page.mouse.click(
      box.x + (target.x / 1080) * box.width,
      box.y + (target.y / 2400) * box.height,
    );
    await sleep(2000);
    const afterTap = await texts();
    if (afterTap.join('|') === afterUp.join('|')) fail('tap after wheel burst did not open a Settings page');
  }

  if (!failed) console.log('PASS: wheel scrolls both directions via scroll commands, tap still works');
} catch (e) {
  fail(e.message);
} finally {
  await browser.close();
  process.exit(failed ? 1 : 0);
}
