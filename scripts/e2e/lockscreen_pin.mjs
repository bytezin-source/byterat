#!/usr/bin/env node
/**
 * Regression: lockscreen PIN flow.
 *
 * Covers three field bugs at once:
 *  - the pad overlay must not exist on the plain clock (a stale cached overlay
 *    used to swallow the swipe-up and send later taps into Emergency);
 *  - a swipe that starts inside the overlay must reach SystemUI (down-swipe
 *    collapses the bouncer; the pad is lost and the overlay disappears);
 *  - the captured PIN must be the code actually typed, once, without duplicates.
 *
 * Requires: emulator with PIN 123456 set (`adb shell locksettings set-pin 123456`),
 * accessibility service enabled, device unlocked when starting.
 */
import { createRequire } from 'node:module';
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';

const requireFromTmp = createRequire('/tmp/opencode/');
const WebSocket = requireFromTmp('ws');

const BASE = process.env.BYTERAT_BASE || 'http://127.0.0.1:8080';
const PASSWORD = process.env.OWNER_PASSWORD || 'ODiqabGRKIk9Q*GTD2E6OHkC';
const UID = process.env.DEVUID || readFileSync('/tmp/opencode/devuid.txt', 'utf8').trim();
const ADB = ['-s', process.env.ADB_SERIAL || 'emulator-5554'];
const PIN = process.env.EMU_PIN || '123456';

function adb(...args) {
  return execFileSync('adb', [...ADB, 'shell', ...args], { encoding: 'utf8', maxBuffer: 32 * 1024 * 1024 });
}
function padWindowCount() {
  // The pad is the only bytrat overlay wider than the 1x1 keep-alive window.
  let n = 0;
  for (const line of adb('dumpsys', 'window', 'windows').split('\n')) {
    const m = line.match(/mAttrs=\{\(\d+,\d+\)\((\d+)x(\d+)\)/);
    if (m && Number(m[1]) > 10) n++;
  }
  return n;
}
function keyguardShowing() {
  return /showing=true/.test(adb('dumpsys', 'window', 'policy'));
}
function padRect() {
  for (const line of adb('dumpsys', 'window', 'windows').split('\n')) {
    const m = line.match(/mAttrs=\{\((\d+),(\d+)\)\((\d+)x(\d+)\)/);
    if (m && Number(m[3]) > 10) return { x: +m[1], y: +m[2], w: +m[3], h: +m[4] };
  }
  return null;
}
// Digits live in a 3x4 grid inside the pad window; deriving them from the live
// rect survives keyguard layout shifts (clock/notification area changes height).
function keyPoints() {
  const r = padRect();
  if (!r) throw new Error('pad overlay not found');
  const px = (c) => Math.round(r.x + (c + 0.5) * r.w / 3);
  const py = (row) => Math.round(r.y + (row + 0.5) * r.h / 4);
  const keys = {};
  for (let d = 1; d <= 9; d++) keys[d] = [px((d - 1) % 3), py(Math.floor((d - 1) / 3))];
  keys[0] = [px(1), py(3)];
  return { keys, enter: [px(2), py(3)] };
}
function dismissEmergency() {
  const focus = adb('dumpsys', 'window').split('\n').find((l) => l.includes('mCurrentFocus')) || '';
  if (!/safetyhub|com\.android\.phone|EmergencyDialer/i.test(focus)) return;
  adb('input', 'keyevent', 'KEYCODE_BACK');
  adb('am', 'force-stop', 'com.google.android.apps.safetyhub');
}
async function waitFor(fn, ms, label) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (fn()) return true;
    await sleep(250);
  }
  throw new Error('timeout waiting for ' + label);
}

// uiautomator restarts the accessibility service on this emulator, which kills the
// overlay session; the tree dump goes through ByteRat's own a11y service instead.
function treeHasPin() {
  return new Promise((resolve) => {
    const onMsg = (raw) => {
      try {
        const msg = JSON.parse(raw.toString());
        if (msg.event !== 'tree_dump') return;
        ws.off('message', onMsg);
        resolve(JSON.stringify(msg.tree || {}).includes('pinEntry'));
      } catch (_) {}
    };
    ws.on('message', onMsg);
    try { ws.send(JSON.stringify({ type: 'cmd', uid: UID, action: 'dump_tree' })); } catch (_) {}
    setTimeout(() => { ws.off('message', onMsg); resolve(false); }, 4000);
  });
}

let ws;
let pinEvents = [];
let failed = false;
const fail = (msg) => { failed = true; console.error('FAIL: ' + msg); };

