#!/usr/bin/env node
/**
 * Regression: a keylog re-render must not move the row the operator is reading.
 *
 * The feed prepends entries and rebuildResult() replaces innerHTML. Without an
 * anchor a new key shifts every row up by one (f5 became f4), which looked like
 * "the panel scrolls by itself". The rebuild now pins the first visible row by
 * data-at; at the top it still follows new entries.
 */
import { createRequire } from 'node:module';
import { setTimeout as sleep } from 'node:timers/promises';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BYTERAT_BASE || 'http://127.0.0.1:8080';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = 'scroll-test-' + Date.now().toString(36);

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
const page = await context.newPage();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

function firstVisibleRow(uid) {
  return page.evaluate((id) => {
    const box = document.getElementById('sms-result-' + id);
    if (!box) return null;
    const top = box.getBoundingClientRect().top;
    const row = Array.from(box.querySelectorAll('.kl-row'))
      .find((el) => el.getBoundingClientRect().bottom > top + 2);
    return {
      text: row ? row.querySelector('.kl-text')?.textContent : null,
      scrollTop: box.scrollTop,
      scrollHeight: box.scrollHeight,
    };
  }, uid);
}

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: 'owner', password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });

  await page.evaluate((uid) => new Promise((resolve, reject) => {
    const proto = location.protocol === 'https:' ? 'wss://' : 'ws://';
    const ws = new WebSocket(proto + location.host + '/ws?role=device');
    ws.onopen = () => {
      ws.send(JSON.stringify({ type: 'hello', uid, device: 'Scroll Test' }));
      setTimeout(resolve, 300);
    };
    ws.onerror = reject;
    window.__scrollWs = ws;
  }), UID);

  await page.waitForSelector('[data-sms-toggle="' + UID + '"]', { timeout: 10000 });
  await page.click('[data-sms-toggle="' + UID + '"]');

  const sendKey = (text) => page.evaluate(({ uid, text }) => {
    window.__scrollWs.send(JSON.stringify({
      type: 'event', event: 'keylog', at: new Date().toISOString(),
      pkg: 'com.teste.app', field: 'pin', text,
    }));
  }, { uid: UID, text });

  for (let i = 0; i < 40; i++) await sendKey('texto ' + i);
  await sleep(1000);

  await page.evaluate((id) => {
    const st = stateFor(id);
    st.tab = 'keylog';
    rebuildResult(id);
    const box = document.getElementById('sms-result-' + id);
    box.scrollTop = 400;
  }, UID);
  await sleep(300);

  const before = await firstVisibleRow(UID);
  if (!before || !before.text) throw new Error('keylog list did not render');
  if (before.scrollTop < 100) throw new Error('list did not scroll: ' + before.scrollTop);

  await sendKey('nova tecla');
  await sleep(500);
  const after = await firstVisibleRow(UID);
  if (after.text !== before.text) fail(`anchor moved: ${before.text} -> ${after.text}`);
  if (after.scrollTop === 0) fail('scroll position reset to the top while reading');

  // At the top the feed must keep following the newest entry.
  await page.evaluate((id) => { document.getElementById('sms-result-' + id).scrollTop = 0; }, UID);
  await sleep(200);
  await sendKey('mais nova');
  await sleep(500);
  const atTop = await firstVisibleRow(UID);
  if (atTop.scrollTop !== 0) fail('feed did not follow at the top: scrollTop=' + atTop.scrollTop);
  if (atTop.text !== 'mais nova') fail('newest row is not visible at the top: ' + atTop.text);

  if (!failed) console.log('PASS: reading position kept, top follows new keys');
} catch (e) {
  fail(e.message);
} finally {
  await browser.close();
  process.exit(failed ? 1 : 0);
}
