/**
 * UI visual audit harness (hot-mounted frontend on :5173).
 * Logs in through the API, seeds localStorage, then for each route/theme:
 * screenshots + computed-style audit against 界面规范 §3 (radius <=4px, no static
 * box-shadow, accent only through tokens).
 *
 * Usage (from frontend/):
 *   node scripts/ui-visual-audit.mjs --routes=landing=/,knowledge=/platform/knowledge-bases
 *   optional: --themes=light,dark  --settle=2200  --full  --width=1440  --height=900
 *   route spec: name=path[>>css selector to click after load][|second click]
 * Env: WR_EMAIL / WR_PASS (owner account), WR_BASE (default http://127.0.0.1:5173)
 * Output: /tmp/ui-accept/shots/<prefix>-<theme>-<name>.png + /tmp/ui-accept/report-<prefix>.json
 */
import fs from 'node:fs';

const arg = (name, fallback) => {
  const hit = process.argv.slice(2).find(a => a.startsWith(`--${name}=`));
  return hit ? hit.slice(name.length + 3) : fallback;
};
const BASE = arg('base', process.env.WR_BASE || 'http://127.0.0.1:5173');
const EMAIL = process.env.WR_EMAIL;
const PASS = process.env.WR_PASS;
const PREFIX = arg('prefix', 'audit');
const THEMES = arg('themes', 'light,dark').split(',');
const SETTLE = Number(arg('settle', 2200));
const FULL = process.argv.includes('--full');
const VIEW = { width: Number(arg('width', 1440)), height: Number(arg('height', 900)) };
const ROUTES = arg('routes', 'landing=/').split(',').map(spec => {
  const [name, rest] = [spec.split('=')[0], spec.slice(spec.indexOf('=') + 1)];
  const [path, ...clicks] = rest.split('>>');
  return { name, path, clicks: clicks.map(c => c.split('|')).flat() };
});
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
// Preference key the app reads at boot (preferenceStorage.userKey): seeding it
// makes useTheme apply the theme itself — attribute, .dark class and the
// inline root background — instead of the harness faking the attribute only.
const THEME_PREF = `Gaze_${login.user?.id ?? 'anon'}_theme`;

const puppeteer = (await import('puppeteer-core')).default;
const browser = await puppeteer.launch({
  executablePath: 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  headless: true,
  args: ['--no-sandbox', '--disable-dev-shm-usage'],
});
const page = await browser.newPage();
await page.setViewport(VIEW);
if (!process.argv.includes('--anon')) {
  await page.evaluateOnNewDocument(s => {
    for (const [k, v] of Object.entries(s)) localStorage.setItem(k, v);
  }, seed);
}
const consoleErrors = [];
page.on('console', m => { if (m.type() === 'error') consoleErrors.push(m.text().slice(0, 160)); });
page.on('pageerror', e => consoleErrors.push('PAGEERROR ' + String(e).slice(0, 160)));

const FLOAT = '.t-dialog__ctx,.t-popup,.t-tooltip,.t-dropdown,.t-message,.t-notification,.t-image-viewer,.t-modal';
const CIRC = '.gaze-pet,[data-accept-circle]';

