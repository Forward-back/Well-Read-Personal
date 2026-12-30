/**
 * Dark-mode token probe: which stylesheet rule actually wins for the TDesign
 * background tokens, and what #app/body/html paint as. Run from frontend/:
 *   node scripts/dark-token-probe.mjs
 * Env: WR_EMAIL / WR_PASS, WR_BASE (default http://127.0.0.1:5173)
 */
import fs from 'node:fs';

const BASE = process.env.WR_BASE || 'http://127.0.0.1:5173';
const login = await (await fetch(`${BASE}/api/v1/auth/login`, {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify({ email: process.env.WR_EMAIL, password: process.env.WR_PASS }),
})).json();
const seed = {
  gaze_token: login.token,
  gaze_refresh_token: login.refresh_token || '',
  gaze_user: JSON.stringify(login.user),
  gaze_tenant: JSON.stringify(login.tenant),
  // preferenceStorage.userKey shape — lets useTheme apply dark through the app path
  [`Gaze_${login.user?.id ?? 'anon'}_theme`]: 'dark',
};

const puppeteer = (await import('puppeteer-core')).default;
const browser = await puppeteer.launch({
  executablePath: 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  headless: true,
  args: ['--no-sandbox', '--disable-dev-shm-usage'],
});
const page = await browser.newPage();
await page.setViewport({ width: 1440, height: 900 });
await page.evaluateOnNewDocument(s => {
  for (const [k, v] of Object.entries(s)) localStorage.setItem(k, v);
}, seed);
await page.goto(BASE + '/platform/reading?run_id=9c1ad7f0-9122-4ec7-a2aa-5da180463d2e', {
  waitUntil: 'networkidle2',
  timeout: 60000,
});
await page.evaluate(() => document.documentElement.setAttribute('theme-mode', 'dark'));
await new Promise(r => setTimeout(r, 1500));

const out = await page.evaluate(() => {
  const cs = getComputedStyle(document.documentElement);
  const vars = ['--td-bg-color-page', '--td-bg-color-container', '--td-bg-color-sidebar',
    '--td-gray-color-14', '--td-gray-color-13', '--w-window', '--w-surface', '--w-page-accent'];
  const resolved = Object.fromEntries(vars.map(v => [v, cs.getPropertyValue(v).trim()]));
  // Which surfaces actually paint, per selector. (Chrome does not expose custom
  // properties through CSSStyleDeclaration on a rule, so rule attribution is not
  // attempted here — read theme.css for that.)
  const paints = {};
  for (const sel of ['html', 'body', '#app', '.app-shell', '.app-window', '.reading-page', '.rv-history']) {
    const el = document.querySelector(sel);
    paints[sel] = el ? getComputedStyle(el).backgroundColor : null;
  }
  return { attr: document.documentElement.getAttribute('theme-mode'), resolved, paints };
});

console.log(JSON.stringify(out, null, 1));
fs.writeFileSync('E:/WellRead(personal)/tmp/ui-accept/dark-token-probe.json', JSON.stringify(out, null, 1));
await browser.close();
