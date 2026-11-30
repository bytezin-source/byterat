// Regression for P-04: the panel can delete a campaign and surfaces the 409
// raised while a build is running. Requires the live local panel.
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const LOGIN = process.env.OWNER_LOGIN || 'owner';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
const page = await context.newPage();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };
let deletes = 0;
let campaigns = [{ id: 'camp_c1', name: 'Campanha um', package: 'com.test.one', cert_sha256: 'abcd', build_count: 0, next_version_code: 1 }];

page.on('dialog', (d) => d.accept());

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: LOGIN, password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  await page.route('**/api/campaigns', (route) => route.fulfill({ json: campaigns }));
  await page.route('**/api/campaigns/camp_c1', (route) => {
    deletes++;
    // First attempt simulates a build in progress; the second succeeds.
    if (deletes === 1) {
      return route.fulfill({ status: 409, json: { error: 'campanha com compilação em andamento' } });
    }
    campaigns = [];
    return route.fulfill({ json: { ok: '1' } });
  });

  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });
  await page.click('.nav-item[data-page="build"]');
  await page.waitForSelector('#buildForm', { state: 'visible' });
  await page.waitForFunction(() => document.querySelectorAll('#campaignSelect option').length > 0
    && document.getElementById('campaignSelect').value === 'camp_c1');

  await page.click('#campaignDeleteBtn');
  await page.waitForFunction(() => (document.getElementById('errorText').textContent || '').includes('compilação'));
  if (deletes !== 1) fail(`expected one DELETE before retry, got ${deletes}`);

  await page.click('#campaignDeleteBtn');
  await page.waitForFunction(() => document.querySelectorAll('#campaignSelect option').length === 1
    && document.getElementById('campaignSelect').value === '');
  if (deletes !== 2) fail(`expected DELETE retry, got ${deletes}`);
  const emptyText = await page.textContent('#campaignSelect');
  if (!emptyText.includes('Nenhuma campanha')) fail('select was not reloaded empty: ' + emptyText);
  if (!(await page.isDisabled('#campaignDeleteBtn'))) {
    fail('delete button stayed enabled with no campaigns');
  }
} finally {
  await browser.close();
}

if (failed) process.exitCode = 1;
else console.log('panel campaign delete regression OK');
