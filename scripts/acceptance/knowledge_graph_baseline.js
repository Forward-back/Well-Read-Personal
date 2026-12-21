/**
 * Knowledge-graph retrieval baseline (real RAG + LLM on the deployed stack).
 *
 * Builds two temporary KBs:
 *  - code KB: local code source sync of the curated Go corpus (imports graph)
 *  - doc KB: zip import of selected repo docs (contains/references graph)
 *
 * Runs 15 code + 15 doc questions (including multi-hop questions where the hit
 * requires citing every expected file) with graph recall ON, then the same set
 * with graph recall OFF. Records citation hits, full-hit, precision/recall,
 * reference counts, retrieval/generation latency, answer length, context
 * chars and approximate prompt+answer tokens.
 *
 * The code corpus is copied into the app container at /app/.baseline-code when
 * that path is not already bind-mounted (production image); docker is required.
 *
 * Usage:
 *   node scripts/acceptance/knowledge_graph_baseline.js
 */
const fs = require('fs')
const os = require('os')
const path = require('path')
const { execFileSync } = require('child_process')

const ROOT = path.resolve(__dirname, '../..')
const API = process.env.WELLREAD_API || 'http://localhost:6152'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
const APP_CONTAINER = process.env.WELLREAD_APP_CONTAINER || 'WellRead-App'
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

const DOC_FILES = [
  'docs/01-项目总览/系统总览.md',
  'docs/01-项目总览/术语与约定.md',
  'docs/02-需求与设计/00-通用与界面/个人版账号与访问.md',
  'docs/02-需求与设计/02-知识库/知识库与文档管理.md',
  'docs/02-需求与设计/02-知识库/知识库图片资产/知识库图片资产.md',
  'docs/02-需求与设计/02-知识库/知识库图片资产/开发方案.md',
  'docs/02-需求与设计/02-知识库/代码项目入库与关联图谱/代码项目文件级入库与关联图谱.md',
  'docs/02-需求与设计/02-知识库/代码项目入库与关联图谱/开发方案.md',
  'docs/02-需求与设计/02-知识库/关联图谱可视化/关联图谱可视化.md',
  'docs/02-需求与设计/02-知识库/关联图谱可视化/开发方案.md',
  'docs/03-进度与交接/当前进度.md',
  'docs/06-架构决策/0016-统一节点卡与图谱两段召回.md',
  'docs/06-架构决策/0017-知识库图片资产按库哈希去重与引用回收.md',
  'docs/06-架构决策/0018-关联图谱采用Obsidian式只读可视化.md',
]

// Paths relative to app/. Dependencies are included so Go package imports
// resolve into real imports edges (searchutil, infrastructure/web_fetch).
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

const CODE_QUESTIONS = [
  { q: 'knowledge_search 工具补充图片信息与生成图片 Markdown 时分别调用了哪个包的哪些函数？这些函数定义在哪个文件？', expect: ['knowledge_search.go', 'imageinfo.go'], multi: true },
  { q: 'grep_chunks 的内容签名、简单分词和 Jaccard 相似度分别由哪个包提供？对应实现位于哪个文件？', expect: ['grep_chunks.go', 'textutil.go'], multi: true },
  { q: 'list_knowledge_chunks 如何收集分块的图片信息？该函数定义在哪个包和文件？', expect: ['list_knowledge_chunks.go', 'imageinfo.go'], multi: true },
  { q: 'web_fetch 工具如何创建抓取器？网页抓取实现位于哪个包和文件？', expect: ['web_fetch.go', 'fetcher.go'], multi: true },
  { q: 'web_fetch 工具遇到抓取错误时如何取得错误码、是否可重试和错误消息？对应实现位于哪个文件？', expect: ['web_fetch.go', 'fetcher.go'], multi: true },
  { q: 'searchutil 的 EnrichSearchResultsImageInfo 与 CollectImageInfoByChunkIDs 分别在哪些工具中被调用？', expect: ['imageinfo.go', 'knowledge_search.go', 'list_knowledge_chunks.go'], multi: true },
  { q: 'searchutil 的 MergeTextChunks 与 AppendWithOverlap 位于哪个文件，核心解决什么问题？', expect: ['chunkmerge.go'] },
  { q: 'knowledge_search 工具的 queries 参数有哪些输入约束和适用场景？', expect: ['knowledge_search.go'] },
  { q: '哪些工具允许并发执行？为什么写入类工具不能并发？', expect: ['execution_policy.go'] },
  { q: 'web_fetch 工具一次最多可以取几个 URL，单页内容有什么限制？', expect: ['web_fetch.go'] },
  { q: 'get_document_info 会返回文档的哪些版本和状态信息？', expect: ['get_document_info.go'] },
  { q: '工具注册表 registry 如何登记内置工具和动态工具？', expect: ['registry.go'] },
  { q: 'mcp_exposure 如何决定哪些 MCP 工具暴露给模型？', expect: ['mcp_exposure.go'] },
  { q: 'search_conversations 搜索会话时受什么范围限制？', expect: ['search_conversations.go'] },
  { q: 'workspace_tools 提供哪些只读工作区操作？', expect: ['workspace_tools.go'] },
]

