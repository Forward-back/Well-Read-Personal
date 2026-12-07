/**
 * API acceptance for the Agent web_fetch tool and the skill usage ledger.
 * Replaces the retired web_search acceptance (2026-12-07 direction change).
 * Creates a temporary workspace/session with a skill bound, runs one
 * real-model turn that must fetch a user-supplied URL, then checks:
 *   - the turn called web_fetch and the fetch succeeded;
 *   - the answer quotes the page title (Example Domain);
 *   - the skill usage endpoint counters increased by one;
 *   - the temporary workspace is deleted.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules node scripts/acceptance/browser/agent_web_fetch_usage_acceptance.js
 */
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const BASE = process.env.WELLREAD_API || 'http://localhost:6152'
const TIMEOUT_MS = Number(process.env.ACCEPT_TIMEOUT_MS || 240000)

function readEnv() {
  const env = {}
  const file = path.join(ROOT, 'deployments/.env')
  if (!fs.existsSync(file)) return env
  for (const line of fs.readFileSync(file, 'utf8').split(/\r?\n/)) {
    const m = line.match(/^([A-Z0-9_]+)=(.*)$/)
    if (m) env[m[1]] = m[2].replace(/^['"]|['"]$/g, '')
  }
  return env
}

const env = readEnv()
const failures = []
const check = (step, ok, detail = '') => {
  console.log(`[${step}] ${ok ? 'ok' : 'FAIL'} ${detail}`)
  if (!ok) failures.push(step)
}

async function main() {
  if (!env.OWNER_EMAIL || !env.OWNER_PASSWORD) throw new Error('OWNER_EMAIL/OWNER_PASSWORD missing')
  const login = await fetch(`${BASE}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ email: env.OWNER_EMAIL, password: env.OWNER_PASSWORD }),
  })
  const loginBody = await login.json()
  const token = loginBody.token
  if (!token) throw new Error(`login failed: ${login.status}`)
  const headers = { authorization: `Bearer ${token}`, 'content-type': 'application/json' }
  const api = async (method, p, body) => {
    const res = await fetch(`${BASE}/api/v1${p}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    const text = await res.text()
    let json = null
    try { json = JSON.parse(text) } catch { /* SSE or empty */ }
    return { status: res.status, json, text }
  }

  const kbs = await api('GET', '/knowledge-bases?page=1&page_size=50')
  const kb = (kbs.json?.data || [])[0]
  if (!kb) throw new Error('no knowledge base available')
  const models = await api('GET', '/models?page=1&page_size=100')
  const model = (models.json?.data || []).find((item) => item.type === 'KnowledgeQA')
  if (!model) throw new Error('no KnowledgeQA model available')
  const skills = await api('GET', '/skills/catalog')
  const skill = (skills.json?.data || []).find((item) => item.enabled !== false)
  if (!skill) throw new Error('no enabled skill for the usage assertion')
  check('bootstrap', true, `kb=${kb.name} model=${model.id} skill=${skill.name}`)

  const usageBefore = await api('GET', `/skills/catalog/${skill.id}/usage`)
  const callsBefore = usageBefore.json?.data?.calls_30_days ?? 0

  let workspaceID = ''
  let sessionID = ''
  try {
    const created = await api('POST', '/agent-workspace/workspaces', {
      title: '网页读取验收工作区', knowledge_base_ids: [kb.id],
    })
    workspaceID = created.json?.data?.id || ''
    if (!workspaceID) throw new Error(`create workspace failed: ${created.status} ${created.text}`)
    const session = await api('POST', `/agent-workspace/workspaces/${workspaceID}/sessions`, {
      title: '网页读取验收会话',
      model_id: model.id,
      skill_id: skill.id,
    })
    sessionID = session.json?.data?.id || ''
    if (!sessionID) throw new Error(`create session failed: ${session.status} ${session.text}`)

    const query = '必须调用 web_fetch 读取 https://example.com 这个网页，然后原样给出它的主标题（H1）文字，不要凭记忆回答。'
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), TIMEOUT_MS)
    const res = await fetch(`${BASE}/api/v1/agent-workspace/sessions/${sessionID}/messages`, {
      method: 'POST',
      headers: { authorization: `Bearer ${token}`, 'content-type': 'application/json' },
      body: JSON.stringify({ query }),
      signal: controller.signal,
    })
    if (!res.ok || !res.body) throw new Error(`turn failed: ${res.status} ${await res.text()}`)

    const reader = res.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    let sawCall = false
    let sawResult = false
    let completed = false
    const consume = (block) => {
      for (const line of block.split(/\r?\n/)) {
        if (!line.startsWith('data:')) continue
        const raw = line.slice(5).trim()
        if (!raw || raw === '[DONE]') continue
        let event
        try { event = JSON.parse(raw) } catch { continue }
        const type = event.type || event.response_type
        const data = event.data || event
        if (type === 'tool_call' && data.tool_name === 'web_fetch') sawCall = true
        if (type === 'tool_result' && data.tool_name === 'web_fetch') sawResult = data.success !== false
        if (type === 'complete') completed = true
      }
    }
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      let index
      while ((index = buffer.indexOf('\n\n')) >= 0) {
        consume(buffer.slice(0, index))
        buffer = buffer.slice(index + 2)
      }
    }
    clearTimeout(timer)
    consume(buffer)

    check('turn-completed', completed, `tool_call=${sawCall} tool_result=${sawResult}`)
    check('web-fetch-called', sawCall && sawResult)

    const messages = await api('GET', `/agent-workspace/sessions/${sessionID}/messages?page=1&page_size=100`)
    const rows = messages.json?.data?.messages || []
    const answer = [...rows].reverse().find((item) => item.role === 'assistant')?.content || ''
    check('answer-quotes-title', /example domain/i.test(answer), `${answer.length} chars`)

    const usageAfter = await api('GET', `/skills/catalog/${skill.id}/usage`)
    const callsAfter = usageAfter.json?.data?.calls_30_days ?? 0
    check('skill-usage-incremented', callsAfter === callsBefore + 1, `${callsBefore} -> ${callsAfter}`)
  } finally {
    if (workspaceID) {
      const deleted = await api('DELETE', `/agent-workspace/workspaces/${workspaceID}`)
      check('cleanup', deleted.status === 200 || deleted.status === 204, `status=${deleted.status}`)
    }
  }

  if (failures.length) {
    console.error(`FAILED: ${failures.join(', ')}`)
    process.exit(1)
  }
  console.log('ALL PASS')
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
