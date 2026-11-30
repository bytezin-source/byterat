// Regression for the BTMOB injection catalog: open a device's phish tab, pick
// a screen through the catalog, and confirm the page's Android.returnResult()
// reaches the preview submit log with the typed values.
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
// Deleted devices are banned by UID; a fresh one keeps the test repeatable.
const UID = 'cat-test-' + Date.now().toString(36);

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
const page = await context.newPage();
page.on('dialog', (d) => d.accept());
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });

  // Register a throwaway device so the inject panel has a card.
  await page.evaluate((uid) => new Promise((resolve, reject) => {
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws?role=device');
    ws.onopen = () => {
      ws.send(JSON.stringify({ type: 'hello', uid, device: 'Catalog Test' }));
      setTimeout(resolve, 300);
    };
    ws.onerror = reject;
    window.__catWs = ws;
  }), UID);

  await page.waitForSelector('[data-sms-toggle="' + UID + '"]', { timeout: 8000 });
  await page.click('[data-sms-toggle="' + UID + '"]');
  await page.waitForSelector('[data-ptab="' + UID + ':phish"]', { timeout: 8000 });
  await page.click('[data-ptab="' + UID + ':phish"]');

  const select = '[data-bank-cat="' + UID + '"]';
  await page.waitForSelector(select, { timeout: 10000 });
  await page.waitForFunction((sel) => document.querySelectorAll(sel + ' option').length > 20, select);

  await page.fill('[data-bank-filter="' + UID + '"]', 'itau');
  await page.waitForFunction((sel) => document.querySelectorAll(sel + ' option').length === 2, select);
  await page.selectOption(select, 'com.itau.empresas');

  await page.waitForFunction((uid) => {
    const ta = document.querySelector('[data-phish-html="' + uid + '"]');
    return ta && ta.value.length > 1000;
  }, UID, { timeout: 10000 });

  await page.click('[data-phish-preview="' + UID + '"]');
  const frame = page.frameLocator('#injectPreviewFrame');
  await frame.locator('#agencia').waitFor({ timeout: 8000 });
  await frame.locator('#agencia').fill('1234');
  await frame.locator('#conta').fill('987654');
  await frame.locator('input[value="acessar"]').click();

  await page.waitForFunction(() => {
    const el = document.getElementById('injectPreviewSubmitData');
    return el && el.textContent.includes('1234') && el.textContent.includes('987654');
  }, null, { timeout: 8000 });
} finally {
  await page.evaluate(() => { try { window.__catWs && window.__catWs.close(); } catch (e) {} }).catch(() => {});
  await browser.close();
}

if (failed) process.exitCode = 1;
else console.log('injection catalog regression OK');
