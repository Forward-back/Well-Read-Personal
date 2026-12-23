/**
 * First-batch acceptance: global MarkdownEditor on skill editor and reading report.
 *
 * Covers:
 *  - MarkdownEditor stays unloaded on skills catalog until the online editor opens
 *  - skill online editor renders MarkdownEditor split/preview, blocks image upload, creates a skill
 *  - editing that skill pre-fills instructions from the catalog read endpoint
 *  - reading report dialog renders MarkdownEditor only after open, blocks image upload,
 *    toggles fullscreen and renders the argument-chain Mermaid inline
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/editor_unification_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { execFileSync } = require('child_process')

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

function psql(sql) {
  const args = ['exec']
  if (env.DB_PASSWORD) args.push('-e', `PGPASSWORD=${env.DB_PASSWORD}`)
  args.push('WellRead-Postgres', 'psql', '-U', env.DB_USER || 'postgres', '-d', env.DB_NAME || 'WellRead', '-t', '-A', '-c', sql)
  return (execFileSync('docker', args, { encoding: 'utf8' }) || '').trim()
}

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
  page.setDefaultTimeout(30000)
  const consoleErrors = []
  const pageErrors = []
  const requests = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => pageErrors.push(String(e)))
  page.on('request', (req) => requests.push(req.url()))

  const editorRequests = () => requests.filter((url) => /MarkdownEditor\.vue|@codemirror|vendor-editor/.test(url))

  async function api(method, url) {
    return page.evaluate(async ({ method, url }) => {
      const token = localStorage.getItem('gaze_token')
      const res = await fetch(url, { method, headers: { Authorization: 'Bearer ' + token } })
      const text = await res.text()
      let body = null
      try { body = JSON.parse(text) } catch { body = text }
      return { status: res.status, body }
    }, { method, url })
  }

  async function waitFor(fn, timeout = 30000, label = 'condition') {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const value = await fn()
      if (value) return value
      await new Promise((resolve) => setTimeout(resolve, 300))
    }
    console.log(`[timeout] ${label}`)
    return null
  }

  async function clickText(selector, text, exact = true) {
    const ok = await page.evaluate(({ selector, text, exact }) => {
      const el = [...document.querySelectorAll(selector)]
        .filter((node) => node.offsetWidth || node.offsetHeight)
        .find((node) => {
          const value = (node.innerText || '').trim()
          return exact ? value === text : value.includes(text)
        })
      if (!el) return false
      el.click()
      return true
    }, { selector, text, exact })
    if (!ok) throw new Error(`clickText missing ${selector} "${text}"`)
  }

  const skillName = 'editor-unify-' + String(Date.now()).slice(-6)
  let skillId = ''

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
    record('login', 'owner logged in')

    // ---- skills page: lazy loading -----------------------------------------
    requests.length = 0
    await page.goto(BASE + '/platform/skills', { waitUntil: 'networkidle2' })
    await page.waitForFunction(() => document.body.innerText.includes('技能'), { timeout: 20000 })
    check('skills-lazy-before', editorRequests().length === 0, `editor requests before editor mount=${editorRequests().length}`)

    await clickText('.skp-btn', '添加技能', true)
    await page.waitForSelector('.skp-tabs', { timeout: 10000 })
    check('skills-lazy-upload-tab', editorRequests().length === 0, `editor requests on upload tab=${editorRequests().length}`)
    await clickText('.skp-tabs button', '在线撰写', true)
    await page.waitForSelector('.md-editor.skp-markdown-editor', { timeout: 20000 })
    await page.waitForSelector('.md-editor.skp-markdown-editor .cm-content', { timeout: 20000 })
    check('skills-lazy-after', editorRequests().length > 0, `editor requests after mount=${editorRequests().length}`)

    await page.type('#skill-name', skillName, { delay: 5 })
    await page.type('#skill-description', '验证全局 MarkdownEditor 技能编辑', { delay: 5 })
    await page.click('.md-editor.skp-markdown-editor .cm-content')
    await page.keyboard.type('# 技能步骤', { delay: 5 })
    await page.keyboard.press('Enter')
    await page.keyboard.type('第一步说明', { delay: 5 })

    const skillImageButtons = await page.evaluate(() =>
      [...document.querySelectorAll('.md-editor.skp-markdown-editor .md-editor__actions button')]
        .filter((b) => (b.innerText || '').includes('插入图片')).length)
    check('skills-no-image-button', skillImageButtons === 0, `skill image buttons=${skillImageButtons}`)

    await clickText('.md-editor.skp-markdown-editor .md-editor__seg button', '预览', true)
    const skillPreview = await waitFor(async () => {
      const text = await page.evaluate(() => document.querySelector('.md-editor.skp-markdown-editor .md-editor__preview')?.innerText || '')
      return text.includes('技能步骤') ? text : null
    }, 10000, 'skill preview')
    check('skills-preview-renders', Boolean(skillPreview), 'skill preview renders MarkdownEditor markdown')

    await clickText('.skp-editor-head button', '创建技能', true)
    await page.waitForFunction((name) => {
      return document.querySelector('.skp-detail-title-row h1')?.textContent?.trim() === name
    }, { timeout: 20000 }, skillName)
    record('skills-create', `created ${skillName}`)

    const catalog = await api('GET', '/api/v1/skills/catalog')
    const createdSkill = (catalog.body?.data || []).find((item) => item.name === skillName)
    skillId = createdSkill?.id || ''
    check('skills-created-in-catalog', Boolean(skillId), `catalog id=${skillId}`)

    // ---- skills edit prefill from catalog read endpoint ---------------------
    await clickText('.skp-detail-actions button', '编辑', true)
    await page.waitForSelector('.md-editor.skp-markdown-editor', { timeout: 20000 })
    const editText = await waitFor(async () => {
      const text = await page.evaluate(() => document.querySelector('.md-editor.skp-markdown-editor .cm-content')?.innerText || '')
      return text.includes('技能步骤') && text.includes('第一步说明') ? text : null
    }, 15000, 'skill edit prefill')
    check('skills-edit-prefill', Boolean(editText), 'existing skill instructions loaded into MarkdownEditor')
    check('skills-edit-name', (await page.$eval('#skill-name', (el) => el.value)) === skillName, 'skill name prefilled')

    // ---- reading report editor ---------------------------------------------
    const readingRunId = process.env.READING_RUN_ID || psql(
      "select id from reading_runs where status='finished' and plan->>'state_version'='3' and jsonb_array_length(coalesce(final->'argument_chain','[]'::jsonb)) > 0 order by updated_at desc limit 1",
    )
    check('reading-run-found', Boolean(readingRunId), `run=${readingRunId}`)

    requests.length = 0
    await page.goto(BASE + '/platform/reading?run_id=' + encodeURIComponent(readingRunId), { waitUntil: 'networkidle2' })
    await page.waitForFunction(() => [...document.querySelectorAll('button')].some((b) => (b.innerText || '').trim() === '报告'), { timeout: 20000 })
    check('report-lazy-before', editorRequests().length === 0, `editor requests before report open=${editorRequests().length}`)

    await clickText('.rv-action-btn', '报告', true)
    await page.waitForSelector('.md-editor.rv-report-md__editor', { timeout: 20000 })
    check('report-lazy-after', editorRequests().length > 0, `editor requests after report open=${editorRequests().length}`)
    const reportImageButtons = await page.evaluate(() =>
      [...document.querySelectorAll('.md-editor.rv-report-md__editor .md-editor__actions button')]
        .filter((b) => (b.innerText || '').includes('插入图片')).length)
    check('report-no-image-button', reportImageButtons === 0, `report image buttons=${reportImageButtons}`)
    check('report-editor-modes', await page.evaluate(() =>
      [...document.querySelectorAll('.md-editor.rv-report-md__editor .md-editor__seg button')].map((b) => b.innerText.trim()).join(',') === '编辑,分屏,预览'),
      'report editor uses global mode tabs')

    const reportPreviewText = await waitFor(async () => {
      const text = await page.evaluate(() => document.querySelector('.md-editor.rv-report-md__editor .md-editor__preview')?.innerText || '')
      return text.trim().length > 0 ? text : null
    }, 15000, 'report preview text')
    check('report-preview-renders', Boolean(reportPreviewText), `report preview chars=${(reportPreviewText || '').length}`)

    const argumentNode = await waitFor(async () => {
      return page.evaluate(() => Boolean(document.querySelector('.md-editor.rv-report-md__editor .md-editor__preview svg [id*="flowchart-E"]')))
    }, 30000, 'argument chain mermaid')
    check('report-argument-chain', Boolean(argumentNode), 'argument chain Mermaid renders inline in report preview')

    await page.click('.rv-report-md__fullscreen')
    const fullscreenOn = await waitFor(async () => page.evaluate(() => Boolean(document.querySelector('.rv-report-md.is-fullscreen'))), 5000, 'report fullscreen')
    check('report-fullscreen-toggle', Boolean(fullscreenOn), 'report fullscreen toggles')
    await page.click('.rv-report-md__fullscreen')
    check('report-fullscreen-off', await page.evaluate(() => !document.querySelector('.rv-report-md.is-fullscreen')), 'report fullscreen turns off')
    await clickText('.rv-report-page__actions button', '取消', true)
    check('report-canceled', await page.evaluate(() => !document.querySelector('.rv-report-page')), 'report dialog closed without saving')

    const unexpectedConsole = consoleErrors.filter((msg) => !/status of 400/.test(msg) && !/status of 404/.test(msg))
    check('console-clean', unexpectedConsole.length === 0, `unexpected console errors=${unexpectedConsole.length}`)
    check('page-clean', pageErrors.length === 0, `page errors=${pageErrors.length}`)
    if (unexpectedConsole.length) console.log('console sample:', unexpectedConsole.slice(0, 5))
    if (pageErrors.length) console.log('page sample:', pageErrors.slice(0, 5))
  } finally {
    if (skillId) {
      try {
        await api('DELETE', '/api/v1/skills/catalog/' + encodeURIComponent(skillId))
      } catch (error) {
        console.log('cleanup skill failed', skillId, error.message)
      }
    }
    fs.writeFileSync(path.join(OUT, 'editor_unification_log.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors, skillName }, null, 2))
    await browser.close()
  }

  console.log('\n==== SUMMARY ====')
  console.log(JSON.stringify({ skillName, checks: log.length, failures: failures.length }, null, 2))
  if (failures.length) {
    for (const f of failures) console.log(`FAIL ${f.step}: ${f.detail}`)
    process.exit(1)
  }
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
