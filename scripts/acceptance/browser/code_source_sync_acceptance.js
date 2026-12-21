/**
 * Async code-source sync acceptance (production stack, real RAG).
 *
 * Covers:
 *  - KB detail -> "添加代码项目" dialog -> local corpus submit returns immediately
 *  - progress card shows status/stage/files while the worker runs
 *  - duplicate submit returns 409 with the active task id
 *  - closing and reopening the dialog re-attaches the running task (latest)
 *  - completion shows result summary, refreshes the document list
 *  - code sync no longer auto-enables the KB graph switch
 *  - console/page errors stay empty; temp KB + corpus cleaned up
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:6151 \
 *     node scripts/acceptance/browser/code_source_sync_acceptance.js
 *
 * Env: CHROME_PATH, ACCEPT_OUT, WELLREAD_API, WELLREAD_APP_CONTAINER.
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { execFileSync } = require('child_process')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:6151'
const API = process.env.WELLREAD_API || 'http://localhost:6152'
const APP_CONTAINER = process.env.WELLREAD_APP_CONTAINER || 'WellRead-App'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_code_sync_accept')
fs.mkdirSync(OUT, { recursive: true })

function readEnv() {
  const env = {}
  const file = path.join(ROOT, 'deployments/.env')
  for (const line of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const m = line.match(/^([A-Z_]+)=(.*)$/)
    if (m) env[m[1]] = m[2].replace(/^['"]|['"]$/g, '')
  }
  return env
}
const env = readEnv()

const CODE_FILES = [
  'internal/agent/tools/knowledge_search.go',
  'internal/agent/tools/execution_policy.go',
  'internal/agent/tools/web_fetch.go',
  'internal/agent/tools/grep_chunks.go',
  'internal/agent/tools/get_document_info.go',
  'internal/agent/tools/registry.go',
  'internal/agent/tools/list_knowledge_chunks.go',
  'internal/agent/tools/workspace_tools.go',
  'internal/agent/tools/mcp_exposure.go',
  'internal/agent/tools/search_conversations.go',
  'internal/searchutil/chunkmerge.go',
  'internal/searchutil/textutil.go',
  'internal/searchutil/imageinfo.go',
  'internal/searchutil/normalize.go',
  'internal/infrastructure/web_fetch/fetcher.go',
  'internal/infrastructure/web_fetch/markdown.go',
]
const CORPUS_CONTAINER = '/app/.code-sync-accept'

const failures = []
const results = { when: new Date().toISOString(), base: BASE, checks: [], consoleErrors: [], pageErrors: [] }
function check(step, condition, detail) {
  results.checks.push({ step, ok: !!condition, detail })
  console.log(`[${condition ? 'PASS' : 'FAIL'} ${step}] ${detail}`)
  if (!condition) failures.push({ step, detail })
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

function prepareCorpus() {
  const dir = path.join(ROOT, 'app', '.code-sync-accept')
  fs.rmSync(dir, { recursive: true, force: true })
  fs.mkdirSync(dir, { recursive: true })
  for (const rel of CODE_FILES) {
    const dst = path.join(dir, rel)
    fs.mkdirSync(path.dirname(dst), { recursive: true })
    fs.copyFileSync(path.join(ROOT, 'app', rel), dst)
  }
  fs.copyFileSync(path.join(ROOT, 'app', 'go.mod'), path.join(dir, 'go.mod'))
  try { execFileSync('docker', ['exec', APP_CONTAINER, 'rm', '-rf', CORPUS_CONTAINER], { stdio: 'ignore' }) } catch {}
  execFileSync('docker', ['cp', dir + '/.', APP_CONTAINER + ':' + CORPUS_CONTAINER])
  return dir
}

function cleanupCorpus() {
  try { fs.rmSync(path.join(ROOT, 'app', '.code-sync-accept'), { recursive: true, force: true }) } catch {}
  try { execFileSync('docker', ['exec', APP_CONTAINER, 'rm', '-rf', CORPUS_CONTAINER], { stdio: 'ignore' }) } catch {}
}

async function waitFor(fn, timeout = 20000, interval = 120, label = 'condition') {
  const started = Date.now()
  while (Date.now() - started < timeout) {
    try {
      const value = await fn()
      if (value) return value
    } catch {
      // keep polling while the page transitions
    }
    await sleep(interval)
  }
  throw new Error('timeout waiting for ' + label)
}

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--window-size=1600,960', '--lang=zh-CN'],
    defaultViewport: { width: 1600, height: 960 },
  })
  const page = await browser.newPage()
  const consoleErrors = []
  const pageErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  const RUN_TAG = 'cs' + String(Date.now()).slice(-6)
  let kbId = ''
  let apiToken = ''
  let taskId = ''
  let corpusDir = ''

  async function api(method, url, body) {
    const res = await fetch(API + url, {
      method,
      headers: {
        Authorization: 'Bearer ' + apiToken,
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await res.text()
    let json = null
    try { json = JSON.parse(text) } catch { json = text }
    return { status: res.status, body: json }
  }

  try {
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
    apiToken = await page.evaluate(() => localStorage.getItem('gaze_token'))
    check('login', !!apiToken, 'owner login via UI')

    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=10')
    const kbList = kbs.body?.data || []
    let sample = kbList.find((kb) => kb.summary_model_id && kb.embedding_model_id) || {}
    if (!sample.embedding_model_id) {
      for (const kb of kbList) {
        const detail = await api('GET', '/api/v1/knowledge-bases/' + kb.id)
        const data = detail.body?.data
        if (data?.embedding_model_id && data?.summary_model_id) { sample = data; break }
      }
    }
    if (!sample.embedding_model_id || !sample.summary_model_id) throw new Error('no sample KB with embedding + summary model')

    const created = await api('POST', '/api/v1/knowledge-bases', {
      name: '代码同步验收-' + RUN_TAG,
      type: 'document',
      embedding_model_id: sample.embedding_model_id,
      summary_model_id: sample.summary_model_id,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: false },
      graph_enabled: false,
      card_coarse_enabled: false,
    })
    if (created.status !== 201 && created.status !== 200) throw new Error('create KB failed: ' + JSON.stringify(created.body).slice(0, 300))
    kbId = created.body.data.id
    results.kbId = kbId

    corpusDir = prepareCorpus()

    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}`, { waitUntil: 'networkidle2' })
    const opened = await page.evaluate(() => {
      const icon = document.querySelector('.t-icon-code, [class*="t-icon-code"]')
      const btn = icon && icon.closest('button')
      if (btn) { btn.click(); return true }
      return false
    })
    check('open-dialog-button', opened, 'code icon button found')
    await waitFor(() => page.evaluate(() => {
      const dialog = [...document.querySelectorAll('.t-dialog')].find((d) => d.offsetParent !== null && d.textContent.includes('添加代码项目'))
      return !!dialog
    }), 6000, 120, 'code source dialog')
    check('dialog-open', true, 'code source dialog visible')

    await page.evaluate(() => {
      const label = [...document.querySelectorAll('.t-dialog label')].find((l) => l.textContent.includes('本地目录'))
      if (label) label.click()
    })
    const pathInput = await page.waitForSelector('.t-dialog input[placeholder*="/path/to/project"]', { timeout: 5000 })
    await pathInput.focus()
    await page.keyboard.down('Control')
    await page.keyboard.press('KeyA')
    await page.keyboard.up('Control')
    await page.keyboard.press('Backspace')
    await pathInput.type(CORPUS_CONTAINER)

    const submitStart = Date.now()
    await page.evaluate(() => {
      const btn = [...document.querySelectorAll('.t-dialog button')].find((b) => b.textContent.includes('开始同步'))
      if (btn) btn.click()
    })
    const progress = await page.waitForSelector('.t-dialog .progress-card', { timeout: 10000 })
    const submitMs = Date.now() - submitStart
    const firstStatus = await page.evaluate(() => document.querySelector('.t-dialog .progress-status')?.textContent?.trim() || '')
    check('admit-fast', submitMs < 5000, `progress card appeared in ${submitMs}ms (${firstStatus})`)
    check('progress-visible', !!progress, 'progress card rendered')

    const latest = await waitFor(async () => {
      const res = await api('GET', `/api/v1/knowledge-bases/${kbId}/code-source/latest`)
      const task = res.body?.data
      return task && (task.status === 'pending' || task.status === 'running' || task.status === 'succeeded') ? task : null
    }, 15000, 200, 'latest task')
    taskId = latest.task_id || latest.id
    results.taskId = taskId
    check('latest-task', !!taskId, `task=${taskId} status=${latest.status} stage=${latest.stage}`)

    const dup = await api('POST', `/api/v1/knowledge-bases/${kbId}/code-source`, {
      kind: 'local', path: CORPUS_CONTAINER, ignore: ['*_test.go'], max_files: 50,
    })
    const dupTaskId = dup.body?.data?.task_id || dup.body?.data?.id
    check('duplicate-409', dup.status === 409 && dupTaskId === taskId, `status=${dup.status} task=${dupTaskId}`)

    const closed = await page.evaluate(() => {
      const dialog = [...document.querySelectorAll('.t-dialog')].find((d) => d.offsetParent !== null)
      if (!dialog) return false
      const close = dialog.querySelector('.t-dialog__close, [class*="dialog__close"]')
      if (close) { close.click(); return true }
      const cancel = [...dialog.querySelectorAll('button')].find((b) => b.textContent.includes('取消'))
      if (cancel) { cancel.click(); return true }
      return false
    })
    await waitFor(() => page.evaluate(() => ![...document.querySelectorAll('.t-dialog')].some((d) => d.offsetParent !== null && d.textContent.includes('添加代码项目'))), 5000, 120, 'dialog closed')
    const reopen = await page.evaluate(() => {
      const icon = document.querySelector('.t-icon-code, [class*="t-icon-code"]')
      const btn = icon && icon.closest('button')
      if (btn) { btn.click(); return true }
      return false
    })
    const reProgress = await waitFor(async () => {
      return page.evaluate(() => {
        const card = document.querySelector('.t-dialog .progress-card')
        if (!card) return null
        return {
          status: document.querySelector('.t-dialog .progress-status')?.textContent?.trim() || '',
          stage: document.querySelector('.t-dialog .progress-stage')?.textContent?.trim() || '',
          files: document.querySelector('.t-dialog .progress-files')?.textContent?.trim() || '',
        }
      })
    }, 10000, 150, 'reopened progress card')
    check('reopen-takeover', closed && reopen && !!reProgress, `closed=${closed} reopened=${reopen} status=${reProgress.status} stage=${reProgress.stage} files=${reProgress.files}`)

    let finalTask = null
    const started = Date.now()
    while (Date.now() - started < 900000) {
      const res = await api('GET', `/api/v1/knowledge-bases/${kbId}/code-source/tasks/${encodeURIComponent(taskId)}`)
      const task = res.body?.data
      if (task) {
        results.lastTask = task
        if (task.status === 'succeeded' || task.status === 'failed') { finalTask = task; break }
      }
      await sleep(1500)
    }
    check('task-succeeded', finalTask && finalTask.status === 'succeeded', `status=${finalTask?.status} error=${finalTask?.error || ''}`)
    const r = finalTask?.result || {}
    check('task-result', (r.files || 0) >= CODE_FILES.length && !(r.failed_files || []).length && !r.graph_error,
      `files=${r.files} chunks=${r.chunks} skipped=${r.skipped} failed=${(r.failed_files || []).length} graph_error=${r.graph_error || 'none'} card_failed=${r.card_failed || 0} duration_ms=${r.duration_ms || 0}`)

    const uiDone = await waitFor(async () => {
      return page.evaluate(() => {
        const dialog = [...document.querySelectorAll('.t-dialog')].find((d) => d.offsetParent !== null && d.textContent.includes('添加代码项目'))
        if (!dialog) return null
        const text = dialog.textContent || ''
        return text.includes('已完成') || text.includes('已同步') ? text : null
      })
    }, 20000, 200, 'dialog completion')
    check('ui-complete', uiDone.includes('已同步'), 'dialog shows success summary')

    const docs = await api('GET', `/api/v1/knowledge-bases/${kbId}/knowledge?page=1&page_size=100`)
    const docList = docs.body?.data || []
    const titles = docList.map((d) => String(d.title || d.file_name || ''))
    check('docs-synced', docList.length >= CODE_FILES.length && titles.some((t) => t.includes('knowledge_search.go')),
      `docs=${docList.length} sample=${titles.find((t) => t.includes('knowledge_search.go')) || 'missing'}`)
    const syncedStatuses = docList.every((d) => !d.engine_sync_status || d.engine_sync_status === 'synced')
    check('engine-synced', syncedStatuses, 'all docs engine_sync_status=synced')

    const kbAfter = await api('GET', '/api/v1/knowledge-bases/' + kbId)
    const kbData = kbAfter.body?.data || {}
    check('auto-enable-off', kbData.graph_enabled === false && kbData.card_coarse_enabled === false,
      `graph_enabled=${kbData.graph_enabled} card_coarse_enabled=${kbData.card_coarse_enabled}`)

    await sleep(800)
    check('console-clean', consoleErrors.length === 0, `console errors=${consoleErrors.length}`)
    check('page-errors-clean', pageErrors.length === 0, `page errors=${pageErrors.length}`)
  } catch (e) {
    results.fatal = e && e.stack ? e.stack : String(e)
  } finally {
    if (kbId && apiToken) {
      try {
        const del = await api('DELETE', '/api/v1/knowledge-bases/' + kbId)
        console.log(`[cleanup] delete KB ${kbId} status=${del.status}`)
        let gone = false
        for (let i = 0; i < 20 && !gone; i += 1) {
          const g = await api('GET', '/api/v1/knowledge-bases/' + kbId)
          if (g.status === 404) gone = true
          else await sleep(500)
        }
        console.log(`[cleanup] KB gone=${gone}`)
      } catch (e) {
        console.log('[cleanup] delete KB failed: ' + e.message)
      }
    }
    cleanupCorpus()
    results.consoleErrors = consoleErrors
    results.pageErrors = pageErrors
    fs.writeFileSync(path.join(OUT, 'code_source_sync_results.json'), JSON.stringify(results, null, 2))
    await browser.close()
    if (failures.length || results.fatal) {
      console.log('\nfailures:', failures)
      if (results.fatal) console.log(results.fatal)
      process.exitCode = 1
    } else {
      console.log(`\nALL PASS (${results.checks.length} checks)`)
    }
  }
}

main().catch((e) => { console.error(e); process.exit(1) })
