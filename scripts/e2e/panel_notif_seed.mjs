#!/usr/bin/env node
/**
 * Regression: a curtain read must not report an unavailable listener as
 * "no notifications".
 *
 * The fake device answers `read_notifs` with a failure, then with an empty
 * success, then with one item. The panel must show the reason, then
 * "nenhuma notificação ativa", then the imported count — the hub used to
 * swallow the whole answer when the array was empty.
 */
import { createRequire } from 'node:module';
import { setTimeout as sleep } from 'node:timers/promises';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BYTERAT_BASE || 'http://127.0.0.1:8080';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = 'notif-seed-' + Date.now().toString(36);

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
const page = await context.newPage();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: 'owner', password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });

  await page.evaluate((uid) => new Promise((resolve, reject) => {
    window.__uid = uid;
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws?role=device');
    window.__notifWs = ws;
    ws.onopen = () => {
      ws.send(JSON.stringify({ type: 'hello', uid, device: 'Notif Seed' }));
      window.__notifReply = { ok: false, error: 'listener_disconnected', notifs: [] };
      ws.onmessage = (ev) => {
        let msg;
        try { msg = JSON.parse(ev.data); } catch (_) { return; }
        if (msg.action !== 'read_notifs') return;
        if (window.__silent) return;
        setTimeout(() => {
          ws.send(JSON.stringify({
            type: 'event', event: 'notif_list', ok: window.__notifReply.ok,
            error: window.__notifReply.error || '', notifs: window.__notifReply.notifs,
          }));
        }, 150);
      };
      setTimeout(resolve, 300);
    };
    ws.onerror = reject;
  }), UID);

  await page.waitForSelector('[data-sms-toggle="' + UID + '"]', { timeout: 10000 });
  await page.click('[data-sms-toggle="' + UID + '"]');
  await page.waitForSelector('[data-data-tab="' + UID + ':notifs"]', { timeout: 10000 });
  await page.click('[data-data-tab="' + UID + ':notifs"]');

  const read = () => page.click('[data-notif-read="' + UID + '"]');

  const settled = (ok, count) => page.waitForFunction(({ uid, ok, count }) => {
    const st = window._stateFor(uid);
    return st.notifSeedLoading === false && st.notifSeed && st.notifSeed.ok === ok && st.notifSeed.count === count;
  }, { uid: UID, ok, count }, { timeout: 8000 });

  await read();
  await settled(false, 0);
  const errorBox = await page.waitForSelector('.notif-seed-error', { timeout: 8000 });
  const errorText = await errorBox.textContent();
  if (!/Ouvinte de notificação desconectado/.test(errorText)) {
    fail('disconnected listener not explained: ' + errorText);
  }

  await page.evaluate(() => { window.__notifReply = { ok: true, error: '', notifs: [] }; });
  await read();
  await settled(true, 0);
  const emptyBox = await page.waitForSelector('.notif-seed-ok', { timeout: 8000 });
  const emptyText = await emptyBox.textContent();
  if (!/nenhuma notificação elegível/.test(emptyText)) {
    fail('empty success not reported: ' + emptyText);
  }

  await page.evaluate(() => {
    window.__notifReply = {
      ok: true, error: '',
      notifs: [{ pkg: 'com.banco.teste', app: 'Banco', title: 'Pix recebido', text: 'R$ 10,00', ts: Date.now() }],
    };
  });
  await read();
  await settled(true, 1);
  const oneBox = await page.waitForSelector('.notif-seed-ok', { timeout: 8000 });
  const oneText = await oneBox.textContent();
  if (!/1 notificações lidas/.test(oneText)) fail('imported count missing: ' + oneText);

  // A silent device must not leave the button disabled forever: the panel times out.
  await page.evaluate(() => { window.__silent = true; });
  await read();
  const timedOut = await page.waitForSelector('.notif-seed-error', { timeout: 20000 });
  const timedOutText = await timedOut.textContent();
  if (!/não respondeu a tempo/.test(timedOutText)) fail('timeout not reported: ' + timedOutText);
  if (await page.locator('[data-notif-read="' + UID + '"]').isDisabled()) fail('read button stayed disabled after timeout');

  // notif_seeded alone also ends the loading state.
  await page.evaluate(() => { window.__silent = true; });
  await read();
  await page.evaluate(() => window.__notifWs.send(JSON.stringify({ type: 'event', event: 'notif_seeded', id: window.__uid })));
  await page.waitForFunction((uid) => window._stateFor(uid).notifSeedLoading === false, UID, { timeout: 5000 });
  if (await page.locator('[data-notif-read="' + UID + '"]').isDisabled()) fail('seeded did not re-enable the button');

  if (!failed) console.log('PASS: unavailable, empty, imported, timeout and seeded states are distinguished');
} catch (e) {
  fail(e.message);
} finally {
  await browser.close();
  process.exit(failed ? 1 : 0);
}
