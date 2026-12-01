/**
 * Cleans up the temporary data created by the MarkdownEditor real-page
 * acceptance scripts: draft, workspace (cascades sessions), document and KB.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/markdown_editor_it_cleanup.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const ROOT = path.resolve(__dirname, '../../..')
const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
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

async function main() {
  if (!fs.existsSync(IDS_FILE)) {
    console.log('no ids file, nothing to clean')
    return
  }
  const ids = JSON.parse(fs.readFileSync(IDS_FILE, 'utf8'))
  const env = readEnv()
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: ['--no-sandbox'],
    defaultViewport: { width: 1280, height: 900 },
  })
  const page = await browser.newPage()
  await page.goto(BASE + '/', { waitUntil: 'networkidle2' })
  await page.waitForSelector('input[type=password]', { timeout: 20000 })
  const email = await page.$('input[type=text]')
  await email.click({ clickCount: 3 })
  await email.type(env.OWNER_EMAIL)
  const pwd = await page.$('input[type=password]')
  await pwd.click({ clickCount: 3 })
  await pwd.type(env.OWNER_PASSWORD)
  await Promise.all([
    page.waitForFunction(() => location.pathname === '/', { timeout: 20000 }),
    page.evaluate(() => [...document.querySelectorAll('button')].find((b) => b.innerText.trim() === '登录').click()),
  ])

  const results = await page.evaluate(async (ids) => {
    const token = localStorage.getItem('gaze_token')
    const api = async (method, url, body) => {
      const res = await fetch(url, {
        method,
        headers: { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' },
        body: body ? JSON.stringify(body) : undefined,
      })
      return { status: res.status, body: await res.json().catch(() => null) }
    }
    const out = {}
    if (ids.knowledgeId) {
      out.draft = await api('DELETE', '/api/v1/knowledge/' + ids.knowledgeId + '/draft')
      if (ids.kbId) {
        out.knowledge = await api('POST', '/api/v1/knowledge/batch-delete', { kb_id: ids.kbId, ids: [ids.knowledgeId] })
      }
    }
    if (ids.workspaceId) {
      out.workspace = await api('DELETE', '/api/v1/agent-workspace/workspaces/' + ids.workspaceId)
    }
    if (ids.kbId) {
      out.kb = await api('DELETE', '/api/v1/knowledge-bases/' + ids.kbId)
      const check = await api('GET', '/api/v1/knowledge-bases?page=1&page_size=50')
      const left = (check.body?.data || []).find((kb) => kb.id === ids.kbId)
      out.kbStillListed = Boolean(left)
    }
    return out
  }, ids)
  console.log(JSON.stringify({ draft: results.draft?.status, knowledge: results.knowledge?.status, workspace: results.workspace?.status, kb: results.kb?.status, kbStillListed: results.kbStillListed }))
  if (!results.kbStillListed) fs.unlinkSync(IDS_FILE)
  await browser.close()
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