const DOC_QUESTIONS = [
  { q: '知识库图片资产按什么规则去重？每日回收如何判断图片已无主？', expect: ['知识库图片资产.md'] },
  { q: '图片资产开发方案里单文档和单次导入的图片数量、大小上限分别是多少？', expect: ['知识库图片资产/开发方案.md'] },
  { q: '图谱两段召回中卡片粗召回与细召回分别负责什么？', expect: ['代码项目文件级入库与关联图谱.md'] },
  { q: '图谱检索在哪些情况下降级回普通检索？', expect: ['代码项目文件级入库与关联图谱.md'] },
  { q: '图谱开发方案里代码同步异步化的任务模型、队列与结果字段是什么？', expect: ['代码项目入库与关联图谱/开发方案.md'] },
  { q: '关联图谱可视化第一版明确不做哪些能力？', expect: ['关联图谱可视化.md'] },
  { q: '关联图谱可视化的数据边界与权限规则是什么？', expect: ['关联图谱可视化.md'] },
  { q: '个人版 MCP 工具面固定多少个？知识面与会话面权限如何？', expect: ['个人版账号与访问.md'] },
  { q: '个人版单个 API Key 的只读范围和会话访问限制是什么？', expect: ['个人版账号与访问.md'] },
  { q: 'ADR 0016 关于统一节点卡与图谱两段召回的核心决策是什么？', expect: ['0016-统一节点卡与图谱两段召回.md'] },
  { q: 'ADR 0017 图片资产按库哈希去重与引用回收的决策是什么？', expect: ['0017-知识库图片资产按库哈希去重与引用回收.md'] },
  { q: 'ADR 0018 为什么关联图谱采用只读可视化？', expect: ['0018-关联图谱采用Obsidian式只读可视化.md'] },
  { q: '系统总览里问答链路和入库链路的职责边界是什么？', expect: ['系统总览.md'] },
  { q: '术语与约定里 internal tenant 的定位是什么？', expect: ['术语与约定.md'] },
  { q: '知识库与文档管理对文档删除与回收站的规定，与图片资产设计中的删除/恢复约束如何衔接？', expect: ['知识库与文档管理.md', '知识库图片资产.md'], multi: true },
]

let token = ''
const log = []
const failures = []
const record = (step, detail) => {
  log.push({ step, detail })
  console.log(`[${step}] ${detail}`)
}

