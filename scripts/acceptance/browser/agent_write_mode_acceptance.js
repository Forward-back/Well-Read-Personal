/**
 * Acceptance for the Agent session-level write mode selector.
 * Creates a temporary workspace/session, switches the mode, reloads, then
 * restores and deletes the temporary data.
 *
 * Usage:
 *   node scripts/acceptance/browser/agent_write_mode_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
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

  async function api(method, url, body) {
    return page.evaluate(async ({ method, url, body }) => {
      const token = localStorage.getItem('gaze_token')
      const res = await fetch(url, {
        method,
        headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
        body: body ? JSON.stringify(body) : undefined,
      })
      const text = await res.text()
      let json = null
      try { json = JSON.parse(text) } catch { json = text }
      return { status: res.status, body: json }
    }, { method, url, body })
  }

  let workspaceID = ''
  let sessionID = ''
  try {
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = await page.$('input[type=email]') || await page.$('input[type=text]')
    await emailInput.type(env.OWNER_EMAIL)
    const pwdInput = await page.$('input[type=password]')
    await pwdInput.type(env.OWNER_PASSWORD)
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })

    const settings = await api('GET', '/api/v1/settings/agent')
    check('settings', settings.status === 200 && !!settings.body?.data, 'settings/agent loads')
    check('settings.write_mode', ['plan', 'approve', 'full'].includes(settings.body?.data?.write_mode), `default write_mode=${settings.body?.data?.write_mode}`)

    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=50')
    const list = Array.isArray(kbs.body?.data) ? kbs.body.data : (kbs.body?.data?.items || [])
    const kb = list.find((item) => item && item.type !== 'faq')
    check('kb', !!kb, 'available knowledge base found')
    if (!kb) throw new Error('no knowledge base')

    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '写入模式验收工作区', knowledge_base_ids: [kb.id],
    })
    check('workspace.create', created.status === 200 || created.status === 201, `workspace create ${created.status}`)
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')

    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '写入模式验收会话',
    })
    check('session.create', session.status === 200 || session.status === 201, `session create ${session.status}`)
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    check('session.default_mode', !session.body?.data?.write_mode, 'new session follows settings default')

    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    // The 2026-12-04 input bar renders the write mode as a popover trigger
    // ("Ask before edits" / "Edit automatically" / "Plan mode"), not a <select>.
    const modeTitleToValue = {
      'Ask before edits': 'approve',
      'Edit automatically': 'full',
      'Plan mode': 'plan',
    }
    const readMode = async () => {
      const title = await page.$eval('.agent-mode-trigger span', (el) => (el.textContent || '').trim())
      return modeTitleToValue[title] || title
    }
    const pickMode = async (title) => {
      await page.click('.agent-mode-trigger')
      await page.waitForSelector('.agent-mode-popover', { timeout: 10000 })
      const clicked = await page.evaluate((wanted) => {
        const item = Array.from(document.querySelectorAll('.agent-mode-item'))
          .find((el) => el.textContent?.includes(wanted))
        item?.click()
        return Boolean(item)
      }, title)
      await new Promise((resolve) => setTimeout(resolve, 600))
      return clicked
    }
    await page.waitForSelector('.agent-mode-trigger', { timeout: 20000 })
    const initial = await readMode()
    check('selector', initial === (settings.body?.data?.write_mode || 'approve'), `selector initial=${initial}`)

    // Select the temporary session from the left workspace list.
    const sessionLoaded = await page.evaluate(() => {
      const buttons = Array.from(document.querySelectorAll('.agent-session-item__main'))
      const target = buttons.find((button) => button.closest('.agent-session-item')?.textContent?.includes('写入模式验收会话'))
      if (!target) return false
      target.click()
      return true
    })
    check('session.select', sessionLoaded, 'temporary session selected')
    await new Promise((resolve) => setTimeout(resolve, 800))

    check('mode.pick', await pickMode('Plan mode'), 'Plan mode item clicked')
    await new Promise((resolve) => setTimeout(resolve, 800))
    const saved = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}`)
    check('session.mode.update', saved.body?.data?.write_mode === 'plan', `saved mode=${saved.body?.data?.write_mode}`)

    await page.reload({ waitUntil: 'networkidle2' })
    await page.waitForSelector('.agent-mode-trigger', { timeout: 20000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-workspace__main')).some((button) => button.textContent?.includes('写入模式验收工作区')),
      { timeout: 20000 },
    )
    await page.evaluate(() => {
      const sessionVisible = Array.from(document.querySelectorAll('.agent-session-item__title'))
        .some((el) => el.textContent?.includes('写入模式验收会话'))
      if (!sessionVisible) {
        const workspace = Array.from(document.querySelectorAll('.agent-workspace__main'))
          .find((button) => button.textContent?.includes('写入模式验收工作区'))
        workspace?.click()
      }
    })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes('写入模式验收会话')),
      { timeout: 10000 },
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('写入模式验收会话'))
      target?.click()
    })
    await new Promise((resolve) => setTimeout(resolve, 1000))
    const debugTitles = await page.evaluate(() => Array.from(document.querySelectorAll('.agent-session-item__title')).map((el) => el.textContent))
    record('session.titles', JSON.stringify(debugTitles))
    const afterReload = await readMode()
    check('session.mode.persist', afterReload === 'plan', `mode after reload=${afterReload}`)
  } catch (error) {
    failures.push({ step: 'exception', detail: String(error && error.stack || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (sessionID) await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: '' })
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) {
      console.log('[cleanup]', String(error))
    }
    check('console', consoleErrors.length === 0, `console errors=${consoleErrors.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    fs.writeFileSync(path.join(OUT, 'agent_write_mode_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
