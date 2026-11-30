// Regression for P-05: the panel CSP must allow what the pages actually use
// (inline scripts/handlers, Leaflet, Google Fonts, OSM tiles, same-origin WS)
// without emitting violations. Requires the live local server.
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
const violations = [];
await context.addInitScript(() => {
  window.__csp = [];
  document.addEventListener('securitypolicyviolation', (e) => {
    window.__csp.push({ directive: e.violatedDirective, blocked: e.blockedURI });
  });
});

let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

async function visit(path, waitMs) {
  const page = await context.newPage();
  await page.goto(BASE + path, { waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(waitMs);
  const found = await page.evaluate(() => window.__csp || []);
  for (const v of found) violations.push({ path, ...v });
  return page;
}

try {
  await visit('/login', 500);
  await visit('/landing', 1200);

  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  const panel = await visit('/', 2500);
  await panel.evaluate(() => new Promise((resolve) => {
    const img = new Image();
    img.onload = img.onerror = resolve;
    img.src = 'https://a.tile.openstreetmap.org/0/0/0.png';
  }));
  await panel.waitForTimeout(300);
  const late = await panel.evaluate(() => window.__csp || []);
  for (const v of late) violations.push({ path: '/', ...v });

  const header = await context.request.get(BASE + '/login');
  const csp = header.headers()['content-security-policy'] || '';
  if (!csp.includes("default-src 'self'")) fail('missing or weakened CSP header');
  if (csp.includes("script-src 'none'")) fail('script-src disabled');
} finally {
  await browser.close();
}

if (violations.length) {
  for (const v of violations) {
    fail(`${v.path}: ${v.directive} blocked ${v.blocked}`);
  }
} else if (!failed) {
  console.log('panel CSP smoke OK');
}

if (failed) process.exitCode = 1;