async function api(method, url, body, raw = false) {
  const res = await fetch(API + url, {
    method,
    headers: {
      Authorization: 'Bearer ' + token,
      ...(body !== undefined && !raw ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body === undefined ? undefined : raw ? body : JSON.stringify(body),
  })
  const text = await res.text()
  let json = null
  try { json = JSON.parse(text) } catch { json = text }
  return { status: res.status, body: json }
}

async function waitApi(fn, timeout = 60000) {
  const start = Date.now()
  while (Date.now() - start < timeout) {
    const v = await fn()
    if (v) return v
    await new Promise((r) => setTimeout(r, 1000))
  }
  return null
}

function prepareCodeDir() {
  const dir = path.join(ROOT, 'app', '.baseline-code')
  fs.rmSync(dir, { recursive: true, force: true })
  fs.mkdirSync(dir, { recursive: true })
  for (const rel of CODE_FILES) {
    const src = path.join(ROOT, 'app', rel)
    const dst = path.join(dir, rel)
    fs.mkdirSync(path.dirname(dst), { recursive: true })
    fs.copyFileSync(src, dst)
  }
  fs.copyFileSync(path.join(ROOT, 'app', 'go.mod'), path.join(dir, 'go.mod'))
  // Production images do not bind-mount ../app; copy the corpus into the app
  // container. Dev hotreload containers already see /app/.baseline-code.
  try {
    execFileSync('docker', ['exec', APP_CONTAINER, 'test', '-f', '/app/.baseline-code/go.mod'], { stdio: 'ignore' })
  } catch {
    try { execFileSync('docker', ['exec', APP_CONTAINER, 'rm', '-rf', '/app/.baseline-code'], { stdio: 'ignore' }) } catch {}
    execFileSync('docker', ['cp', dir + '/.', APP_CONTAINER + ':/app/.baseline-code'])
  }
  return dir
}

function cleanupCodeDir() {
  try { fs.rmSync(path.join(ROOT, 'app', '.baseline-code'), { recursive: true, force: true }) } catch {}
  try { execFileSync('docker', ['exec', APP_CONTAINER, 'rm', '-rf', '/app/.baseline-code'], { stdio: 'ignore' }) } catch {}
}

async function waitCodeSyncTask(kbId, taskId, timeout = 1800000) {
  const start = Date.now()
  let last = ''
  while (Date.now() - start < timeout) {
    const res = await api('GET', `/api/v1/knowledge-bases/${kbId}/code-source/tasks/${encodeURIComponent(taskId)}`)
    const view = res.body?.data
    if (view) {
      const key = `${view.status}:${view.stage}:${view.files_done}/${view.files_total}`
      if (key !== last) {
        record('code-sync', `status=${view.status} stage=${view.stage || '-'} files=${view.files_done}/${view.files_total}`)
        last = key
      }
      if (view.status === 'succeeded') return view
      if (view.status === 'failed') throw new Error('code sync failed: ' + (view.error || 'unknown'))
    }
    await new Promise((r) => setTimeout(r, 2000))
  }
  throw new Error('code sync task did not finish in time')
}

async function fetchGraphStats(kbId) {
  const res = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/graph')
  const view = res.body?.data
  if (!view) return { status: res.status }
  const edgeTypes = {}
  for (const e of view.edges || []) edgeTypes[e.edge_type] = (edgeTypes[e.edge_type] || 0) + 1
  return {
    graphEnabled: view.graph_enabled,
    totalNodes: view.total_node_count,
    totalEdges: view.total_edge_count,
    returnedNodes: view.returned_node_count,
    truncated: view.truncated,
    edgeTypes,
  }
}

function buildDocZip() {
  const dir = path.join(OUT, 'baseline-docs')
  fs.rmSync(dir, { recursive: true, force: true })
  for (const rel of DOC_FILES) {
    const dst = path.join(dir, rel)
    fs.mkdirSync(path.dirname(dst), { recursive: true })
    fs.copyFileSync(path.join(ROOT, rel), dst)
  }
  const zip = path.join(OUT, 'baseline-docs.zip')
  execFileSync('powershell.exe', [
    '-NoProfile',
    '-Command',
    `Compress-Archive -Path '${path.join(dir, 'docs')}\\*' -DestinationPath '${zip}' -Force`,
  ])
  return zip
}

async function createKB(name, graph) {
  const list = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=20')
  const kbs = list.body?.data || []
  let sample = kbs.find((k) => k.summary_model_id) || {}
  if (!sample.embedding_model_id) {
    for (const kb of kbs) {
      const d = await api('GET', '/api/v1/knowledge-bases/' + kb.id)
      const data = d.body?.data
      if (data?.embedding_model_id && data?.summary_model_id) { sample = data; break }
    }
  }
  const res = await api('POST', '/api/v1/knowledge-bases', {
    name,
    type: 'document',
    embedding_model_id: sample.embedding_model_id,
    summary_model_id: sample.summary_model_id,
    indexing_strategy: { vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: graph },
    graph_enabled: graph,
    card_coarse_enabled: graph,
  })
  if (res.status !== 201 && res.status !== 200) throw new Error('create KB failed: ' + JSON.stringify(res.body).slice(0, 300))
  return res.body.data.id
}

async function listDocs(kbId) {
  const res = await api('GET', '/api/v1/knowledge-bases/' + kbId + '/knowledge?page=1&page_size=200')
  return res.body?.data || []
}

async function waitDocsSettled(kbId, timeout = 900000) {
  const ok = await waitApi(async () => {
    const docs = await listDocs(kbId)
    if (!docs.length) return null
    return docs.every((d) => d.parse_status === 'completed'
      && (!d.engine_sync_status || d.engine_sync_status === 'synced')
      && d.summary_status !== 'pending')
      ? docs
      : null
  }, timeout)
  if (!ok) throw new Error('documents did not settle for KB ' + kbId)
  return ok
}

function resolveRefDocIds(refs) {
  const out = new Set()
  for (const r of refs || []) {
    let id = String(r.knowledge_id || '')
    if (id.startsWith('s:') || id.startsWith('d:')) {
      id = id.slice(2).split(':')[0].split('#')[0]
    }
    if (id) out.add(id)
  }
  return out
}

async function ask(kbId, query) {
  const created = await api('POST', '/api/v1/sessions', { title: 'graph-baseline-' + Date.now() })
  const sid = created.body?.data?.id
  if (!sid) throw new Error('create session failed')
  const headers = {
    Authorization: 'Bearer ' + token,
    'Content-Type': 'text/event-stream;charset=utf-8',
  }
  const started = Date.now()
  const res = await fetch(API + '/api/v1/knowledge-chat/' + sid, {
    method: 'POST',
    headers,
    body: JSON.stringify({ query, knowledge_base_ids: [kbId], channel: 'web', disable_title: true }),
  })
  if (!res.ok) {
    await api('DELETE', '/api/v1/sessions/' + sid)
    throw new Error('chat failed: ' + res.status)
  }
  const reader = res.body.getReader()
  const dec = new TextDecoder()
  let buf = ''
  let refs = []
  let answer = ''
  let retrievalMs = null
  let generateMs = null
  let contextChars = null
  let contextCount = null
  let genChars = null
  let complete = null
  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buf += dec.decode(value, { stream: true })
    let idx
    while ((idx = buf.indexOf('\n\n')) >= 0) {
      const frame = buf.slice(0, idx)
      buf = buf.slice(idx + 2)
      let data = ''
      for (const line of frame.split(/\n/)) {
        if (line.startsWith('data:')) data += line.slice(5).trim()
      }
      if (!data) continue
      let p = null
      try { p = JSON.parse(data) } catch { continue }
      const rt = p.response_type
      if (rt === 'stage' && p.data?.stage === 'retrieval_done') retrievalMs = p.data.t_ms
      if (rt === 'stage' && p.data?.stage === 'context_done') {
        contextCount = p.data.counts?.contexts ?? null
        contextChars = p.data.counts?.chars ?? null
      }
      if (rt === 'stage' && p.data?.stage === 'generate_done') {
        generateMs = p.data.t_ms
        genChars = p.data.counts?.chars ?? null
      }
      if (rt === 'references') refs = p.data?.references || []
      if (rt === 'answer') answer += p.content || ''
      if (rt === 'complete') {
        complete = p.data || {}
        try { await reader.cancel() } catch {}
        break
      }
    }
    if (complete) break
  }
  const elapsed = Date.now() - started
  const final = complete?.final_content || answer
  const refIds = resolveRefDocIds(refs)
  const refTitles = new Set((refs || []).map((r) => [r.knowledge_title, r.knowledge_filename].filter(Boolean).join(' ')))
  await api('DELETE', '/api/v1/sessions/' + sid)
  // RAG-side usage is not exposed to the normal QA SSE stream yet; keep any
  // real usage if the server starts sending it, plus a char-based estimate.
  const usage = complete?.usage || null
  const approxTokens = Math.ceil(((contextChars || 0) + (final || '').length) / 1.7)
  return {
    refs: refs.length, refIds: [...refIds], refTitles: [...refTitles], answer: final, elapsed,
    retrievalMs, generateMs, contextChars, contextCount, genChars, usage, approxTokens,
  }
}

function docLabel(d) {
  const parts = [d.folder_path, d.title, d.file_name]
  if (d.folder_path && d.file_name) parts.push(`${d.folder_path}/${d.file_name}`)
  return parts.filter(Boolean).join(' ')
}

function scoreQuestion(q, docs, result) {
  const docMap = Object.fromEntries(docs.map((d) => [d.id, docLabel(d)]))
  const expectedIds = new Set()
  for (const d of docs) {
    if (q.expect.some((e) => docLabel(d).includes(e))) expectedIds.add(d.id)
  }
  for (const id of result.refIds) {
    if (expectedIds.has(id)) continue
    const label = docMap[id] || ''
    if (q.expect.some((e) => label.includes(e))) expectedIds.add(id)
  }
  const refSet = new Set(result.refIds)
  const citedExpected = [...expectedIds].filter((id) => refSet.has(id))
  const hit = citedExpected.length > 0
  const fullHit = expectedIds.size > 0 && citedExpected.length === expectedIds.size
  const precision = refSet.size ? citedExpected.length / refSet.size : 0
  const recall = expectedIds.size ? citedExpected.length / expectedIds.size : 0
  return { hit, fullHit, precision, recall, expectedIds: [...expectedIds], citedExpected }
}

async function setGraph(kbId, enabled) {
  const cur = await api('GET', '/api/v1/knowledge-bases/' + kbId)
  const d = cur.body?.data
  const res = await api('PUT', '/api/v1/knowledge-bases/' + kbId, {
    name: d.name,
    config: {
      graph_enabled: enabled,
      card_coarse_enabled: enabled,
      indexing_strategy: {
        vector_enabled: true, keyword_enabled: true, gaze_enabled: false, graph_enabled: enabled,
      },
    },
  })
  if (res.status !== 200) throw new Error('toggle graph failed: ' + res.status)
}

async function runCondition(kbId, docs, questions) {
  const rows = []
  for (let i = 0; i < questions.length; i += 1) {
    const q = questions[i]
    process.stdout.write(`  q${i + 1}/${questions.length} ... `)
    try {
      const r = await ask(kbId, q.q)
      const s = scoreQuestion(q, docs, r)
      rows.push({ q: q.q, expect: q.expect, multi: !!q.multi, ...r, ...s })
      console.log(`refs=${r.refs} hit=${s.hit} full=${s.fullHit} p=${s.precision.toFixed(2)} r=${s.recall.toFixed(2)} t=${r.elapsed}ms ctx=${r.contextChars ?? '-'}`)
    } catch (e) {
      console.log('FAIL ' + e.message)
      failures.push({ q: q.q, error: e.message })
    }
    await new Promise((r) => setTimeout(r, 200))
  }
  const n = Math.max(rows.length, 1)
  const multiRows = rows.filter((r) => r.multi)
  return {
    rows,
    hitRate: rows.filter((r) => r.hit).length / n,
    fullHitRate: rows.filter((r) => r.fullHit).length / n,
    multiQuestions: multiRows.length,
    multiFullHitRate: multiRows.length ? multiRows.filter((r) => r.fullHit).length / multiRows.length : null,
    meanPrecision: rows.reduce((a, r) => a + r.precision, 0) / n,
    meanRecall: rows.reduce((a, r) => a + r.recall, 0) / n,
    meanRefs: rows.reduce((a, r) => a + r.refs, 0) / n,
    meanRetrievalMs: rows.reduce((a, r) => a + (r.retrievalMs || 0), 0) / n,
    meanGenerateMs: rows.reduce((a, r) => a + (r.generateMs || 0), 0) / n,
    meanElapsed: rows.reduce((a, r) => a + r.elapsed, 0) / n,
    meanAnswerChars: rows.reduce((a, r) => a + (r.answer || '').length, 0) / n,
    meanContextChars: rows.reduce((a, r) => a + (r.contextChars || 0), 0) / n,
    meanContexts: rows.reduce((a, r) => a + (r.contextCount || 0), 0) / n,
    meanApproxTokens: rows.reduce((a, r) => a + (r.approxTokens || 0), 0) / n,
    usageRecorded: rows.filter((r) => r.usage).length,
  }
}

async function cleanupKBs(ids) {
  for (const id of ids) {
    try {
      const res = await api('DELETE', '/api/v1/knowledge-bases/' + id)
      record('cleanup', `kb ${id} status=${res.status}`)
    } catch (e) {
      record('cleanup', `kb ${id} failed: ${e.message}`)
    }
  }
  cleanupCodeDir()
}

async function main() {
  const login = await fetch(API + '/api/v1/auth/login', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: env.OWNER_EMAIL, password: env.OWNER_PASSWORD }),
  })
  token = (await login.json()).token
  const stamp = String(Date.now()).slice(-6)
  const result = { stamp, approxTokensNote: 'approxTokens = (contextChars + answerChars) / 1.7' }

  record('setup', 'creating code KB (graph off)')
  prepareCodeDir()
  const codeKb = await createKB('图谱基线-代码库-' + stamp, false)
  result.codeKb = codeKb
  const sync = await api('POST', '/api/v1/knowledge-bases/' + codeKb + '/code-source', {
    kind: 'local',
    path: '/app/.baseline-code',
    ignore: ['*_test.go'],
    max_files: 50,
  })
  if (sync.status !== 202 && sync.status !== 409) {
    throw new Error('code sync admission failed: ' + sync.status + ' ' + JSON.stringify(sync.body).slice(0, 300))
  }
  const taskId = sync.body?.data?.task_id || sync.body?.data?.id
  if (!taskId) throw new Error('code sync task id missing: ' + JSON.stringify(sync.body).slice(0, 300))
  record('code-sync', `admitted status=${sync.status} task=${taskId}`)
  const syncTask = await waitCodeSyncTask(codeKb, taskId)
  const syncResult = syncTask.result || {}
  record('code-sync', `succeeded files=${syncResult.files} chunks=${syncResult.chunks} skipped=${syncResult.skipped} `
    + `failed=${(syncResult.failed_files || []).length} card_failed=${syncResult.card_failed || 0} `
    + `graph_error=${syncResult.graph_error || 'none'} duration_ms=${syncResult.duration_ms || 0}`)
  if (syncResult.graph_error) failures.push({ q: 'code-sync graph', error: syncResult.graph_error })
  if ((syncResult.failed_files || []).length > 0) {
    failures.push({ q: 'code-sync push', error: 'failed files: ' + syncResult.failed_files.join(', ') })
  }

  const kbAfter = await api('GET', '/api/v1/knowledge-bases/' + codeKb)
  const kbData = kbAfter.body?.data || {}
  record('auto-enable', `graph_enabled=${kbData.graph_enabled} card_coarse_enabled=${kbData.card_coarse_enabled}`)
  if (kbData.graph_enabled || kbData.card_coarse_enabled) {
    failures.push({ q: 'auto-enable', error: 'code sync must not enable graph' })
  }
  await setGraph(codeKb, true)
  const codeDocs = await waitDocsSettled(codeKb, 900000)
  record('code-docs', `${codeDocs.length} documents settled`)

  record('setup', 'creating doc KB')
  const docKb = await createKB('图谱基线-文档库-' + stamp, true)
  result.docKb = docKb
  const zip = buildDocZip()
  const form = new FormData()
  form.append('file', new Blob([fs.readFileSync(zip)], { type: 'application/zip' }), 'baseline-docs.zip')
  const upload = await fetch(API + '/api/v1/knowledge-bases/' + docKb + '/knowledge/archive', {
    method: 'POST', headers: { Authorization: 'Bearer ' + token }, body: form,
  })
  record('doc-upload', `status=${upload.status}`)
  const docDocs = await waitDocsSettled(docKb, 1800000)
  record('doc-docs', `${docDocs.length} documents settled`)

  const codeGraph = await fetchGraphStats(codeKb)
  const docGraph = await fetchGraphStats(docKb)
  result.graphStats = { code: codeGraph, doc: docGraph }
  record('graph-stats', `code nodes=${codeGraph.totalNodes} edges=${codeGraph.totalEdges} ${JSON.stringify(codeGraph.edgeTypes)}; `
    + `doc nodes=${docGraph.totalNodes} edges=${docGraph.totalEdges} ${JSON.stringify(docGraph.edgeTypes)}`)
  if (!codeGraph.edgeTypes || !codeGraph.edgeTypes.imports) {
    failures.push({ q: 'graph-stats', error: 'code imports edges = 0; baseline corpus has no resolved imports' })
  }

  record('run', 'code graph ON')
  result.codeOn = await runCondition(codeKb, codeDocs, CODE_QUESTIONS)
  record('run', 'doc graph ON')
  result.docOn = await runCondition(docKb, docDocs, DOC_QUESTIONS)

  await setGraph(codeKb, false)
  await setGraph(docKb, false)
  record('run', 'code graph OFF')
  result.codeOff = await runCondition(codeKb, codeDocs, CODE_QUESTIONS)
  record('run', 'doc graph OFF')
  result.docOff = await runCondition(docKb, docDocs, DOC_QUESTIONS)

  fs.writeFileSync(path.join(OUT, 'knowledge_graph_baseline.json'), JSON.stringify(result, null, 2))
  const summary = {}
  for (const key of ['codeOn', 'codeOff', 'docOn', 'docOff']) {
    const r = result[key]
    summary[key] = {
      hitRate: +r.hitRate.toFixed(3),
      fullHitRate: +r.fullHitRate.toFixed(3),
      multiQuestions: r.multiQuestions,
      multiFullHitRate: r.multiFullHitRate == null ? null : +r.multiFullHitRate.toFixed(3),
      meanPrecision: +r.meanPrecision.toFixed(3),
      meanRecall: +r.meanRecall.toFixed(3),
      meanRefs: +r.meanRefs.toFixed(2),
      meanRetrievalMs: Math.round(r.meanRetrievalMs),
      meanGenerateMs: Math.round(r.meanGenerateMs),
      meanElapsed: Math.round(r.meanElapsed),
      meanAnswerChars: Math.round(r.meanAnswerChars),
      meanContextChars: Math.round(r.meanContextChars),
      meanContexts: +r.meanContexts.toFixed(2),
      meanApproxTokens: Math.round(r.meanApproxTokens),
      realUsageRows: r.usageRecorded,
      questions: r.rows.length,
    }
  }
  console.log('\n==== BASELINE SUMMARY ====')
  console.log(JSON.stringify(summary, null, 2))
  console.log('json:', path.join(OUT, 'knowledge_graph_baseline.json'))
  await cleanupKBs([codeKb, docKb])
  if (failures.length) {
    console.log('failures:', failures)
    process.exitCode = 1
  }
}

main().catch((e) => { console.error(e); process.exit(1) })
