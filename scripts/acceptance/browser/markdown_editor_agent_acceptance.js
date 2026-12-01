/**
 * Real-page integration acceptance for the CodeMirror 6 MarkdownEditor:
 * Agent workspace (AgentWorkspace.vue).
 *
 * Creates (or reuses) a temporary workspace over the temp KB from
 * markdown_editor_real_pages_acceptance.js, opens the document through the
 * tree, and verifies draft autosave / restore after reload / submit.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/markdown_editor_agent_acceptance.js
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
const IDS_FILE = path.join(OUT, 'editor-it-ids.json')
const WS_TITLE = '编辑器联调工作区'
const SESSION_TITLE = '联调会话'
const DOC_TITLE_PREFIX = '编辑器联调文档'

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

  async function waitApi(predicate, timeout = 15000) {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const result = await predicate()
      if (result) return result
      await new Promise((resolve) => setTimeout(resolve, 500))
    }
    return null
  }

  async function focusEditorEnd() {
    for (let attempt = 0; attempt < 3; attempt += 1) {
      const box = await page.evaluate(() => {
        const el = document.querySelector('.agent-editor .cm-content')
        if (!el) return null
        const rect = el.getBoundingClientRect()
        return { x: rect.left + 60, y: rect.top + 30 }
      })
      if (!box) throw new Error('agent editor content not found')
      await page.mouse.click(box.x, box.y)
      const focused = await page.evaluate(() => (document.activeElement?.className || '').toString().includes('cm-content'))
      if (focused) break
      await new Promise((resolve) => setTimeout(resolve, 350))
    }
    await page.keyboard.down('Control')
    await page.keyboard.press('End')
    await page.keyboard.up('Control')
  }

  const editorText = () => page.evaluate(() => {
    const content = document.querySelector('.agent-editor .cm-content')
    return content ? content.innerText : ''
  })

  async function openWorkspaceDoc() {
    await page.goto(BASE + '/platform/agent', { waitUntil: 'networkidle2' })
    await page.waitForSelector('.agent-workspace__main', { timeout: 20000 })
    const workspaceClicked = await page.evaluate((title) => {
      const row = [...document.querySelectorAll('.agent-workspace__main')]
        .find((el) => (el.innerText || '').includes(title))
      if (!row) return false
      row.click()
      return true
    }, WS_TITLE)
    if (!workspaceClicked) throw new Error('workspace row not found')
    await page.waitForFunction(
      (title) => [...document.querySelectorAll('.agent-session-item__main')].some((el) => (el.innerText || '').includes(title)),
      { timeout: 10000 },
      SESSION_TITLE,
    ).catch(async () => {
      // Workspace row toggles expansion; a second click re-expands.
      await page.evaluate((title) => {
        const row = [...document.querySelectorAll('.agent-workspace__main')].find((el) => (el.innerText || '').includes(title))
        row?.click()
      }, WS_TITLE)
      await page.waitForFunction(
        (title) => [...document.querySelectorAll('.agent-session-item__main')].some((el) => (el.innerText || '').includes(title)),
        { timeout: 10000 },
        SESSION_TITLE,
      )
    })
    const sessionClicked = await page.evaluate((title) => {
      const row = [...document.querySelectorAll('.agent-session-item__main')]
        .find((el) => (el.innerText || '').includes(title))
      if (!row) return false
      row.click()
      return true
    }, SESSION_TITLE)
    if (!sessionClicked) throw new Error('session row not found')
    await new Promise((resolve) => setTimeout(resolve, 800))
    const ensureDocRow = async () => page.evaluate((prefix) => {
      const row = [...document.querySelectorAll('.agent-tree__row.is-child')]
        .find((el) => (el.innerText || '').includes(prefix))
      if (row) { row.click(); return true }
      const kbRow = [...document.querySelectorAll('.agent-tree__row.is-kb')]
        .find((el) => (el.innerText || '').includes('编辑器联调临时库'))
      if (kbRow) kbRow.click()
      return false
    }, DOC_TITLE_PREFIX)
    let docClicked = await ensureDocRow()
    if (!docClicked) {
      await new Promise((resolve) => setTimeout(resolve, 600))
      docClicked = await ensureDocRow()
    }
    if (!docClicked) throw new Error('doc tree row not found')
    await page.waitForSelector('.agent-editor .cm-editor', { timeout: 20000 })
    await page.waitForFunction(
      () => (document.querySelector('.agent-editor .cm-content')?.innerText || '').includes('联调标题'),
      { timeout: 15000 },
    )
  }

  const RUN_TAG = String(Date.now()).slice(-6)

  try {
    // ---- login -------------------------------------------------------------
    await page.goto(BASE + '/', { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = await page.$('input[type=text]')
    await emailInput.click({ clickCount: 3 })
    await emailInput.type(env.OWNER_EMAIL)
    const pwdInput = await page.$('input[type=password]')
    await pwdInput.click({ clickCount: 3 })
    await pwdInput.type(env.OWNER_PASSWORD)
    await Promise.all([
      page.waitForFunction(() => location.pathname === '/', { timeout: 20000 }),
      page.evaluate(() => [...document.querySelectorAll('button')].find((b) => b.innerText.trim() === '登录').click()),
    ])

    const ids = JSON.parse(fs.readFileSync(IDS_FILE, 'utf8'))
    if (!ids.kbId || !ids.knowledgeId) throw new Error('run markdown_editor_real_pages_acceptance.js first')

    // ---- test workspace + session -----------------------------------------
    const workspaces = await api('GET', '/api/v1/agent-workspace/workspaces')
    let workspace = (workspaces.body?.data || []).find((ws) => ws.title === WS_TITLE)
    if (!workspace) {
      const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
        title: WS_TITLE,
        knowledge_base_ids: [ids.kbId],
      })
      if (created.status !== 200 && created.status !== 201) {
        throw new Error('create workspace failed: ' + JSON.stringify(created.body).slice(0, 300))
      }
      workspace = created.body.data
    }
    ids.workspaceId = workspace.id
    fs.writeFileSync(IDS_FILE, JSON.stringify(ids))
    const sessions = await api('GET', '/api/v1/agent-workspace/workspaces/' + workspace.id + '/sessions')
    let session = (sessions.body?.data || []).find((item) => item.title === SESSION_TITLE)
    if (!session) {
      const created = await api('POST', '/api/v1/agent-workspace/workspaces/' + workspace.id + '/sessions', { title: SESSION_TITLE })
      if (created.status !== 200 && created.status !== 201) {
        throw new Error('create session failed: ' + JSON.stringify(created.body).slice(0, 300))
      }
      session = created.body.data
    }
    ids.sessionId = session.id
    fs.writeFileSync(IDS_FILE, JSON.stringify(ids))
    record('setup', `workspace ${workspace.id.slice(0, 8)} session ${session.id.slice(0, 8)}`)

    const draftContent = async () => (await api('GET', '/api/v1/knowledge/' + ids.knowledgeId + '/draft')).body?.data?.content || ''
    const contentVersion = async () => (await api('GET', '/api/v1/knowledge/' + ids.knowledgeId + '/content')).body?.data?.version?.id || ''
    await api('DELETE', '/api/v1/knowledge/' + ids.knowledgeId + '/draft')

    // ---- 1. open doc from the workspace tree ------------------------------
    await openWorkspaceDoc()
    check('agent-open-editor', true, 'clicking the tree doc expands the editor with content')
    await page.screenshot({ path: path.join(OUT, 'real-editor-agent-open.png') })

    // ---- 2. draft autosave -------------------------------------------------
    await focusEditorEnd()
    await page.keyboard.type('，联调W' + RUN_TAG)
    const draftSaved = await waitApi(async () => (await draftContent()).includes('联调W' + RUN_TAG), 15000)
    check('agent-draft-save', Boolean(draftSaved), 'draft autosaved with 联调W')

    // ---- 3. draft restore after reload ------------------------------------
    await openWorkspaceDoc()
    const restored = await page.waitForFunction(
      (marker) => (document.querySelector('.agent-editor .cm-content')?.innerText || '').includes(marker),
      { timeout: 10000 },
      '联调W' + RUN_TAG,
    ).then(() => true).catch(() => false)
    check('agent-draft-restore', restored, 'reload restores draft into the Agent editor')

    // ---- 4. submit from the editor tab row --------------------------------
    await page.waitForFunction(
      () => (document.querySelector('.agent-editor .md-editor__save')?.innerText || '').trim() === '已保存',
      { timeout: 10000 },
    )
    const beforeVersion = await contentVersion()
    const submitClicked = await page.evaluate(() => {
      const button = document.querySelector('.agent-editor .agent-submit-btn')
      if (!button || button.disabled) return false
      button.click()
      return true
    })
    check('agent-submit-click', submitClicked, 'submit button clicked')
    const commitDone = await waitApi(async () => {
      const version = await contentVersion()
      const draft = await api('GET', '/api/v1/knowledge/' + ids.knowledgeId + '/draft')
      return version && version !== beforeVersion && !draft.body?.data?.content ? version : null
    }, 40000)
    check('agent-commit', Boolean(commitDone), 'commit created a new version and cleared the draft')
    const stillOpen = await page.waitForFunction(
      () => Boolean(document.querySelector('.agent-editor .cm-content')),
      { timeout: 15000 },
    ).then(() => true).catch(() => false)
    check('agent-editor-remains', stillOpen, 'editor stays open after submit (agent flow reloads content)')
    const refreshed = await page.waitForFunction(
      (marker) => (document.querySelector('.agent-editor .cm-content')?.innerText || '').includes(marker),
      { timeout: 15000 },
      '联调W' + RUN_TAG,
    ).then(() => true).catch(() => false)
    check('agent-content-refresh', refreshed, 'editor content reflects the committed document')
    await page.screenshot({ path: path.join(OUT, 'real-editor-agent-submitted.png') })

    const expectedNetworkErrors = consoleErrors.filter((text) => !text.includes('409'))
    check('console-errors', expectedNetworkErrors.length === 0, `console errors: ${expectedNetworkErrors.length}`)
    check('page-errors', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
    if (expectedNetworkErrors.length) record('console-samples', expectedNetworkErrors.slice(0, 3).join(' | ').slice(0, 400))
  } finally {
    fs.writeFileSync(path.join(OUT, 'markdown-editor-agent.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
  }

  if (failures.length) {
    console.error(`\n${failures.length} failure(s)`)
    for (const failure of failures) console.error(`- [${failure.step}] ${failure.detail}`)
    process.exit(1)
  }
  console.log('\nAll Agent workspace editor checks passed')
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
