// Regression for P-06: only the phish preview frame may feed the submit log.
// Requires the live local panel and owner login. Run with Node 24:
//   node scripts/e2e/panel_preview_message.mjs
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  const page = await context.newPage();
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });

  // A message posted by the panel window itself (not the preview frame) must
  // be ignored: otherwise any opener/page can spoof the submit log.
  await page.evaluate(() => {
    document.getElementById('injectPreviewSubmitLog').style.display = 'none';
    document.getElementById('injectPreviewSubmitData').textContent = '';
    window.postMessage({ type: 'phish_preview_submit', data: { evil: true } }, '*');
  });
  await page.waitForTimeout(200);
  const spoofed = await page.evaluate(() => ({
    shown: getComputedStyle(document.getElementById('injectPreviewSubmitLog')).display !== 'none',
    data: document.getElementById('injectPreviewSubmitData').textContent,
  }));
  if (spoofed.shown) fail('message from the panel window was accepted');
  if (spoofed.data.includes('evil')) fail('spoofed payload reached the log box');

  // A real submit from inside the sandboxed preview frame must still arrive.
  await page.evaluate(() => new Promise((resolve) => {
    const frame = document.getElementById('injectPreviewFrame');
    frame.addEventListener('load', resolve, { once: true });
    frame.srcdoc = '<script>parent.postMessage({type:"phish_preview_submit",data:{ok:true}},"*")<\/script>';
  }));
  await page.waitForTimeout(300);
  const real = await page.evaluate(() => ({
    shown: getComputedStyle(document.getElementById('injectPreviewSubmitLog')).display !== 'none',
    data: document.getElementById('injectPreviewSubmitData').textContent,
  }));
  if (!real.shown) fail('preview frame submit was ignored');
  if (!real.data.includes('"ok": true')) fail('preview frame payload missing: ' + real.data);
} finally {
  await browser.close();
}

if (failed) process.exitCode = 1;
else console.log('panel preview message regression OK');
