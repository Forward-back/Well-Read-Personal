/**
 * Real-page integration acceptance for the CodeMirror 6 MarkdownEditor:
 * knowledge base document detail (doc-content.vue).
 *
 * Covers the gaps the dev harness cannot: real document load, 1.2s draft
 * autosave, draft restore after reload, draft commit (user_edit version),
 * and the stale-draft lock -> split merge pane -> 提交合并版本 path.
 *
 * Uses a temporary KB + manual markdown document (created via API, moved into
 * the folder view root). Cleanup is handled by editor_it_cleanup.js.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/markdown_editor_real_pages_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const { loginViaTerminal } = require('./login_flow')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
fs.mkdirSync(OUT, { recursive: true })
const IDS_FILE = path.join(OUT, 'editor-it-ids.json')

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

const DOC_CONTENT = [
  '# 联调标题',
  '',
  '编辑联调用文档，包含 **加粗** 与表格。',
  '',
  '| 特性 | 说明 |',
  '| --- | --- |',
  '| 机械 | 形状 |',
  '| 电气 | 电压 |',
  '',
  '```go',
  'fmt.Println(1)',
  '```',
  '',
  '## 小节',
  '',
  '- [ ] 待办',
  '- [x] 已完成',
  '',
].join('\n')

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
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,960'],
    defaultViewport: { width: 1440, height: 960 },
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

  async function clickButtonByText(text, scope = 'body') {
    const ok = await page.evaluate(({ text, scope }) => {
      const root = document.querySelector(scope) || document.body
      const buttons = [...root.querySelectorAll('button, .t-button, [role="button"]')]
      const target = buttons.find((el) => (el.innerText || '').trim() === text)
      if (!target) return false
      target.click()
      return true
    }, { text, scope })
    return ok
  }

  const editorText = () => page.evaluate(() => {
    const content = document.querySelector('.doc-main-drawer .cm-content') || document.querySelector('.cm-content')
    return content ? content.innerText : ''
  })

  async function focusEditorEnd(selector) {
    for (let attempt = 0; attempt < 3; attempt += 1) {
      const box = await page.evaluate((sel) => {
        const el = document.querySelector(sel)
        if (!el) return null
        const rect = el.getBoundingClientRect()
        return { x: rect.left + 60, y: rect.top + 30 }
      }, selector)
      if (!box) throw new Error('editor content not found: ' + selector)
      await page.mouse.click(box.x, box.y)
      const focused = await page.evaluate(() => (document.activeElement?.className || '').toString().includes('cm-content'))
      if (focused) break
      await new Promise((resolve) => setTimeout(resolve, 350))
    }
    await page.keyboard.down('Control')
    await page.keyboard.press('End')
    await page.keyboard.up('Control')
  }

  const RUN_TAG = String(Date.now()).slice(-6)

  try {
    // ---- login -------------------------------------------------------------
    await page.goto(BASE + '/', { waitUntil: 'networkidle2' })
    await loginViaTerminal(page, env)

    // ---- test data ---------------------------------------------------------
    let ids = fs.existsSync(IDS_FILE) ? JSON.parse(fs.readFileSync(IDS_FILE, 'utf8')) : null
    if (ids?.kbId) {
      const kb = await api('GET', '/api/v1/knowledge-bases/' + ids.kbId)
      if (kb.status !== 200) ids = null
    }
    if (!ids) {
      const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=5')
      const sample = (kbs.body?.data || [])[0]
      const stamp = Date.now()
      const kb = await api('POST', '/api/v1/knowledge-bases', {
        name: '编辑器联调临时库-' + stamp,
        type: 'document',
        embedding_model_id: sample?.embedding_model_id,
        summary_model_id: sample?.summary_model_id || undefined,
        indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: false },
      })
      if (kb.status !== 201 && kb.status !== 200) throw new Error('create KB failed: ' + JSON.stringify(kb.body).slice(0, 300))
      const kbId = kb.body.data.id
      const knowledge = await api('POST', '/api/v1/knowledge-bases/' + kbId + '/knowledge/manual', {
        title: '编辑器联调文档-' + stamp,
        content: DOC_CONTENT,
        status: 'publish',
      })
      if (knowledge.status !== 200) throw new Error('create knowledge failed: ' + JSON.stringify(knowledge.body).slice(0, 300))
      const knowledgeId = knowledge.body.data.id
      ids = { kbId, knowledgeId }
      fs.writeFileSync(IDS_FILE, JSON.stringify(ids))
    }
    const { kbId, knowledgeId } = ids
    record('setup', `temp KB ${kbId.slice(0, 8)} doc ${knowledgeId.slice(0, 8)}`)

    await waitApi(async () => {
      const detail = await api('GET', '/api/v1/knowledge/' + knowledgeId)
      return detail.body?.data?.parse_status === 'completed'
    }, 20000)

    // Move after processing finishes: the processing path saves the whole row
    // and would overwrite a folder_id written while parsing was still running.
    const moved = await api('POST', '/api/v1/knowledge/folder', {
      kb_id: kbId,
      knowledge_ids: [knowledgeId],
      folder_path: '',
    })
    if (moved.status !== 200) throw new Error('move knowledge failed: ' + JSON.stringify(moved.body).slice(0, 300))

    const openDocEditor = async () => {
      await page.goto(BASE + '/platform/knowledge-bases/' + kbId, { waitUntil: 'networkidle2' })
      await page.waitForFunction(() => document.body.innerText.includes('编辑器联调文档'), { timeout: 20000 })
      const clicked = await page.evaluate(() => {
        const title = [...document.querySelectorAll('.doc-card-area *')]
          .find((el) => (el.innerText || '').trim().startsWith('编辑器联调文档') && el.children.length === 0)
        if (!title) return false
        const card = title.closest('[class*="card"], [class*="row"], a, li') || title
        card.click()
        return true
      })
      if (!clicked) throw new Error('doc card not found')
      await page.waitForSelector('.doc-main-drawer', { timeout: 20000 })
      await page.waitForFunction(() => [...document.querySelectorAll('.doc-main-drawer button')].some((b) => (b.innerText || '').trim() === '编辑'), { timeout: 20000 })
      const editClicked = await page.evaluate(() => {
        const button = [...document.querySelectorAll('.doc-main-drawer button')].find((b) => (b.innerText || '').trim() === '编辑')
        if (!button) return false
        button.click()
        return true
      })
      if (!editClicked) throw new Error('edit button not found')
      await page.waitForSelector('.doc-main-drawer .cm-editor', { timeout: 20000 })
      await page.waitForFunction(() => (document.querySelector('.doc-main-drawer .cm-content')?.innerText || '').includes('联调标题'), { timeout: 10000 })
      await page.waitForFunction(
        () => (document.querySelector('.doc-main-drawer .md-editor__save')?.innerText || '').trim() === '已保存',
        { timeout: 10000 },
      ).catch(() => undefined)
      await new Promise((resolve) => setTimeout(resolve, 400))
    }

    const draftContent = async () => (await api('GET', '/api/v1/knowledge/' + knowledgeId + '/draft')).body?.data?.content || ''
    const contentMarkdown = async () => {
      const res = await api('GET', '/api/v1/knowledge/' + knowledgeId + '/content')
      return res.body?.data?.markdown || ''
    }
    const contentVersion = async () => {
      const res = await api('GET', '/api/v1/knowledge/' + knowledgeId + '/content')
      return res.body?.data?.version?.id || ''
    }

    // ---- 1. open editor, content loads -------------------------------------
    await api('DELETE', '/api/v1/knowledge/' + knowledgeId + '/draft')
    await openDocEditor()
    check('open-editor', (await editorText()).includes('联调标题'), 'editor loads real document in split mode')
    await page.screenshot({ path: path.join(OUT, 'real-editor-kb-open.png') })

    // ---- 2. draft autosave -------------------------------------------------
    await focusEditorEnd('.doc-main-drawer .cm-content')
    await page.keyboard.type('，联调A' + RUN_TAG)
    const draftSaved = await waitApi(async () => (await draftContent()).includes('联调A' + RUN_TAG), 10000)
    check('draft-save', Boolean(draftSaved), '1.2s autosave persisted draft with 联调A')

    // ---- 3. draft restore after reload ------------------------------------
    await openDocEditor()
    const restored = (await editorText()).includes('联调A' + RUN_TAG)
    check('draft-restore', restored, 'reload restores draft into the editor')

    // ---- 4. submit draft (commit re-ingests synchronously, ~5s) ------------
    await page.waitForFunction(
      () => (document.querySelector('.doc-main-drawer .md-editor__save')?.innerText || '').trim() === '已保存',
      { timeout: 10000 },
    )
    const beforeVersion = await contentVersion()
    const submitted = await clickButtonByText('提交', '.doc-main-drawer')
    check('submit-click', submitted, 'submit button clicked')
    const commitDone = await waitApi(async () => {
      const version = await contentVersion()
      const draft = await api('GET', '/api/v1/knowledge/' + knowledgeId + '/draft')
      return version && version !== beforeVersion && !draft.body?.data?.content ? version : null
    }, 40000)
    check('commit-version', Boolean(commitDone), 'commit created a new version and cleared the draft')
    const editorClosed = await page.waitForFunction(
      () => !document.querySelector('.doc-main-drawer .cm-editor'),
      { timeout: 15000 },
    ).then(() => true).catch(() => false)
    check('editor-closed', editorClosed, 'editor closed after submit')
    const toastShown = await page.waitForFunction(
      () => (document.body.innerText || '').includes('已提交并重新入库'),
      { timeout: 10000 },
    ).then(() => true).catch(() => false)
    check('submit-toast', toastShown, 'success toast 已提交并重新入库 shown')
    await page.screenshot({ path: path.join(OUT, 'real-editor-kb-preview.png') })

    // ---- 5. stale draft lock + split merge path ----------------------------
    // Seed one extra committed version so the conflict rollback below always
    // has an older version to target on a fresh knowledge base.
    const seedBase = await contentVersion()
    const seedCommit = await api('POST', '/api/v1/knowledge/' + knowledgeId + '/draft/commit', {
      content: await contentMarkdown(),
      base_version_id: seedBase,
      message: '联调基线版本',
    })
    check('version-seed', seedCommit.status === 200, `extra baseline version ok (${seedCommit.status})`)
    await openDocEditor()
    await focusEditorEnd('.doc-main-drawer .cm-content')
    await page.keyboard.type('，联调B' + RUN_TAG)
    const draftB = await waitApi(async () => (await draftContent()).includes('联调B' + RUN_TAG), 10000)
    check('conflict-draft', Boolean(draftB), 'draft with 联调B saved before conflict setup')
    // Simulate an out-of-band commit so the draft's base version goes stale.
    const staleBase = await contentVersion()
    const externalMarker = '联调标题'
    // Simulate an out-of-band version bump without touching the draft table:
    // rolling back to the previous version creates a new current version, so
    // the saved draft's base version goes stale and the server locks it.
    const versionsRes = await api('GET', '/api/v1/knowledge/' + knowledgeId + '/versions')
    const versions = versionsRes.body?.data?.versions || []
    const olderVersion = versions.find((v) => !v.is_current)
    if (!olderVersion) throw new Error('need an older version for conflict setup')
    const rollback = await api(
      'POST',
      '/api/v1/knowledge/' + knowledgeId + '/versions/' + olderVersion.id + '/rollback',
      { comment: '联调外部提交' },
    )
    check('conflict-setup', rollback.status === 200, `out-of-band rollback ok (${rollback.status})`)
    // Reopen the editor: server draft conflict snapshot locks the stale draft.
    await openDocEditor()
    const bannerShown = await page.waitForFunction(
      () => (document.querySelector('.doc-draft-banner')?.innerText || '').includes('已锁定'),
      { timeout: 15000 },
    ).then(() => true).catch(() => false)
    check('conflict-banner', bannerShown, 'stale draft shows locked banner')
    await page.screenshot({ path: path.join(OUT, 'real-editor-kb-locked.png') })
    const viewDiffClicked = await page.evaluate(() => {
      const button = [...document.querySelectorAll('.doc-draft-banner button')].find(
        (b) => (b.innerText || '').trim() === '查看差异' && b.getBoundingClientRect().width > 0,
      )
      if (!button) return false
      button.click()
      return true
    })
    check('conflict-view-diff', viewDiffClicked, 'clicked 查看差异')
    const mergePane = await page.waitForSelector('.doc-merge-pane', { timeout: 15000 }).then(() => true).catch(() => false)
    check('conflict-merge-pane', mergePane, 'split merge pane opened')
    const leftDiff = await page.waitForFunction(
      (marker) => (document.querySelector('.doc-merge-pane__left')?.innerText || '').includes(marker),
      { timeout: 15000 },
      '联调B' + RUN_TAG,
    ).then(() => true).catch(() => false)
    check('conflict-left-draft', leftDiff, 'left pane shows the draft diff')
    const rightLatest = await page.waitForFunction(
      (marker) => (document.querySelector('.doc-merge-pane__right .cm-content')?.innerText || '').includes(marker),
      { timeout: 15000 },
      externalMarker,
    ).then(() => true).catch(() => false)
    check('conflict-right-latest', rightLatest, 'right pane edits the latest version')
    await page.screenshot({ path: path.join(OUT, 'real-editor-kb-merge.png') })
    // Edit the latest side and submit the merged version.
    await focusEditorEnd('.doc-merge-pane__right .cm-content')
    const mergeMarker = '，合并补丁' + RUN_TAG
    await page.keyboard.type(mergeMarker)
    await page.waitForFunction(
      () => (document.querySelector('.doc-merge-pane__right .md-editor__save')?.innerText || '').trim() === '已保存',
      { timeout: 10000 },
    ).catch(() => undefined)
    const mergeSubmitClicked = await page.evaluate(() => {
      const button = [...document.querySelectorAll('.doc-merge-pane__actions button')].find(
        (b) => (b.innerText || '').trim() === '提交合并版本' && b.getBoundingClientRect().width > 0,
      )
      if (!button) return false
      button.click()
      return true
    })
    check('conflict-merge-submit', mergeSubmitClicked, 'clicked 提交合并版本')
    await page.waitForFunction(() => !document.querySelector('.doc-merge-pane'), { timeout: 60000 })
    const mergeDone = await waitApi(async () => {
      const markdown = await contentMarkdown()
      return markdown.includes(externalMarker) && markdown.includes(mergeMarker) ? markdown : null
    }, 40000)
    check('conflict-merge-success', Boolean(mergeDone), 'merged version committed with latest + local markers')

    // ---- 6. editor still usable after conflict merge -----------------------
    await openDocEditor()
    await focusEditorEnd('.doc-main-drawer .cm-content')
    await page.keyboard.type('，联调C' + RUN_TAG)
    const draftC = await waitApi(async () => (await draftContent()).includes('联调C' + RUN_TAG), 10000)
    check('post-conflict-edit', Boolean(draftC), 'editor keeps working after conflict merge')

    // Cancel edit mode; the draft stays for cleanup.
    await clickButtonByText('取消', '.doc-main-drawer')
    await new Promise((resolve) => setTimeout(resolve, 500))

    const expectedNetworkErrors = consoleErrors.filter((text) => !text.includes('409'))
    check('console-errors', expectedNetworkErrors.length === 0, `console errors: ${expectedNetworkErrors.length} (409 network log excluded)`)
    check('page-errors', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
    if (expectedNetworkErrors.length) record('console-samples', expectedNetworkErrors.slice(0, 3).join(' | ').slice(0, 400))
  } finally {
    fs.writeFileSync(path.join(OUT, 'markdown-editor-real-pages.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
  }

  if (failures.length) {
    console.error(`\n${failures.length} failure(s)`)
    for (const failure of failures) console.error(`- [${failure.step}] ${failure.detail}`)
    process.exit(1)
  }
  console.log('\nAll knowledge-base real-page editor checks passed')
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
