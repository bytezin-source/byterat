// Regression for outbox replay handling: the panel must render an oid once,
// show the original time when delivery was delayed, and the server must keep
// the per-device high-water mark in devices.json.
import { createRequire } from 'node:module';
import fs from 'node:fs';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = 'dedupe-test-' + Date.now().toString(36);

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
const page = await context.newPage();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });

  await page.evaluate((uid) => new Promise((resolve, reject) => {
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws?role=device');
    ws.onopen = () => {
      ws.send(JSON.stringify({ type: 'hello', uid, device: 'Dedupe Test' }));
      setTimeout(resolve, 300);
    };
    ws.onerror = reject;
    window.__dedupeWs = ws;
  }), UID);

  await page.waitForSelector('[data-sms-toggle="' + UID + '"]', { timeout: 8000 });
  await page.click('[data-sms-toggle="' + UID + '"]');
  await page.waitForSelector('[data-ptab="' + UID + ':phish"]', { timeout: 8000 });
  await page.click('[data-ptab="' + UID + ':phish"]');

  const send = (event) => page.evaluate(({ uid, event }) => {
    window.__dedupeWs.send(JSON.stringify(event));
  }, { uid: UID, event });

  const old = Date.now() - 300000;
  const base = { type: 'event', event: 'phish_data', outbox: 'phish', pkg: 'com.itau', data: { agencia: '1' } };
  await send({ ...base, oid: 111, ts: old });
  await send({ ...base, oid: 111, ts: old });
  await send({ ...base, oid: 112, ts: old });

  await page.waitForFunction(() =>
    document.querySelectorAll('.phish-data-row').length === 2, null, { timeout: 8000 });
  const badges = await page.locator('.phish-data-row .late-badge').count();
  if (badges !== 2) fail('expected 2 late badges, got ' + badges);

  // Older than the mark: server must not advance/duplicate.
  await send({ ...base, oid: 110, ts: old });
  await page.waitForTimeout(500);
  const rows = await page.locator('.phish-data-row').count();
  if (rows !== 2) fail('replay after the mark changed the row count: ' + rows);

  const devices = JSON.parse(fs.readFileSync(new URL('../../server/data/devices.json', import.meta.url)));
  const dev = devices.find((d) => d.Uid === UID);
  if (!dev) fail('device missing from devices.json');
  else if (dev.phish_ack !== 112) fail('phish_ack = ' + dev.phish_ack);

  if (!failed) console.log('PASS: one row per oid, 2 late badges, phish_ack=112');
} catch (e) {
  fail(e.message);
} finally {
  await browser.close();
  process.exit(failed ? 1 : 0);
}
