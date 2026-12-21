/**
 * Real-stack check for graph consistency across KB clone and knowledge move
 * (batches 7: knowledge_transfer_graph).
 *
 * Creates temp KBs against the running backend (real parse/RAG/graph):
 *  A: AlphaDoc -> [[BetaDoc]] reference
 *  B: GammaDoc -> [[BetaDoc]] (unresolved before the move)
 * Then:
 *  - clone A: clone KB graph must carry doc/section nodes and AlphaDoc->BetaDoc references
 *  - move BetaDoc A -> B (reuse_vectors): A loses the BetaDoc node and Alpha->Beta
 *    reference; B gains the BetaDoc node and Gamma->Beta reference from sibling rebuild
 *  - cleanup all temp KBs
 *
 * Usage:
 *   WELLREAD_API=http://localhost:6152 node scripts/acceptance/knowledge_graph_transfer_acceptance.js
 */
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../..')
const API = process.env.WELLREAD_API || 'http://localhost:6152'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
fs.mkdirSync(OUT, { recursive: true })

function readEnv() {
  const env = {}
  for (const line of fs.readFileSync(path.join(ROOT, 'deployments/.env'), 'utf8').split(/\r?\n/)) {
    const m = line.match(/^([A-Z_]+)=(.*)$/)
    if (m) env[m[1]] = m[2].replace(/^['"]|['"]$/g, '')
  }
  return env
}
const env = readEnv()
const failures = []
const results = { when: new Date().toISOString(), checks: [] }
function check(step, condition, detail) {
  results.checks.push({ step, ok: !!condition, detail })
  console.log(`[${condition ? 'PASS' : 'FAIL'} ${step}] ${detail}`)
  if (!condition) failures.push({ step, detail })
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

let token = ''
async function api(method, url, body) {
  const res = await fetch(API + url, {
    method,
    headers: {
      Authorization: 'Bearer ' + token,
      ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await res.text()
  let json = null
  try { json = JSON.parse(text) } catch { json = text }
  return { status: res.status, body: json }
}

async function waitFor(fn, timeout, label, interval = 500) {
  const started = Date.now()
  while (Date.now() - started < timeout) {
    const v = await fn()
    if (v) return v
    await sleep(interval)
  }
  throw new Error('timeout waiting for ' + label)
}

async function createKB(name, sample, graph) {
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

async function createManual(kbId, title, content) {
  const res = await api('POST', `/api/v1/knowledge-bases/${kbId}/knowledge/manual`, {
    title, content, status: 'publish', channel: 'web',
  })
  if (res.status !== 200 || !res.body?.data?.id) throw new Error('create manual failed: ' + JSON.stringify(res.body).slice(0, 300))
  return res.body.data.id
}

async function listDocs(kbId) {
  const res = await api('GET', `/api/v1/knowledge-bases/${kbId}/knowledge?page=1&page_size=100`)
  return res.body?.data || []
}

async function waitDocsSettled(kbId, ids, timeout = 180000) {
  return waitFor(async () => {
    const docs = await listDocs(kbId)
    const byId = Object.fromEntries(docs.map((d) => [d.id, d]))
    const ok = ids.every((id) => byId[id] && byId[id].parse_status === 'completed')
    return ok ? docs : null
  }, timeout, 'docs settled in ' + kbId)
}

async function getGraph(kbId) {
  const res = await api('GET', `/api/v1/knowledge-bases/${kbId}/graph`)
  return res.status === 200 ? res.body?.data : null
}

function graphInfo(view, docNodeByKnowledge) {
  const nodeKnowledge = new Map()
  for (const n of view?.nodes || []) nodeKnowledge.set(n.id, n.knowledge_id)
  const edges = []
  for (const e of view?.edges || []) {
    edges.push({ type: e.edge_type, from: nodeKnowledge.get(e.from_node_id) || '', to: nodeKnowledge.get(e.to_node_id) || '' })
  }
  const docNodes = new Set()
  for (const n of view?.nodes || []) {
    if (docNodeByKnowledge.has(n.knowledge_id) && n.node_type === 'doc') docNodes.add(n.knowledge_id)
  }
  return { nodes: view?.nodes?.length || 0, edges, docNodes: [...docNodes] }
}

function hasRef(info, fromKid, toKid) {
  return info.edges.some((e) => e.type === 'references' && e.from === fromKid && e.to === toKid)
}

async function waitGraph(kbId, predicate, label, timeout = 90000) {
  let last = null
  return waitFor(async () => {
    last = await getGraph(kbId)
    if (!last) return null
    return predicate(last) ? last : null
  }, timeout, label).catch((e) => {
    console.error('last graph snapshot:', JSON.stringify(last && { nodes: last.nodes?.length, edges: last.edges?.length }))
    throw e
  })
}

async function waitProgress(pathName, taskId, timeout = 180000) {
  return waitFor(async () => {
    const res = await api('GET', `${pathName}/${encodeURIComponent(taskId)}`)
    const p = res.body?.data
    if (!p) return null
    if (p.status === 'completed') return p
    if (p.status === 'failed') throw new Error(`${pathName} failed: ${p.error || p.message}`)
    return null
  }, timeout, pathName + ' progress', 800)
}

async function deleteKB(id) {
  if (!id) return
  const res = await api('DELETE', '/api/v1/knowledge-bases/' + id)
  console.log(`[cleanup] delete KB ${id} status=${res.status}`)
  for (let i = 0; i < 20; i += 1) {
    const g = await api('GET', '/api/v1/knowledge-bases/' + id)
    if (g.status === 404) return
    await sleep(500)
  }
  console.log(`[cleanup] KB ${id} still visible after delete`)
}

async function main() {
  const login = await fetch(API + '/api/v1/auth/login', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: env.OWNER_EMAIL, password: env.OWNER_PASSWORD }),
  })
  token = (await login.json()).token
  if (!token) throw new Error('login failed')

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

  const stamp = String(Date.now()).slice(-6)
  const created = []
  try {
    const kbA = await createKB('图谱迁移验收A-' + stamp, sample, true)
    const kbB = await createKB('图谱迁移验收B-' + stamp, sample, true)
    created.push(kbA, kbB)

    const betaId = await createManual(kbA, 'BetaDoc', '# BetaDoc\n\nBeta body content.\n')
    await waitDocsSettled(kbA, [betaId])
    await waitGraph(kbA, (v) => graphInfo(v, new Set([betaId])).docNodes.includes(betaId), 'A beta node')
    const alphaId = await createManual(kbA, 'AlphaDoc', '# AlphaDoc\n\nSee [[BetaDoc]] for details.\n')
    const gammaId = await createManual(kbB, 'GammaDoc', '# GammaDoc\n\nPoints to [[BetaDoc]].\n')
    await waitDocsSettled(kbA, [alphaId])
    await waitDocsSettled(kbB, [gammaId])
    const idsA = new Set([alphaId, betaId])
    const idsB = new Set([gammaId])

    const graphA = await waitGraph(kbA, (v) => hasRef(graphInfo(v, idsA), alphaId, betaId), 'A references')
    check('a-references-before', hasRef(graphInfo(graphA, idsA), alphaId, betaId),
      `A nodes=${graphA.nodes?.length} edges=${graphA.edges?.length}`)

    // 1) Clone A -> clone graph has nodes and Alpha->Beta references.
    const copy = await api('POST', '/api/v1/knowledge-bases/copy', { source_id: kbA })
    if (copy.status !== 200 || !copy.body?.data?.task_id) throw new Error('copy KB failed: ' + JSON.stringify(copy.body).slice(0, 300))
    const cloneTask = copy.body.data.task_id
    const cloneTarget = copy.body.data.target_id
    created.push(cloneTarget)
    await waitProgress('/api/v1/knowledge-bases/copy/progress', cloneTask)
    const cloneDocs = await waitFor(async () => {
      const docs = await listDocs(cloneTarget)
      return docs.length >= 2 && docs.every((d) => d.parse_status === 'completed') ? docs : null
    }, 180000, 'clone docs settled')
    const cloneAlpha = cloneDocs.find((d) => d.title === 'AlphaDoc')?.id || ''
    const cloneBeta = cloneDocs.find((d) => d.title === 'BetaDoc')?.id || ''
    if (!cloneAlpha || !cloneBeta) throw new Error('clone docs missing AlphaDoc/BetaDoc')
    const cloneSet = new Set(cloneDocs.map((d) => d.id))
    const cloneGraph = await waitGraph(cloneTarget, (v) => hasRef(graphInfo(v, cloneSet), cloneAlpha, cloneBeta), 'clone references')
    check('clone-graph', cloneGraph.nodes?.length > 0 && hasRef(graphInfo(cloneGraph, cloneSet), cloneAlpha, cloneBeta),
      `nodes=${cloneGraph.nodes?.length} edges=${cloneGraph.edges?.length} alpha=${cloneAlpha} beta=${cloneBeta}`)

    // 2) Move BetaDoc A -> B (reuse_vectors).
    const move = await api('POST', '/api/v1/knowledge/move', {
      knowledge_ids: [betaId], source_kb_id: kbA, target_kb_id: kbB, mode: 'reuse_vectors',
    })
    if (move.status !== 200 || !move.body?.data?.task_id) throw new Error('move failed: ' + JSON.stringify(move.body).slice(0, 300))
    await waitProgress('/api/v1/knowledge/move/progress', move.body.data.task_id)

    const graphAAfter = await waitGraph(kbA, (v) => !graphInfo(v, idsA).docNodes.includes(betaId), 'A beta node removed')
    const infoA = graphInfo(graphAAfter, idsA)
    check('move-source-cleaned', !infoA.docNodes.includes(betaId) && !hasRef(infoA, alphaId, betaId),
      `A docNodes=${infoA.docNodes.join(',')} alpha->beta=${hasRef(infoA, alphaId, betaId)}`)

    const idsBAfter = new Set([gammaId, betaId])
    const graphBAfter = await waitGraph(kbB, (v) => hasRef(graphInfo(v, idsBAfter), gammaId, betaId) && graphInfo(v, idsBAfter).docNodes.includes(betaId), 'B sibling reference')
    const infoB = graphInfo(graphBAfter, idsBAfter)
    check('move-target-rebuilt', infoB.docNodes.includes(betaId) && hasRef(infoB, gammaId, betaId),
      `B docNodes=${infoB.docNodes.join(',')} gamma->beta=${hasRef(infoB, gammaId, betaId)}`)

    results.summary = {
      kbA, kbB, cloneTarget, cloneTask, cloneAlpha, cloneBeta,
      aBefore: { nodes: graphA.nodes?.length, edges: graphA.edges?.length },
      clone: { nodes: cloneGraph.nodes?.length, edges: cloneGraph.edges?.length },
      aAfter: { docNodes: infoA.docNodes, alphaBeta: hasRef(infoA, alphaId, betaId) },
      bAfter: { docNodes: infoB.docNodes, gammaBeta: hasRef(infoB, gammaId, betaId) },
    }
  } catch (e) {
    results.fatal = e && e.stack ? e.stack : String(e)
  } finally {
    for (const id of created.reverse()) await deleteKB(id)
    fs.writeFileSync(path.join(OUT, 'knowledge_graph_transfer_results.json'), JSON.stringify(results, null, 2))
    if (failures.length || results.fatal) {
      console.log('failures:', failures)
      if (results.fatal) console.log(results.fatal)
      process.exitCode = 1
    } else {
      console.log(`ALL PASS (${results.checks.length} checks)`)
    }
  }
}

main().catch((e) => { console.error(e); process.exit(1) })
