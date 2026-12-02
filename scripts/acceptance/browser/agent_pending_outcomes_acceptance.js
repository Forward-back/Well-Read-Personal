/**
 * Acceptance for approve-mode pending outcomes:
 * - an open pending from a previous turn rejects new writes to the same doc;
 * - reject appends a terminal system message;
 * - confirming an expired pending returns 400, marks it expired, appends the
 *   expiry message, and leaves the document untouched.
 *
 * Uses a temporary KB + document and two real model turns. The expiry path
 * forces expires_at into the past directly in Postgres (temp row only).
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/agent_pending_outcomes_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const { execFileSync } = require('child_process')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
const PG_CONTAINER = process.env.WELLREAD_PG_CONTAINER || 'WellRead-Postgres'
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
const DB_DRIVER = process.env.WELLREAD_DB_DRIVER || env.DB_DRIVER || 'postgres'
const PG_USER = process.env.WELLREAD_DB_USER || env.DB_USER || 'root'
const PG_NAME = process.env.WELLREAD_DB_NAME || env.DB_NAME || 'WellRead'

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
  const DOC_TITLE = '确认终态验收文档-' + stamp
  let workspaceID = ''
  let sessionID = ''
  let kbID = ''
  let docID = ''
  let firstPendingID = ''

  async function messagesText() {
    const res = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=200`)
    return JSON.stringify(res.body || '')
  }

  async function pendingIDs() {
    const text = await messagesText()
    return Array.from(new Set([...text.matchAll(/"pending_task_id":"([^"]+)"/g)].map((m) => m[1])))
  }

  async function sendTurn(query) {
    return api('POST', `/api/v1/agent-workspace/sessions/${sessionID}/messages`, { query })
  }

  async function openPendingIDs() {
    const ids = await pendingIDs()
    const open = []
    for (const id of ids) {
      const res = await api('GET', `/api/v1/agent-workspace/pending/${id}`)
      if (res.body?.data?.status === 'pending') open.push(id)
    }
    return open
  }

  async function docContent() {
    const res = await api('GET', `/api/v1/knowledge/${docID}/content`)
    return res.body?.data?.markdown || ''
  }

  if (DB_DRIVER !== 'postgres') {
    record('skip', `DB_DRIVER=${DB_DRIVER}; the expiry path forces expires_at via Postgres`)
    fs.writeFileSync(
      path.join(OUT, 'agent_pending_outcomes_acceptance.json'),
      JSON.stringify({ log, failures, skipped: true }, null, 2),
    )
    await browser.close()
    console.log('SKIP: expiry path requires Postgres')
    return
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
      name: '确认终态验收库-' + stamp,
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

    // ---- workspace + approve-mode session --------------------------------
    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '确认终态验收工作区-' + stamp, knowledge_base_ids: [kbID],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '确认终态验收会话-' + stamp,
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    const mode = await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'approve' })
    check('session.mode', mode.body?.data?.write_mode === 'approve', `mode=${mode.body?.data?.write_mode}`)

    // ---- turn 1: create a pending on 「概览」 -----------------------------
    await sendTurn(`请调用 edit_document_section 工具，把文档《${DOC_TITLE}》的「概览」章节替换为「概览验收修改一。」。只改这一节，不要新建文档。必须调用工具。`)
    firstPendingID = await poll(async () => {
      const open = await openPendingIDs()
      return open.length ? open[open.length - 1] : null
    }, 180000)
    check('pending.created', !!firstPendingID, `pending id=${firstPendingID}`)
    if (!firstPendingID) throw new Error('pending not created')
    const firstPending = await api('GET', `/api/v1/agent-workspace/pending/${firstPendingID}`)
    check('pending.no_plan', !firstPending.body?.data?.plan_id, 'pending is not plan-bound')
    check('doc.unchanged.before_confirm', !(await docContent()).includes('概览验收修改一'), 'document unchanged before confirm')

    // ---- turn 2: a new turn cannot write the same doc --------------------
    const idsBefore = new Set(await pendingIDs())
    await sendTurn(`请再次调用 edit_document_section 工具，把同一文档《${DOC_TITLE}》的「细节」章节替换为「细节验收修改二。」。即使失败也必须调用工具尝试，不要只回复文字。`)
    const blockedText = await poll(async () => {
      const text = await messagesText()
      return text.includes('该文档已有待确认变更') ? text : null
    }, 90000)
    check('cross_turn.blocked', !!blockedText, 'tool rejected a second-turn write on the same doc')
    const idsAfter = await pendingIDs()
    check('cross_turn.no_new_pending', idsAfter.every((id) => idsBefore.has(id)),
      `pending ids before=${idsBefore.size} after=${idsAfter.length}`)
    check('cross_turn.doc_unchanged', !(await docContent()).includes('细节验收修改二'),
      'document unchanged after blocked write')

    // ---- reject -> terminal system message -------------------------------
    const rejected = await api('POST', `/api/v1/agent-workspace/pending/${firstPendingID}/reject`, {
      comment: '验收驳回理由',
    })
    check('reject.status', rejected.status === 200 && rejected.body?.data?.status === 'rejected',
      `status=${rejected.body?.data?.status}`)
    const rejectText = await messagesText()
    check('reject.message', rejectText.includes('用户已驳回本次待确认变更') && rejectText.includes('验收驳回理由'),
      'reject terminal system message recorded')
    check('reject.doc_unchanged', !(await docContent()).includes('概览验收修改一'),
      'document unchanged after reject')

    // ---- turn 3: new pending, then expire it -----------------------------
    await sendTurn(`请调用 edit_document_section 工具，把文档《${DOC_TITLE}》的「概览」章节替换为「概览验收修改三。」。只改这一节，必须调用工具。`)
    const expiredPendingID = await poll(async () => {
      const open = await openPendingIDs()
      return open.length ? open[open.length - 1] : null
    }, 180000)
    check('expire.pending_created', !!expiredPendingID && expiredPendingID !== firstPendingID,
      `pending id=${expiredPendingID}`)
    if (!expiredPendingID) throw new Error('second pending not created')
    if (!/^[0-9a-fA-F-]{36}$/.test(expiredPendingID)) throw new Error('unexpected pending id')
    execFileSync('docker', [
      'exec', PG_CONTAINER, 'psql', '-U', PG_USER, '-d', PG_NAME, '-c',
      `UPDATE agent_pending_tasks SET expires_at = now() - interval '1 hour' WHERE id = '${expiredPendingID}';`,
    ], { stdio: 'pipe' })

    const expiredConfirm = await api('POST', `/api/v1/agent-workspace/pending/${expiredPendingID}/confirm`, {})
    check('expire.confirm_status', expiredConfirm.status === 400,
      `confirm status=${expiredConfirm.status} body=${JSON.stringify(expiredConfirm.body).slice(0, 120)}`)
    const expiredView = await api('GET', `/api/v1/agent-workspace/pending/${expiredPendingID}`)
    check('expire.status', expiredView.body?.data?.status === 'expired',
      `status=${expiredView.body?.data?.status}`)
    const expireText = await messagesText()
    check('expire.message', expireText.includes('待确认变更已过期') && expireText.includes('未写入任何文档'),
      'expiry terminal system message recorded')
    check('expire.doc_unchanged', !(await docContent()).includes('概览验收修改三'),
      'document unchanged after expiry')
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
    fs.writeFileSync(path.join(OUT, 'agent_pending_outcomes_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)') && !text.includes('409 (Conflict)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
