#!/usr/bin/env node
// 文档治理静态门禁：相对链接可达性 + 文档状态字段合法性。
// 用法：node scripts/check-doc-links.mjs   只读检查，发现违规退出码 1。
import fs from 'node:fs'
import path from 'node:path'

const root = path.resolve(import.meta.dirname, '..')
const SCAN_DIRS = ['docs', 'app', 'frontend', 'rag', 'mcp', 'deployments', 'scripts']
const SCAN_ROOT_FILES = ['CLAUDE.md', 'README.md', 'AGENTS.md']
const ALLOWED_STATUS = ['当前', '优化中', '重构中', '规划', '历史']
const DOC_RULE = /^docs\/0[1-3]-/
// 依赖目录、构建产物与第三方内容不属于本仓文档治理范围。
const SKIP_DIRS = new Set(['node_modules', '.git', 'dist', '__pycache__', '.venv', 'venv', 'site-packages', '.pytest_cache', 'vendor'])
// 历史归档保留原貌，不校验状态措辞。
const ARCHIVE_PREFIX = 'docs/04-历史归档/'
const LINK = /(\[[^\]]*\]\()([^)\s]+)(\))/g

function walkMarkdown(dir, out) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (SKIP_DIRS.has(entry.name)) continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) walkMarkdown(full, out)
    else if (entry.isFile() && entry.name.toLowerCase().endsWith('.md')) out.push(full)
  }
  return out
}

const files = []
for (const d of SCAN_DIRS) {
  const abs = path.join(root, d)
  if (fs.existsSync(abs)) walkMarkdown(abs, files)
}
for (const f of SCAN_ROOT_FILES) {
  const abs = path.join(root, f)
  if (fs.existsSync(abs)) files.push(abs)
}

const brokenLinks = []
const badStatus = []
const missingStatus = []
// 入口规范文档体积警告（不阻断）：oil-govern 口径 >10 KB 必拆，4–8 KB 为健康区间。
const ENTRY_BUDGET = { 'CLAUDE.md': 10240, 'AGENTS.md': 8192, 'README.md': 12288 }
const sizeWarn = []
for (const [name, budget] of Object.entries(ENTRY_BUDGET)) {
  const abs = path.join(root, name)
  if (!fs.existsSync(abs)) continue
  const bytes = fs.statSync(abs).size
  if (bytes > budget) sizeWarn.push({ rel: name, bytes, budget, over: bytes - budget })
}

for (const abs of files) {
  const rel = path.relative(root, abs).replace(/\\/g, '/')
  const lines = fs.readFileSync(abs, 'utf8').split(/\r?\n/)
  let inFence = false
  let statusSeen = false
  lines.forEach((line, index) => {
    if (/^\s*(```|~~~)/.test(line)) {
      inFence = !inFence
      return
    }
    if (inFence) return
    if (index < 15 && !statusSeen) {
      const m = line.match(/状态\s*[:：]\s*([^\s>｜|（(，,。；;：:【】\]]+)/)
      if (m) {
        statusSeen = true
        if (!rel.startsWith(ARCHIVE_PREFIX) && !ALLOWED_STATUS.includes(m[1])) {
          badStatus.push({ rel, line: index + 1, value: m[1] })
        }
      }
    }
    LINK.lastIndex = 0
    let match
    while ((match = LINK.exec(line))) {
      const target = match[2]
      if (/^[a-z][a-z0-9+.-]*:\/\//i.test(target) || /^(mailto|data):/i.test(target) || target.startsWith('#')) continue
      const clean = decodeURI(target.split('#')[0].split('?')[0]).trim()
      if (!clean) continue
      if (!fs.existsSync(path.resolve(path.dirname(abs), clean))) {
        brokenLinks.push({ rel, line: index + 1, target: clean })
      }
    }
  })
  if (!statusSeen && DOC_RULE.test(rel) && !rel.startsWith(ARCHIVE_PREFIX) && lines.length > 4) {
    if (!/状态\s*[:：]/.test(lines.slice(0, 15).join('\n'))) missingStatus.push(rel)
  }
}

console.log(JSON.stringify({ scannedFiles: files.length, brokenLinks, badStatus, missingStatus, sizeWarn }, null, 2))
for (const w of sizeWarn) {
  console.error(`警告：${w.rel} 体积 ${w.bytes} 字节，超出 ${w.budget} 预算 ${w.over} 字节（入口规范文档应精简，规则转脚本或下沉到 02 文档）。`)
}
process.exit(brokenLinks.length || badStatus.length || missingStatus.length ? 1 : 0)
