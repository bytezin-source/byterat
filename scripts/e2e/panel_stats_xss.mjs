// Regression for P0-1 (stored XSS in the Statistics manufacturer chart and in
// the device-meta server list). Requires the live local panel and owner login.
// Run from anywhere with Node 24:
//   node scripts/e2e/panel_stats_xss.mjs
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';

function fail(msg) {
  console.error('FAIL: ' + msg);
  process.exitCode = 1;
}

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  const page = await context.newPage();
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });
  await page.waitForFunction(() => typeof window._renderStats === 'function');

  // 1) Manufacturer chart: the device name is split at the first space and
  //    interpolated into innerHTML. A raw payload would become a live <img>.
  const payload = '<img/src=x/onerror=window.__xss=1>';
  const chart = await page.evaluate((name) => {
    window.__xss = 0;
    window._renderStats([{ id: 'xss-device', device: name, online: true, battery: 50 }]);
    return {
      html: document.getElementById('stMfrChart').innerHTML,
      text: document.querySelector('#stMfrChart .st-bar-lbl')?.textContent || '',
      imgs: document.querySelectorAll('#stMfrChart img').length,
    };
  }, payload);
  await page.waitForTimeout(150);
  const xss = await page.evaluate(() => window.__xss);

  if (chart.imgs !== 0) fail(`chart parsed raw markup (${chart.imgs} <img> elements)`);
  if (!chart.html.includes('&lt;img')) fail('chart label is not HTML-escaped: ' + chart.html);
  if (chart.text.trim() !== payload) fail('chart label text was mangled: ' + JSON.stringify(chart.text));
  if (xss !== 0) fail('chart payload executed without escaping (window.__xss=' + xss + ')');

  // 2) Domain list in the device-meta modal: value goes into both a quoted
  //    attribute and a text node.
  const goodDomain = 'https://ok.example';
  const badDomain = 'https://evil.example/"><img src=x onerror=window.__xssDomains=1>';
  await page.route('**/api/devices/*/meta', (route) =>
    route.fulfill({ json: { custom_name: '', hidden_from: [] } }));
  await page.route('**/api/users', (route) => route.fulfill({ json: [] }));
  await page.route('**/api/domains', (route) =>
    route.fulfill({ json: { domains: [goodDomain, badDomain] } }));

  await page.evaluate(() => {
    window.__xssDomains = 0;
    return window.openDeviceMetaModal('xss-device');
  });
  await page.waitForFunction(() => document.querySelectorAll('.dsm-server-btn').length === 2);
  await page.waitForTimeout(150);

  const domains = await page.evaluate(() =>
    Array.from(document.querySelectorAll('.dsm-server-btn')).map((b) => ({
      url: b.dataset.dsmUrl,
      text: b.textContent.trim(),
      imgs: b.querySelectorAll('img').length,
    })));
  const xssDomains = await page.evaluate(() => window.__xssDomains);

  if (domains[0]?.url !== goodDomain) fail('good domain attribute changed: ' + JSON.stringify(domains[0]));
  if (domains[1]?.url !== badDomain) fail('bad domain attribute mangled: ' + JSON.stringify(domains[1]));
  if (domains[1]?.text !== badDomain.replace(/^https?:\/\//, '')) {
    fail('bad domain button text mangled: ' + JSON.stringify(domains[1]?.text));
  }
  if (domains.some((d) => d.imgs !== 0)) fail('domain text parsed raw markup');
  if (xssDomains !== 0) fail('domain payload executed without escaping (window.__xssDomains=' + xssDomains + ')');

  await page.evaluate(() => window.closeDeviceMetaModal());
  if (!process.exitCode) console.log('panel XSS regression OK');
} catch (err) {
  fail(err.stack || String(err));
} finally {
  await browser.close();
}
