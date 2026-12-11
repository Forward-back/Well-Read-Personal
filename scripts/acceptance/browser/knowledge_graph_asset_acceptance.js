/**
 * P0 graph + image asset acceptance (5173 + real dev backend).
 *
 * Covers:
 *  - KB advanced settings graph/card switches persist and gate each other
 *  - editor image insert (button -> upload -> resource:// -> cursor after snippet)
 *  - preview image is authorized and renders
 *  - asset upload limits (SVG rejected, >10MB rejected)
 *  - 61 distinct refs rejected on document create
 *  - zip import rewrites image refs to resource:// and image is readable
 *  - KB copy clones image bytes; target image survives source doc delete
 *  - trash/restore keeps image readable
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/knowledge_graph_asset_acceptance.js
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

const PNG_PATH = path.join(OUT, 'asset-sample.png')
function ensurePngFixture() {
  const script = [
    'Add-Type -AssemblyName System.Drawing',
    '$bmp = New-Object System.Drawing.Bitmap(64,64)',
    '$g = [System.Drawing.Graphics]::FromImage($bmp)',
    '$g.Clear([System.Drawing.Color]::FromArgb(255,210,70,70))',
    '$g.Dispose()',
    `$bmp.Save('${PNG_PATH.replace(/'/g, "''")}', [System.Drawing.Imaging.ImageFormat]::Png)`,
    '$bmp.Dispose()',
  ].join('; ')
  execFileSync('powershell.exe', ['-NoProfile', '-Command', script])
}
ensurePngFixture()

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

function buildZipFixture(stamp) {
  const dir = path.join(OUT, `zip-fixture-${stamp}`)
  fs.mkdirSync(path.join(dir, 'notes', 'images'), { recursive: true })
  fs.writeFileSync(
    path.join(dir, 'notes', 'index.md'),
    [
      '# 压缩包验收',
      '',
      '正文引用图片：',
      '',
      '![示例图](images/pic.png)',
      '',
    ].join('\n'),
  )
  fs.copyFileSync(PNG_PATH, path.join(dir, 'notes', 'images', 'pic.png'))
  const zip = path.join(dir, 'fixture.zip')
  const src = path.join(dir, 'notes', '*')
  execFileSync('powershell.exe', [
    '-NoProfile',
    '-Command',
    `Compress-Archive -Path '${src}' -DestinationPath '${zip}' -Force`,
  ])
  return zip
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

  async function uploadBlob(url, base64, filename, mime) {
    return page.evaluate(async ({ url, base64, filename, mime }) => {
      const token = localStorage.getItem('gaze_token')
      const bin = atob(base64)
      const bytes = new Uint8Array(bin.length)
      for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i)
      const form = new FormData()
      form.append('file', new File([bytes], filename, { type: mime }))
      const res = await fetch(url, {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + token },
        body: form,
      })
      const text = await res.text()
      let json = null
      try { json = JSON.parse(text) } catch { json = text }
      return { status: res.status, body: json }
    }, { url, base64, filename, mime })
  }

  async function uploadOversize(url) {
    return page.evaluate(async (url) => {
      const token = localStorage.getItem('gaze_token')
      const bytes = new Uint8Array(10 * 1024 * 1024 + 1)
      bytes.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a], 0)
      const form = new FormData()
      form.append('file', new File([bytes], 'huge.png', { type: 'image/png' }))
      const res = await fetch(url, {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + token },
        body: form,
      })
      const text = await res.text()
      let json = null
      try { json = JSON.parse(text) } catch { json = text }
      return { status: res.status, body: json }
    }, url)
  }

  async function waitApi(predicate, timeout = 20000) {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const result = await predicate()
      if (result) return result
      await new Promise((resolve) => setTimeout(resolve, 500))
    }
    return null
  }

  const editorText = () => page.evaluate(() => {
    const content = document.querySelector('.doc-main-drawer .cm-content')
    return content ? content.innerText : ''
  })

  async function openDocEditor(kbId, title) {
    await page.goto(BASE + '/platform/knowledge-bases/' + kbId, { waitUntil: 'networkidle2' })
    await page.waitForFunction((t) => (document.body.innerText || '').includes(t), { timeout: 20000 }, title)
    const clicked = await page.evaluate((t) => {
      const titleEl = [...document.querySelectorAll('.doc-card-area *')]
        .find((el) => (el.innerText || '').trim().startsWith(t) && el.children.length === 0)
      if (!titleEl) return false
      const card = titleEl.closest('[class*="card"], [class*="row"], a, li') || titleEl
      card.click()
      return true
    }, title)
    if (!clicked) throw new Error('doc card not found: ' + title)
    await page.waitForSelector('.doc-main-drawer', { timeout: 20000 })
    await page.waitForFunction(
      () => [...document.querySelectorAll('.doc-main-drawer button')].some((b) => (b.innerText || '').trim() === '编辑'),
      { timeout: 20000 },
    )
    await page.evaluate(() => {
      const button = [...document.querySelectorAll('.doc-main-drawer button')].find((b) => (b.innerText || '').trim() === '编辑')
      button?.click()
    })
    await page.waitForSelector('.doc-main-drawer .cm-editor', { timeout: 20000 })
    await page.waitForFunction(
      () => (document.querySelector('.doc-main-drawer .cm-content')?.innerText || '').trim().length > 0,
      { timeout: 20000 },
    )
  }

  async function focusEditorEnd() {
    const box = await page.evaluate(() => {
      const el = document.querySelector('.doc-main-drawer .cm-content')
      if (!el) return null
      const rect = el.getBoundingClientRect()
      return { x: rect.left + 60, y: rect.top + 30 }
    })
    if (!box) throw new Error('editor content not found')
    await page.mouse.click(box.x, box.y)
    await page.keyboard.down('Control')
    await page.keyboard.press('End')
    await page.keyboard.up('Control')
  }

  async function setSwitch(label, on) {
    const result = await page.evaluate(({ label, on }) => {
      const row = [...document.querySelectorAll('.setting-row')]
        .find((r) => (r.querySelector('label')?.innerText || '').includes(label))
      if (!row) return 'row-missing'
      const sw = row.querySelector('.t-switch')
      if (!sw) return 'switch-missing'
      const checked = sw.classList.contains('t-is-checked')
      if (checked !== on) sw.click()
      return checked === on ? 'already' : 'clicked'
    }, { label, on })
    return result
  }

  async function switchDisabled(label) {
    return page.evaluate((label) => {
      const row = [...document.querySelectorAll('.setting-row')]
        .find((r) => (r.querySelector('label')?.innerText || '').includes(label))
      const sw = row?.querySelector('.t-switch')
      return Boolean(sw?.classList.contains('t-is-disabled'))
    }, label)
  }

  async function saveSettings() {
    const clicked = await page.evaluate(() => {
      const btn = [...document.querySelectorAll('button')].find((b) => (b.innerText || '').trim() === '保存并关闭')
      if (!btn) return false
      btn.click()
      return true
    })
    if (!clicked) throw new Error('save button not found')
    await page.waitForFunction(
      () => ![...document.querySelectorAll('button')].some((b) => (b.innerText || '').trim() === '保存并关闭' && b.getBoundingClientRect().width > 0),
      { timeout: 20000 },
    ).catch(() => {})
    await new Promise((resolve) => setTimeout(resolve, 800))
    await page.evaluate(() => {
      const cancel = [...document.querySelectorAll('.t-dialog button')].find((b) => (b.innerText || '').trim() === '取消')
      if (cancel && cancel.getBoundingClientRect().width > 0) cancel.click()
    })
    await new Promise((resolve) => setTimeout(resolve, 300))
  }

  const RUN_TAG = String(Date.now()).slice(-6)
  const result = { runTag: RUN_TAG }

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

    // ---- setup: temp KB + manual doc --------------------------------------
    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=10')
    const kbList = kbs.body?.data || []
    let sampleData = kbList.find((kb) => kb.summary_model_id) || {}
    if (!sampleData.embedding_model_id) {
      for (const kb of kbList) {
        const detail = await api('GET', '/api/v1/knowledge-bases/' + kb.id)
        const data = detail.body?.data
        if (data?.embedding_model_id && data?.summary_model_id) {
          sampleData = data
          break
        }
      }
    }
    if (!sampleData.embedding_model_id || !sampleData.summary_model_id) {
      throw new Error('no sample KB with embedding + summary model')
    }
    const created = await api('POST', '/api/v1/knowledge-bases', {
      name: '图谱资产验收库-' + RUN_TAG,
      type: 'document',
      embedding_model_id: sampleData.embedding_model_id,
      summary_model_id: sampleData.summary_model_id || undefined,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: true },
      graph_enabled: true,
      card_coarse_enabled: true,
    })
    if (created.status !== 201 && created.status !== 200) {
      throw new Error('create KB failed: ' + JSON.stringify(created.body).slice(0, 400))
    }
    const kbId = created.body.data.id
    result.kbId = kbId
    record('setup-kb', `temp KB ${kbId}`)

    const docTitle = '图谱资产验收文档-' + RUN_TAG
    const manual = await api('POST', '/api/v1/knowledge-bases/' + kbId + '/knowledge/manual', {
      title: docTitle,
      content: `# ${docTitle}\n\n正文第一段，用于图谱章节节点。\n\n## 第二节\n\n第二段内容。\n`,
      status: 'publish',
    })
    if (manual.status !== 200) throw new Error('create manual doc failed: ' + JSON.stringify(manual.body).slice(0, 400))
    const docId = manual.body.data.id
    result.docId = docId
    const moved = await api('POST', '/api/v1/knowledge/folder', {
      kb_id: kbId,
      knowledge_ids: [docId],
      folder_path: '',
    })
    check('setup-move', moved.status === 200, `manual document moved to KB root (${moved.status})`)
    record('setup-doc', `manual doc ${docId}`)
    const parsed = await waitApi(async () => {
      const detail = await api('GET', '/api/v1/knowledge/' + docId)
      return detail.body?.data?.parse_status === 'completed'
    }, 60000)
    check('setup-parse', Boolean(parsed), 'manual document parsed')

    // ---- 1. settings toggles ----------------------------------------------
    await page.goto(BASE + '/platform/knowledge-bases/' + kbId + '/settings?section=advanced', { waitUntil: 'networkidle2' })
    await page.waitForFunction(() => [...document.querySelectorAll('.setting-row label')].some((l) => l.innerText.includes('启用图谱召回')), { timeout: 20000 })
    const initial = await api('GET', '/api/v1/knowledge-bases/' + kbId)
    check('settings-initial', initial.body?.data?.graph_enabled === true, 'KB created with graph_enabled=true')

    check('toggle-graph-off', (await setSwitch('启用图谱召回', false)) !== 'row-missing', 'graph switch toggled off')
    await new Promise((resolve) => setTimeout(resolve, 300))
    check('card-auto-disabled', await switchDisabled('启用卡片粗召回'), 'card-coarse switch disabled when graph off')
    await saveSettings()
    const afterOff = await waitApi(async () => {
      const res = await api('GET', '/api/v1/knowledge-bases/' + kbId)
      return res.body?.data?.graph_enabled === false ? res : null
    }, 15000)
    check('settings-off-persist', Boolean(afterOff), 'graph_enabled=false persisted')

    await page.goto(BASE + '/platform/knowledge-bases/' + kbId + '/settings?section=advanced', { waitUntil: 'networkidle2' })
    await page.waitForFunction(() => [...document.querySelectorAll('.setting-row label')].some((l) => l.innerText.includes('启用图谱召回')), { timeout: 20000 })
    check('toggle-graph-on', (await setSwitch('启用图谱召回', true)) !== 'row-missing', 'graph switch toggled back on')
    await new Promise((resolve) => setTimeout(resolve, 300))
    check('card-enabled-again', !(await switchDisabled('启用卡片粗召回')), 'card-coarse switch enabled again')
    check('toggle-card-on', (await setSwitch('启用卡片粗召回', true)) !== 'row-missing', 'card-coarse switch toggled on')
    await saveSettings()
    const afterOn = await waitApi(async () => {
      const res = await api('GET', '/api/v1/knowledge-bases/' + kbId)
      return res.body?.data?.graph_enabled === true && res.body?.data?.card_coarse_enabled === true ? res : null
    }, 15000)
    check('settings-on-persist', Boolean(afterOn), 'graph_enabled=true persisted')
    check('card-persist', Boolean(afterOn), 'card_coarse_enabled=true persisted')
    await page.screenshot({ path: path.join(OUT, 'graph-assets-settings.png') })

    // ---- 2. editor image insert -------------------------------------------
    await openDocEditor(kbId, docTitle)
    await focusEditorEnd()
    const fileInput = await page.$('.doc-main-drawer .md-editor input[type=file]')
    check('image-input-present', Boolean(fileInput), 'editor image file input present')
    await fileInput.uploadFile(PNG_PATH)
    const inserted = await waitApi(async () => {
      const text = await editorText()
      const m = text.match(/resource:\/\/([A-Za-z0-9_-]{22})/)
      return m ? m[0] : null
    }, 30000)
    check('image-ref-inserted', Boolean(inserted), 'editor inserted a resource:// reference')
    result.sourceHandle = inserted || ''
    const cursorAtEnd = await page.evaluate(() => {
      const text = document.querySelector('.doc-main-drawer .cm-content')?.innerText || ''
      return /resource:\/\/[A-Za-z0-9_-]{22}\)\s*\n?$/.test(text)
    })
    check('image-cursor-after', cursorAtEnd, 'cursor placed after inserted image snippet')
    await page.keyboard.type('光标验证' + RUN_TAG)
    const typedAfter = await page.evaluate((tag) => {
      const text = document.querySelector('.doc-main-drawer .cm-content')?.innerText || ''
      return /resource:\/\/[A-Za-z0-9_-]{22}\)\s*\n?光标验证/.test(text) && text.includes(tag)
    }, RUN_TAG)
    check('image-cursor-typing', typedAfter, 'typed text lands after the image snippet')

    const draft = await waitApi(async () => {
      const res = await api('GET', '/api/v1/knowledge/' + docId + '/draft')
      const content = res.body?.data?.content || ''
      return content.includes(inserted) ? content : null
    }, 15000)
    check('image-draft-saved', Boolean(draft), 'draft autosave persisted the image reference')

    const imageStatus = await page.evaluate(async (ref) => {
      const token = localStorage.getItem('gaze_token')
      const res = await fetch('/files?file_path=' + encodeURIComponent(ref), { headers: { Authorization: 'Bearer ' + token } })
      return res.status
    }, inserted)
    check('image-fetch', imageStatus === 200, `resource:// fetch returns 200 (got ${imageStatus})`)

    await page.evaluate(() => {
      const btn = [...document.querySelectorAll('.md-editor__seg button')].find((b) => (b.innerText || '').trim() === '预览')
      btn?.click()
    })
    await new Promise((resolve) => setTimeout(resolve, 1200))
    const previewImg = await page.evaluate(() => {
      const img = [...document.querySelectorAll('.doc-main-drawer .md-editor__preview img')]
        .find((el) => (el.getAttribute('data-protected-src') || el.src || '').includes('resource://') || (el.src || '').startsWith('blob:'))
      return img ? { src: img.src, loaded: img.complete && img.naturalWidth > 0 } : null
    })
    check('image-preview-render', Boolean(previewImg?.loaded), `preview image loaded (${previewImg?.src?.slice(0, 40)})`)
    await page.screenshot({ path: path.join(OUT, 'graph-assets-editor-preview.png') })

    // commit the draft so the image becomes part of a version + chunks
    const contentRes = await api('GET', '/api/v1/knowledge/' + docId + '/content')
    const baseVersion = contentRes.body?.data?.version?.id || ''
    const commit = await api('POST', '/api/v1/knowledge/' + docId + '/draft/commit', {
      content: await (async () => (await api('GET', '/api/v1/knowledge/' + docId + '/draft')).body?.data?.content || '')(),
      base_version_id: baseVersion,
      message: '图谱资产验收提交',
    })
    check('image-commit', commit.status === 200, `draft commit with image ok (${commit.status})`)

    // ---- 3. upload limits --------------------------------------------------
    const svg = Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"><rect width="1" height="1"/></svg>').toString('base64')
    const svgRes = await uploadBlob('/api/v1/knowledge-bases/' + kbId + '/assets', svg, 'bad.svg', 'image/svg+xml')
    check('limit-svg', svgRes.status >= 400 && svgRes.status < 500, `SVG upload rejected (${svgRes.status})`)
    const huge = await uploadOversize('/api/v1/knowledge-bases/' + kbId + '/assets')
    check('limit-10mb', huge.status >= 400 && huge.status < 500, `>10MB upload rejected (${huge.status})`)

    const fakeRefs = Array.from({ length: 61 }, (_, i) => {
      const suffix = String(i).padStart(22, '0')
      return `resource://${suffix}`
    })
    const tooMany = await api('POST', '/api/v1/knowledge-bases/' + kbId + '/knowledge/manual', {
      title: '超限图片文档-' + RUN_TAG,
      content: '# 超限\n\n' + fakeRefs.map((r) => `![x](${r})`).join('\n'),
      status: 'publish',
    })
    check('limit-60', tooMany.status >= 400 && tooMany.status < 500, `61 image refs rejected (${tooMany.status})`)

    // ---- 4. zip import -----------------------------------------------------
    const zipPath = buildZipFixture(RUN_TAG)
    const zipB64 = fs.readFileSync(zipPath).toString('base64')
    const zipUpload = await uploadBlob('/api/v1/knowledge-bases/' + kbId + '/knowledge/archive', zipB64, 'fixture.zip', 'application/zip')
    check('zip-upload', zipUpload.status === 200, `zip archive uploaded (${zipUpload.status})`)
    const zipResult = zipUpload.body?.data || {}
    check('zip-images', (zipResult.images_imported || 0) >= 1, `zip imported ${zipResult.images_imported || 0} image(s)`)
    check('zip-errors', (zipResult.errors || []).length === 0, `zip errors: ${(zipResult.errors || []).length}`)
    let zipDoc = zipResult.documents?.[0]?.knowledge || null
    if (!zipDoc) {
      zipDoc = await waitApi(async () => {
        const list = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/knowledge?page=1&page_size=50')
        const items = list.body?.data || []
        return items.find((x) => (x.file_name || x.title || '') === 'index.md') || null
      }, 30000)
    }
    check('zip-doc-created', Boolean(zipDoc), 'zip import created a document')
    let zipContent = ''
    let zipRef = ''
    if (zipDoc) {
      result.zipDocId = zipDoc.id
      const settled = await waitApi(async () => {
        const detail = await api('GET', '/api/v1/knowledge/' + zipDoc.id)
        const status = detail.body?.data?.parse_status
        if (status === 'completed' || status === 'failed') return status
        return null
      }, 300000)
      check('zip-parse', settled === 'completed', `zip document parse status=${settled}`)
      const contentRes2 = await api('GET', '/api/v1/knowledge/' + zipDoc.id + '/content')
      zipContent = contentRes2.body?.data?.markdown || ''
      zipRef = (zipContent.match(/resource:\/\/[A-Za-z0-9_-]{22}/) || [''])[0]
      check('zip-rewrite', zipRef.startsWith('resource://'), 'zip markdown rewritten to resource://')
      check('zip-no-relative', !zipContent.includes('images/pic.png)'), 'original relative image path removed')
      const zipImgStatus = await page.evaluate(async (ref) => {
        const token = localStorage.getItem('gaze_token')
        const res = await fetch('/files?file_path=' + encodeURIComponent(ref), { headers: { Authorization: 'Bearer ' + token } })
        return res.status
      }, zipRef)
      check('zip-image-fetch', zipImgStatus === 200, `zip image fetch returns 200 (got ${zipImgStatus})`)
      result.zipHandle = zipRef
    }

    // ---- 5. KB copy --------------------------------------------------------
    const sourceStable = await waitApi(async () => {
      const list = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/knowledge?page=1&page_size=100')
      const items = list.body?.data || []
      if (!items.length) return null
      return items.every((x) => x.parse_status === 'completed'
        && (!x.engine_sync_status || x.engine_sync_status === 'synced')
        && x.summary_status !== 'pending')
        ? items
        : null
    }, 300000)
    check('copy-source-stable', Boolean(sourceStable), 'source documents settled before clone')
    const copy = await api('POST', '/api/v1/knowledge-bases/copy', { source_id: kbId })
    check('copy-enqueue', copy.status === 200 && copy.body?.data?.task_id, `KB copy enqueued (${copy.status})`)
    let targetKbId = copy.body?.data?.target_id || ''
    if (copy.body?.data?.task_id) {
      const done = await waitApi(async () => {
        const prog = await api('GET', '/api/v1/knowledge-bases/copy/progress/' + encodeURIComponent(copy.body.data.task_id))
        const status = prog.body?.data?.status
        return status === 'completed' || status === 'failed' ? status : null
      }, 300000)
      check('copy-task', done === 'completed', `KB copy task status=${done}`)
    }
    if (!targetKbId) {
      const list = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=10&keyword=' + encodeURIComponent('图谱资产验收库-' + RUN_TAG))
      targetKbId = (list.body?.data || []).find((kb) => kb.id !== kbId && (kb.name || '').includes(RUN_TAG))?.id || ''
    }
    check('copy-target', Boolean(targetKbId), 'copy target KB found')
    result.targetKbId = targetKbId
    if (targetKbId) {
      const targetDocs = await waitApi(async () => {
        const list = await api('GET', '/api/v1/knowledge-bases/' + targetKbId + '/knowledge?page=1&page_size=50')
        const items = list.body?.data?.items || list.body?.data || []
        const hit = items.find((x) => (x.title || '').includes(RUN_TAG))
        return hit || null
      }, 60000)
      check('copy-doc', Boolean(targetDocs), 'copied document present in target KB')
      if (targetDocs) {
        result.targetDocId = targetDocs.id
        const targetContent = await waitApi(async () => {
          const res = await api('GET', '/api/v1/knowledge/' + targetDocs.id + '/content')
          const md = res.body?.data?.markdown || ''
          return md.includes('resource://') ? md : null
        }, 30000)
        const targetRef = (targetContent?.match(/resource:\/\/[A-Za-z0-9_-]{22}/) || [''])[0]
        check('copy-rewrite', Boolean(targetContent), 'copied content still has an image reference')
        check('copy-new-handle', Boolean(targetRef) && targetRef !== (result.sourceHandle || ''), 'copied image has a distinct handle')
        const targetImg = await page.evaluate(async (ref) => {
          const token = localStorage.getItem('gaze_token')
          const res = await fetch('/files?file_path=' + encodeURIComponent(ref), { headers: { Authorization: 'Bearer ' + token } })
          return res.status
        }, targetRef)
        check('copy-image-fetch', targetImg === 200, `copied image fetch returns 200 (got ${targetImg})`)

        // delete the source doc, target image must survive
        const del = await api('DELETE', '/api/v1/knowledge/' + docId)
        check('lifecycle-delete', del.status === 200, `source doc deleted to trash (${del.status})`)
        await new Promise((resolve) => setTimeout(resolve, 800))
        const targetImgAfter = await page.evaluate(async (ref) => {
          const token = localStorage.getItem('gaze_token')
          const res = await fetch('/files?file_path=' + encodeURIComponent(ref), { headers: { Authorization: 'Bearer ' + token } })
          return res.status
        }, targetRef)
        check('copy-independent', targetImgAfter === 200, `copied image survives source delete (${targetImgAfter})`)

        const restore = await api('POST', '/api/v1/knowledge/' + docId + '/restore')
        check('lifecycle-restore', restore.status === 200, `source doc restored (${restore.status})`)
        const sourceImgAfter = await page.evaluate(async (ref) => {
          const token = localStorage.getItem('gaze_token')
          const res = await fetch('/files?file_path=' + encodeURIComponent(ref), { headers: { Authorization: 'Bearer ' + token } })
          return res.status
        }, result.sourceHandle)
        check('lifecycle-image', sourceImgAfter === 200, `source image readable after delete+restore (${sourceImgAfter})`)
      }
    }

    const unexpectedConsole = consoleErrors.filter((msg) => !/status of 400/.test(msg))
    check('console-clean', unexpectedConsole.length === 0, `unexpected console errors: ${unexpectedConsole.length}`)
    check('page-clean', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
    if (unexpectedConsole.length) console.log('console sample:', unexpectedConsole.slice(0, 5))
    if (pageErrors.length) console.log('page sample:', pageErrors.slice(0, 5))
  } finally {
    fs.writeFileSync(path.join(OUT, 'knowledge_graph_asset_ids.json'), JSON.stringify(result, null, 2))
    fs.writeFileSync(path.join(OUT, 'knowledge_graph_asset_log.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
  }

  console.log('\n==== SUMMARY ====')
  console.log(JSON.stringify(result, null, 2))
  console.log(`checks=${log.length} failures=${failures.length}`)
  if (failures.length) {
    for (const f of failures) console.log(`FAIL ${f.step}: ${f.detail}`)
    process.exit(1)
  }
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
