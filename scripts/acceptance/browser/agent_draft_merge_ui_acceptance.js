/**
 * Acceptance for the draft-conflict merge UI on both entry points:
 * - Agent workspace: locked-draft banner -> 查看差异 -> split merge pane;
 * - knowledge-base detail: banner -> 查看差异 -> merge pane -> 让 Gaze 合并
 *   jumps to the Agent workbench and re-opens the same merge pane.
 *
 * Uses two temporary documents (one per entry point) and API seeding for the
 * conflict state; no model turn is involved.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/agent_draft_merge_ui_acceptance.js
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

const BASE_DOC = '# 草稿合并 UI 验收\n\n## 一\n\n原文章节。\n'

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

  async function clickButtonText(text, scope) {
    return page.evaluate(({ text, scope }) => {
      const root = document.querySelector(scope) || document
      const button = [...root.querySelectorAll('button')].find((b) => (b.innerText || '').trim() === text)
      if (!button) return false
      button.click()
      return true
    }, { text, scope })
  }

  const stamp = Date.now()
  const TITLE_A = '草稿合并验收A-' + stamp
  const TITLE_B = '草稿合并验收B-' + stamp
  let workspaceID = ''
  let sessionID = ''
  let kbID = ''
  let rootFolderID = ''
  let docA = ''
  let docB = ''

  // draft/commit clears the draft, so the external bump is produced by
  // rolling a previously committed version forward again after the draft save.
  async function seedConflict(title) {
    const created = await api('POST', `/api/v1/knowledge-bases/${kbID}/knowledge/manual`, {
      title, content: BASE_DOC, status: 'publish',
    })
    if (created.status !== 200) throw new Error('doc create failed: ' + JSON.stringify(created.body).slice(0, 200))
    const docID = created.body?.data?.id || ''
    if (!docID) throw new Error('doc id missing')
    // The KB document list filters by folder id; documents created without one
    // are only listed by the flat API, so file them under the root folder.
    const moved = await api('POST', '/api/v1/knowledge/folder', {
      kb_id: kbID, knowledge_ids: [docID], folder_id: rootFolderID,
    })
    if (moved.status !== 200) throw new Error('root move failed: ' + JSON.stringify(moved.body).slice(0, 200))
    // Manual create runs an async parse task; it rewrites the chunk set when it
    // finishes and would clobber the version commits seeded below.
    const parsed = await poll(async () => {
      const res = await api('GET', `/api/v1/knowledge/${docID}`)
      return res.body?.data?.parse_status === 'completed'
    }, 30000)
    if (!parsed) throw new Error('document parse did not complete')
    const initial = await api('POST', `/api/v1/knowledge/${docID}/draft/commit`, {
      content: BASE_DOC, base_version_id: '', message: '初始版本',
    })
    const baseVersion = initial.body?.data?.version?.id || ''
    if (!baseVersion) throw new Error('initial version missing')
    const externalContent = BASE_DOC + '\n外部更新 UI 段落。\n'
    const external = await api('POST', `/api/v1/knowledge/${docID}/draft/commit`, {
      content: externalContent, base_version_id: baseVersion, message: '外部更新',
    })
    const externalVersion = external.body?.data?.version?.id || ''
    if (!externalVersion) throw new Error('external version missing')
    const reset = await api('POST', `/api/v1/knowledge/${docID}/versions/${baseVersion}/rollback`, {})
    const resetVersion = reset.body?.data?.version?.id || ''
    if (!resetVersion) throw new Error('reset rollback failed: ' + JSON.stringify(reset.body).slice(0, 200))
    const draftContent = BASE_DOC + '\n草稿新增 UI 段落。\n'
    const saved = await api('PUT', `/api/v1/knowledge/${docID}/draft`, {
      content: draftContent, base_version_id: resetVersion,
    })
    if (saved.status !== 200) throw new Error('draft save failed: ' + saved.status)
    const bumped = await api('POST', `/api/v1/knowledge/${docID}/versions/${externalVersion}/rollback`, {})
    if (bumped.status !== 200) throw new Error('external bump failed: ' + JSON.stringify(bumped.body).slice(0, 200))
    const locked = await api('GET', `/api/v1/knowledge/${docID}/draft`)
    return { docID, locked: locked.body?.data?.locked === true }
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

    // ---- temp KB + two conflict-seeded documents -------------------------
    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=5')
    const sample = (kbs.body?.data || [])[0]
    const kb = await api('POST', '/api/v1/knowledge-bases', {
      name: '草稿合并UI验收库-' + stamp,
      type: 'document',
      embedding_model_id: sample?.embedding_model_id,
      summary_model_id: sample?.summary_model_id || undefined,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: false },
    })
    check('setup.kb', kb.status === 200 || kb.status === 201, `kb status=${kb.status}`)
    kbID = kb.body?.data?.id || ''
    if (!kbID) throw new Error('kb id missing')
    const folders = await api('GET', `/api/v1/knowledge-bases/${kbID}/knowledge/folders`)
    rootFolderID = folders.body?.data?.root_folder_id || ''
    if (!rootFolderID) throw new Error('root folder id missing')
    const seededA = await seedConflict(TITLE_A)
    docA = seededA.docID
    check('setup.doc_a', !!docA && seededA.locked, `doc A=${docA} locked=${seededA.locked}`)
    const seededB = await seedConflict(TITLE_B)
    docB = seededB.docID
    check('setup.doc_b', !!docB && seededB.locked, `doc B=${docB} locked=${seededB.locked}`)

    const created = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '草稿合并UI验收工作区-' + stamp, knowledge_base_ids: [kbID],
    })
    workspaceID = created.body?.data?.id || ''
    if (!workspaceID) throw new Error('workspace id missing')
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '草稿合并UI验收会话-' + stamp,
    })
    sessionID = session.body?.data?.id || ''
    if (!sessionID) throw new Error('session id missing')
    await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'approve' })

    // ---- part A: Agent workspace entry -----------------------------------
    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForFunction(
      (title) => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes(title)),
      { timeout: 30000 },
      '草稿合并UI验收会话',
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('草稿合并UI验收会话'))
      target?.click()
    })
    await sleep(800)
    const clickedDoc = await page.evaluate((title) => {
      const row = [...document.querySelectorAll('.agent-tree__row.is-child')]
        .find((el) => (el.innerText || '').includes(title))
      if (!row) return false
      row.click()
      return true
    }, TITLE_A)
    check('agent.doc_open', clickedDoc, 'opened conflict document in the Agent tree')
    const banner = await poll(async () => page.$('.agent-draft-banner'), 20000)
    check('agent.banner', !!banner, 'locked-draft banner shown in Agent workspace')
    const bannerText = banner ? await banner.evaluate((el) => el.textContent || '') : ''
    check('agent.banner_text', bannerText.includes('已锁定'), `banner text=${bannerText.slice(0, 80)}`)
    check('agent.view_diff_click', await clickButtonText('查看差异', '.agent-draft-banner'), 'clicked 查看差异')
    const agentPane = await poll(async () => page.$('.agent-merge-pane'), 15000)
    check('agent.merge_pane', !!agentPane, 'Agent merge pane opened')
    const agentLeft = await poll(async () => {
      const text = await page.evaluate(() => {
        const el = document.querySelector('.agent-merge-pane__left')
        return el ? el.innerText : ''
      })
      return text.includes('草稿新增 UI 段落') ? text : null
    }, 15000, 300)
    const agentRight = await poll(async () => {
      const text = await page.evaluate(() => {
        const el = document.querySelector('.agent-merge-pane__right .cm-content')
        return el ? el.innerText : ''
      })
      return text.includes('外部更新 UI 段落') ? text : null
    }, 15000, 300)
    check('agent.left_draft', !!agentLeft, 'left column shows the draft diff')
    check('agent.right_latest', !!agentRight, 'right column shows the latest version')
    if (!agentRight) {
      const dbg = await page.evaluate(() => {
        const pane = document.querySelector('.agent-merge-pane__right')
        return {
          text: pane ? (pane.innerText || '').slice(0, 300) : null,
          cmCount: document.querySelectorAll('.agent-merge-pane__right .cm-content').length,
          cmText: document.querySelector('.agent-merge-pane__right .cm-content')?.innerText?.slice(0, 300) || '',
          mode: document.querySelector('.agent-merge-pane__right .md-editor')?.className || '',
        }
      })
      record('debug.agent_right', JSON.stringify(dbg))
      const apiContent = await api('GET', `/api/v1/knowledge/${docA}/content`)
      record('debug.doc_a_content', String(apiContent.body?.data?.markdown || '').slice(0, 200))
      const apiDraft = await api('GET', `/api/v1/knowledge/${docA}/draft`)
      record('debug.doc_a_draft', JSON.stringify(apiDraft.body?.data || {}).slice(0, 300))
    }
    await page.screenshot({ path: path.join(OUT, 'agent-draft-merge-pane.png') })
    check('agent.later_click', await clickButtonText('暂不处理', '.agent-merge-pane__actions'), 'clicked 暂不处理')
    const agentPaneClosed = await poll(async () => {
      const pane = await page.$('.agent-merge-pane')
      return !pane
    }, 10000)
    check('agent.later_closed', agentPaneClosed === true, 'merge pane closed after 暂不处理')
    const bannerAfterLater = await page.$('.agent-draft-banner')
    check('agent.banner_after_later', !!bannerAfterLater, 'conflict banner remains so the merge can be reopened')

    // ---- part B: knowledge-base detail entry + jump ----------------------
    await page.goto(`${BASE}/platform/knowledge-bases/${kbID}`, { waitUntil: 'networkidle2' })
    await page.waitForFunction((title) => document.body.innerText.includes(title), { timeout: 20000 }, TITLE_B)
    const openedCard = await page.evaluate((title) => {
      const node = [...document.querySelectorAll('.doc-card-area *')]
        .find((el) => (el.innerText || '').trim().startsWith(title) && el.children.length === 0)
      if (!node) return false
      const card = node.closest('[class*="card"], [class*="row"], a, li') || node
      card.click()
      return true
    }, TITLE_B)
    check('kb.card_open', openedCard, 'opened conflict document card in the knowledge base')
    await page.waitForSelector('.doc-main-drawer', { timeout: 20000 })
    const drawerText = await page.evaluate(() => {
      const el = document.querySelector('.doc-main-drawer')
      return el ? (el.innerText || '').slice(0, 400) : ''
    })
    record('debug.drawer_text', drawerText.replace(/\s+/g, ' '))
    const editClicked = await clickButtonText('编辑', '.doc-main-drawer')
    check('kb.edit_click', editClicked, 'clicked 编辑 in the knowledge-base detail')
    const draftB = await api('GET', `/api/v1/knowledge/${docB}/draft`)
    record('debug.doc_b_draft', JSON.stringify(draftB.body?.data || {}).slice(0, 300))
    const kbBanner = await poll(async () => page.$('.doc-draft-banner'), 20000)
    check('kb.banner', !!kbBanner, 'locked-draft banner shown in knowledge-base detail')
    if (!kbBanner) {
      const dbg = await page.evaluate(() => {
        const drawer = document.querySelector('.doc-main-drawer')
        return {
          drawerText: drawer ? (drawer.innerText || '').replace(/\s+/g, ' ').slice(0, 500) : '',
          editorMode: !!document.querySelector('.doc-content-editor'),
          banners: document.querySelectorAll('.doc-draft-banner').length,
          buttons: [...(drawer?.querySelectorAll('button') || [])].map((b) => (b.innerText || '').trim()).filter(Boolean).slice(0, 20),
        }
      })
      record('debug.kb_banner', JSON.stringify(dbg))
    }
    check('kb.view_diff_click', await clickButtonText('查看差异', '.doc-draft-banner'), 'clicked 查看差异')
    const kbPane = await poll(async () => page.$('.doc-merge-pane'), 15000)
    check('kb.merge_pane', !!kbPane, 'knowledge-base merge pane opened')
    const kbLeft = await poll(async () => {
      const text = await page.evaluate(() => {
        const el = document.querySelector('.doc-merge-pane__left')
        return el ? el.innerText : ''
      })
      return text.includes('草稿新增 UI 段落') ? text : null
    }, 15000, 300)
    const kbRight = await poll(async () => {
      const text = await page.evaluate(() => {
        const el = document.querySelector('.doc-merge-pane__right .cm-content')
        return el ? el.innerText : ''
      })
      return text.includes('外部更新 UI 段落') ? text : null
    }, 15000, 300)
    check('kb.left_draft', !!kbLeft, 'left column shows the draft diff')
    check('kb.right_latest', !!kbRight, 'right column shows the latest version')
    await page.screenshot({ path: path.join(OUT, 'kb-draft-merge-pane.png') })

    check('kb.gaze_merge_click', await clickButtonText('让 Gaze 合并', '.doc-merge-pane__actions'), 'clicked 让 Gaze 合并')
    const jumped = await poll(async () => {
      return page.evaluate(() => location.pathname === '/platform/agent' && !location.search.includes('mergeDraftDoc'))
    }, 30000)
    check('kb.jump', jumped === true, `url=${await page.evaluate(() => location.pathname + location.search)}`)
    const jumpedPane = await poll(async () => page.$('.agent-merge-pane'), 30000)
    check('jump.merge_pane', !!jumpedPane, 'Agent merge pane opened after the jump')
    const jumpedRight = await page.evaluate(() => {
      const el = document.querySelector('.agent-merge-pane__right .cm-content')
      return el ? el.innerText : ''
    })
    check('jump.right_latest', jumpedRight.includes('外部更新 UI 段落'), 'jumped pane edits the latest version')
    await page.screenshot({ path: path.join(OUT, 'gaze-merge-jump.png') })
  } catch (error) {
    failures.push({ step: 'exception', detail: String((error && error.stack) || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (docA) await api('DELETE', `/api/v1/knowledge/${docA}/draft`)
      if (docB) await api('DELETE', `/api/v1/knowledge/${docB}/draft`)
    } catch (error) { console.log('[cleanup drafts]', String(error)) }
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
    } catch (error) { console.log('[cleanup workspace]', String(error)) }
    try {
      if (kbID) await api('DELETE', `/api/v1/knowledge-bases/${kbID}`)
    } catch (error) { console.log('[cleanup kb]', String(error)) }
    fs.writeFileSync(path.join(OUT, 'agent_draft_merge_ui_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('400 (Bad Request)') && !text.includes('409 (Conflict)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
