/**
 * P0 UI batch probe (2026-12-04 visual batch) on the deployed frontend:
 *   - Agent 回答中的 Mermaid 围栏渲染为 SVG；
 *   - 思考块使用同色 2px 左竖线（存在思考块时断言，否则记录 skipped）；
 *   - MarkdownEditor 大纲高亮随编辑区滚动变化。
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules WELLREAD_WEB=http://localhost:6151 \
 *   AGENT_SESSION_ID=<session with mermaid answer> \
 *   DOC_SESSION_ID=<session whose workspace contains the target doc> \
 *   DOC_TITLE=<doc title> node scripts/acceptance/browser/agent_ui_batch_probe.js
 */
const fs = require('fs')
const path = require('path')
const os = require('os')
const puppeteer = require('puppeteer-core')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:6151'
const MERMAID_SESSION = process.env.AGENT_SESSION_ID || ''
const MERMAID_TITLE = process.env.AGENT_SESSION_TITLE || ''
const DOC_SESSION = process.env.DOC_SESSION_ID || ''
const DOC_SESSION_TITLE = process.env.DOC_SESSION_TITLE || ''
const DOC_TITLE = process.env.DOC_TITLE || ''
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')

function readEnv() {
  const env = {}
  const file = path.join(ROOT, 'deployments/.env')
  if (!fs.existsSync(file)) return env
  for (const line of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const m = line.match(/^([A-Z0-9_]+)=(.*)$/)
    if (m) env[m[1]] = m[2].replace(/^['"]|['"]$/g, '')
  }
  return env
}

const env = readEnv()
const log = []
const failures = []
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const record = (step, detail) => { log.push({ step, detail }); console.log(`[${step}] ${detail}`) }
const check = (step, ok, detail) => {
  record(step, `${ok ? 'ok' : 'FAIL'} ${detail ?? ''}`)
  if (!ok) failures.push(step)
}

async function main() {
  if (!env.OWNER_EMAIL || !env.OWNER_PASSWORD) throw new Error('OWNER_EMAIL/OWNER_PASSWORD missing')
  if (!MERMAID_SESSION) throw new Error('AGENT_SESSION_ID missing')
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

  try {
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = (await page.$('input[type=email]')) || (await page.$('input[type=text]'))
    await emailInput.type(env.OWNER_EMAIL)
    await (await page.$('input[type=password]')).type(env.OWNER_PASSWORD)
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })
    record('login', 'ok')

    // The ?session= deep link only loads inside the selected workspace, so
    // click the session in the left workspace list instead.
    const openSession = async (title) => {
      await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
      await sleep(1500)
      const clicked = await page.evaluate((wanted) => {
        const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
          .find((button) => button.closest('.agent-session-item')?.textContent?.includes(wanted))
        target?.click()
        return Boolean(target)
      }, title)
      if (clicked) {
        await page.waitForSelector('.agent-timeline', { timeout: 20000 })
        await sleep(2500)
      }
      return clicked
    }

    // 1. Mermaid rendering in Agent history answers.
    if (MERMAID_TITLE) {
      check('session.open', await openSession(MERMAID_TITLE), MERMAID_TITLE)
    } else {
      await page.goto(`${BASE}/platform/agent?session=${MERMAID_SESSION}`, { waitUntil: 'networkidle2' })
      await sleep(2500)
    }
    const mermaid = await page.evaluate(() => {
      const blocks = Array.from(document.querySelectorAll('pre.md-mermaid, .chat-mermaid-block__canvas'))
      const rendered = blocks.filter((el) => el.getAttribute('data-mermaid') === 'true' && el.querySelector('svg'))
      return { blocks: blocks.length, rendered: rendered.length }
    })
    check('mermaid.rendered', mermaid.blocks > 0 && mermaid.rendered > 0, JSON.stringify(mermaid))

    // 2. Thinking block left rule (same color, 2px) when a block exists.
    const thinking = await page.evaluate(() => {
      const pre = document.querySelector('.agent-thinking pre')
      if (!pre) return { exists: false }
      const style = getComputedStyle(pre)
      const summary = document.querySelector('.agent-thinking summary')
      return {
        exists: true,
        borderLeft: style.borderLeftWidth,
        borderColor: style.borderLeftColor,
        color: getComputedStyle(summary || pre).color,
      }
    })
    if (thinking.exists) {
      check('thinking.leftRule', thinking.borderLeft === '2px', JSON.stringify(thinking))
    } else {
      record('thinking.leftRule', 'skipped (no thinking block in session)')
    }

    // 3. Outline highlight follows editor scroll.
    if (DOC_SESSION && DOC_TITLE) {
      if (DOC_SESSION_TITLE) {
        await openSession(DOC_SESSION_TITLE)
      } else {
        await page.goto(`${BASE}/platform/agent?session=${DOC_SESSION}`, { waitUntil: 'networkidle2' })
        await sleep(2000)
      }
      const opened = await page.evaluate((title) => {
        const node = Array.from(document.querySelectorAll('.agent-tree__row'))
          .find((el) => el.textContent?.includes(title))
        node?.click()
        return Boolean(node)
      }, DOC_TITLE)
      record('outline.openDoc', String(opened))
      await sleep(1500)
      const toggled = await page.evaluate(() => {
        const btn = Array.from(document.querySelectorAll('.md-editor button'))
          .find((el) => (el.textContent || '').trim() === '大纲')
        btn?.click()
        return Boolean(btn)
      })
      record('outline.toggle', String(toggled))
      await sleep(600)
      const outline = await page.evaluate(async () => {
        const items = Array.from(document.querySelectorAll('.md-editor__outline-item'))
        const scroller = document.querySelector('.md-editor .cm-scroller')
        if (!items.length || !scroller) return { items: items.length, scroller: Boolean(scroller) }
        const active = () => Array.from(document.querySelectorAll('.md-editor__outline-item.is-current'))
          .map((el) => el.textContent.trim())[0] || ''
        const before = active()
        scroller.scrollTop = scroller.scrollHeight / 2
        scroller.dispatchEvent(new Event('scroll'))
        await new Promise((r) => setTimeout(r, 500))
        const middle = active()
        scroller.scrollTop = scroller.scrollHeight
        scroller.dispatchEvent(new Event('scroll'))
        await new Promise((r) => setTimeout(r, 500))
        const bottom = active()
        scroller.scrollTop = 0
        scroller.dispatchEvent(new Event('scroll'))
        await new Promise((r) => setTimeout(r, 900))
        const top = active()
        return { items: items.length, before, middle, bottom, top }
      })
      check(
        'outline.followScroll',
        outline.items > 0 && outline.middle !== outline.top && outline.top !== outline.bottom,
        JSON.stringify(outline),
      )
    } else {
      record('outline.followScroll', 'skipped (DOC_SESSION_ID/DOC_TITLE not set)')
    }
  } catch (error) {
    failures.push({ step: 'exception', detail: String(error && error.stack || error) })
    console.log('[FAIL exception]', error)
  } finally {
    check('console', consoleErrors.length === 0, `console errors=${consoleErrors.length}`)
    fs.writeFileSync(path.join(OUT, 'agent_ui_batch_probe.json'), JSON.stringify({ log, failures, consoleErrors }, null, 2))
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
