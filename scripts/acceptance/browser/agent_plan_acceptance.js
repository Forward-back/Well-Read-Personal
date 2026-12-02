/**
 * Acceptance for plan mode: generate a plan through a real model turn, verify
 * the plan artifact and approval semantics, then clean up.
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
const GAZE_HOME = path.resolve(process.env.GAZE_HOME || path.join(ROOT, '.gaze'))

const log = []
const failures = []
const record = (step, detail) => { log.push({ step, detail }); console.log(`[${step}] ${detail}`) }
const check = (step, condition, detail) => {
  if (condition) record(step, detail)
  else { failures.push({ step, detail }); console.log(`[FAIL ${step}] ${detail}`) }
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

    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=50')
    const list = Array.isArray(kbs.body?.data) ? kbs.body.data : (kbs.body?.data?.items || [])
    const kb = list.find((item) => item && item.type !== 'faq')
    check('kb', !!kb, 'available knowledge base found')
    if (!kb) throw new Error('no knowledge base')

    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '计划模式验收工作区', knowledge_base_ids: [kb.id],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '计划模式验收会话',
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    const mode = await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'plan' })
    check('session.mode', mode.body?.data?.write_mode === 'plan', `mode=${mode.body?.data?.write_mode}`)

    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('.agent-foot-mode select', { timeout: 20000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes('计划模式验收会话')),
      { timeout: 20000 },
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('计划模式验收会话'))
      target?.click()
    })
    await new Promise((resolve) => setTimeout(resolve, 1000))

    await page.type('.agent-composer__input textarea', '请只读地给出一个整理当前知识库文档的执行计划，用 - [ ] 复选框列出步骤，不要修改任何文档。')
    await page.click('.agent-send')
    await page.waitForSelector('.agent-plan-card', { timeout: 180000 })
    await new Promise((resolve) => setTimeout(resolve, 1500))

    const plans = await api('GET', `/api/v1/agent-workspace/plans?session_id=${sessionID}`)
    const plan = Array.isArray(plans.body?.data) ? plans.body.data[0] : null
    check('plan.created', !!plan, 'plan indexed')
    check('plan.status', plan?.status === 'draft', `status=${plan?.status}`)
    check('plan.steps', (plan?.steps || []).length > 0, `steps=${plan?.steps?.length}`)
    check('plan.content', !!plan?.content && plan.content.includes('- ['), 'plan body has checkboxes')

    if (plan) {
      const localPath = path.join(GAZE_HOME, 'plans', workspaceID, sessionID, plan.id, 'plan.md')
      check('plan.file', fs.existsSync(localPath), 'plan.md exists in .gaze')

      const updated = await api('PUT', `/api/v1/agent-workspace/plans/${plan.id}`, {
        content: plan.content + '\n\n补充说明：先在预览中核对改动。\n',
      })
      check('plan.edit', updated.status === 200 && updated.body?.data?.revision >= 1, `edit status=${updated.status}`)
      const revision = await api('POST', `/api/v1/agent-workspace/plans/${plan.id}/revision`, {})
      check('plan.revision', revision.status === 200 && revision.body?.data?.revision > plan.revision, `revision=${revision.body?.data?.revision}`)

      const approved = await api('POST', `/api/v1/agent-workspace/plans/${plan.id}/approve`, { execution_mode: 'approve' })
      check('plan.approve', approved.status === 200 && approved.body?.data?.status === 'approved', `status=${approved.body?.data?.status}`)
      check('plan.read_only', approved.body?.data?.read_only === true, 'approved plan is read-only')
      const sessionAfter = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}`)
      check('plan.session_mode', sessionAfter.body?.data?.write_mode === 'approve', `session mode=${sessionAfter.body?.data?.write_mode}`)
      const writeAfter = await api('PUT', `/api/v1/agent-workspace/plans/${plan.id}`, { content: plan.content })
      check('plan.locked', writeAfter.status >= 400, `write after approve status=${writeAfter.status}`)
    }
  } catch (error) {
    failures.push({ step: 'exception', detail: String(error && error.stack || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) {
      console.log('[cleanup]', String(error))
    }
    fs.writeFileSync(path.join(OUT, 'agent_plan_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