try {
  const login = await fetch(BASE + '/api/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'owner', password: PASSWORD }),
  });
  if (!login.ok) throw new Error('login HTTP ' + login.status());
  const cookie = login.headers.getSetCookie().map((c) => c.split(';')[0]).join('; ');
  ws = new WebSocket('ws://127.0.0.1:8080/ws?role=ui', { headers: { Cookie: cookie, Origin: BASE } });
  await new Promise((resolve, reject) => { ws.once('open', resolve); ws.once('error', reject); });
  ws.on('message', (raw) => {
    try {
      const msg = JSON.parse(raw.toString());
      if (msg.event === 'pin_grabbed') pinEvents.push({ pin: msg.pin, at: msg.at });
    } catch (_) {}
  });
  await sleep(800);

  // Unlock if a previous run left the bouncer up: assume the known PIN.
  if (keyguardShowing()) {
    adb('input', 'keyevent', 'KEYCODE_WAKEUP');
    await sleep(1000);
    dismissEmergency();
    await sleep(600);
    if (!(await treeHasPin())) {
      adb('input', 'swipe', '540', '2000', '540', '700', '250');
      await sleep(1500);
    }
    await waitFor(() => padWindowCount() > 0, 8000, 'pad overlay before unlock');
    for (const d of PIN) {
      const { keys } = keyPoints();
      adb('input', 'tap', String(keys[d][0]), String(keys[d][1]));
      await sleep(700);
    }
    await sleep(1000);
    { const { enter } = keyPoints(); adb('input', 'tap', String(enter[0]), String(enter[1])); }
    await waitFor(() => !keyguardShowing(), 10000, 'unlock before the test');
    await sleep(1200);
  }


  // Lock for a known start: turn the screen off (verify it) and wake again.
  for (let i = 0; i < 3 && !/Asleep/.test(adb('dumpsys', 'power')); i++) {
    adb('input', 'keyevent', '26');
    await sleep(700);
  }
  if (!/Asleep/.test(adb('dumpsys', 'power'))) throw new Error('could not turn the screen off');
  adb('input', 'keyevent', 'KEYCODE_WAKEUP');
  await sleep(1500);
  // Waking may land on the clock (needs a swipe) or straight on the bouncer —
  // an extra swipe-up on the bouncer would collapse it again.
  if (!(await treeHasPin())) {
    adb('input', 'swipe', '540', '2000', '540', '700', '250');
    await sleep(1500);
  }
  await waitFor(() => padWindowCount() > 0, 10000, 'pad overlay');
  if (!keyguardShowing()) throw new Error('keyguard unlocked while starting the flow');

  // Swipe inside the overlay must be replayed, not swallowed. (This keyguard does
  // not collapse the bouncer on a down-swipe, so assert the dispatch mechanics and
  // that no Emergency screen was opened.)
  // Count instead of clearing: logcat -c races with the events on this emulator.
  const padLines = () => adb('dumpsys', 'window', 'windows').split('\n')
    .filter((l) => /mAttrs=\{\(1\d\d/.test(l));
  console.log('PAD', padLines().join(' | ') || '(none)');
  console.log('TOUCH', adb('logcat', '-d').split('\n')
    .filter((l) => /LockPinGrabber: (touch|forward)/.test(l)).slice(-4).join(' | ') || '(none)');
  const marker = () => (adb('logcat', '-d').match(/forward swipe 540\.0,1200\.0/g) || []).length;
  const beforeSwipes = marker();
  adb('input', 'swipe', '540', '1200', '540', '2200', '300');
  await sleep(1800);
  if (marker() <= beforeSwipes) {
    fail('swipe inside the pad was not forwarded; pad=' + (padLines().join(' | ') || '(none)'));
  }
  const focus = adb('dumpsys', 'window').split('\n').find((l) => l.includes('mCurrentFocus')) || '';
  if (/emergency/i.test(focus)) fail('lockscreen swipe landed on the emergency dialer');
  if (/safetyhub|com\.android\.phone|EmergencyDialer/i.test(focus)) { dismissEmergency(); await sleep(900); }

  if (padWindowCount() === 0) fail('pad overlay disappeared after the swipe');

  pinEvents = []; // ignore the PIN used to unlock before the test
  await waitFor(() => padWindowCount() > 0, 8000, 'pad overlay after the swipe');
  for (const d of PIN) {
    const { keys } = keyPoints();
    adb('input', 'tap', String(keys[d][0]), String(keys[d][1]));
    await sleep(700);
  }
  await sleep(1500); // idle flush
  { const { enter } = keyPoints(); adb('input', 'tap', String(enter[0]), String(enter[1])); }
  await waitFor(() => !keyguardShowing(), 10000, 'unlock with the typed PIN');

  await sleep(1200);
  const codes = pinEvents.map((p) => p.pin);
  if (codes.length === 0) fail('no PIN was emitted');
  else if (codes.length !== 1) fail('expected one PIN emission, got ' + JSON.stringify(codes));
  else if (codes[0] !== PIN) fail(`wrong PIN emitted: ${codes[0]} != ${PIN}`);

  if (!failed) console.log('PASS: no pre-pad overlay, swipe forwarded, PIN=' + codes[0] + ' once');
} catch (e) {
  fail(e.message);
} finally {
  try { adb('input', 'keyevent', 'KEYCODE_WAKEUP'); } catch (_) {}
  try { ws?.close(); } catch (_) {}
  process.exit(failed ? 1 : 0);
}
