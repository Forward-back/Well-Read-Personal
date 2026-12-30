/**
 * Landing content density metrics + scrolled screenshots (hot-mounted :5173).
 * Measures per-section height / CJK char count / visible node count of `/` and
 * writes viewport shots so content-density changes can be compared before/after.
 *
 * Usage (from frontend/):
 *   node scripts/landing-content-metrics.mjs [--base=http://127.0.0.1:5173]
 *   env: WR_EMAIL / WR_PASS (owner account), WR_BASE
 * Output: stdout JSON + tmp/ui-accept/shots/hc-<theme>-<n>.png
 */
import fs from 'node:fs';

const BASE = process.env.WR_BASE || 'http://127.0.0.1:5173';
const EMAIL = process.env.WR_EMAIL;
const PASS = process.env.WR_PASS;
if (!EMAIL || !PASS) throw new Error('WR_EMAIL / WR_PASS required');
const OUT = 'E:/WellRead(personal)/tmp/ui-accept/shots';
fs.mkdirSync(OUT, { recursive: true });

const login = await (await fetch(`${BASE}/api/v1/auth/login`, {
  method: 'POST',
  headers: { 'content-type': 'application/json' },
  body: JSON.stringify({ email: EMAIL, password: PASS }),
})).json();
if (!login.success || !login.token) throw new Error(`login failed: ${login.message}`);
const seed = {
  gaze_token: login.token,
  gaze_refresh_token: login.refresh_token || '',
  gaze_user: JSON.stringify(login.user),
  gaze_tenant: JSON.stringify(login.tenant),
};
const THEME_PREF = `Gaze_${login.user?.id ?? 'anon'}_theme`;

const puppeteer = (await import('puppeteer-core')).default;
const browser = await puppeteer.launch({
  executablePath: 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  headless: true,
  args: ['--no-sandbox', '--disable-dev-shm-usage'],
});
const page = await browser.newPage();
await page.setViewport({ width: 1440, height: 900 });
await page.evaluateOnNewDocument((s, pref) => {
  for (const [k, v] of Object.entries(s)) localStorage.setItem(k, v);
  localStorage.setItem(pref, JSON.stringify({ value: 'light' }));
}, seed, THEME_PREF);

await page.goto(`${BASE}/`, { waitUntil: 'networkidle2' });
await new Promise(r => setTimeout(r, 3500));

const metrics = await page.evaluate(() => {
  const scroller = document.querySelector('.landing__scroll');
  const inner = document.querySelector('.landing__inner');
  const secs = [...inner.querySelectorAll(':scope > section')];
  const txt = el => (el ? (el.innerText || '') : '').trim();
  return {
    scrollHeight: scroller?.scrollHeight,
    clientHeight: scroller?.clientHeight,
    sections: secs.map(s => {
      const head = txt(s.querySelector('h2') || s.querySelector('h1')).split('\n')[0];
      const body = txt(s);
      const words = body.split(/\s+/).filter(Boolean).length;
      const cjk = (body.match(/[\u4e00-\u9fff]/g) || []).length;
      const nodes = [...s.querySelectorAll('*')].filter(el => {
        const b = el.getBoundingClientRect();
        return b.width > 1 && b.height > 1;
      }).length;
      return {
        cls: s.className,
        id: s.id || null,
        head,
        top: Math.round(s.getBoundingClientRect().top + (scroller?.scrollTop || 0)),
        height: Math.round(s.getBoundingClientRect().height),
        chars: body.length,
        cjkChars: cjk,
        words,
        nodes,
        lines: body.split('\n').filter(Boolean).length,
      };
    }),
  };
});
console.log(JSON.stringify(metrics, null, 1));

const sc = metrics.scrollHeight - metrics.clientHeight;
const stops = [0, 0.22, 0.42, 0.62, 0.82, 1].map(f => Math.round(sc * f));
for (const [i, y] of stops.entries()) {
  await page.evaluate((sel, top) => {
    const el = document.querySelector(sel);
    if (el) el.scrollTop = top;
  }, '.landing__scroll', y);
  await new Promise(r => setTimeout(r, 900));
  await page.screenshot({ path: `${OUT}/hc-light-${i}.png` });
  console.log(`shot hc-light-${i}.png scrollTop=${y}`);
}
await browser.close();
