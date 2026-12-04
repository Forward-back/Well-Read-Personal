/**
 * Visual smoke for the redesigned version dialog (list selection + split
 * compare view) and the inline plan card position.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules WELLREAD_WEB=http://localhost:5173 \
 *     AGENT_SESSION_ID=<session-with-plan> \
 *     node scripts/acceptance/browser/agent_versions_ui_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const SESSION_ID = process.env.AGENT_SESSION_ID || ''
const DOC_TITLE = process.env.AGENT_DOC_TITLE || '8.3 IO接口'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')

function readEnv() {
  const env = {}
  const file = path.join(ROOT, 'deployments/.env')
  if (!fs.existsSync(file)) return env
  for (const line of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const m = line.match(/^([A-Z_]+)=(.*)$/)
    if (m) env[m[1]] = m[2].replace(/^['"]|['"]$/g, '')
  }
  return env
}
const env = readEnv()
const log = []
const failures = []
const record = (step, detail) => { log.push({ step, detail }); console.log(`[${step}] ${detail}`) }
const check = (step, ok, detail) => {
  record(step, `${ok ? 'ok' : 'FAIL'} ${detail ?? ''}`)
  if (!ok) failures.push(step)
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function main() {
  if (!env.OWNER_EMAIL || !env.OWNER_PASSWORD) throw new Error('OWNER_EMAIL/OWNER_PASSWORD missing')
  if (!SESSION_ID) throw new Error('AGENT_SESSION_ID missing')
  fs.mkdirSync(OUT, { recursive: true })
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    protocolTimeout: 300000,
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--window-size=1680,1000'],
    defaultViewport: { width: 1680, height: 1000 },
  })
  const page = await browser.newPage()
  const consoleErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => consoleErrors.push(String(e)))

  await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
  await page.waitForSelector('input[type=password]', { timeout: 20000 })
  const emailInput = (await page.$('input[type=email]')) || (await page.$('input[type=text]'))
  await emailInput.type(env.OWNER_EMAIL)
  await (await page.$('input[type=password]')).type(env.OWNER_PASSWORD)
  await page.keyboard.press('Enter')
  await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })
  record('login', 'ok')

  await page.goto(`${BASE}/platform/agent?session=${SESSION_ID}`, { waitUntil: 'networkidle2' })
  await sleep(1500)
  const session = await page.evaluate(async (id) => {
    const res = await fetch(`/api/v1/agent-workspace/sessions/${id}`, {
      headers: { Authorization: 'Bearer ' + localStorage.getItem('gaze_token') },
    })
    return (await res.json()).data
  }, SESSION_ID)
  // Expand every workspace, then click the session by title.
  await page.waitForSelector('.agent-workspace__main', { timeout: 20000 })
  for (let attempt = 0; attempt < 5; attempt += 1) {
    await page.evaluate(() => {
      document.querySelectorAll('.agent-workspace').forEach((el) => {
        if (!el.querySelector('.agent-session-item')) el.querySelector('.agent-workspace__main')?.click()
      })
    })
    try {
      await page.waitForFunction(
        () => [...document.querySelectorAll('.agent-session-item')].some((el) => (el.textContent || '').includes('测试plan')),
        { timeout: 4000 },
      )
      break
    } catch {
      await sleep(600)
    }
  }
  const clickedSession = await page.evaluate(() => {
    const row = [...document.querySelectorAll('.agent-session-item')]
      .find((el) => (el.textContent || '').includes('测试plan'))
    if (!row) return false
    row.querySelector('.agent-session-item__main')?.click()
    return true
  })
  if (!clickedSession) {
    const titles = await page.evaluate(() => [...document.querySelectorAll('.agent-workspace, .agent-session-item__title')].map((el) => (el.textContent || '').trim().slice(0, 30)))
    throw new Error('session row not found; visible=' + JSON.stringify(titles))
  }
  await sleep(1500)

  // Plan card must sit inside the message timeline, not appended last.
  const planCard = await page.evaluate(() => {
    const card = document.querySelector('.agent-plan-card')
    if (!card) return { found: false }
    const insideTurn = !!card.closest('.agent-turn__content')
    const lastChildOfTimeline = (() => {
      const timeline = card.closest('.agent-chat__timeline, .agent-chat')
      if (!timeline) return false
      const sections = [...timeline.querySelectorAll(':scope > .agent-turn')]
      if (!sections.length) return false
      return sections[sections.length - 1].contains(card)
    })()
    return { found: true, insideTurn, lastChildOfTimeline }
  })
  check('plan.inline', planCard.found && planCard.insideTurn, JSON.stringify(planCard))

  // Open the doc that has multiple versions.
  await page.click('.agent-tree__search')
  await page.type('.agent-tree__search', DOC_TITLE)
  await sleep(600)
  const clickedDoc = await page.evaluate((title) => {
    const node = [...document.querySelectorAll('.agent-tree__row.is-child')]
      .find((el) => (el.textContent || '').includes(title))
    if (!node) return false
    node.click()
    return true
  }, DOC_TITLE)
  if (!clickedDoc) throw new Error('doc row not found')
  await sleep(1500)
  const clickedVersions = await page.evaluate(() => {
    const btn = [...document.querySelectorAll('.agent-icon-btn')]
      .find((el) => (el.getAttribute('aria-label') || '').includes('版本'))
    if (!btn) return false
    btn.click()
    return true
  })
  if (!clickedVersions) throw new Error('versions button not found')
  await page.waitForSelector('.agent-version-list.is-scroll, .agent-version-list', { timeout: 15000 })
  const listState = await page.evaluate(() => {
    const list = document.querySelector('.agent-version-list')
    const style = list ? getComputedStyle(list) : null
    return {
      rows: document.querySelectorAll('.agent-version-row').length,
      selected: document.querySelectorAll('.agent-version-row.is-selected').length,
      scrollbarHidden: style ? style.scrollbarWidth === 'none' : false,
      maxHeight: style?.maxHeight || '',
    }
  })
  check('versions.list', listState.rows >= 2 && listState.selected === 2, JSON.stringify(listState))
  check('versions.scroll', listState.scrollbarHidden, listState.maxHeight)
  const rowActions = await page.evaluate(() => {
    const dialog = document.querySelector('.agent-versions-dialog')
    const actions = [...document.querySelectorAll('.agent-version-action')]
    const current = actions.find((el) => (el.textContent || '').trim() === '当前')
    const page = document.querySelector('.agent-page') || document.body
    const probe = document.createElement('span')
    probe.style.color = 'var(--ag-accent)'
    page.appendChild(probe)
    const accent = getComputedStyle(probe).color
    probe.remove()
    const currentStyle = current ? getComputedStyle(current) : null
    return {
      texts: actions.map((el) => (el.textContent || '').trim()),
      currentFilled: !!currentStyle && currentStyle.backgroundColor === accent,
      currentWhiteText: !!currentStyle && currentStyle.color === 'rgb(255, 255, 255)',
      noClose: !document.querySelector('.agent-versions-close'),
      titleText: document.querySelector('.agent-versions-title')?.textContent?.trim() || '',
      noHint: !document.querySelector('.agent-version-actions')?.innerText.includes('勾选两个版本后对比'),
    }
  })
  check('versions.rowActions', rowActions.texts.includes('当前') && rowActions.texts.includes('回滚')
    && rowActions.currentFilled && rowActions.currentWhiteText, JSON.stringify(rowActions))
  check('versions.title', rowActions.titleText === '版本历史' && rowActions.noClose, JSON.stringify({
    title: rowActions.titleText, noClose: rowActions.noClose,
  }))
  check('versions.noHint', rowActions.noHint, 'pick hint removed')

  const dialogRect = () => {
    const dialog = document.querySelector('.agent-versions-dialog')?.closest('.t-dialog')
    if (!dialog) return { w: 0, h: 0, y: 0 }
    const r = dialog.getBoundingClientRect()
    return { w: r.width, h: r.height, y: r.top }
  }
  await sleep(500)
  const beforeRect = await page.evaluate(dialogRect)
  const comparePayloads = []
  page.on('response', async (res) => {
    if (!res.url().includes('/versions/compare')) return
    try { comparePayloads.push(await res.json()) } catch {}
  })
  await page.evaluate(() => {
    const btn = [...document.querySelectorAll('.agent-version-actions .agent-btn')].pop()
    btn?.click()
  })
  await page.waitForSelector('.agent-version-compare__grid', { timeout: 20000 })
  await sleep(600)
  const compareState = await page.evaluate((dialogRectSource) => {
    const dialogRect = eval(`(${dialogRectSource})`)
    const r = dialogRect()
    const lines = [...document.querySelectorAll('.agent-version-compare__line')]
    const panes = [...document.querySelectorAll('.agent-version-compare__pane')]
    const grid = document.querySelector('.agent-version-compare__grid')
    const head = document.querySelector('.agent-version-compare__head')
    const arrow = document.querySelector('.agent-version-arrow')
    const page = document.querySelector('.agent-page') || document.body
    const probe = document.createElement('span')
    probe.style.color = 'var(--ag-accent)'
    page.appendChild(probe)
    const accent = getComputedStyle(probe).color
    probe.remove()
    const host = document.querySelector('.agent-versions-dialog-host') || document.querySelector('.agent-versions-dialog')?.closest('.t-dialog')
    const hostRect = host?.getBoundingClientRect()
    const gridRect = grid?.getBoundingClientRect()
    return {
      w: r.w,
      h: r.h,
      rows: lines.length / 2,
      dels: lines.filter((c) => c.classList.contains('is-del')).length,
      adds: lines.filter((c) => c.classList.contains('is-add')).length,
      selects: document.querySelectorAll('.agent-version-compare__head select').length,
      back: (() => {
        const btn = document.querySelector('.agent-version-back')
        if (!btn) return false
        const cs = getComputedStyle(btn)
        return (btn.textContent || '').trim() === '<' && cs.borderTopWidth === '0px' && cs.backgroundColor === 'rgba(0, 0, 0, 0)'
      })(),
      centered: Math.abs(r.y + r.h / 2 - window.innerHeight / 2) <= 10,
      rect: { y: Math.round(r.y), h: Math.round(r.h), vh: window.innerHeight },
      alignment: (() => {
        const back = document.querySelector('.agent-version-back')
        const close = [...document.querySelectorAll('.t-dialog__close')].find((el) => el.offsetHeight > 0)
        if (!back || !close) return { ok: false, reason: `back=${!!back} close=${!!close}` }
        const b = back.getBoundingClientRect()
        const c = close.getBoundingClientRect()
        const host = back.closest('.t-dialog')?.getBoundingClientRect()
        const dy = Math.abs((b.top + b.height / 2) - (c.top + c.height / 2))
        const nearLeft = host ? Math.abs(b.left - host.left) <= 40 : false
        return { ok: dy <= 2 && nearLeft, dy: Math.round(dy * 10) / 10, nearLeft, back: { x: Math.round(b.left), y: Math.round(b.top) }, close: { x: Math.round(c.left), y: Math.round(c.top) } }
      })(),
      noSmallLine: !head.innerText.includes('原始 Markdown') && !head.innerText.includes('对比 V'),
      noTitle: !document.querySelector('.agent-versions-dialog')?.innerText.includes('版本历史'),
      fullBleed: !!hostRect && !!gridRect && Math.abs(gridRect.left - hostRect.left) <= 1 && Math.abs(gridRect.right - hostRect.right) <= 1,

      hiddenScroll: panes.length === 2 && panes.every((el) => getComputedStyle(el).scrollbarWidth === 'none'),
    }
  }, dialogRect.toString())
  const compareMeta = (() => {
    const data = comparePayloads[0]?.data
    return data ? {
      from: data.from?.version_label, to: data.to?.version_label,
      fromLen: (data.from_markdown || '').length, toLen: (data.to_markdown || '').length,
      equal: (data.from_markdown || '') === (data.to_markdown || ''),
    } : null
  })()
  console.log('[compare.meta]', JSON.stringify(compareMeta))
  check('compare.rendered', compareState.rows > 0 && compareState.dels + compareState.adds > 0,
    JSON.stringify({ rows: compareState.rows, dels: compareState.dels, adds: compareState.adds, meta: compareMeta }))
  check('compare.header', compareState.selects === 2 && compareState.back, JSON.stringify(compareState))
  check('compare.fullBleed', compareState.fullBleed && compareState.hiddenScroll,
    JSON.stringify({ fullBleed: compareState.fullBleed, hiddenScroll: compareState.hiddenScroll }))
  check('compare.centered', compareState.centered, JSON.stringify(compareState.rect))
  check('compare.width', Math.abs(compareState.w - 920) < 2, String(compareState.w))
  check('compare.backAlign', compareState.alignment.ok, JSON.stringify(compareState.alignment))
  const noArrow = await page.evaluate((dialogRectSource) => !document.querySelector('.agent-version-arrow'), dialogRect.toString())
  check('compare.noArrow', noArrow, 'arrow removed')
  check('compare.noTitle', compareState.noTitle, 'compare view has no title')
  check('compare.sizeStable', Math.abs(compareState.w - beforeRect.w) < 2 && Math.abs(compareState.h - beforeRect.h) < 2,
    `before=${beforeRect.w}x${beforeRect.h} after=${compareState.w}x${compareState.h}`)
  await page.screenshot({ path: path.join(OUT, 'agent_versions_compare.png') })

  const syncState = await page.evaluate(async () => {
    const panes = [...document.querySelectorAll('.agent-version-compare__pane')]
    if (panes.length !== 2) return { error: panes.length }
    const [left, right] = panes
    left.scrollTop = 120
    left.scrollLeft = 60
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
    return { top: right.scrollTop, left: right.scrollLeft }
  })
  check('compare.scrollSync', syncState.top === 120 && syncState.left === 60, JSON.stringify(syncState))

  await page.evaluate(() => {
    document.querySelector('.agent-version-back')?.click()
  })
  await page.waitForSelector('.agent-version-list', { timeout: 10000 })
  check('compare.back', true, 'back to list')

  check('console', consoleErrors.length === 0, JSON.stringify(consoleErrors.slice(0, 3)))
  await browser.close()
  if (failures.length) {
    console.error(`FAIL: ${failures.length} checks failed`)
    process.exit(1)
  }
  console.log('PASS: versions UI smoke')
}

main().catch((err) => {
  console.error('[FAIL]', err && err.stack ? err.stack : err)
  process.exit(1)
})
