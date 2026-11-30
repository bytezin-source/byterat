// Usability regression for the Compilação tab: validation before enqueue,
// focus, disabled/progress states and the success focus target.
import { createRequire } from 'node:module';

const requireFromTmp = createRequire('/tmp/opencode/');
const { chromium } = requireFromTmp('playwright');

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';

const browser = await chromium.launch({ headless: true });
const context = await browser.newContext();
const page = await context.newPage();
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };
let posts = 0;
let lastBody = '';

try {
  const login = await context.request.post(BASE + '/api/login', {
    data: { login: 'owner', password: PASSWORD },
  });
  if (!login.ok()) throw new Error('login HTTP ' + login.status());

  await page.route('**/api/campaigns', (route) => route.fulfill({
    json: [{ id: 'camp_c1', name: 'Campanha um', package: 'com.test.one', cert_sha256: 'abcd', build_count: 0, next_version_code: 1 }],
  }));
  await page.route('**/api/build', async (route) => {
    posts++;
    lastBody = route.request().postData() || '';
    await route.fulfill({ json: { id: 'b1' } });
  });
  await page.route('**/api/build/status**', (route) => route.fulfill({ json: { status: 'done', ui_theme: 'default' } }));

  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });
  await page.click('.nav-item[data-page="build"]');
  await page.waitForSelector('#buildForm', { state: 'visible' });
  await page.waitForFunction(() => document.getElementById('campaignSelect').value === 'camp_c1');
  await page.click('#buildBtn');

  // Empty name is rejected before any request, and the field is focused.
  await page.waitForFunction(() => document.getElementById('errorText').style.display === 'block');
  const nameError = await page.textContent('#errorText');
  if (!/nome do aplicativo/i.test(nameError)) fail('mensagem de nome: ' + nameError);
  if (await page.evaluate(() => document.activeElement.id) !== 'nameInput') fail('foco não foi para #nameInput');
  if (posts !== 0) fail('enfileirou com nome vazio');

  await page.fill('#nameInput', 'App teste');
  await page.evaluate(() => {
    document.getElementById('antiUninstallToggle').checked = true;
    document.getElementById('netRescueToggle').checked = true;
  });
  await page.evaluate(() => {
    const el = document.getElementById('webviewToggle');
    el.checked = true;
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await page.click('#buildBtn');
  await page.waitForFunction(() => /URL/i.test(document.getElementById('errorText').textContent || ''));
  if (await page.evaluate(() => document.activeElement.id) !== 'webviewUrlInput') fail('foco não foi para a URL');

  await page.fill('#webviewUrlInput', 'https://example.com');
  await page.evaluate(() => {
    const el = document.getElementById('weightToggle');
    el.checked = true;
    el.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await page.fill('#weightInput', '0');
  await page.click('#buildBtn');
  await page.waitForFunction(() => /peso/i.test(document.getElementById('errorText').textContent || ''));
  if (await page.evaluate(() => document.activeElement.id) !== 'weightInput') fail('foco não foi para o peso');
  if (posts !== 0) fail('enfileirou com peso inválido');

  await page.fill('#weightInput', '7');
  await page.click('#buildBtn');
  await page.waitForSelector('#downloadRow', { state: 'visible' });
  if (posts !== 1) fail('esperava um POST, obteve ' + posts);
  if (!lastBody.includes('weight_mb')) fail('peso não foi enviado: ' + lastBody);
  if (!lastBody.includes('webview_url')) fail('URL da WebView não foi enviada');
  if (!lastBody.includes('anti_uninstall')) fail('opção anti-uninstall não foi enviada');
  if (!lastBody.includes('net_rescue')) fail('opção de resgate de rede não foi enviada');
  const focusId = await page.evaluate(() => document.activeElement.id);
  if (focusId !== 'loaderLink') fail('foco de sucesso não foi para o download: ' + focusId);
  if (await page.isEnabled('#buildBtn') === false) fail('botão continuou desabilitado após concluir');
  if ((await page.textContent('#buildBtn')).trim() !== 'Compilar') fail('texto do botão não voltou ao normal');
} finally {
  await browser.close();
}

if (failed) process.exitCode = 1;
else console.log('panel build usability OK');
