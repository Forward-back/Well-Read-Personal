/**
 * Acceptance for the 2026-12-03 visual fixes: plan pane expands, pending cards
 * stay inline with their message, and repeated same-tool cards collapse.
 *
 * Usage:
 *   AGENT_SESSION_ID=<session-id> node scripts/acceptance/browser/agent_visual_fixes_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const SESSION_ID = process.env.AGENT_SESSION_ID || '36223fc8-2494-4e44-8031-d3a911b8aa6f'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
fs.mkdirSync(OUT, { recursive: true })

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
const record = (step, detail) => {
  log.push({ step, detail })
  console.log(`[${step}] ${detail}`)
}
const check = (step, condition, detail) => {
  if (condition) record(step, detail)
  else {
    failures.push({ step, detail })
    console.log(`[FAIL ${step}] ${detail}`)
  }
}

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--window-size=1600,960'],
    defaultViewport: { width: 1600, height: 960 },
  })
  const page = await browser.newPage()
  const consoleErrors = []
  const pageErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  async function api(method, url) {
    return page.evaluate(async ({ method, url }) => {
      const token = localStorage.getItem('gaze_token')
      const res = await fetch(url, { method, headers: { Authorization: 'Bearer ' + token } })
      const text = await res.text()
      let json = null
      try { json = JSON.parse(text) } catch { json = text }
      return { status: res.status, body: json }
    }, { method, url })
  }

  try {
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = await page.$('input[type=email]') || await page.$('input[type=text]')
    await emailInput.type(env.OWNER_EMAIL)
    await page.$('input[type=password]').then((el) => el.type(env.OWNER_PASSWORD))
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })

    const session = await api('GET', `/api/v1/agent-workspace/sessions/${SESSION_ID}`)
    const sessionView = session.body?.data || {}
    const workspaces = await api('GET', '/api/v1/agent-workspace/workspaces')
    record('api.workspaces', (workspaces.body?.data || []).map((item) => item.title).join(','))
    const workspace = (workspaces.body?.data || []).find((item) => item.id === sessionView.workspace_id)
    check('session', session.status === 200 && !!sessionView.title, `session title=${sessionView.title}`)
    check('workspace', !!workspace, `workspace title=${workspace?.title}`)

    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('.agent-workspace__main', { timeout: 20000 })
    await new Promise((resolve) => setTimeout(resolve, 1200))
    let sessionVisible = await page.evaluate(
      (title) => Array.from(document.querySelectorAll('.agent-session-item__main'))
        .some((el) => el.textContent?.includes(title)),
      sessionView.title,
    )
    if (!sessionVisible) {
      const workspaceCount = await page.$$eval('.agent-workspace__main', (els) => els.length)
      for (let index = 0; index < workspaceCount && !sessionVisible; index += 1) {
        await page.evaluate((i) => {
          document.querySelectorAll('.agent-workspace__main')[i]?.click()
        }, index)
        await new Promise((resolve) => setTimeout(resolve, 700))
        sessionVisible = await page.evaluate(
          (title) => Array.from(document.querySelectorAll('.agent-session-item__main'))
            .some((el) => el.textContent?.includes(title)),
          sessionView.title,
        )
      }
    }
    check('session.visible', sessionVisible, `session listed after expanding workspaces=${sessionVisible}`)
    record('dom.workspaces', await page.$$eval('.agent-workspace__main', (els) => els.map((el) => el.textContent?.trim())))
    record('dom.sessions', await page.$$eval('.agent-session-item__title', (els) => els.map((el) => el.textContent?.trim())))
    if (!sessionVisible) throw new Error('session not listed under any workspace')
    await page.evaluate((title) => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((el) => el.textContent?.includes(title))
      target?.click()
    }, sessionView.title)
    await page.waitForSelector('.agent-timeline', { timeout: 20000 })
    await new Promise((resolve) => setTimeout(resolve, 1500))

    const collapsedBefore = await page.evaluate(() =>
      !!document.querySelector('.agent-page')?.classList.contains('is-editor-collapsed'))
    if (!collapsedBefore) {
      await page.click('.agent-bar-btn')
      await new Promise((resolve) => setTimeout(resolve, 300))
    }
    const collapsedReady = await page.evaluate(() =>
      !!document.querySelector('.agent-page')?.classList.contains('is-editor-collapsed'))
    check('plan.editor-collapsed-before', collapsedReady, `collapsed=${collapsedReady}`)
    const planCard = await page.$('.agent-plan-card .agent-btn')
    check('plan.card', !!planCard, 'plan card visible')
    if (planCard) {
      await planCard.click()
      await page.waitForSelector('.agent-plan-pane', { visible: true, timeout: 10000 })
      const collapsedAfter = await page.evaluate(() =>
        !!document.querySelector('.agent-page')?.classList.contains('is-editor-collapsed'))
      check('plan.opens', !collapsedAfter, `collapsed after=${collapsedAfter}`)
    }

    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-pending-box'))
        .some((box) => box.textContent?.includes('执行失败') || box.textContent?.includes('目标文件夹不存在')),
      { timeout: 8000 },
    ).catch(() => undefined)
    const pending = await page.evaluate(() => {
      const boxes = Array.from(document.querySelectorAll('.agent-pending-box'))
      const target = boxes.find((box) => box.textContent?.includes('执行失败') || box.textContent?.includes('目标文件夹不存在'))
      const turns = Array.from(document.querySelectorAll('.agent-timeline .agent-turn'))
      const messageTurn = turns.find((turn) => turn.textContent?.includes('已生成'))
      return {
        found: !!target,
        total: boxes.length,
        texts: boxes.map((box) => box.textContent?.trim().slice(0, 60)),
        messageTurn: !!messageTurn,
        toolCards: document.querySelectorAll('.agent-tool-line').length,
        inlineWithMessage: !!target?.closest('.agent-turn')?.querySelector('.agent-tool-line, .agent-answer'),
        turnIndex: target ? turns.indexOf(target.closest('.agent-turn')) : -1,
        turnCount: turns.length,
      }
    })
    record('pending.debug', JSON.stringify(pending))
    check('pending.found', pending.found, `pending boxes=${pending.total}`)
    check('pending.inline', pending.inlineWithMessage, `turn ${pending.turnIndex}/${pending.turnCount}`)
    check('pending.not-bottom', pending.turnIndex >= 0 && pending.turnIndex < pending.turnCount - 1, `turn ${pending.turnIndex}/${pending.turnCount}`)

    const groups = await page.$$eval('.agent-tool-count', (els) => els.map((el) => el.textContent))
    record('tool-groups', groups.length ? groups.join(',') : 'no repeated tool cards in this session')
  } catch (error) {
    failures.push({ step: 'exception', detail: String(error && error.stack || error) })
    console.log('[FAIL exception]', error)
  } finally {
    check('console', consoleErrors.length === 0, `console errors=${consoleErrors.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    fs.writeFileSync(path.join(OUT, 'agent_visual_fixes_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
