/**
 * Acceptance for approve-mode aggregated pending writes and draft conflict
 * activation/merge. Part A exercises the draft API; part B uses one real model
 * turn to create an L1 pending card and confirms it.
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
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

const DOC_CONTENT = `# 验收文档

## 一

第一节原文。

## 二

第二节原文。
`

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
  let kbID = ''
  let docA = ''
  let docB = ''
  try {
    await page.goto(`${BASE}/login`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('input[type=password]', { timeout: 20000 })
    const emailInput = await page.$('input[type=email]') || await page.$('input[type=text]')
    await emailInput.type(env.OWNER_EMAIL)
    const pwdInput = await page.$('input[type=password]')
    await pwdInput.type(env.OWNER_PASSWORD)
    await page.keyboard.press('Enter')
    await page.waitForFunction(() => !!localStorage.getItem('gaze_token'), { timeout: 20000 })

    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=5')
    const sample = (kbs.body?.data || [])[0]
    const stamp = Date.now()
    const kb = await api('POST', '/api/v1/knowledge-bases', {
      name: '写入模式验收临时库-' + stamp,
      type: 'document',
      embedding_model_id: sample?.embedding_model_id,
      summary_model_id: sample?.summary_model_id || undefined,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: false },
    })
    kbID = kb.body?.data?.id || ''
    check('kb.create', !!kbID, `kb status=${kb.status}`)

    const createdA = await api('POST', `/api/v1/knowledge-bases/${kbID}/knowledge/manual`, {
      title: '草稿冲突验收-' + stamp, content: DOC_CONTENT, status: 'publish',
    })
    docA = createdA.body?.data?.id || ''
    check('doc.a', !!docA, `doc A status=${createdA.status}`)
    const createdB = await api('POST', `/api/v1/knowledge-bases/${kbID}/knowledge/manual`, {
      title: '确认写入验收-' + stamp, content: DOC_CONTENT, status: 'publish',
    })
    docB = createdB.body?.data?.id || ''
    check('doc.b', !!docB, `doc B status=${createdB.status}`)

    // ---- Part A: draft lock -> activate -> merge commit -------------------
    // Wait for the async parse first: its initial version must be stable
    // before we seed versions, otherwise the draft lock state is racy.
    const waitParsed = async (id) => {
      for (let i = 0; i < 120; i += 1) {
        const res = await api('GET', `/api/v1/knowledge/${id}`)
        if (res.body?.data?.parse_status === 'completed') return true
        await wait(500)
      }
      return false
    }
    check('doc.a.parsed', await waitParsed(docA), 'doc A parse completed')
    check('doc.b.parsed', await waitParsed(docB), 'doc B parse completed')
    const parsedA = (await api('GET', `/api/v1/knowledge/${docA}/content`)).body?.data || {}
    const parseVersionA = parsedA.version?.id || ''
    check('draft.parsed_version', !!parseVersionA, `parsed version=${parseVersionA}`)
    const initialCommit = await api('POST', `/api/v1/knowledge/${docA}/draft/commit`, {
      content: DOC_CONTENT + '\n\n外部更新段落。\n', base_version_id: parseVersionA, message: '初始版本',
    })
    const baseA = initialCommit.body?.data?.version?.id || ''
    check('draft.initial_version', !!baseA, `initial version=${baseA}`)
    const draftContent = DOC_CONTENT + '\n\n草稿新增段落。\n'
    const savedDraft = await api('PUT', `/api/v1/knowledge/${docA}/draft`, {
      content: draftContent, base_version_id: baseA,
    })
    check('draft.save', savedDraft.status === 200, `save status=${savedDraft.status}`)
    // Roll back to the parsed version (not current any more) so the draft
    // deterministically sits on a non-current base.
    const rollback = await api('POST', `/api/v1/knowledge/${docA}/versions/${parseVersionA}/rollback`, { comment: '验收外部版本' })
    check('draft.external.version', rollback.status === 200 && !!rollback.body?.data?.version?.id, `rollback version status=${rollback.status}`)
    await wait(800)
    const lockedDraft = await api('GET', `/api/v1/knowledge/${docA}/draft`)
    check('draft.locked', lockedDraft.body?.data?.locked === true, `locked=${lockedDraft.body?.data?.locked}`)
    const lockedSave = await api('PUT', `/api/v1/knowledge/${docA}/draft`, {
      content: draftContent + '\n\nmore', base_version_id: baseA,
    })
    check('draft.locked.save', lockedSave.status === 409, `locked save status=${lockedSave.status}`)

    const activated = await api('POST', `/api/v1/knowledge/${docA}/draft/conflict`, {})
    check('draft.activate', activated.status === 200 && !!activated.body?.data?.conflict, `activate status=${activated.status}`)
    check('draft.activate.snapshot', activated.body?.data?.conflict?.content === draftContent, 'original draft preserved in conflict snapshot')
    const latestContentA = (await api('GET', `/api/v1/knowledge/${docA}/content`)).body?.data || {}
    check('draft.activate.latest', activated.body?.data?.draft?.base_version_id === latestContentA.version?.id, 'draft base moved to latest version')

    const mergedContent = DOC_CONTENT + '\n\n草稿新增段落。\n'
    const mergedSave = await api('PUT', `/api/v1/knowledge/${docA}/draft`, {
      content: mergedContent, base_version_id: latestContentA.version?.id,
    })
    check('draft.merge.save', mergedSave.status === 200, `merge save status=${mergedSave.status}`)
    const mergedCommit = await api('POST', `/api/v1/knowledge/${docA}/draft/commit`, {
      content: mergedContent, base_version_id: latestContentA.version?.id, message: '合并草稿验收',
    })
    check('draft.merge.commit', mergedCommit.status === 200 && !!mergedCommit.body?.data?.version?.id, `commit status=${mergedCommit.status}`)
    const afterMergeDraft = await api('GET', `/api/v1/knowledge/${docA}/draft`)
    check('draft.merge.cleared', !afterMergeDraft.body?.data, 'draft deleted after merge commit')
    const afterMergeContent = (await api('GET', `/api/v1/knowledge/${docA}/content`)).body?.data?.markdown || ''
    check('draft.merge.content', afterMergeContent.includes('草稿新增段落'), 'merged content in new version')

    // ---- Part B: approve-mode L1 pending through a real turn --------------
    const ws = await api('POST', '/api/v1/agent-workspace/workspaces', {
      title: '确认写入验收工作区', knowledge_base_ids: [kbID],
    })
    workspaceID = ws.body?.data?.id || ''
    const session = await api('POST', `/api/v1/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '确认写入验收会话',
    })
    sessionID = session.body?.data?.id || ''
    await api('PUT', `/api/v1/agent-workspace/sessions/${sessionID}`, { write_mode: 'approve' })
    check('agent.session', !!sessionID, `session=${sessionID}`)

    await page.goto(`${BASE}/platform/agent`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('.agent-foot-mode select', { timeout: 20000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-session-item__title')).some((el) => el.textContent?.includes('确认写入验收会话')),
      { timeout: 20000 },
    )
    await page.evaluate(() => {
      const target = Array.from(document.querySelectorAll('.agent-session-item__main'))
        .find((button) => button.closest('.agent-session-item')?.textContent?.includes('确认写入验收会话'))
      target?.click()
    })
    await wait(800)
    await page.type('.agent-composer__input textarea', '请在同一回合内连续调用两次 edit_document_section：第一次把《确认写入验收》文档的「一」节替换为「验收修改完成。」，第二次把「二」节替换为「验收修改完成。」。两节都要改，不要新建文档，两次调用完成后再回复。')
    await page.click('.agent-send')
    await page.waitForSelector('.agent-pending-box', { timeout: 180000 })
    const aggregated = await page.waitForFunction(
      () => Array.from(document.querySelectorAll('.agent-pending-box')).some((node) => node.textContent?.includes('共 2 处')),
      { timeout: 30000 },
    ).then(() => true).catch(() => false)
    record('pending.aggregate_wait', `aggregated=${aggregated}`)
    await wait(800)
    const pendingCount = await page.$$eval('.agent-pending-box', (nodes) => nodes.filter((node) => node.textContent?.includes('待确认')).length)
    check('pending.single', pendingCount === 1, `pending cards=${pendingCount}`)
    const pendingText = await page.$eval('.agent-pending-box', (node) => node.textContent || '')
    check('pending.aggregate', pendingText.includes('共 2 处'), `card text=${pendingText.slice(0, 160)}`)
    const beforeConfirm = (await api('GET', `/api/v1/knowledge/${docB}/content`)).body?.data?.markdown || ''
    check('pending.no_write', beforeConfirm.includes('第一节原文') && !beforeConfirm.includes('验收修改完成'), 'document unchanged before confirmation')

    const confirmButton = await page.$$eval('.agent-pending-box', (nodes) => {
      const target = nodes.find((node) => node.textContent?.includes('待确认'))
      const button = Array.from(target?.querySelectorAll('button') || []).find((item) => item.textContent?.includes('确认执行'))
      if (!button) return false
      button.click()
      return true
    })
    check('pending.confirm.click', confirmButton === true, 'confirm button clicked')
    await page.waitForFunction(() => {
      const dialog = Array.from(document.querySelectorAll('.t-dialog button')).find((button) => button.textContent?.trim() === '确认执行')
      if (dialog) { dialog.click(); return true }
      return false
    }, { timeout: 10000 }).catch(() => undefined)
    await wait(3000)
    const afterConfirm = (await api('GET', `/api/v1/knowledge/${docB}/content`)).body?.data?.markdown || ''
    check('pending.applied', afterConfirm.includes('验收修改完成'), 'document changed after confirmation')
  } catch (error) {
    failures.push({ step: 'exception', detail: String(error && error.stack || error) })
    console.log('[FAIL exception]', error)
  } finally {
    try {
      if (workspaceID) await api('DELETE', `/api/v1/agent-workspace/workspaces/${workspaceID}`)
      if (kbID) await api('DELETE', `/api/v1/knowledge-bases/${kbID}`)
    } catch (error) {
      console.log('[cleanup]', String(error))
    }
    const unexpectedConsole = consoleErrors.filter((text) => !text.includes('409 (Conflict)') && !text.includes('400 (Bad Request)'))
    check('console', unexpectedConsole.length === 0, `console errors=${unexpectedConsole.length}`)
    check('page', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    fs.writeFileSync(path.join(OUT, 'agent_approve_draft_acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
    console.log(`\n${failures.length ? 'FAIL' : 'PASS'}: ${log.length} checks, ${failures.length} failures`)
    if (failures.length) process.exit(1)
  }
}

main()
