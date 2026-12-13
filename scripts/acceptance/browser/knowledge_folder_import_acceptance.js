/**
 * Batch 1 acceptance: folder import with images + restore sibling references.
 *
 * Covers:
 *  - folder batch endpoint: four image layouts (assets/, ../images/, same-dir,
 *    vault-absolute), wiki image embed, unreferenced image not imported
 *  - resource:// rewrite, image fetch 200, per-document binding
 *  - asset group naming and -2 suffix on a second import of the same root
 *  - re-import idempotency (no duplicate documents/assets)
 *  - restoring a trashed document brings back sibling reference edges
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/knowledge_folder_import_acceptance.js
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
  const res = execFileSync('docker', [
    'exec', 'WellRead-Postgres', 'psql', '-U', env.DB_USER || 'root', '-d', env.DB_NAME || 'WellRead',
    '-t', '-A', '-c', sql,
  ], { encoding: 'utf8' })
  return (res || '').trim()
}

function ensurePng(file, size, rgb) {
  const script = [
    'Add-Type -AssemblyName System.Drawing',
    `$bmp = New-Object System.Drawing.Bitmap(${size},${size})`,
    '$g = [System.Drawing.Graphics]::FromImage($bmp)',
    `$g.Clear([System.Drawing.Color]::FromArgb(255,${rgb.join(',')}))`,
    '$g.Dispose()',
    `$bmp.Save('${file.replace(/'/g, "''")}', [System.Drawing.Imaging.ImageFormat]::Png)`,
    '$bmp.Dispose()',
  ].join('; ')
  execFileSync('powershell.exe', ['-NoProfile', '-Command', script])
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

  async function waitApi(predicate, timeout = 60000) {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const result = await predicate()
      if (result) return result
      await new Promise((resolve) => setTimeout(resolve, 500))
    }
    return null
  }

  function batchPayload(kbId, entries, targetFolder) {
    return { kbId, targetFolder, entries }
  }

  async function uploadFolderBatch(payload) {
    return page.evaluate(async ({ kbId, targetFolder, entries }) => {
      const token = localStorage.getItem('gaze_token')
      const form = new FormData()
      for (const entry of entries) {
        const bin = atob(entry.base64)
        const bytes = new Uint8Array(bin.length)
        for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i)
        const name = entry.name.split('/').pop()
        form.append('files', new File([bytes], name, { type: entry.mime }))
        form.append('paths', entry.name)
      }
      if (targetFolder) form.append('target_folder', targetFolder)
      const res = await fetch('/api/v1/knowledge-bases/' + kbId + '/knowledge/import-folder', {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + token },
        body: form,
      })
      const text = await res.text()
      let json = null
      try { json = JSON.parse(text) } catch { json = text }
      return { status: res.status, body: json }
    }, payload)
  }

  const entry = (name, file, mime) => ({
    name,
    mime,
    base64: fs.readFileSync(file).toString('base64'),
  })

  const RUN_TAG = String(Date.now()).slice(-6)
  const result = { runTag: RUN_TAG }
  const createdKbs = []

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

    // ---- sample models -----------------------------------------------------
    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=10')
    const kbList = kbs.body?.data || []
    let sample = kbList.find((kb) => kb.summary_model_id) || {}
    if (!sample.embedding_model_id) {
      for (const kb of kbList) {
        const detail = await api('GET', '/api/v1/knowledge-bases/' + kb.id)
        const data = detail.body?.data
        if (data?.embedding_model_id && data?.summary_model_id) {
          sample = data
          break
        }
      }
    }
    if (!sample.embedding_model_id || !sample.summary_model_id) {
      throw new Error('no sample KB with embedding + summary model')
    }
    const createKb = async (name, graphEnabled) => {
      const created = await api('POST', '/api/v1/knowledge-bases', {
        name,
        type: 'document',
        embedding_model_id: sample.embedding_model_id,
        summary_model_id: sample.summary_model_id,
        indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: graphEnabled },
        graph_enabled: graphEnabled,
        card_coarse_enabled: graphEnabled,
      })
      if (created.status !== 201 && created.status !== 200) {
        throw new Error('create KB failed: ' + JSON.stringify(created.body).slice(0, 400))
      }
      createdKbs.push(created.body.data.id)
      return created.body.data.id
    }

    // ---- part A: folder import --------------------------------------------
    const kbId = await createKb('文件夹导入验收库-' + RUN_TAG, false)
    result.kbId = kbId
    const tenantId = psql('select id from tenants order by id limit 1')
    const rootName = '验收文件夹-' + RUN_TAG
    const destFolder = '导入目标-' + RUN_TAG
    const fixtureDir = path.join(OUT, 'folder-fixture-' + RUN_TAG)
    fs.mkdirSync(path.join(fixtureDir, 'assets'), { recursive: true })
    fs.mkdirSync(path.join(fixtureDir, 'images'), { recursive: true })
    fs.mkdirSync(path.join(fixtureDir, 'sub', 'deep'), { recursive: true })
    fs.mkdirSync(path.join(fixtureDir, 'scattered'), { recursive: true })
    const p1 = path.join(fixtureDir, 'assets', 'p1.png')
    const p2 = path.join(fixtureDir, 'images', 'p2.png')
    const p3 = path.join(fixtureDir, 'sub', 'deep', 'p3.png')
    const p4 = path.join(fixtureDir, 'scattered', 'p4.png')
    const p5 = path.join(fixtureDir, 'p5.png')
    const unused = path.join(fixtureDir, 'unused.png')
    ensurePng(p1, 96, [210, 70, 70])
    ensurePng(p2, 104, [70, 150, 210])
    ensurePng(p3, 112, [90, 200, 120])
    ensurePng(p4, 120, [200, 180, 60])
    ensurePng(p5, 128, [140, 90, 200])
    ensurePng(unused, 100, [30, 30, 30])

    const entries = []
    // Write the Markdown fixtures before the entry helper reads them.
    fs.writeFileSync(path.join(fixtureDir, 'notes1.md'), '# 布局一\n\n![p1](assets/p1.png)\n')
    fs.writeFileSync(path.join(fixtureDir, 'sub', 'notes2.md'), '# 布局二\n\n![p2](../images/p2.png)\n')
    fs.writeFileSync(path.join(fixtureDir, 'sub', 'deep', 'notes3.md'), '# 布局三\n\n![p3](p3.png)\n')
    fs.writeFileSync(path.join(fixtureDir, 'notes4.md'), '# 布局四\n\n![p4](/' + rootName + '/scattered/p4.png)\n')
    fs.writeFileSync(path.join(fixtureDir, 'wiki.md'), '# 维基嵌入\n\n![[assets/p1.png|维基图]]\n')
    entries.push(entry(rootName + '/notes1.md', path.join(fixtureDir, 'notes1.md'), 'text/markdown'))
    entries.push(entry(rootName + '/sub/notes2.md', path.join(fixtureDir, 'sub', 'notes2.md'), 'text/markdown'))
    entries.push(entry(rootName + '/sub/deep/notes3.md', path.join(fixtureDir, 'sub', 'deep', 'notes3.md'), 'text/markdown'))
    entries.push(entry(rootName + '/notes4.md', path.join(fixtureDir, 'notes4.md'), 'text/markdown'))
    entries.push(entry(rootName + '/wiki.md', path.join(fixtureDir, 'wiki.md'), 'text/markdown'))
    entries.push(entry(rootName + '/assets/p1.png', p1, 'image/png'))
    entries.push(entry(rootName + '/images/p2.png', p2, 'image/png'))
    entries.push(entry(rootName + '/sub/deep/p3.png', p3, 'image/png'))
    entries.push(entry(rootName + '/scattered/p4.png', p4, 'image/png'))
    entries.push(entry(rootName + '/unused.png', unused, 'image/png'))

    const upload = await uploadFolderBatch(batchPayload(kbId, entries, destFolder))
    check('folder-http', upload.status === 200, `folder import HTTP ${upload.status}`)
    const data = upload.body?.data || upload.body || {}
    check('folder-docs', data.markdown_count === 5 && (data.documents || []).length === 5,
      `documents=${(data.documents || []).length} markdown_count=${data.markdown_count}`)
    check('folder-images', data.images_imported === 5, `images_imported=${data.images_imported}`)
    check('folder-errors', (data.errors || []).length === 0,
      `errors=${JSON.stringify((data.errors || []).slice(0, 2))}`)

    const docIds = (data.documents || []).map((doc) => doc.knowledge?.id).filter(Boolean)
    result.docIds = docIds
    check('folder-paths', (data.documents || []).every((doc) => (doc.folder_path || '').startsWith(destFolder + '/')),
      'documents keep the destination folder prefix')
    check('folder-group', (data.documents || []).length > 0, 'import reported documents')

    for (const docId of docIds) {
      const parsed = await waitApi(async () => {
        const detail = await api('GET', '/api/v1/knowledge/' + docId)
        const status = detail.body?.data?.parse_status
        return status === 'completed' || status === 'failed' ? status : null
      }, 180000)
      check('folder-parse-' + docId.slice(0, 6), parsed === 'completed', `parse status=${parsed}`)
      const contentRes = await api('GET', '/api/v1/knowledge/' + docId + '/content')
      const md = contentRes.body?.data?.markdown || ''
      check('folder-rewrite-' + docId.slice(0, 6), /resource:\/\/[A-Za-z0-9_-]{22}/.test(md),
        'markdown rewritten to resource://')
      check('folder-no-relative-' + docId.slice(0, 6), !/\]\((\.\.\/)?(assets|images|scattered)?\/?p\d\.png\)/.test(md),
        'no local image path survives')
      const ref = (md.match(/resource:\/\/[A-Za-z0-9_-]{22}/) || [''])[0]
      if (ref) {
        const status = await page.evaluate(async (r) => {
          const token = localStorage.getItem('gaze_token')
          const res = await fetch('/files?file_path=' + encodeURIComponent(r), { headers: { Authorization: 'Bearer ' + token } })
          return res.status
        }, ref)
        check('folder-image-' + docId.slice(0, 6), status === 200, `image fetch HTTP ${status}`)
      }
    }

    const assetCount = Number(psql(
      `select count(*) from resources where tenant_id=${Number(tenantId)} and kb_id='${kbId}' and kind='image' and state='active' and asset_group='${rootName}'`,
    ))
    check('asset-count', assetCount === 4, `distinct stored images=${assetCount}`)
    const bindingCount = Number(psql(
      `select count(*) from resource_bindings where owner_type='knowledge' and owner_id in (${docIds.map((id) => `'${id}'`).join(',')}) and relation='attachment'`,
    ))
    check('binding-count', bindingCount >= 5, `attachment bindings=${bindingCount}`)
    const unusedStored = Number(psql(
      `select count(*) from resources where tenant_id=${Number(tenantId)} and kb_id='${kbId}' and metadata->>'original_path' like '%unused%'`,
    ))
    check('unused-skipped', unusedStored === 0, `unreferenced images stored=${unusedStored}`)

    const repeat = await uploadFolderBatch(batchPayload(kbId, entries, destFolder))
    const repeatData = repeat.body?.data || repeat.body || {}
    check('repeat-duplicates', (repeatData.documents || []).length === 0 && (repeatData.errors || []).length === 5,
      `repeat documents=${(repeatData.documents || []).length} errors=${(repeatData.errors || []).length}`)
    const assetsAfterRepeat = Number(psql(
      `select count(*) from resources where tenant_id=${Number(tenantId)} and kb_id='${kbId}' and kind='image' and state='active'`,
    ))
    check('repeat-no-new-assets', assetsAfterRepeat === 4, `assets after repeat=${assetsAfterRepeat}`)

    fs.writeFileSync(path.join(fixtureDir, 'second.md'), '# 二次导入\n\n![p5](p5.png)\n')
    const suffixEntries = [
      entry(rootName + '/second-' + RUN_TAG + '.md', path.join(fixtureDir, 'second.md'), 'text/markdown'),
      entry(rootName + '/p5.png', p5, 'image/png'),
    ]
    const second = await uploadFolderBatch(batchPayload(kbId, suffixEntries, destFolder))
    const secondData = second.body?.data || second.body || {}
    check('second-doc', (secondData.documents || []).length === 1, `second import documents=${(secondData.documents || []).length}`)
    const suffixAssets = Number(psql(
      `select count(*) from resources where tenant_id=${Number(tenantId)} and kb_id='${kbId}' and kind='image' and state='active' and asset_group='${rootName}-2'`,
    ))
    check('group-suffix', suffixAssets === 1, `second-import assets under ${rootName}-2 = ${suffixAssets}`)

    // ---- part B: restore sibling reference edges --------------------------
    const graphKbId = await createKb('恢复回补验收库-' + RUN_TAG, true)
    result.graphKbId = graphKbId
    const targetTitle = '系统手册-' + RUN_TAG
    const sourceTitle = '产品汇报-' + RUN_TAG
    const createDoc = async (title, content) => {
      const res = await api('POST', '/api/v1/knowledge-bases/' + graphKbId + '/knowledge/manual', {
        title,
        content,
        status: 'publish',
      })
      if (res.status !== 200) throw new Error('create doc failed: ' + JSON.stringify(res.body).slice(0, 300))
      return res.body.data.id
    }
    const targetDocId = await createDoc(targetTitle, `# ${targetTitle}\n\n## 概述\n\n正文内容。\n`)
    const sourceDocId = await createDoc(sourceTitle, `# ${sourceTitle}\n\n## 概述\n\n参见 [[${targetTitle}]]\n`)
    result.sourceDocId = sourceDocId
    result.targetDocId = targetDocId
    for (const docId of [targetDocId, sourceDocId]) {
      const parsed = await waitApi(async () => {
        const detail = await api('GET', '/api/v1/knowledge/' + docId)
        return detail.body?.data?.parse_status === 'completed' ? true : null
      }, 180000)
      check('graph-parse-' + docId.slice(0, 6), Boolean(parsed), 'manual document parsed')
    }
    const refEdgeCount = () => Number(psql(
      `select count(*) from knowledge_edges e join knowledge_nodes n on n.id=e.to_node_id ` +
      `where e.knowledge_base_id='${graphKbId}' and e.edge_type='references' and n.knowledge_id='${targetDocId}'`,
    ))
    // Both documents parse concurrently, so the source may have built its graph
    // before the target's doc node existed. Reparse the source once to resolve
    // the reference deterministically; this precondition is not what the
    // restore case is testing.
    await api('POST', '/api/v1/knowledge/' + sourceDocId + '/reparse')
    const reparsed = await waitApi(async () => {
      const detail = await api('GET', '/api/v1/knowledge/' + sourceDocId)
      return detail.body?.data?.parse_status === 'completed' ? true : null
    }, 180000)
    check('graph-reparse-source', Boolean(reparsed), 'source document reparsed')
    const initialEdges = await waitApi(async () => {
      const count = refEdgeCount()
      return count > 0 ? count : null
    }, 60000)
    check('graph-edge-initial', Boolean(initialEdges), `reference edges before trash=${initialEdges}`)

    const trashed = await api('DELETE', '/api/v1/knowledge/' + targetDocId)
    check('graph-trash', trashed.status === 200, `target trashed (${trashed.status})`)
    check('graph-edge-gone', refEdgeCount() === 0, 'reference edges removed with the target')

    const restored = await api('POST', '/api/v1/knowledge/' + targetDocId + '/restore')
    check('graph-restore', restored.status === 200, `target restored (${restored.status})`)
    const backEdges = await waitApi(async () => {
      const count = refEdgeCount()
      return count > 0 ? count : null
    }, 60000)
    check('graph-edge-back', Boolean(backEdges), `reference edges after restore=${backEdges}`)

    const unexpectedConsole = consoleErrors.filter((msg) => !/status of 400/.test(msg))
    check('console-clean', unexpectedConsole.length === 0, `unexpected console errors: ${unexpectedConsole.length}`)
    check('page-clean', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
    if (unexpectedConsole.length) console.log('console sample:', unexpectedConsole.slice(0, 5))
  } finally {
    for (const kbId of createdKbs) {
      try {
        await api('DELETE', '/api/v1/knowledge-bases/' + kbId)
      } catch (error) {
        console.log('cleanup KB failed', kbId, error.message)
      }
    }
    fs.writeFileSync(path.join(OUT, 'knowledge_folder_import_ids.json'), JSON.stringify(result, null, 2))
    fs.writeFileSync(path.join(OUT, 'knowledge_folder_import_log.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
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
