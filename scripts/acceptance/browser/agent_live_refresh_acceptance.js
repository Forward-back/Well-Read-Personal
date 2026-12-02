/**
 * Acceptance for live refresh in the Agent workspace:
 * - SSE: during a full-permission turn the edited document refreshes in the
 *   middle pane before the turn finishes (document_change side effect);
 * - window focus: an external version commit and an externally created
 *   document show up after the window regains focus (throttled best-effort).
 *
 * Uses one temporary KB and one real model turn.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/agent_live_refresh_acceptance.js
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
const SSE_MARK = 'SSE刷新标记'
const FOCUS_MARK = '焦点刷新标记'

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

  async function poll(fn, timeoutMs, intervalMs = 500) {
    const deadline = Date.now() + timeoutMs
    let last
    while (Date.now() < deadline) {
      last = await fn()
      if (last) return last
      await sleep(intervalMs)
    }
    return last
  }

  const editorText = () => page.evaluate(() => {
    const el = document.querySelector('.agent-editor__md .cm-content')
    return el ? el.innerText : ''
  })

  const isStreaming = () => page.evaluate(() => !!document.querySelector('.agent-send.is-stop'))

  async function sendViaUI(query) {
    await page.evaluate((query) => {
      const textarea = document.querySelector('.agent-composer textarea')
      if (!textarea) throw new Error('composer textarea missing')
      const setter = Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set
      setter.call(textarea, query)
      textarea.dispatchEvent(new Event('input', { bubbles: true }))
    }, query)
    await sleep(200)
    const clicked = await page.evaluate(() => {
      const button = document.querySelector('.agent-send:not(.is-stop)')
      if (!button || button.disabled) return false
      button.click()
      return true
    })
    if (!clicked) throw new Error('send button not clickable')
  }

  const stamp = Date.now()
  const DOC_TITLE = '实时刷新验收文档-' + stamp
  const NEW_DOC_TITLE = '焦点刷新新文档-' + stamp
  const QUERY = `必须调用 edit_document_section 工具：在「概览」章节末尾追加一行「${SSE_MARK}」。只做这一处修改，不要只回复文字。`
  let workspaceID = ''
  let sessionID = ''
  let kbID = ''
  let docID = ''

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
      name: '实时刷新验收库-' + stamp,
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
    await poll(async () => {
      const res = await api('GET', `/api/v1/knowledge/${docID}`)
      return res.body?.data?.parse_status === 'completed'
    }, 30000)

    // ---- workspace + full-permission session -----------------------------
    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '实时刷新验收工作区-' + stamp, knowledge_base_ids: [kbID],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '实时刷新验收会话-' + stamp,
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    const mode = await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'full' })
    check('session.mode', mode.body?.data?.write_mode === 'full', `mode=${mode.body?.data?.write_mode}`)

    // ---- open session + document in the workspace UI ---------------------
    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForFunction(
      (title) => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes(title)),
      { timeout: 30000 },
      '实时刷新验收会话',
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('实时刷新验收会话'))
      target?.click()
    })
    const opened = await poll(async () => page.evaluate((title) => {
      const row = [...document.querySelectorAll('.agent-tree__row.is-child')]
        .find((el) => (el.innerText || '').includes(title))
      if (!row) return false
      row.click()
      return true
    }, DOC_TITLE), 20000)
    check('ui.doc_open', opened === true, 'opened the document in the Agent tree')
    const initial = await poll(async () => {
      const text = await editorText()
      return text.includes('初始概览内容') ? text : null
    }, 20000)
    check('ui.editor_loaded', !!initial, 'editor shows the initial content')

    // ---- part A: SSE refreshes the editor mid-turn -----------------------
    let markerSeenDuringTurn = false
    let markerSeenAtAll = false
    let attempt = 0
    while (attempt < 2 && !markerSeenAtAll) {
      attempt++
      await sendViaUI(QUERY)
      const started = await poll(async () => isStreaming(), 30000, 200)
      check(`sse.stream_started.${attempt}`, started === true, `streaming flag=${started}`)
      let streamingWhileMarker = false
      const deadline = Date.now() + 300000
      while (Date.now() < deadline) {
        const text = await editorText()
        if (text.includes(SSE_MARK)) {
          markerSeenAtAll = true
          streamingWhileMarker = await isStreaming()
          break
        }
        if (!(await isStreaming())) {
          // the turn finished without refreshing the editor during the stream
          break
        }
        await sleep(200)
      }
      if (markerSeenDuringTurn === false && markerSeenAtAll && streamingWhileMarker) {
        markerSeenDuringTurn = true
      }
      await poll(async () => !(await isStreaming()), 120000, 500)
      if (!markerSeenAtAll) {
        const after = await api('GET', `/api/v1/knowledge/${docID}/content`)
        if (String(after.body?.data?.markdown || '').includes(SSE_MARK)) {
          markerSeenAtAll = true
        }
      }
      if (!markerSeenAtAll && attempt < 2) {
        record(`sse.retry.${attempt}`, 'marker missing after attempt; retrying')
      }
    }
    check('sse.marker', markerSeenAtAll, `editor contains ${SSE_MARK}`)
    check('sse.during_turn', markerSeenDuringTurn, 'marker appeared while the turn was still streaming')
    await sleep(1200)
    const editorAfterTurn = await editorText()
    check('sse.editor_after_turn', editorAfterTurn.includes(SSE_MARK), 'marker still shown after the turn finished')
    const serverAfterTurn = await api('GET', `/api/v1/knowledge/${docID}/content`)
    check('sse.doc_committed', String(serverAfterTurn.body?.data?.markdown || '').includes(SSE_MARK),
      'full-permission edit committed to the document')

    // ---- part B: external commit refreshes on window focus ---------------
    const before = await api('GET', `/api/v1/knowledge/${docID}/content`)
    const versionID = before.body?.data?.version?.id || ''
    const externalContent = String(before.body?.data?.markdown || '') + `\n${FOCUS_MARK}。\n`
    const external = await api('POST', `/api/v1/knowledge/${docID}/draft/commit`, {
      content: externalContent, base_version_id: versionID, message: '焦点刷新外部更新',
    })
    check('focus.external_commit', external.status === 200 && !!external.body?.data?.version?.id,
      `commit status=${external.status}`)
    await sleep(2500)
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    const focusApplied = await poll(async () => {
      const text = await editorText()
      return text.includes(FOCUS_MARK) ? text : null
    }, 20000, 300)
    check('focus.doc_refreshed', !!focusApplied, 'editor picked up the external version on focus')

    // ---- part C: externally created document appears on focus ------------
    const newDoc = await api('POST', `/api/v1/knowledge-bases/${kbID}/knowledge/manual`, {
      title: NEW_DOC_TITLE, content: '# 新文档\n\n内容。\n', status: 'publish',
    })
    check('focus.new_doc_created', newDoc.status === 200 && !!newDoc.body?.data?.id, `status=${newDoc.status}`)
    await sleep(2500)
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    const treeUpdated = await poll(async () => page.evaluate((title) => {
      const tree = document.querySelector('.agent-tree')
      return tree ? (tree.innerText || '').includes(title) : false
    }, NEW_DOC_TITLE), 20000, 300)
    check('focus.tree_refreshed', treeUpdated === true, 'new document appears in the tree on focus')
    await page.screenshot({ path: path.join(OUT, 'agent-live-refresh.png') })
  } catch (error) {
    failures.push({ step: 'exception', detail: String((error && error.stack) || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (sessionID) {
        const dump = await api('GET', `/api/v1/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=100`)
        fs.writeFileSync(path.join(OUT, 'agent_live_refresh_messages.json'), JSON.stringify(dump.body, null, 2))
      }
    } catch (error) { console.log('[dump messages]', String(error)) }
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) { console.log('[cleanup workspace]', String(error)) }
    try {
      if (kbID) await api('DELETE', `/api/v1/knowledge-bases/${kbID}`)
    } catch (error) { console.log('[cleanup kb]', String(error)) }
    fs.writeFileSync(path.join(OUT, 'agent_live_refresh_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)') && !text.includes('409 (Conflict)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
