/**
 * P1-F acceptance: trash consistency on the real run stack.
 *
 * Covers:
 *  - clear KB asynchronously moves active docs to trash, keeps pre-existing trash timestamps
 *  - trash keeps chunks, drafts and storage accounting
 *  - restore from the trash dialog reuses retained chunks, keeps the draft, re-syncs engine and graph
 *  - purge from the trash dialog deletes chunks/drafts, keeps doc_versions audit, reduces storage
 *  - deleting a KB purges its remaining trashed docs
 *  - retired skill routes/tables are gone while the prompt catalog stays
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:6151 \
 *     node scripts/acceptance/browser/knowledge_trash_consistency_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { execFileSync } = require('child_process')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:6151'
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

  async function waitApi(predicate, timeout = 60000, label = 'api') {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const result = await predicate()
      if (result) return result
      await new Promise((resolve) => setTimeout(resolve, 500))
    }
    console.log(`[timeout] ${label}`)
    return null
  }

  async function waitDb(sql, predicate, timeout = 60000, label = 'db') {
    const started = Date.now()
    while (Date.now() - started < timeout) {
      const value = psql(sql)
      if (predicate(value)) return value
      await new Promise((resolve) => setTimeout(resolve, 500))
    }
    console.log(`[timeout] ${label}`)
    return null
  }

  const RUN_TAG = String(Date.now()).slice(-6)
  const result = { runTag: RUN_TAG }
  const createdKbs = []
  let kbId = ''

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
    record('login', 'owner logged in')

    const tenantId = Number(psql('select id from tenants order by id limit 1'))
    const storageUsed = () => Number(psql(`select storage_used from tenants where id=${tenantId}`))

    // ---- setup KB and docs -------------------------------------------------
    const kbs = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=10')
    let sample = (kbs.body?.data || []).find((kb) => kb.summary_model_id) || {}
    if (!sample.embedding_model_id) {
      for (const kb of kbs.body?.data || []) {
        const detail = await api('GET', '/api/v1/knowledge-bases/' + kb.id)
        if (detail.body?.data?.embedding_model_id && detail.body?.data?.summary_model_id) {
          sample = detail.body.data
          break
        }
      }
    }
    if (!sample.embedding_model_id || !sample.summary_model_id) {
      throw new Error('no sample KB with embedding + summary model')
    }
    const created = await api('POST', '/api/v1/knowledge-bases', {
      name: '回收站一致性验收库-' + RUN_TAG,
      type: 'document',
      embedding_model_id: sample.embedding_model_id,
      summary_model_id: sample.summary_model_id,
      indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: true },
      graph_enabled: true,
      card_coarse_enabled: false,
    })
    if (created.status !== 201 && created.status !== 200) {
      throw new Error('create KB failed: ' + JSON.stringify(created.body).slice(0, 400))
    }
    kbId = created.body.data.id
    createdKbs.push(kbId)
    result.kbId = kbId

    const createDoc = async (title, body) => {
      const res = await api('POST', '/api/v1/knowledge-bases/' + kbId + '/knowledge/manual', {
        title,
        content: body,
        status: 'publish',
      })
      if (res.status !== 200) throw new Error('create doc failed: ' + JSON.stringify(res.body).slice(0, 300))
      const id = res.body.data.id
      const parsed = await waitApi(async () => {
        const detail = await api('GET', '/api/v1/knowledge/' + id)
        return detail.body?.data?.parse_status === 'completed' ? detail.body.data : null
      }, 120000, 'parse ' + title)
      check('setup-parse-' + title.slice(-3), Boolean(parsed), `doc ${id} parsed`)
      await waitApi(async () => {
        const detail = await api('GET', '/api/v1/knowledge/' + id)
        return detail.body?.data?.engine_sync_status === 'synced' ? true : null
      }, 120000, 'engine synced ' + title)
      return id
    }

    const titleA = '恢复文档-' + RUN_TAG
    const titleB = '彻底删除文档-' + RUN_TAG
    const titleC = '先删回收站文档-' + RUN_TAG
    const bodyA = `# ${titleA}\n\n## 概述\n\n第一段内容，用于验证恢复保留 chunks 与版本。\n\n## 细节\n\n第二段内容。\n`
    const bodyB = `# ${titleB}\n\n## 概述\n\n用于验证彻底删除级联与空间扣减。\n`
    const bodyC = `# ${titleC}\n\n## 概述\n\n先进入回收站，验证清空不覆盖旧删除时间。\n`
    const docA = await createDoc(titleA, bodyA)
    const docB = await createDoc(titleB, bodyB)
    const docC = await createDoc(titleC, bodyC)
    result.docA = docA
    result.docB = docB
    result.docC = docC

    const chunkIDs = (docId) => psql(
      `select coalesce(string_agg(id, ',' order by chunk_index), '') from chunks where knowledge_id='${docId}' and deleted_at is null`,
    )
    const activeChunks = (docId) => Number(psql(`select count(*) from chunks where knowledge_id='${docId}' and deleted_at is null`))
    const versionCount = (docId) => Number(psql(`select count(*) from doc_versions where knowledge_id='${docId}'`))
    const draftCount = (docId) => Number(psql(`select count(*) from doc_drafts where knowledge_id='${docId}'`))
    const graphNodes = (docId) => Number(psql(`select count(*) from knowledge_nodes where knowledge_id='${docId}'`))

    const chunksA = chunkIDs(docA)
    const chunksB = activeChunks(docB)
    const storageB = Number(psql(`select coalesce(storage_size, 0) from knowledges where id='${docB}'`))
    check('setup-chunks-a', chunksA.split(',').filter(Boolean).length > 0, `docA chunks=${chunksA.split(',').filter(Boolean).length}`)
    check('setup-graph-a', graphNodes(docA) > 0, `docA nodes=${graphNodes(docA)}`)

    const versionsA2 = await api('GET', '/api/v1/knowledge/' + docA + '/versions')
    const latestA = versionsA2.body?.data?.versions?.[0]?.id || ''
    const versionsA = versionCount(docA)
    const draftSaveA = await api('PUT', '/api/v1/knowledge/' + docA + '/draft', {
      content: bodyA + '\n草稿内容，恢复后应保留。\n',
      base_version_id: latestA,
    })
    check('setup-draft-a', draftSaveA.status === 200, `draft A saved (${draftSaveA.status})`)
    const versionsB2 = await api('GET', '/api/v1/knowledge/' + docB + '/versions')
    const latestB = versionsB2.body?.data?.versions?.[0]?.id || ''
    const versionsB = versionCount(docB)
    const draftSaveB = await api('PUT', '/api/v1/knowledge/' + docB + '/draft', {
      content: bodyB + '\n待删除草稿。\n',
      base_version_id: latestB,
    })
    check('setup-draft-b', draftSaveB.status === 200, `draft B saved (${draftSaveB.status})`)

    // ---- pre-existing trash entry -----------------------------------------
    const delC = await api('DELETE', '/api/v1/knowledge/' + docC)
    check('pre-delete-c', delC.status === 200, `docC delete accepted (${delC.status})`)
    const deletedAtC = await waitDb(
      `select deleted_at::text from knowledges where id='${docC}' and deleted_at is not null`,
      (v) => v !== '',
      60000, 'docC trashed',
    )
    check('pre-delete-c-trashed', Boolean(deletedAtC), `docC deleted_at=${deletedAtC}`)

    const storageBeforeClear = storageUsed()

    // ---- clear KB ----------------------------------------------------------
    const clear = await api('DELETE', '/api/v1/knowledge-bases/' + kbId + '/knowledge')
    const clearData = clear.body?.data || {}
    check('clear-http', clear.status === 200, `clear HTTP ${clear.status}`)
    check('clear-count', clearData.deleted_count === 2, `clear counted only active docs=${clearData.deleted_count}`)
    check('clear-task', Boolean(clearData.task_id), `clear returned task_id=${clearData.task_id}`)
    const activeGone = await waitApi(async () => {
      const list = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/knowledge?page=1&page_size=50')
      return (list.body?.data || []).length === 0 ? true : null
    }, 60000, 'active docs empty')
    check('clear-active-empty', Boolean(activeGone), 'active document list is empty')
    const trashList = await waitApi(async () => {
      const list = await api('GET', '/api/v1/knowledge/trash?kb_id=' + kbId + '&page=1&page_size=50')
      return list.body?.data?.total === 3 ? list.body.data : null
    }, 60000, 'trash total 3')
    check('clear-trash-total', Boolean(trashList), `trash total=${trashList?.total}`)
    const trashC = trashList?.items?.find((x) => x.id === docC)
    const deletedAtCAfter = psql(`select deleted_at::text from knowledges where id='${docC}'`)
    check('clear-keeps-old-deleted-at',
      Boolean(trashC) && deletedAtCAfter === deletedAtC,
      `C deleted_at kept (${deletedAtCAfter})`)
    check('clear-keeps-chunks', activeChunks(docA) === chunksA.split(',').filter(Boolean).length,
      `docA chunks after trash=${activeChunks(docA)}`)
    check('clear-keeps-drafts', draftCount(docA) === 1 && draftCount(docB) === 1,
      `drafts A=${draftCount(docA)} B=${draftCount(docB)}`)
    check('clear-keeps-storage', storageUsed() === storageBeforeClear,
      `storage_used unchanged after trash=${storageUsed()}`)

    // ---- browser: restore docA from trash dialog ---------------------------
    await page.goto(BASE + '/platform/knowledge-bases/' + kbId, { waitUntil: 'networkidle2' })
    await page.waitForSelector('button[aria-label="回收站"]', { timeout: 30000 })
    await page.click('button[aria-label="回收站"]')
    await page.waitForSelector('.kb-trash-dialog .kb-trash-row', { timeout: 30000 })
    const rowsBefore = await page.$$eval('.kb-trash-row', (rows) => rows.length)
    check('ui-trash-rows', rowsBefore === 3, `trash dialog rows=${rowsBefore}`)

    const clickedRestore = await page.evaluate((title) => {
      const row = [...document.querySelectorAll('.kb-trash-row')].find((r) => r.querySelector('strong')?.innerText.trim() === title)
      const btn = row?.querySelector('.kb-trash-action:not(.is-danger)')
      if (!btn) return false
      btn.click()
      return true
    }, titleA)
    check('ui-restore-click', clickedRestore, 'clicked restore for docA')
    const restoredActive = await waitApi(async () => {
      const list = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/knowledge?page=1&page_size=50')
      return (list.body?.data || []).some((x) => x.id === docA) ? true : null
    }, 60000, 'docA restored')
    check('restore-active', Boolean(restoredActive), 'docA back in active list')
    const restoredDetail = await api('GET', '/api/v1/knowledge/' + docA)
    const detailData = restoredDetail.body?.data || {}
    check('restore-status', detailData.parse_status === 'completed', `docA parse_status=${detailData.parse_status}`)
    check('restore-chunks-same', chunkIDs(docA) === chunksA, 'docA chunk IDs unchanged (retained chunks reused)')
    check('restore-versions-same', versionCount(docA) === versionsA, `docA versions=${versionCount(docA)}`)
    check('restore-keeps-draft', draftCount(docA) === 1, 'docA draft still exists')
    const contentA = await api('GET', '/api/v1/knowledge/' + docA + '/content')
    check('restore-content', (contentA.body?.data?.markdown || '').includes('第一段内容'), 'docA content readable after restore')
    const restoredSynced = await waitApi(async () => {
      const detail = await api('GET', '/api/v1/knowledge/' + docA)
      return detail.body?.data?.engine_sync_status === 'synced' ? true : null
    }, 120000, 'docA engine synced')
    check('restore-engine-synced', Boolean(restoredSynced), 'docA engine_sync_status=synced')
    const restoredGraph = await waitDb(
      `select count(*) from knowledge_nodes where knowledge_id='${docA}'`,
      (v) => Number(v) > 0,
      60000, 'docA graph rebuilt',
    )
    check('restore-graph', Boolean(restoredGraph), `docA graph nodes=${restoredGraph}`)

    // ---- browser: purge docB from trash dialog -----------------------------
    await page.waitForFunction((title) => {
      return [...document.querySelectorAll('.kb-trash-row')].some((r) => r.querySelector('strong')?.innerText.trim() === title)
    }, { timeout: 30000 }, titleB)
    const clickedPurge = await page.evaluate((title) => {
      const row = [...document.querySelectorAll('.kb-trash-row')].find((r) => r.querySelector('strong')?.innerText.trim() === title)
      const btn = row?.querySelector('.kb-trash-action.is-danger')
      if (!btn) return false
      btn.click()
      return true
    }, titleB)
    check('ui-purge-click', clickedPurge, 'clicked purge for docB')
    await page.waitForFunction(() => {
      return [...document.querySelectorAll('.t-dialog')].some((d) => (d.offsetWidth || d.offsetHeight) && d.innerText.includes('此操作不可恢复'))
    }, { timeout: 10000 })
    const confirmedPurge = await page.evaluate(() => {
      const dialog = [...document.querySelectorAll('.t-dialog')].find((d) => (d.offsetWidth || d.offsetHeight) && d.innerText.includes('此操作不可恢复'))
      const btn = dialog && [...dialog.querySelectorAll('button')].find((b) => b.innerText.trim() === '彻底删除')
      if (!btn) return false
      btn.click()
      return true
    })
    check('ui-purge-confirm', confirmedPurge, 'confirmed purge dialog')
    const purgedRowGone = await page.waitForFunction((title) => {
      return ![...document.querySelectorAll('.kb-trash-row')].some((r) => r.querySelector('strong')?.innerText.trim() === title)
    }, { timeout: 30000 }, titleB).then(() => true).catch(() => false)
    check('ui-purge-row-gone', purgedRowGone, 'docB row removed from trash dialog')

    const purgedDb = await waitDb(
      `select count(*) from knowledges where id='${docB}'`,
      (v) => v === '0',
      30000, 'docB row gone',
    )
    check('purge-row-gone', purgedDb === '0', 'docB knowledge row hard deleted')
    check('purge-chunks-gone', activeChunks(docB) === 0, `docB active chunks=${activeChunks(docB)}`)
    check('purge-draft-gone', draftCount(docB) === 0, `docB draft rows=${draftCount(docB)}`)
    check('purge-versions-kept', versionCount(docB) === versionsB && versionsB > 0,
      `docB audit versions kept=${versionCount(docB)}`)
    check('purge-storage-adjusted', storageUsed() === storageBeforeClear - storageB,
      `storage_used after purge=${storageUsed()} expected=${storageBeforeClear - storageB}`)

    // ---- delete KB with docC still in trash --------------------------------
    const extraTrash = await api('DELETE', '/api/v1/knowledge/' + docA)
    check('cleanup-delete-a', extraTrash.status === 200, `docA moved to trash (${extraTrash.status})`)
    await waitApi(async () => {
      const list = await api('GET', '/api/v1/knowledge/trash?kb_id=' + kbId + '&page=1&page_size=50')
      return list.body?.data?.total === 2 ? true : null
    }, 60000, 'trash A + C')

    const delKb = await api('DELETE', '/api/v1/knowledge-bases/' + kbId)
    check('kb-delete-http', delKb.status === 200, `KB delete HTTP ${delKb.status}`)
    const kbGone = await waitApi(async () => {
      const res = await api('GET', '/api/v1/knowledge-bases/' + kbId)
      return res.status === 404 || res.status === 400 ? true : null
    }, 30000, 'KB gone')
    check('kb-delete-visible', Boolean(kbGone), 'KB no longer readable')
    const kbRowsGone = await waitDb(
      `select count(*) from knowledges where knowledge_base_id='${kbId}'`,
      (v) => v === '0',
      120000, 'KB docs purged',
    )
    check('kb-delete-purges-trash', kbRowsGone === '0', 'active + trashed docs purged with KB')
    const kbChunksGone = await waitDb(
      `select count(*) from chunks where knowledge_id in ('${docA}','${docC}') and deleted_at is null`,
      (v) => v === '0',
      60000, 'KB chunks deleted',
    )
    check('kb-delete-chunks', kbChunksGone === '0', 'remaining KB chunks removed')
    createdKbs.length = 0

    // ---- retired skill surfaces -------------------------------------------
    const catalog = await api('GET', '/api/v1/skills/catalog')
    check('skill-catalog-kept', catalog.status === 200, `skill catalog HTTP ${catalog.status}`)
    const oldSkills = await api('GET', '/api/v1/skills')
    check('skill-install-route-gone', oldSkills.status === 404, `old /skills HTTP ${oldSkills.status}`)
    const dropped = Number(psql(
      "select count(*) from pg_tables where schemaname='public' and tablename in ('tenant_skills','tenant_skill_snapshots','tenant_user_env_vars')",
    ))
    check('skill-tables-dropped', dropped === 0, `retired skill tables=${dropped}`)

    const unexpectedConsole = consoleErrors.filter((msg) => !/status of 400/.test(msg) && !/status of 404/.test(msg))
    check('console-clean', unexpectedConsole.length === 0, `unexpected console errors: ${unexpectedConsole.length}`)
    check('page-clean', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
    if (unexpectedConsole.length) console.log('console sample:', unexpectedConsole.slice(0, 5))
    if (pageErrors.length) console.log('page sample:', pageErrors.slice(0, 5))
  } finally {
    for (const id of createdKbs) {
      try {
        await api('DELETE', '/api/v1/knowledge-bases/' + id)
      } catch (error) {
        console.log('cleanup KB failed', id, error.message)
      }
    }
    fs.writeFileSync(path.join(OUT, 'knowledge_trash_consistency_ids.json'), JSON.stringify(result, null, 2))
    fs.writeFileSync(path.join(OUT, 'knowledge_trash_consistency_log.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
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
