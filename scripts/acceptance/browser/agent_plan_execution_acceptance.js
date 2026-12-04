/**
 * Acceptance for approved-plan execution: pause/continue, checklist ticking,
 * pending binding (plan_step_index), and staying in execution mode after the
 * plan completes.
 *
 * Uses a temporary KB + manual markdown document and a real model turn.
 * Cleanup deletes the workspace (cascades plan files) and the temp KB.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/agent_plan_execution_acceptance.js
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
const record = (step, detail) => { log.push({ step, detail }); console.log(`[${step}] ${detail}`) }
const check = (step, condition, detail) => {
  if (condition) record(step, detail)
  else { failures.push({ step, detail }); console.log(`[FAIL ${step}] ${detail}`) }
}
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    protocolTimeout: 300000,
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

  async function poll(fn, timeoutMs, intervalMs = 2000) {
    const deadline = Date.now() + timeoutMs
    let last
    while (Date.now() < deadline) {
      last = await fn()
      if (last) return last
      await sleep(intervalMs)
    }
    return last
  }

  const stamp = Date.now()
  const DOC_TITLE = '计划执行验收文档-' + stamp
  const DOC_CONTENT = '## 概览\n\n初始概览内容。\n\n## 细节\n\n初始细节内容。\n'
  let workspaceID = ''
  let sessionID = ''
  let kbID = ''
  let planID = ''
  let docID = ''

  const getPlan = async () => {
    const res = await api('GET', `/api/v1/agent-workspace/plans/${planID}`)
    return res.status === 200 ? res.body?.data : null
  }

  const clickPlanPrimary = async () => {
    const clicked = await page.evaluate(() => {
      const button = document.querySelector('.agent-plan-pane__actions .agent-btn.is-primary')
      if (!button) return false
      button.click()
      return true
    })
    if (!clicked) throw new Error('plan primary button missing')
  }

  try {
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = (await page.$('input[type=email]')) || (await page.$('input[type=text]'))
    await emailInput.type(env.OWNER_EMAIL)
    const pwdInput = await page.$('input[type=password]')
    await pwdInput.type(env.OWNER_PASSWORD)
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })

    // ---- temp KB + document ----------------------------------------------
    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=5')
    const sample = (kbs.body?.data || [])[0]
    const kb = await api('POST', '/api/v1/knowledge-bases', {
      name: '计划执行验收库-' + stamp,
      type: 'document',
      embedding_model_id: sample?.embedding_model_id,
      summary_model_id: sample?.summary_model_id || undefined,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: false },
    })
    check('setup.kb', kb.status === 200 || kb.status === 201, `kb status=${kb.status}`)
    kbID = kb.body?.data?.id || ''
    if (!kbID) throw new Error('kb id missing')
    const knowledge = await api('POST', `/api/v1/knowledge-bases/${kbID}/knowledge/manual`, {
      title: DOC_TITLE, content: DOC_CONTENT, status: 'publish',
    })
    check('setup.doc', knowledge.status === 200, `doc status=${knowledge.status}`)
    docID = knowledge.body?.data?.id || ''
    if (!docID) throw new Error('doc id missing')

    // ---- workspace + plan-mode session -----------------------------------
    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '计划执行验收工作区-' + stamp, knowledge_base_ids: [kbID],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '计划执行验收会话-' + stamp,
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    const mode = await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'plan' })
    check('session.mode', mode.body?.data?.write_mode === 'plan', `mode=${mode.body?.data?.write_mode}`)

    // ---- plan mode: ask the model for a plan -----------------------------
    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes('计划执行验收会话')),
      { timeout: 30000 },
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('计划执行验收会话'))
      target?.click()
    })
    await sleep(1200)
    await page.type('.agent-composer__input textarea', '请给出一个三步执行计划，用 - [ ] 复选框列出步骤，不要修改任何文档。')
    await page.click('.agent-send')
    const listed = await poll(async () => {
      const res = await api('GET', `/api/v1/agent-workspace/plans?session_id=${sessionID}`)
      const items = Array.isArray(res.body?.data) ? res.body.data : []
      return items.length ? items[0] : null
    }, 240000)
    check('plan.created', !!listed, 'plan generated by model')
    if (!listed) throw new Error('plan not generated')
    planID = listed.id
    await page.waitForFunction(() => !document.querySelector('.agent-send.is-stop'), { timeout: 240000 })

    const controlled = [
      '## 执行计划',
      `- [ ] 用 get_document 读取文档《${DOC_TITLE}》`,
      '- [ ] 用 edit_document_section 在「概览」章节末尾追加一行「验收追加A」',
      '- [ ] 第 2 步应用后用 get_document 复核文档内容',
    ].join('\n') + '\n'
    const updated = await api('PUT', `/api/v1/agent-workspace/plans/${planID}`, { content: controlled })
    check('plan.controlled', updated.status === 200 && (updated.body?.data?.steps || []).length === 3,
      `steps=${updated.body?.data?.steps?.length}`)

    const approved = await api('POST', `/api/v1/agent-workspace/plans/${planID}/approve`, { execution_mode: 'approve' })
    check('plan.approved', approved.status === 200 && approved.body?.data?.status === 'approved',
      `status=${approved.body?.data?.status}`)
    const sessionAfter = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}`)
    check('plan.session_mode', sessionAfter.body?.data?.write_mode === 'approve',
      `mode=${sessionAfter.body?.data?.write_mode}`)

    // ---- execution UI -----------------------------------------------------
    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes('计划执行验收会话')),
      { timeout: 30000 },
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('计划执行验收会话'))
      target?.click()
    })
    await page.waitForSelector('.agent-tab.is-plan', { timeout: 30000 })
    await page.evaluate(() => {
      if (document.querySelector('.agent-page.is-editor-collapsed')) {
        document.querySelector('.agent-bar-btn')?.click()
      }
    })
    await page.waitForFunction(() => !document.querySelector('.agent-page.is-editor-collapsed'), { timeout: 10000 })
    await page.evaluate(() => document.querySelector('.agent-tab.is-plan')?.click())
    await page.waitForSelector('.agent-plan-pane__actions .agent-btn.is-primary', { timeout: 20000 })

    // 1) start execution, then stop once the plan turns executing -> paused
    await clickPlanPrimary()
    await page.waitForSelector('.agent-send.is-stop', { timeout: 30000 })
    const executing = await poll(async () => {
      const view = await getPlan()
      return view && view.status === 'executing' ? view : null
    }, 20000, 300)
    check('exec.executing', !!executing, `status=${(await getPlan())?.status}`)
    await page.click('.agent-send.is-stop')
    const paused = await poll(async () => {
      const view = await getPlan()
      return view && view.status === 'paused' ? view : null
    }, 40000)
    check('exec.paused', !!paused, `status=${(await getPlan())?.status}`)
    check('exec.paused_steps', !!paused && paused.steps.every((step) => step.status !== 'done'),
      `steps=${paused?.steps?.map((s) => s.status).join(',')}`)

    // 2) continue -> model reads, edits (pending), asks for confirmation
    await page.waitForFunction(() => !document.querySelector('.agent-send.is-stop'), { timeout: 30000 })
    await clickPlanPrimary()
    await page.waitForSelector('.agent-send.is-stop', { timeout: 30000 })
    const pendingID = await poll(async () => {
      const res = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=100`)
      const text = JSON.stringify(res.body || '')
      const match = text.match(/"pending_task_id":"([^"]+)"/)
      return match ? match[1] : null
    }, 240000)
    check('exec.pending', !!pendingID, 'pending created during execution')
    if (!pendingID) throw new Error('pending not created')
    const pending = await api('GET', `/api/v1/agent-workspace/pending/${pendingID}`)
    check('exec.pending.plan', pending.body?.data?.plan_id === planID, `plan_id=${pending.body?.data?.plan_id}`)
    check('exec.pending.step', (pending.body?.data?.plan_step_indexes || []).includes(1),
      `step_indexes=${JSON.stringify(pending.body?.data?.plan_step_indexes)}`)

    const waiting = await poll(async () => {
      const view = await getPlan()
      const step = view?.steps?.[1]
      return step?.status === 'waiting_confirm' ? view : null
    }, 60000)
    check('exec.step_waiting', !!waiting, `step1=${(await getPlan())?.steps?.[1]?.status}`)
    const domHint = await poll(async () => page.$('.agent-plan-step.is-waiting_confirm'), 30000, 500)
    check('exec.dom_waiting', !!domHint, 'plan card shows waiting_confirm')

    const before = await api('GET', `/api/v1/knowledge/${docID}/content`)
    check('exec.doc_unchanged', !(before.body?.data?.markdown || '').includes('验收追加A'),
      'document unchanged before confirm')

    const confirmed = await api('POST', `/api/v1/agent-workspace/pending/${pendingID}/confirm`, {})
    check('exec.confirm', confirmed.status === 200, `confirm status=${confirmed.status}`)
    const stepDone = await poll(async () => {
      const view = await getPlan()
      return view?.steps?.[1]?.status === 'done' ? view : null
    }, 30000)
    check('exec.step_done', !!stepDone, `step1=${(await getPlan())?.steps?.[1]?.status}`)
    const applied = await api('GET', `/api/v1/knowledge/${docID}/content`)
    check('exec.doc_applied', (applied.body?.data?.markdown || '').includes('验收追加A'),
      'document applied after confirm')

    // 3) continue to completion -> executed, session keeps execution mode
    const afterConfirm = await getPlan()
    if (afterConfirm?.status === 'executed') {
      check('exec.final', false, 'plan executed before final continue; step3 ticked early')
    } else {
      await page.waitForFunction(() => !document.querySelector('.agent-send.is-stop'), { timeout: 30000 })
      await clickPlanPrimary()
      const executed = await poll(async () => {
        const view = await getPlan()
        return view && view.status === 'executed' ? view : null
      }, 300000)
      check('exec.final', !!executed, `status=${(await getPlan())?.status}`)
      if (executed) {
        check('exec.final_steps', executed.steps.every((step) => step.status === 'done'),
          `steps=${executed.steps.map((s) => s.status).join(',')}`)
        const doneCount = await poll(async () => {
          const count = await page.evaluate(() => document.querySelectorAll('.agent-plan-step.is-done').length)
          return count === executed.steps.length ? count : null
        }, 30000, 500)
        check('exec.dom_done', doneCount === executed.steps.length, `dom done=${doneCount}`)
      }
    }
    const finalSession = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}`)
    check('exec.mode_stay', finalSession.body?.data?.write_mode === 'approve',
      `mode=${finalSession.body?.data?.write_mode}`)
  } catch (error) {
    failures.push({ step: 'exception', detail: String((error && error.stack) || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) { console.log('[cleanup workspace]', String(error)) }
    try {
      if (kbID) await api('DELETE', `/api/v1/knowledge-bases/${kbID}`)
    } catch (error) { console.log('[cleanup kb]', String(error)) }
    fs.writeFileSync(path.join(OUT, 'agent_plan_execution_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
