/**
 * Acceptance for a plan-bound pending that fails with a version conflict:
 * confirming after an external document update returns 409, the pending turns
 * failed, the bound plan step turns blocked, and a terminal system message is
 * recorded. Uses a temporary KB + document and two real model turns.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/agent_plan_conflict_acceptance.js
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

const DOC_CONTENT = '## 概览\n\n初始概览内容。\n\n## 细节\n\n初始细节内容。\n'

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    protocolTimeout: 600000,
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
  const DOC_TITLE = '计划冲突验收文档-' + stamp
  let workspaceID = ''
  let sessionID = ''
  let kbID = ''
  let docID = ''
  let planID = ''
  const turnDumps = []

  const getPlan = async () => {
    const res = await api('GET', `/api/v1/agent-workspace/plans/${planID}`)
    return res.status === 200 ? res.body?.data : null
  }

  async function sendTurn(query, planIDOverride) {
    return api('POST', `/api/v1/agent-workspace/sessions/${sessionID}/messages`, {
      query, ...(planIDOverride ? { plan_id: planIDOverride } : {}),
    })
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
      name: '计划冲突验收库-' + stamp,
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
      title: '计划冲突验收工作区-' + stamp, knowledge_base_ids: [kbID],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '计划冲突验收会话-' + stamp,
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    const mode = await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'plan' })
    check('session.mode', mode.body?.data?.write_mode === 'plan', `mode=${mode.body?.data?.write_mode}`)

    // ---- plan turn + controlled two-step plan ----------------------------
    await sendTurn('请给出一个两步执行计划，用 - [ ] 复选框列出步骤，不要修改任何文档。')
    const listed = await poll(async () => {
      const res = await api('GET', `/api/v1/agent-workspace/plans?session_id=${sessionID}`)
      const items = Array.isArray(res.body?.data) ? res.body.data : []
      return items.length ? items[0] : null
    }, 60000)
    check('plan.created', !!listed, 'plan generated by model')
    if (!listed) throw new Error('plan not generated')
    planID = listed.id

    const controlled = [
      '## 执行计划',
      `- [ ] 用 get_document 读取文档《${DOC_TITLE}》`,
      '- [ ] 必须调用 edit_document_section 在「概览」章节末尾追加一行「冲突追加B」（plan_step_index=1）',
    ].join('\n') + '\n'
    const updated = await api('PUT', `/api/v1/agent-workspace/plans/${planID}`, { content: controlled })
    check('plan.controlled', updated.status === 200 && (updated.body?.data?.steps || []).length === 2,
      `steps=${updated.body?.data?.steps?.length}`)
    const approved = await api('POST', `/api/v1/agent-workspace/plans/${planID}/approve`, { execution_mode: 'approve' })
    check('plan.approved', approved.status === 200 && approved.body?.data?.status === 'approved',
      `status=${approved.body?.data?.status}`)

    // ---- execute -> pending on step 1 ------------------------------------
    let pendingID = null
    for (let attempt = 1; attempt <= 2 && !pendingID; attempt++) {
      const turn = await sendTurn(
        '继续执行计划，从剩余未完成步骤开始；每一步都必须实际调用对应工具，不要只回复文字。',
        planID,
      )
      turnDumps.push(String(turn.body || '').slice(-4000))
      pendingID = await poll(async () => {
        const res = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=100`)
        const text = JSON.stringify(res.body || '')
        const match = text.match(/"pending_task_id":"([^"]+)"/)
        return match ? match[1] : null
      }, 180000)
      if (!pendingID && attempt === 1) {
        record('exec.retry', `no pending after attempt 1; plan status=${(await getPlan())?.status}`)
      }
    }
    check('exec.pending', !!pendingID, `pending id=${pendingID}`)
    if (!pendingID) throw new Error('pending not created')
    const pending = await api('GET', `/api/v1/agent-workspace/pending/${pendingID}`)
    check('exec.pending.plan', pending.body?.data?.plan_id === planID, `plan_id=${pending.body?.data?.plan_id}`)
    check('exec.pending.step', (pending.body?.data?.plan_step_indexes || []).includes(1),
      `step_indexes=${JSON.stringify(pending.body?.data?.plan_step_indexes)}`)
    const waiting = await poll(async () => {
      const view = await getPlan()
      return view?.steps?.[1]?.status === 'waiting_confirm' ? view : null
    }, 30000)
    check('exec.step_waiting', !!waiting, `step1=${(await getPlan())?.steps?.[1]?.status}`)

    // ---- external version bump while the pending is open -----------------
    const before = await api('GET', `/api/v1/knowledge/${docID}/content`)
    const baseVersion = before.body?.data?.version?.id || ''
    check('conflict.base_version', !!baseVersion, `base version=${baseVersion}`)
    const externalContent = (before.body?.data?.markdown || '') + '\n外部更新标记。\n'
    const external = await api('POST', `/api/v1/knowledge/${docID}/draft/commit`, {
      content: externalContent, base_version_id: baseVersion, message: '验收外部更新',
    })
    check('conflict.external_commit', external.status === 200 && !!external.body?.data?.version?.id,
      `commit status=${external.status}`)

    // ---- confirm -> 409, failed pending, blocked step, message -----------
    const confirmed = await api('POST', `/api/v1/agent-workspace/pending/${pendingID}/confirm`, {})
    check('conflict.confirm_status', confirmed.status === 409,
      `confirm status=${confirmed.status} body=${JSON.stringify(confirmed.body).slice(0, 160)}`)
    const failedPending = await poll(async () => {
      const res = await api('GET', `/api/v1/agent-workspace/pending/${pendingID}`)
      return res.body?.data?.status === 'failed' ? res.body.data : null
    }, 15000, 500)
    check('conflict.pending_failed', !!failedPending, `status=${(await api('GET', `/api/v1/agent-workspace/pending/${pendingID}`)).body?.data?.status}`)
    const blocked = await poll(async () => {
      const view = await getPlan()
      return view?.steps?.[1]?.status === 'blocked' ? view : null
    }, 15000, 500)
    check('conflict.step_blocked', !!blocked, `step1=${(await getPlan())?.steps?.[1]?.status}`)
    const planAfter = await getPlan()
    check('conflict.plan_not_executed', planAfter?.status !== 'executed', `plan status=${planAfter?.status}`)
    const messages = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=100`)
    const messageText = JSON.stringify(messages.body || '')
    check('conflict.message', messageText.includes('执行失败'), 'terminal failure system message recorded')
    const after = (await api('GET', `/api/v1/knowledge/${docID}/content`)).body?.data?.markdown || ''
    check('conflict.doc_kept_external', after.includes('外部更新标记') && !after.includes('冲突追加B'),
      'external version kept, pending change not applied')
  } catch (error) {
    failures.push({ step: 'exception', detail: String((error && error.stack) || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (sessionID) {
        const dump = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=200`)
        fs.writeFileSync(path.join(OUT, 'agent_plan_conflict_messages.json'),
          JSON.stringify({ turnDumps, messages: dump.body }, null, 2))
      }
    } catch (error) { console.log('[dump messages]', String(error)) }
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) { console.log('[cleanup workspace]', String(error)) }
    try {
      if (kbID) await api('DELETE', `/api/v1/knowledge-bases/${kbID}`)
    } catch (error) { console.log('[cleanup kb]', String(error)) }
    fs.writeFileSync(path.join(OUT, 'agent_plan_conflict_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)') && !text.includes('409 (Conflict)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
