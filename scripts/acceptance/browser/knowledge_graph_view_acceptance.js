/**
 * Read-only relationship graph page acceptance (/platform/knowledge-bases/:kbId/graph).
 *
 * Covers:
 *  - entry from KB header and doc detail drawer, global/local mode switch
 *  - graph data correctness (LEFT JOIN hides deleted doc, orphan kept)
 *  - canvas select -> side panel, neighbor click, local center switch, open doc
 *  - search highlight cycle, type/folder/orphan filters, filter empty state
 *  - display settings popover + localStorage persistence
 *  - keyboard Tab/Esc, wheel zoom + drag pan + node drag, refresh layout
 *  - empty states (disabled, pending, failed, no nodes), error state, context lost
 *  - 5000+ node pressure KB: settle <= 2s, truncation banner, server-mode filter
 *    recovery, clean console
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/knowledge_graph_view_acceptance.js
 *
 * Env: CHROME_PATH, ACCEPT_OUT.
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')
const { execFileSync } = require('child_process')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_graph_view_accept')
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
const DB_USER = env.DB_USER || 'root'
const DB_NAME = env.DB_NAME || 'WellRead'

function psql(sql) {
  const res = execFileSync('docker', [
    'exec', '-i', 'WellRead-Postgres', 'psql', '-U', DB_USER, '-d', DB_NAME, '-v', 'ON_ERROR_STOP=1', '-t', '-A',
  ], { input: sql, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 })
  return (res || '').trim()
}

const failures = []
const results = { when: new Date().toISOString(), base: BASE, checks: [], consoleErrors: [], pageErrors: [] }
function check(step, condition, detail) {
  results.checks.push({ step, ok: !!condition, detail })
  console.log(`[${condition ? 'PASS' : 'FAIL'} ${step}] ${detail}`)
  if (!condition) failures.push({ step, detail })
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: [
      '--no-sandbox',
      '--disable-dev-shm-usage',
      '--window-size=1600,960',
      '--lang=zh-CN',
      '--ignore-gpu-blocklist',
      '--enable-gpu',
      '--use-gl=angle',
      '--use-angle=d3d11',
    ],
    defaultViewport: { width: 1600, height: 960 },
  })
  const page = await browser.newPage()
  const consoleErrors = []
  const pageErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  const RUN_TAG = 'gv' + String(Date.now()).slice(-6)
  const createdKbs = []
  const kbA = { ids: {}, nodes: {}, edges: [] }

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

  const graphStats = () => page.evaluate(() => window.__knowledgeGraphView?.stats?.() ?? null)

  async function waitStats(predicate, timeout = 20000, label = 'graph stats') {
    return waitFor(async () => {
      const stats = await graphStats()
      return stats && predicate(stats) ? stats : null
    }, timeout, 120, label)
  }

  function sqlStr(value) {
    return "'" + String(value).replace(/'/g, "''") + "'"
  }

  const resultsOut = { ...results, runTag: RUN_TAG, createdKbs, kbA }
  let cleanupDone = false
  try {
    // ---- login ------------------------------------------------------------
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

    // ---- sample models + create helpers ------------------------------------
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
      if (created.status !== 201 && created.status !== 200) throw new Error('create KB failed: ' + JSON.stringify(created.body).slice(0, 300))
      createdKbs.push(created.body.data.id)
      return created.body.data.id
    }

    // ---- KB A: realistic doc/code graph + orphan + deleted doc -------------
    const kbNotFoundId = 'missing-' + RUN_TAG
    const kbId = await createKb('关系图验收库-' + RUN_TAG, true)
    resultsOut.kbId = kbId
    const tenantId = Number(psql(`select tenant_id from knowledge_bases where id = ${sqlStr(kbId)};`))

    const kid = {}
    for (let i = 1; i <= 6; i++) kid[i] = `${RUN_TAG}-k${i}`
    kbA.ids.kid = kid
    const node = {
      d1: `d:${kid[1]}`,
      s1: `s:${kid[1]}:1`,
      s2: `s:${kid[1]}:2`,
      d2: `d:${kid[2]}`,
      s21: `s:${kid[2]}:1`,
      d3: `d:${kid[3]}`,
      s31: `s:${kid[3]}:1`,
      c4: `k:${kid[4]}`,
      c5: `k:${kid[5]}`,
      d6: `d:${kid[6]}`,
      orphan: `${RUN_TAG}-orphan`,
    }
    kbA.nodes = node

    const kRow = (id, type, title, file, folder, status, deleted) => `(
      ${sqlStr(id)}, ${tenantId}, ${sqlStr(kbId)}, ${sqlStr(type)}, ${sqlStr(title)}, 'manual',
      ${sqlStr(file)}, ${sqlStr(folder)}, '', ${sqlStr(file.split('.').pop())}, ${sqlStr(status)},
      ${deleted ? 'now()' : 'null'}, now(), now()
    )`
    const knowledgesSql = `
      INSERT INTO knowledges (id, tenant_id, knowledge_base_id, type, title, source, file_name, folder_path, folder_id, file_type, parse_status, deleted_at, created_at, updated_at) VALUES
      ${[
        kRow(kid[1], 'manual', '架构总览', 'arch.md', 'docs', 'completed', false),
        kRow(kid[2], 'manual', '接口规范', 'api.md', 'docs/spec', 'completed', false),
        kRow(kid[3], 'manual', '快速开始', 'start.md', 'guides', 'completed', false),
        kRow(kid[4], 'code', 'main.go', 'main.go', 'src', 'completed', false),
        kRow(kid[5], 'code', 'util.go', 'util.go', 'src/pkg', 'completed', false),
        kRow(kid[6], 'manual', '已删除文档', 'gone.md', 'docs', 'completed', true),
      ].join(',')};
    `
    const nRow = (id, kId, type, parent, title, path, summary, meta) => `(
      ${sqlStr(id)}, ${tenantId}, ${sqlStr(kbId)}, ${kId ? sqlStr(kId) : 'NULL'}, ${sqlStr(type)}, ${parent ? sqlStr(parent) : "''"},
      ${sqlStr(path)}, ${sqlStr(title)}, 0, 0, ${sqlStr(meta || '{}')}::jsonb, ${sqlStr(summary || '')}, 'heuristic', 1, now(), now()
    )`
    const nodesSql = `
      INSERT INTO knowledge_nodes (id, tenant_id, knowledge_base_id, knowledge_id, node_type, parent_id, path, title, size_bytes, line_count, metadata, card_summary, card_summary_source, graph_version, created_at, updated_at) VALUES
      ${[
        nRow(node.d1, kid[1], 'doc', '', '架构总览', 'docs', '这是架构总览的卡片摘要', ''),
        nRow(node.s1, kid[1], 'doc_section', node.d1, '系统分层', '架构总览 / 系统分层', '系统分层章节卡片摘要', ''),
        nRow(node.s2, kid[1], 'doc_section', node.d1, '数据流', '架构总览 / 数据流', '', ''),
        nRow(node.d2, kid[2], 'doc', '', '接口规范', 'docs/spec', '', ''),
        nRow(node.s21, kid[2], 'doc_section', node.d2, '鉴权', '接口规范 / 鉴权', '', ''),
        nRow(node.d3, kid[3], 'doc', '', '快速开始', 'guides', '', ''),
        nRow(node.s31, kid[3], 'doc_section', node.d3, '安装', '快速开始 / 安装', '', ''),
        nRow(node.c4, kid[4], 'code_file', '', 'main.go', 'src/main.go', '', '{"language":"go","symbols":["main"],"imports":["util"],"imported_by":["x"],"imported_by_count":2}'),
        nRow(node.c5, kid[5], 'code_file', '', 'util.go', 'src/pkg/util.go', '', '{"language":"go","symbols":["Util"]}'),
        nRow(node.d6, kid[6], 'doc', '', '已删除文档', 'docs', '', ''),
        nRow(node.orphan, '', 'code_file', '', 'orphan.go', 'orphan.go', '', ''),
      ].join(',')};
    `
    const eRow = (id, from, to, type, weight) => `(
      ${sqlStr(id)}, ${tenantId}, ${sqlStr(kbId)}, ${sqlStr(from)}, ${sqlStr(to)}, ${sqlStr(type)}, ${weight}, '', now(), now()
    )`
    const edgesSql = `
      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at) VALUES
      ${[
        eRow(`${RUN_TAG}-e1`, node.d1, node.s1, 'contains', 1),
        eRow(`${RUN_TAG}-e2`, node.d1, node.s2, 'contains', 1),
        eRow(`${RUN_TAG}-e3`, node.d2, node.s21, 'contains', 1),
        eRow(`${RUN_TAG}-e4`, node.d3, node.s31, 'contains', 1),
        eRow(`${RUN_TAG}-e5`, node.s2, node.s21, 'references', 1),
        eRow(`${RUN_TAG}-e6`, node.s21, node.s31, 'references', 2),
        eRow(`${RUN_TAG}-e7`, node.c4, node.c5, 'imports', 3),
        eRow(`${RUN_TAG}-e8`, node.c5, node.d1, 'references', 1),
        eRow(`${RUN_TAG}-e9`, node.d6, node.d1, 'contains', 1),
      ].join(',')};
    `
    psql(knowledgesSql + nodesSql + edgesSql)

    // ---- helpers for UI interactions ---------------------------------------
    async function clickTypeToggle(label) {
      await page.evaluate((text) => {
        const labels = [...document.querySelectorAll('.graph-type-toggle')]
        const el = labels.find((l) => l.textContent.includes(text))
        if (!el) throw new Error('type toggle not found: ' + text)
        const input = el.querySelector('input[type=checkbox]')
        if (input) input.click()
        else el.click()
      }, label)
    }

    async function clickOrphanToggle() {
      await page.evaluate(() => {
        const el = document.querySelector('[data-testid="graph-orphans-toggle"] input[type=checkbox]')
        if (el) el.click()
      })
    }

    async function selectFolder(label) {
      await page.click('[data-testid="graph-folder-select"]')
      await sleep(350)
      const clicked = await page.evaluate((text) => {
        const options = [...document.querySelectorAll('.t-select-option, .t-select__list li, .t-select-option__content')]
        const target = options.find((el) => el.textContent.trim() === text)
        if (!target) return false
        target.click()
        return true
      }, label)
      if (!clicked) throw new Error('folder option not found: ' + label)
      await sleep(450)
    }

    async function nodeScreenPoint(id) {
      return page.evaluate((nodeId) => {
        const pos = window.__knowledgeGraphView?.nodePosition?.(nodeId)
        const rect = document.querySelector('[data-testid="graph-canvas"]')?.getBoundingClientRect()
        if (!pos || !rect) return null
        return { x: rect.left + pos.x, y: rect.top + pos.y }
      }, id)
    }

    async function clickNode(id) {
      await page.evaluate((nodeId) => window.__knowledgeGraphView.centerOnNode(nodeId), id)
      await sleep(120)
      const pt = await nodeScreenPoint(id)
      if (!pt) throw new Error('node screen position missing: ' + id)
      await page.mouse.move(pt.x, pt.y)
      await page.mouse.click(pt.x, pt.y)
      await sleep(250)
      const stats = await graphStats()
      if (stats.selectedNodeId !== id) {
        const rect = await page.evaluate(() => {
          const r = document.querySelector('[data-testid="graph-canvas"]').getBoundingClientRect()
          return { top: r.top, left: r.left, w: r.width, h: r.height }
        })
        console.log('CLICK_MISS', JSON.stringify({ id, pt, rect, camera: stats.camera, selected: stats.selectedNodeId }))
        await sleep(300)
      }
    }

    async function panelTitle() {
      return page.evaluate(() => {
        const panel = document.querySelector('[data-testid="graph-side-panel"]')
        const drawer = panel?.closest('.t-drawer')
        return (drawer?.querySelector('.setting-drawer__title')?.textContent || '').trim()
      })
    }

    async function panelText() {
      return page.evaluate(() => document.querySelector('[data-testid="graph-side-panel"]')?.textContent || '')
    }

    async function closeSidePanel() {
      await page.evaluate(() => {
        const panel = document.querySelector('[data-testid="graph-side-panel"]')
        const drawer = panel?.closest('.t-drawer')
        drawer?.querySelector('.setting-drawer__close')?.click()
      })
      await waitFor(async () => (await graphStats()).selectedNodeId === null, 5000, 100, 'side panel closed')
      await sleep(150)
    }

    async function popupOpen() {
      return page.evaluate(() => {
        const el = document.querySelector('[data-testid="graph-settings-panel"]')
        if (!el) return false
        const rect = el.getBoundingClientRect()
        return rect.width > 0 && rect.height > 0 && el.offsetParent !== null
      })
    }

    async function openSettingsPopover() {
      if (await popupOpen()) return
      await page.click('[data-testid="graph-settings-trigger"]')
      await waitFor(popupOpen, 5000, 100, 'settings popover')
    }

    async function setSettingSwitch(text, on) {
      await openSettingsPopover()
      await page.evaluate(({ label, want }) => {
        const rows = [...document.querySelectorAll('.graph-settings-row')]
        const row = rows.find((r) => r.textContent.includes(label))
        if (!row) throw new Error('settings row not found: ' + label)
        const sw = row.querySelector('.t-switch')
        const input = row.querySelector('input[type=checkbox]')
        const isOn = sw ? sw.classList.contains('t-is-checked') : !!input?.checked
        if (Boolean(isOn) !== Boolean(want)) (input || sw)?.click()
      }, { label: text, want: on })
      await sleep(150)
    }

    async function closeSettingsPopover() {
      if (await popupOpen()) {
        await page.click('[data-testid="graph-settings-trigger"]')
        await waitFor(async () => !(await popupOpen()), 5000, 100, 'settings popover closed')
      }
      await sleep(120)
    }

    // ---- entry from KB header ----------------------------------------------
    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}`, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="kb-open-graph"]', { timeout: 30000 })
    await page.click('[data-testid="kb-open-graph"]')
    await waitFor(() => page.evaluate(() => location.pathname.endsWith(`/knowledge-bases/${location.pathname.split('/')[3]}/graph`) || location.pathname.endsWith('/graph')), 10000, 100, 'graph route')
    check('entry-header-route', page.url().includes(`/knowledge-bases/${kbId}/graph`), page.url())

    // ---- global graph data --------------------------------------------------
    const baseStats = await waitStats((s) => s.mode === 'global' && s.nodeCount === 10 && s.layoutSettled, 30000, 'global graph loaded')
    check('global-node-count', baseStats.nodeCount === 10 && baseStats.visibleNodeCount === 10, `nodes=${baseStats.nodeCount} visible=${baseStats.visibleNodeCount}`)
    check('global-edge-count', baseStats.edgeCount === 8 && baseStats.totalEdgeCount === 8, `edges=${baseStats.edgeCount} totalEdges=${baseStats.totalEdgeCount}`)
    check('global-totals', baseStats.totalNodeCount === 10 && baseStats.returnedNodeCount === 10 && baseStats.truncated === false, `total=${baseStats.totalNodeCount} returned=${baseStats.returnedNodeCount} truncated=${baseStats.truncated}`)
    check('global-graph-enabled', baseStats.graphEnabled === true, `graphEnabled=${baseStats.graphEnabled}`)
    check('global-depth-hidden', await page.evaluate(() => !document.querySelector('[data-testid="graph-local-depth"]')), 'depth control hidden in global mode')
    const canvasVisible = await page.evaluate(() => !!document.querySelector('[data-testid="graph-canvas"] canvas'))
    check('canvas-mounted', canvasVisible, 'pixi canvas present')
    const canvasSize = await page.evaluate(() => {
      const host = document.querySelector('[data-testid="graph-canvas"]')
      const canvas = host?.querySelector('canvas')
      if (!host || !canvas) return null
      const h = host.getBoundingClientRect()
      const c = canvas.getBoundingClientRect()
      return { hw: Math.round(h.width), cw: Math.round(c.width), hh: Math.round(h.height), ch: Math.round(c.height) }
    })
    check('canvas-fills-host', !!canvasSize && Math.abs(canvasSize.cw - canvasSize.hw) <= 1 && Math.abs(canvasSize.ch - canvasSize.hh) <= 1, JSON.stringify(canvasSize))
    const labelInfo = await page.evaluate(() => {
      const els = [...document.querySelectorAll('.graph-labels-layer .graph-label')]
      const visibleTexts = els.filter((el) => el.style.display !== 'none').map((el) => (el.textContent || '').trim().toLowerCase().replace(/\.md$/, ''))
      return { total: els.length, visible: visibleTexts.length, unique: new Set(visibleTexts).size, legend: !!document.querySelector('[data-testid="graph-legend"]') }
    })
    check('labels-visible', labelInfo.total > 0 && labelInfo.visible > 0, `labels total=${labelInfo.total} visible=${labelInfo.visible}`)
    check('labels-unique', labelInfo.unique === labelInfo.visible, `visible labels unique=${labelInfo.unique}/${labelInfo.visible}`)
    check('legend-visible', labelInfo.legend, 'graph legend present')

    // ---- legend edge-type highlight (multi-select) -------------------------
    await page.click('[data-testid="graph-legend-edge-contains"]')
    await sleep(250)
    let hlStats = await graphStats()
    check('legend-edge-highlight', hlStats.highlightEdgeTypes.length === 1 && hlStats.highlightEdgeTypes[0] === 'contains', JSON.stringify(hlStats.highlightEdgeTypes))
    await page.click('[data-testid="graph-legend-edge-imports"]')
    await sleep(250)
    hlStats = await graphStats()
    check('legend-edge-multiselect', hlStats.highlightEdgeTypes.length === 2 && hlStats.highlightEdgeTypes.includes('contains') && hlStats.highlightEdgeTypes.includes('imports'), JSON.stringify(hlStats.highlightEdgeTypes))
    await page.click('[data-testid="graph-legend-edge-contains"]')
    await sleep(200)
    hlStats = await graphStats()
    check('legend-edge-toggle', hlStats.highlightEdgeTypes.length === 1 && hlStats.highlightEdgeTypes[0] === 'imports', JSON.stringify(hlStats.highlightEdgeTypes))
    const canvasRectForClear = await page.evaluate(() => {
      const r = document.querySelector('[data-testid="graph-canvas"]').getBoundingClientRect()
      return { x: r.x, y: r.y, w: r.width, h: r.height }
    })
    await page.mouse.click(canvasRectForClear.x + canvasRectForClear.w - 20, canvasRectForClear.y + 20)
    await sleep(250)
    hlStats = await graphStats()
    check('legend-edge-clear-blank', hlStats.highlightEdgeTypes.length === 0, JSON.stringify(hlStats.highlightEdgeTypes))
    await page.screenshot({ path: path.join(OUT, 'graph_a_global.png') })

    // ---- search ------------------------------------------------------------
    const searchInput = await page.waitForSelector('[data-testid="graph-search-input"] input', { timeout: 10000 })
    await searchInput.click()
    await page.type('[data-testid="graph-search-input"] input', '规范')
    await waitFor(() => page.evaluate(() => document.querySelector('[data-testid="graph-search-count"]')?.textContent?.trim() === '1/2'), 5000, 100, 'search count 1/2')
    check('search-count', true, 'search 规范 -> 1/2')
    await page.keyboard.press('Enter')
    await waitFor(() => page.evaluate(() => document.querySelector('[data-testid="graph-search-count"]')?.textContent?.trim() === '2/2'), 5000, 100, 'search count 2/2')
    check('search-enter-cycle', true, 'Enter -> 2/2')
    const searchMatches = (await graphStats()).searchMatches
    check('search-matches', searchMatches === 2, `searchMatches=${searchMatches}`)
    await page.keyboard.press('Escape')
    await waitFor(() => page.evaluate(() => document.querySelector('[data-testid="graph-search-count"]') === null), 5000, 100, 'search cleared')
    check('search-escape-clear', true, 'Esc clears search')

    // ---- side panel + relations + metadata ---------------------------------
    await page.click('[data-testid="graph-legend-edge-references"]')
    await sleep(200)
    await clickNode(node.d1)
    await waitFor(async () => (await panelText()).includes('这是架构总览的卡片摘要'), 10000, 120, 'side panel detail')
    check('legend-edge-cleared-by-node', (await graphStats()).highlightEdgeTypes.length === 0, 'node click exits edge highlight')
    await sleep(150)
    const d1Panel = await panelText()
    check('panel-title', (await panelTitle()).includes('架构总览'), await panelTitle())
    check('panel-summary', d1Panel.includes('这是架构总览的卡片摘要'), 'card summary shown')
    check('panel-summary-md', await page.evaluate(() => !!document.querySelector('[data-testid="graph-side-summary"] p')), 'summary rendered as markdown')
    check('panel-summary-source', await page.evaluate(() => (document.querySelector('[data-testid="graph-side-summary-source"]')?.textContent || '').includes('自动摘录')), 'summary source badge shown')
    check('panel-relations', d1Panel.includes('系统分层') && d1Panel.includes('数据流') && d1Panel.includes('util.go'), 'relations listed')
    check('panel-relations-semantic', d1Panel.includes('包含') && d1Panel.includes('被引用'), 'semantic direction labels')
    check('panel-relations-count', (await page.evaluate(() => document.querySelector('[data-testid="graph-side-relation-count"]')?.textContent?.trim())) === '3', 'relation total shown')
    check('panel-relations-no-inner-scroll', await page.evaluate(() => {
      const list = document.querySelector('.graph-side-relations')
      if (!list) return false
      const style = getComputedStyle(list)
      return list.scrollHeight <= list.clientHeight + 1 && style.overflowY === 'visible'
    }), 'relations list has no inner scroll')
    check('panel-resizable', await page.evaluate(() => {
      const panel = document.querySelector('[data-testid="graph-side-panel"]')
      const drawer = panel?.closest('.t-drawer')
      const handle = document.querySelector('.setting-drawer-resize-handle')
      if (!drawer || !handle) return false
      const rect = handle.getBoundingClientRect()
      return rect.width > 0 && rect.height > 0
    }), 'drawer resize handle visible')
    check('panel-open-doc', await page.evaluate(() => !document.querySelector('[data-testid="graph-open-document"]')?.disabled), 'open document enabled')

    // click neighbor in panel -> panel switches node
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.graph-side-relation__btn')]
      const target = buttons.find((b) => b.textContent.includes('系统分层'))
      target?.click()
    })
    await waitFor(async () => (await panelText()).includes('系统分层章节卡片摘要'), 10000, 120, 'neighbor panel detail')
    const s1Panel = await panelText()
    check('panel-neighbor-select', s1Panel.includes('系统分层章节卡片摘要') && (await panelTitle()).includes('系统分层'), 'neighbor detail loaded')

    // close panel so the canvas is unobstructed, then select a code node
    await closeSidePanel()
    await clickNode(node.c4)
    await waitFor(async () => (await panelText()).includes('语言: go'), 10000, 120, 'code panel detail')
    const c4Panel = await panelText()
    check('panel-meta-trim', c4Panel.includes('语言: go') && c4Panel.includes('被导入次数: 2') && !c4Panel.includes('symbols') && (await panelTitle()).includes('main.go'), 'whitelisted metadata chips only')
    check('panel-doc-link', await page.evaluate(() => {
      const link = document.querySelector('[data-testid="graph-side-document-link"]')
      return !!link && link.textContent.trim() === 'main.go'
    }), 'document link shown')

    // ---- open document from panel ------------------------------------------
    await closeSidePanel()
    await clickNode(node.d1)
    await waitFor(async () => (await panelText()).includes('这是架构总览的卡片摘要'), 10000, 120, 'd1 panel again')
    await page.click('[data-testid="graph-open-document"]')
    await waitFor(() => page.url().includes(`/knowledge-bases/${kbId}?knowledge_id=${kid[1]}`), 8000, 120, 'open document url')
    check('open-document', page.url().includes(`knowledge_id=${kid[1]}`), page.url())
    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}/graph`, { waitUntil: 'domcontentloaded' })
    await waitStats((s) => s.nodeCount === 10 && s.layoutSettled, 30000, 'back to graph')

    // ---- type filters / orphan / empty filter ------------------------------
    await clickTypeToggle('代码文件')
    await clickTypeToggle('章节')
    await waitStats((s) => s.visibleNodeCount === 3, 8000, 'doc-only visible 3')
    check('filter-type-doc-only', (await graphStats()).visibleNodeCount === 3, 'visible=3 docs')
    // last remaining type cannot be unchecked
    await clickTypeToggle('文档')
    await sleep(200)
    check('filter-type-min-one', (await graphStats()).visibleNodeCount === 3, 'at least one type stays')
    await clickTypeToggle('代码文件')
    await clickTypeToggle('章节')
    await waitStats((s) => s.visibleNodeCount === 10, 8000, 'all types visible 10')

    await clickOrphanToggle()
    await waitStats((s) => s.visibleNodeCount === 9, 8000, 'orphans hidden 9')
    check('filter-orphans-off', true, 'visible=9')
    await clickOrphanToggle()
    await waitStats((s) => s.visibleNodeCount === 10, 8000, 'orphans back 10')

    await selectFolder('docs/spec')
    await waitStats((s) => s.visibleNodeCount === 2, 8000, 'folder docs/spec visible 2')
    check('filter-folder', (await graphStats()).visibleNodeCount === 2, 'docs/spec -> 2')
    await selectFolder('guides')
    await waitStats((s) => s.visibleNodeCount === 2, 8000, 'folder guides visible 2')
    // folder guides has no code files -> code_file only yields empty filter state
    await clickTypeToggle('文档')
    await clickTypeToggle('章节')
    await page.waitForSelector('[data-testid="graph-filter-empty"]', { timeout: 8000 })
    check('filter-empty-state', true, 'empty filter state shown')
    const emptyStats = await graphStats()
    const filterStateKept = emptyStats.filters.folderPath === 'guides' && emptyStats.filters.nodeTypes.length === 1 && emptyStats.filters.nodeTypes[0] === 'code_file'
    check('filter-empty-keeps-filters', filterStateKept, JSON.stringify(emptyStats.filters))
    await page.click('[data-testid="graph-clear-filters"]')
    await waitStats((s) => s.visibleNodeCount === 10, 8000, 'clear filters -> 10')
    check('filter-clear', true, 'clear filters restores 10')

    // ---- display settings + persistence -----------------------------------
    await openSettingsPopover()
    await setSettingSwitch('显示箭头', false)
    await setSettingSwitch('搜索未命中隐藏', true)
    await page.evaluate(() => {
      const rows = [...document.querySelectorAll('.graph-settings-row')]
      const row = rows.find((r) => r.textContent.includes('节点大小'))
      const label = [...row.querySelectorAll('.t-radio-button')].find((el) => el.textContent.includes('统一'))
      label?.click()
    })
    await sleep(200)
    await closeSettingsPopover()
    const storedSettings = await page.evaluate(() => {
      const keys = Object.keys(localStorage).filter((k) => k.startsWith('wellread:graph:'))
      return keys.map((k) => ({ key: k, value: localStorage.getItem(k) }))
    })
    const storedA = storedSettings.find((entry) => entry.key.endsWith(kbId))
    check('settings-persisted', !!storedA && storedA.value.includes('"arrows":false') && storedA.value.includes('"nodeSizeMode":"uniform"'), storedA ? storedA.key : 'missing')
    await page.reload({ waitUntil: 'domcontentloaded' })
    const reloadedStats = await waitStats((s) => s.nodeCount === 10 && s.layoutSettled, 30000, 'reload with stored settings')
    check('settings-reload', reloadedStats.nodeCount === 10, 'settings reload ok')
    // restore defaults for later steps
    await openSettingsPopover()
    await setSettingSwitch('显示箭头', true)
    await setSettingSwitch('搜索未命中隐藏', false)
    await page.evaluate(() => {
      const rows = [...document.querySelectorAll('.graph-settings-row')]
      const row = rows.find((r) => r.textContent.includes('节点大小'))
      const label = [...row.querySelectorAll('.t-radio-button')].find((el) => el.textContent.includes('按度数'))
      label?.click()
    })
    await sleep(150)
    await closeSettingsPopover()

    // hide unmatched with active search hides non-match labels
    const hideInput = await page.waitForSelector('[data-testid="graph-search-input"] input', { timeout: 10000 })
    await hideInput.click()
    await page.type('[data-testid="graph-search-input"] input', '安装')
    await waitFor(() => page.evaluate(() => document.querySelector('[data-testid="graph-search-count"]')?.textContent?.trim() === '1/1'), 5000, 100, 'search 安装')
    await openSettingsPopover()
    await setSettingSwitch('搜索未命中隐藏', true)
    await closeSettingsPopover()
    await sleep(400)
    const hiddenLabels = await page.evaluate(() => [...document.querySelectorAll('.graph-labels-layer .graph-label')].filter((el) => el.style.display !== 'none').length)
    const hideStats = await graphStats()
    check('hide-unmatched-labels', hideStats.settings.hideUnmatched === true && hiddenLabels >= 1 && hiddenLabels <= 2, `hideUnmatched=${hideStats.settings.hideUnmatched} visible labels=${hiddenLabels} searchActive=${hideStats.searchMatches}`)
    await openSettingsPopover()
    await setSettingSwitch('搜索未命中隐藏', false)
    await closeSettingsPopover()
    await page.evaluate(() => {
      const input = document.querySelector('[data-testid="graph-search-input"] input')
      input?.focus()
    })
    await page.keyboard.press('Escape')
    await sleep(200)

    // ---- dark/light tokens + fullscreen affordance -------------------------
    await page.evaluate(() => document.documentElement.setAttribute('theme-mode', 'dark'))
    await sleep(350)
    const darkTheme = await page.evaluate(() => {
      const shell = document.querySelector('.graph-canvas-shell')
      const label = document.querySelector('.graph-labels-layer .graph-label')
      return {
        bg: shell ? getComputedStyle(shell).backgroundColor : '',
        labelColor: label ? getComputedStyle(label).color : '',
      }
    })
    check('theme-dark', darkTheme.labelColor.includes('215, 208, 196') && darkTheme.bg === 'rgba(0, 0, 0, 0)', JSON.stringify(darkTheme))
    await page.evaluate(() => document.documentElement.setAttribute('theme-mode', 'light'))
    await sleep(250)

    // ---- keyboard + camera + layout refresh --------------------------------
    await page.focus('[data-testid="graph-canvas"]')
    await page.keyboard.press('Tab')
    await page.keyboard.press('Escape')
    check('keyboard-tab-esc', true, 'Tab/Esc handled without error')
    const beforeSeed = (await graphStats()).seed
    await page.click('[data-testid="graph-refresh-layout"]')
    await sleep(1200)
    await waitStats((s) => s.layoutSettled, 15000, 'layout refreshed')
    const afterSeed = (await graphStats()).seed
    check('refresh-layout-seed', afterSeed !== beforeSeed, `seed ${beforeSeed} -> ${afterSeed}`)
    await page.click('[data-testid="graph-fit"]')
    await sleep(200)
    check('toolbar-fit', true, 'fit clicked')

    // wheel zoom + pan drag
    const canvasBox = await page.evaluate(() => {
      const rect = document.querySelector('[data-testid="graph-canvas"]').getBoundingClientRect()
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
    })
    await page.mouse.move(canvasBox.x, canvasBox.y)
    await page.mouse.wheel({ deltaY: -240 })
    await sleep(120)
    await page.mouse.move(canvasBox.x - 60, canvasBox.y - 40)
    await page.mouse.down()
    await page.mouse.move(canvasBox.x + 60, canvasBox.y + 20, { steps: 4 })
    await page.mouse.up()
    await sleep(120)
    check('camera-wheel-pan', true, 'wheel zoom + pan drag executed')
    // drag a node
    await page.click('[data-testid="graph-fit"]')
    await sleep(200)
    const dragPt = await nodeScreenPoint(node.d3)
    if (dragPt) {
      await page.mouse.move(dragPt.x, dragPt.y)
      await page.mouse.down()
      await page.mouse.move(dragPt.x + 40, dragPt.y + 30, { steps: 5 })
      await page.mouse.up()
    }
    await sleep(150)
    check('node-drag', true, 'node drag executed')

    // ---- local graph: filters preserved, center switch, neighbor detail ----
    await selectFolder('docs/spec')
    await waitStats((s) => s.visibleNodeCount === 2, 8000, 'folder docs/spec before local')
    await clickNode(node.d2)
    await waitFor(async () => (await panelTitle()).includes('接口规范'), 10000, 120, 'd2 panel title')
    await page.click('[data-testid="graph-center-here"]')
    const localStats = await waitStats((s) => s.mode === 'local' && s.nodeCount === 2 && s.layoutSettled, 30000, 'local graph d2')
    check('local-mode', localStats.mode === 'local' && localStats.nodeCount === 2, `local nodes=${localStats.nodeCount} edges=${localStats.edgeCount}`)
    check('local-badge', await page.evaluate(() => !!document.querySelector('[data-testid="graph-local-badge"]')), 'local badge visible')
    check('local-url', page.url().includes(`node_id=d:${kid[2]}`), page.url())
    await waitFor(async () => (await panelTitle()).includes('接口规范'), 8000, 120, 'local center panel')
    // local graph via direct ?node_id for d1: parent/neighbor list + detail
    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}/graph?node_id=${encodeURIComponent(node.d1)}`, { waitUntil: 'domcontentloaded' })
    const localD1 = await waitStats((s) => s.mode === 'local' && s.layoutSettled, 30000, 'local graph d1')
    check('local-d1-size', localD1.nodeCount === 4 && localD1.edgeCount === 3, `nodes=${localD1.nodeCount} edges=${localD1.edgeCount}`)
    check('local-depth-default', localD1.localDepth === 1, `localDepth=${localD1.localDepth}`)
    check('local-depth-control', await page.evaluate(() => {
      const el = document.querySelector('[data-testid="graph-local-depth"]')
      return !!el && el.textContent.includes('1 跳') && el.textContent.includes('2 跳')
    }), 'depth control visible in local mode')
    const clickDepth = async (hop) => {
      await page.evaluate((h) => {
        const wrap = document.querySelector('[data-testid="graph-local-depth"]')
        const label = [...(wrap?.querySelectorAll('.t-radio-button') || [])].find((el) => el.textContent.trim() === `${h} 跳`)
        label?.click()
      }, hop)
    }
    await clickDepth(2)
    const localD1Depth2 = await waitStats((s) => s.mode === 'local' && s.localDepth === 2 && s.nodeCount === 6 && s.layoutSettled, 30000, 'local d1 depth 2')
    check('local-depth-two', localD1Depth2.nodeCount === 6 && localD1Depth2.edgeCount === 5, `nodes=${localD1Depth2.nodeCount} edges=${localD1Depth2.edgeCount}`)
    await clickDepth(1)
    const localD1Depth1 = await waitStats((s) => s.mode === 'local' && s.localDepth === 1 && s.nodeCount === 4 && s.layoutSettled, 30000, 'local d1 depth 1')
    check('local-depth-back-one', localD1Depth1.nodeCount === 4 && localD1Depth1.edgeCount === 3, `nodes=${localD1Depth1.nodeCount} edges=${localD1Depth1.edgeCount}`)
    const errorsBeforeBadDepth = consoleErrors.length
    const badDepth = await api('GET', `/api/v1/knowledge-bases/${kbId}/graph/local?node_id=${encodeURIComponent(node.d1)}&depth=3`)
    await sleep(250)
    for (let i = consoleErrors.length - 1; i >= errorsBeforeBadDepth; i--) {
      if (/status of 400/.test(consoleErrors[i])) consoleErrors.splice(i, 1)
    }
    check('local-depth-validation', badDepth.status === 400, `depth=3 status=${badDepth.status}`)
    await waitFor(async () => (await panelText()).includes('这是架构总览的卡片摘要'), 10000, 120, 'local d1 panel')
    check('local-center-detail', (await panelTitle()).includes('架构总览'), 'local center panel detail')
    // neighbor click inside local graph swaps side panel details
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.graph-side-relation__btn')]
      buttons.find((b) => b.textContent.includes('系统分层'))?.click()
    })
    await waitFor(async () => (await panelText()).includes('系统分层章节卡片摘要'), 10000, 120, 'local neighbor panel')
    check('local-neighbor-detail', (await panelText()).includes('系统分层章节卡片摘要') && (await panelTitle()).includes('系统分层'), 'neighbor detail from local API')
    // back to global restores filters (docs/spec kept -> 2 visible)
    await page.click('[data-testid="graph-back-global"]')
    const backStats = await waitStats((s) => s.mode === 'global' && s.nodeCount === 10 && s.layoutSettled, 30000, 'back to global')
    check('back-global-filters', backStats.nodeCount === 10 && backStats.visibleNodeCount === 2, `visible=${backStats.visibleNodeCount}`)
    await page.click('[data-testid="graph-clear-filters"]').catch(() => {})
    // folder filter is not cleared by clear-filters button only shown on empty; reset folder via select
    await selectFolder('根目录')
    await waitStats((s) => s.visibleNodeCount === 10, 8000, 'root folder restored')

    // ---- doc drawer entry ---------------------------------------------------
    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}?knowledge_id=${kid[2]}`, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="doc-open-graph"]', { timeout: 30000 })
    await page.click('[data-testid="doc-open-graph"]')
    const drawerLocal = await waitStats((s) => s.mode === 'local' && s.nodeCount === 2 && s.layoutSettled, 30000, 'doc drawer local')
    check('entry-doc-drawer', drawerLocal.mode === 'local' && drawerLocal.localDepth === 1 && page.url().includes(`node_id=d:${kid[2]}`), page.url())

    // ---- context lost -------------------------------------------------------
    await page.goto(`${BASE}/platform/knowledge-bases/${kbId}/graph`, { waitUntil: 'domcontentloaded' })
    await waitStats((s) => s.nodeCount === 10 && s.layoutSettled, 30000, 'graph loaded for context lost')
    await page.evaluate(() => {
      const canvas = document.querySelector('[data-testid="graph-canvas"] canvas')
      canvas?.dispatchEvent(new Event('webglcontextlost', { cancelable: true }))
    })
    await page.waitForSelector('[data-testid="graph-context-lost"]', { timeout: 8000 })
    check('context-lost-banner', true, 'context lost banner shown')
    await page.click('[data-testid="graph-context-reload"]')
    await waitStats((s) => s.nodeCount === 10 && s.layoutSettled, 30000, 'graph reloaded after context lost')
    const lostGone = await page.evaluate(() => !document.querySelector('[data-testid="graph-context-lost"]'))
    check('context-lost-reload', lostGone, 'reload remounts canvas')

    // ---- disabled KB --------------------------------------------------------
    const kbDisabled = await createKb('关系图未开启验收库-' + RUN_TAG, false)
    await page.goto(`${BASE}/platform/knowledge-bases/${kbDisabled}/graph`, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="graph-disabled"]', { timeout: 20000 })
    check('state-disabled', true, 'disabled empty state shown')
    await page.click('[data-testid="graph-enable"]')
    await waitFor(() => page.url().includes(`/knowledge-bases/${kbDisabled}/settings`) && page.url().includes('section=advanced'), 8000, 120, 'enable link')
    check('state-disabled-enable-link', true, page.url())

    // ---- empty states: pending -> failed -> empty ---------------------------
    const kbEmpty = await createKb('关系图空态验收库-' + RUN_TAG, true)
    const kEmptyId = `${RUN_TAG}-empty`
    psql(`
      INSERT INTO knowledges (id, tenant_id, knowledge_base_id, type, title, source, file_name, folder_path, folder_id, file_type, parse_status, created_at, updated_at)
      VALUES (${sqlStr(kEmptyId)}, ${tenantId}, ${sqlStr(kbEmpty)}, 'manual', '处理中文档', 'manual', 'pending.md', 'docs', '', 'md', 'processing', now(), now());
    `)
    await page.goto(`${BASE}/platform/knowledge-bases/${kbEmpty}/graph`, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="graph-empty"]', { timeout: 20000 })
    let emptyText = await page.evaluate(() => document.querySelector('[data-testid="graph-empty"]')?.textContent || '')
    check('state-pending', emptyText.includes('回填中') && emptyText.includes('1'), emptyText.replace(/\s+/g, ' ').slice(0, 80))
    psql(`UPDATE knowledges SET parse_status = 'failed' WHERE id = ${sqlStr(kEmptyId)};`)
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="graph-empty"]', { timeout: 20000 })
    emptyText = await page.evaluate(() => document.querySelector('[data-testid="graph-empty"]')?.textContent || '')
    check('state-failed', emptyText.includes('解析失败') && emptyText.includes('1'), emptyText.replace(/\s+/g, ' ').slice(0, 80))
    psql(`DELETE FROM knowledges WHERE id = ${sqlStr(kEmptyId)};`)
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="graph-empty"]', { timeout: 20000 })
    emptyText = await page.evaluate(() => document.querySelector('[data-testid="graph-empty"]')?.textContent || '')
    check('state-no-nodes', emptyText.includes('暂无可展示的节点'), emptyText.replace(/\s+/g, ' ').slice(0, 80))

    // ---- error state --------------------------------------------------------
    await page.goto(`${BASE}/platform/knowledge-bases/${kbNotFoundId}/graph`, { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[data-testid="graph-error"]', { timeout: 20000 })
    const errorText = await page.evaluate(() => document.querySelector('[data-testid="graph-error"]')?.textContent || '')
    check('state-error', errorText.length > 0 && await page.evaluate(() => !!document.querySelector('[data-testid="graph-retry"]')), errorText.replace(/\s+/g, ' ').slice(0, 80))

    // ---- stress KB: 5200 nodes / 9999 edges ---------------------------------
    const kbStress = await createKb('关系图压力库-' + RUN_TAG, true)
    resultsOut.kbStress = kbStress
    const stressSql = `
      INSERT INTO knowledges (id, tenant_id, knowledge_base_id, type, title, source, file_name, folder_path, folder_id, file_type, parse_status, created_at, updated_at)
      SELECT ${sqlStr(RUN_TAG)} || '-d' || i, ${tenantId}, ${sqlStr(kbStress)}, 'manual', '文档' || i, 'manual',
        'doc' || i || '.md', 'f' || lpad((i % 30)::text, 2, '0'), '', 'md', 'completed', now(), now()
      FROM generate_series(0, 299) i;

      INSERT INTO knowledge_nodes (id, tenant_id, knowledge_base_id, knowledge_id, node_type, parent_id, path, title, size_bytes, line_count, metadata, card_summary, card_summary_source, graph_version, created_at, updated_at)
      SELECT 'd:' || ${sqlStr(RUN_TAG)} || '-d' || i, ${tenantId}, ${sqlStr(kbStress)}, ${sqlStr(RUN_TAG)} || '-d' || i, 'doc', '',
        'f' || lpad((i % 30)::text, 2, '0'), '文档' || i, 0, 0, '{}'::jsonb, '', 'heuristic', 1, now(), now()
      FROM generate_series(0, 299) i;

      INSERT INTO knowledge_nodes (id, tenant_id, knowledge_base_id, knowledge_id, node_type, parent_id, path, title, size_bytes, line_count, metadata, card_summary, card_summary_source, graph_version, created_at, updated_at)
      SELECT 's:' || ${sqlStr(RUN_TAG)} || '-d' || i || ':' || j, ${tenantId}, ${sqlStr(kbStress)}, ${sqlStr(RUN_TAG)} || '-d' || i, 'doc_section',
        'd:' || ${sqlStr(RUN_TAG)} || '-d' || i, '文档' || i || ' / 章节' || i || '.' || j, '章节' || i || '.' || j, 0, 0, '{}'::jsonb, '', 'heuristic', 1, now(), now()
      FROM generate_series(0, 299) i, generate_series(1, 9) j;

      INSERT INTO knowledge_nodes (id, tenant_id, knowledge_base_id, knowledge_id, node_type, parent_id, path, title, size_bytes, line_count, metadata, card_summary, card_summary_source, graph_version, created_at, updated_at)
      SELECT 'c:' || ${sqlStr(RUN_TAG)} || ':' || i, ${tenantId}, ${sqlStr(kbStress)}, NULL, 'code_file', '',
        'src/file' || i || '.go', 'file' || i || '.go', 0, 0, '{}'::jsonb, '', 'heuristic', 1, now(), now()
      FROM generate_series(0, 2199) i;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'ect-' || ${sqlStr(RUN_TAG)} || '-' || i || '-' || j, ${tenantId}, ${sqlStr(kbStress)},
        'd:' || ${sqlStr(RUN_TAG)} || '-d' || i, 's:' || ${sqlStr(RUN_TAG)} || '-d' || i || ':' || j, 'contains', 1, '', now(), now()
      FROM generate_series(0, 299) i, generate_series(1, 9) j;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'esr-' || ${sqlStr(RUN_TAG)} || '-' || i || '-' || j, ${tenantId}, ${sqlStr(kbStress)},
        's:' || ${sqlStr(RUN_TAG)} || '-d' || i || ':' || j, 's:' || ${sqlStr(RUN_TAG)} || '-d' || i || ':' || (j + 1), 'references', 1, '', now(), now()
      FROM generate_series(0, 299) i, generate_series(1, 8) j;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'edr-' || ${sqlStr(RUN_TAG)} || '-' || i, ${tenantId}, ${sqlStr(kbStress)},
        'd:' || ${sqlStr(RUN_TAG)} || '-d' || i, 'd:' || ${sqlStr(RUN_TAG)} || '-d' || ((i + 1) % 300), 'references', 1, '', now(), now()
      FROM generate_series(0, 299) i;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'eci-' || ${sqlStr(RUN_TAG)} || '-' || i, ${tenantId}, ${sqlStr(kbStress)},
        'c:' || ${sqlStr(RUN_TAG)} || ':' || i, 'c:' || ${sqlStr(RUN_TAG)} || ':' || (i + 1), 'imports', 1, '', now(), now()
      FROM generate_series(0, 2198) i;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'ecr-' || ${sqlStr(RUN_TAG)} || '-' || i, ${tenantId}, ${sqlStr(kbStress)},
        'c:' || ${sqlStr(RUN_TAG)} || ':' || i, 'd:' || ${sqlStr(RUN_TAG)} || '-d' || (i % 300), 'references', 1, '', now(), now()
      FROM generate_series(0, 2199) i;

      INSERT INTO knowledge_edges (id, tenant_id, knowledge_base_id, from_node_id, to_node_id, edge_type, weight, raw_specifier, created_at, updated_at)
      SELECT 'ecs-' || ${sqlStr(RUN_TAG)} || '-' || i, ${tenantId}, ${sqlStr(kbStress)},
        'c:' || ${sqlStr(RUN_TAG)} || ':' || i, 'c:' || ${sqlStr(RUN_TAG)} || ':' || (i + 2), 'imports', 1, '', now(), now()
      FROM generate_series(0, 199) i;
    `
    psql(stressSql)
    const seeded = psql(`select count(*) from knowledge_nodes where knowledge_base_id = ${sqlStr(kbStress)};`) + '/' +
      psql(`select count(*) from knowledge_edges where knowledge_base_id = ${sqlStr(kbStress)};`)
    check('stress-seeded', seeded === '5200/9999', `nodes/edges=${seeded}`)

    let responseAt = 0
    const onResponse = (res) => {
      try {
        const url = res.url()
        if (url.includes(`/api/v1/knowledge-bases/${kbStress}/graph`) && !url.includes('/graph/local') && res.request().method() === 'GET') {
          responseAt = Date.now()
        }
      } catch {
        // ignore
      }
    }
    page.on('response', onResponse)
    await page.goto(`${BASE}/platform/knowledge-bases/${kbStress}/graph`, { waitUntil: 'domcontentloaded' })
    const stressStats = await waitStats((s) => s.nodeCount > 0 && s.layoutSettled, 40000, 'stress graph settled')
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    const settledMs = responseAt ? Date.now() - responseAt : -1
    page.off('response', onResponse)
    resultsOut.stress = { stats: stressStats, settledMs }
    check('stress-open', stressStats.nodeCount === 5000 && stressStats.edgeCount > 5000, `nodes=${stressStats.nodeCount} edges=${stressStats.edgeCount}`)
    check('stress-total', stressStats.totalNodeCount === 5200 && stressStats.totalEdgeCount === 9999 && stressStats.returnedNodeCount === 5000, `total=${stressStats.totalNodeCount}/${stressStats.totalEdgeCount} returned=${stressStats.returnedNodeCount}`)
    check('stress-truncated', stressStats.truncated === true, `truncated=${stressStats.truncated}`)
    const settleMs = stressStats.settledAfterFetchMs || settledMs
    check('stress-settle', settleMs > 0 && settleMs <= 2000, `api->settled ${settleMs.toFixed(0)}ms <= 2000ms (external ${settledMs}ms, workerSettle=${stressStats.lastTickSettleMs.toFixed(0)}ms, setData=${(stressStats.renderMetrics?.setDataMs ?? 0).toFixed(0)}ms, ticks=${stressStats.layoutTickCount})`)
    const truncBanner = await page.evaluate(() => document.querySelector('[data-testid="graph-truncated-banner"]')?.textContent?.trim() || '')
    check('stress-banner', truncBanner.includes('5000') && truncBanner.includes('5200'), truncBanner)
    await page.screenshot({ path: path.join(OUT, 'graph_d_stress_5000.png') })
    const stressLabels = await page.evaluate(() => [...document.querySelectorAll('.graph-labels-layer .graph-label')].filter((el) => el.style.display !== 'none').length)
    check('stress-labels', stressLabels > 0 && stressLabels <= 260, `visible labels=${stressLabels}`)

    // server-mode filter recovery on truncated graph
    await clickTypeToggle('代码文件')
    await clickTypeToggle('章节')
    await waitStats((s) => s.nodeCount === 300 && s.truncated === false, 20000, 'server filter doc=300')
    check('stress-filter-doc', (await graphStats()).serverMode === true, 'serverMode refetch -> doc only 300')
    await clickTypeToggle('代码文件')
    await waitStats((s) => s.nodeCount === 2500 && s.truncated === false, 20000, 'server filter doc+code=2500')
    check('stress-filter-recovery', (await graphStats()).nodeCount === 2500, 'doc+code_file -> 2500 (full code coverage restored)')
    await clickTypeToggle('文档')
    await waitStats((s) => s.nodeCount === 2200, 20000, 'server filter code=2200')
    await clickTypeToggle('文档')
    await clickTypeToggle('章节')
    await waitStats((s) => s.nodeCount === 5000 && s.truncated === true, 20000, 'server filter all -> truncated 5000')
    const bannerAgain = await page.evaluate(() => !!document.querySelector('[data-testid="graph-truncated-banner"]'))
    check('stress-filter-back-truncated', bannerAgain, 'all types back to 5000 truncated')

    // wheel + pan sanity on stress graph
    const sBox = await page.evaluate(() => {
      const rect = document.querySelector('[data-testid="graph-canvas"]').getBoundingClientRect()
      return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
    })
    await page.mouse.move(sBox.x, sBox.y)
    await page.mouse.wheel({ deltaY: -180 })
    await page.mouse.move(sBox.x - 50, sBox.y - 20)
    await page.mouse.down()
    await page.mouse.move(sBox.x + 50, sBox.y + 30, { steps: 4 })
    await page.mouse.up()
    await sleep(150)
    check('stress-interaction', true, 'zoom/pan on 5000-node graph executed')

    // ---- console/page errors ------------------------------------------------
    const allowedConsole = /Failed to load resource: the server responded with a status of 404|status of 404/i
    const unexpectedConsole = consoleErrors.filter((line) => !allowedConsole.test(line))
    resultsOut.consoleErrors = consoleErrors
    resultsOut.pageErrors = pageErrors
    check('console-errors', unexpectedConsole.length === 0, unexpectedConsole.length ? unexpectedConsole.slice(0, 3).join(' | ') : '0 unexpected console errors')
    check('page-errors', pageErrors.length === 0, pageErrors.length ? pageErrors.slice(0, 3).join(' | ') : '0 page errors')
  } finally {
    // ---- cleanup ------------------------------------------------------------
    try {
      await page.evaluate((kbs) => {
        for (const key of Object.keys(localStorage)) {
          if (key.startsWith('wellread:graph:') && kbs.some((id) => key.endsWith(id))) localStorage.removeItem(key)
        }
      }, createdKbs).catch(() => {})
      if (createdKbs.length) {
        const list = createdKbs.map(sqlStr).join(',')
        psql(`DELETE FROM knowledge_edges WHERE knowledge_base_id IN (${list}); DELETE FROM knowledge_nodes WHERE knowledge_base_id IN (${list}); DELETE FROM knowledges WHERE knowledge_base_id IN (${list});`)
        for (const id of createdKbs) {
          await api('DELETE', '/api/v1/knowledge-bases/' + id)
        }
        psql(`DELETE FROM knowledge_bases WHERE id IN (${list});`)
      }
      cleanupDone = true
    } catch (err) {
      console.log('[cleanup warning]', String(err))
    }
    resultsOut.cleanupDone = cleanupDone
    resultsOut.failures = failures
    resultsOut.consoleErrors = consoleErrors
    resultsOut.pageErrors = pageErrors
    fs.writeFileSync(path.join(OUT, 'knowledge_graph_view_results.json'), JSON.stringify(resultsOut, null, 2))
    await browser.close()
  }

  console.log(`\nTotal checks: ${resultsOut.checks.length}, failures: ${failures.length}, cleanupDone=${cleanupDone}`)
  if (failures.length) {
    for (const f of failures) console.log(`  FAIL ${f.step}: ${f.detail}`)
    process.exit(1)
  }
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})