const auditFn = (floatSel, circSel) => {
  const px = v => parseFloat(v) || 0;
  const radius = r => Math.max(...String(r).split('/').map(s => px(s.trim())));
  // Dark-mode fork detector: a light-only literal background stays white when
  // the theme flips (the history drawer did exactly this). Relative luminance
  // > 0.7 on an opaque fill = light surface inside a dark page.
  const rgb = c => {
    const m = String(c).match(/rgba?\(([^)]+)\)/);
    if (!m) return null;
    const p = m[1].split(/[,\s/]+/).filter(Boolean).map(Number);
    return { r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1 };
  };
  const lum = ({ r, g, b }) => {
    const f = v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; };
    return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
  };
  const darkTheme = document.documentElement.getAttribute('theme-mode') === 'dark';
  const sel = el => {
    if (el.id) return '#' + el.id;
    const cls = [...el.classList].slice(0, 3).join('.');
    const dn = el.dataset?.feature ? `[data-feature=${el.dataset.feature}]` : '';
    return el.tagName.toLowerCase() + (cls ? '.' + cls : '') + dn;
  };
  const path = el => {
    const out = [];
    let n = el;
    while (n && n.tagName && out.length < 5) {
      const cls = [...n.classList].slice(0, 2).join('.');
      out.unshift(n.tagName.toLowerCase() + (cls ? '.' + cls : ''));
      n = n.parentElement;
    }
    return out.join(' > ');
  };
  const root = getComputedStyle(document.documentElement);
  const shell = document.querySelector('.app-shell');
  const shellStyle = shell ? getComputedStyle(shell) : null;
  const tokens = {};
  for (const t of ['--w-page-accent', '--w-hairline', '--w-line', '--w-surface', '--w-cream', '--w-paper', '--w-ink', '--w-body', '--w-muted', '--kb-canvas', '--kb-surface-1', '--kb-hairline', '--w-card-radius', '--w-control-radius']) {
    tokens[t] = (shellStyle || root).getPropertyValue(t).trim();
  }
  const out = { feature: shell?.dataset?.feature ?? null, tokens, radius: {}, shadowStatic: {}, shadowFloat: {}, smallText: {}, lightOnDark: {}, scrollbars: 0 };
  const nodes = [...document.querySelectorAll('body *')].filter(el => {
    const s = getComputedStyle(el);
    if (s.display === 'none' || s.visibility === 'hidden' || +s.opacity === 0) return false;
    const b = el.getBoundingClientRect();
    return b.width > 1 && b.height > 1;
  });
  for (const el of nodes) {
    const s = getComputedStyle(el);
    const b = el.getBoundingClientRect();
    if (darkTheme && b.width >= 24 && b.height >= 16 && !el.closest('img,canvas,svg')) {
      const bg = rgb(s.backgroundColor);
      if (bg && bg.a > 0.7 && lum(bg) > 0.7) {
        const k = `${sel(el)} {${s.backgroundColor}} :: ${path(el)}`;
        out.lightOnDark[k] = (out.lightOnDark[k] || 0) + 1;
      }
    }
    const rd = Math.max(radius(s.borderTopLeftRadius), radius(s.borderTopRightRadius), radius(s.borderBottomLeftRadius), radius(s.borderBottomRightRadius));
    const circle = Math.abs(b.width - b.height) <= 2 && rd >= Math.min(b.width, b.height) / 2 - 0.5;
    if (!(circle || el.closest(circSel)) && rd > 4) {
      const k = `${sel(el)} {r=${rd}} :: ${path(el)}`;
      out.radius[k] = (out.radius[k] || 0) + 1;
    }
    if (s.boxShadow && s.boxShadow !== 'none') {
      const k = `${sel(el)} {${s.boxShadow.slice(0, 70)}} :: ${path(el)}`;
      const bucket = el.closest(floatSel) ? out.shadowFloat : out.shadowStatic;
      bucket[k] = (bucket[k] || 0) + 1;
    }
    const fs = px(s.fontSize);
    if (fs && fs < 12 && el.children.length === 0 && el.textContent.trim()) {
      out.smallText[`${sel(el)} {${fs}px}`] = (out.smallText[`${sel(el)} {${fs}px}`] || 0) + 1;
    }
  }
  out.nodeCount = nodes.length;
  out.docHeight = document.documentElement.scrollHeight;
  return out;
};

const report = {};
for (const theme of THEMES) {
  await page.evaluateOnNewDocument((k, t) => localStorage.setItem(k, t), THEME_PREF, theme);
  for (const route of ROUTES) {
    await page.goto(BASE + route.path, { waitUntil: 'networkidle2', timeout: 60000 }).catch(e => console.log('NAV_FAIL', route.path, e.message));
    for (const click of route.clicks) {
      // SPA 路由在 networkidle2 之后还可能正在挂载，`page.$` 会抢在元素出现前查一次就报 MISS。
      const el = await page.waitForSelector(click, { timeout: 4000 }).catch(() => null);
      if (el) { await el.click(); await new Promise(r => setTimeout(r, 1200)); } else console.log('CLICK_MISS', click);
    }
    await page.evaluate(t => document.documentElement.setAttribute('theme-mode', t), theme);
    await new Promise(r => setTimeout(r, SETTLE));
    const key = `${theme}:${route.name}`;
    report[key] = await page.evaluate(auditFn, FLOAT, CIRC);
    report[key].lightOnDarkCount = Object.keys(report[key].lightOnDark).length;
    report[key].url = page.url();
    const file = `${OUT}/${PREFIX}-${theme}-${route.name}.png`;
    await page.screenshot({ path: file, fullPage: FULL });
    console.log('SHOT', file);
  }
}
fs.writeFileSync(`E:/WellRead(personal)/tmp/ui-accept/report-${PREFIX}.json`, JSON.stringify(report, null, 1));

const summary = {};
for (const [k, v] of Object.entries(report)) {
  summary[k] = {
    url: v.url?.replace(BASE, ''), feature: v.feature, nodes: v.nodeCount,
    rOver4: Object.keys(v.radius).length,
    staticShadow: Object.keys(v.shadowStatic).length,
    floatShadow: Object.keys(v.shadowFloat).length,
    textUnder12: Object.keys(v.smallText).length,
    lightOnDark: Object.keys(v.lightOnDark || {}).length,
    lightOnDarkKeys: Object.keys(v.lightOnDark || {}).slice(0, 8),
    accent: v.tokens['--w-page-accent'], canvas: v.tokens['--kb-canvas'] || v.tokens['--w-cream'],
    hairline: v.tokens['--kb-hairline'] || v.tokens['--w-hairline'],
    radius: Object.keys(v.radius).slice(0, 8),
    shadow: Object.keys(v.shadowStatic).slice(0, 8),
    small: Object.keys(v.smallText).slice(0, 6),
  };
}
console.log('SUMMARY ' + JSON.stringify(summary, null, 1));
console.log('CONSOLE_ERRORS ' + consoleErrors.length, consoleErrors.slice(0, 6));
await browser.close();
