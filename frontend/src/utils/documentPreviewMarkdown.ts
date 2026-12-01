import hljs from 'highlight.js'
import { Marked, Renderer, type Token } from 'marked'
import markedKatex from 'marked-katex-extension'

import { domPurifyAllowedUriRegexp } from './markdownDomPurify.ts'
import { escapeHTML, safeMarkdownToHTML, sanitizeDocumentPreviewHTML } from './security.ts'

const PREVIEW_IMAGE_ATTRIBUTES = 'loading="lazy" decoding="async" fetchpriority="low"'
const HIGHLIGHT_AUTO_MAX_CHARS = 32_768

export function isSafePreviewImageHref(href: unknown): href is string {
  if (typeof href !== 'string') return false
  const trimmed = href.trim()
  if (!trimmed || trimmed.startsWith('#')) return false
  return domPurifyAllowedUriRegexp.test(trimmed)
}

function highlightPreviewCode(source: string, lang?: string): string {
  if (lang && hljs.getLanguage(lang)) {
    try {
      return hljs.highlight(source, { language: lang }).value
    } catch {
      // Fall through to auto-detect or plain text.
    }
  }
  if (source.length > HIGHLIGHT_AUTO_MAX_CHARS) {
    return escapeHTML(source)
  }
  return hljs.highlightAuto(source).value
}

function createPreviewMarkdownRenderer(): Renderer {
  const renderer = new Renderer()
  renderer.image = ({ href, title, text }) => {
    if (!isSafePreviewImageHref(href)) return ''
    const safeHref = href.trim().replace(/"/g, '&quot;')
    const safeTitle = title ? ` title="${escapeHTML(title)}"` : ''
    return `<img src="${safeHref}" alt="${escapeHTML(text || '')}"${safeTitle} class="markdown-image" ${PREVIEW_IMAGE_ATTRIBUTES}>`
  }
  renderer.code = ({ text, lang }) => {
    const source = typeof text === 'string' ? text : ''
    // Mermaid is rendered client-side after the HTML is injected; the
    // data-mermaid marker is what renderMermaidInContainer scans for.
    if ((lang || '').trim().toLowerCase() === 'mermaid') {
      return `<pre class="md-mermaid" data-mermaid="false"><code class="language-mermaid">${escapeHTML(source)}</code></pre>`
    }
    const language = (lang || '').replace(/[^a-zA-Z0-9#+._-]/g, '')
    const languageClass = language ? ` language-${language}` : ''
    return `<pre><code class="hljs${languageClass}">${highlightPreviewCode(source, lang)}</code></pre>`
  }
  // Obsidian-style task checkboxes as spans: keeps the sanitizer allowlist
  // unchanged (input/checked are not allowed) while allowing full CSS control.
  renderer.checkbox = ({ checked }) =>
    `<span class="md-task${checked ? ' is-checked' : ''}"></span>`
  return renderer
}

/** Obsidian wraps tables in a scroll container; mirror that in the reading view. */
function wrapPreviewTables(html: string): string {
  return html
    .replace(/<table(\s|>)/g, '<div class="md-table-wrapper"><table$1')
    .replace(/<\/table>/g, '</table></div>')
}

/**
 * `==text==` highlight is an Obsidian/Typora extension outside GFM; marked
 * renders it as plain text. This inline extension turns it into <mark>.
 */
const highlightExtension = {
  name: 'highlight',
  level: 'inline' as const,
  start(src: string) {
    return src.indexOf('==')
  },
  tokenizer(this: any, src: string) {
    const match = /^==(?=\S)([\s\S]*?\S)==/.exec(src)
    if (!match) return undefined
    const tokens: Token[] = []
    this.lexer.inlineTokens(match[1], tokens)
    return { type: 'highlight', raw: match[0], text: match[1], tokens }
  },
  renderer(this: any, token: { tokens?: Token[] }) {
    return `<mark>${this.parser.parseInline(token.tokens ?? [])}</mark>`
  },
  childTokens: ['tokens'],
}

const CALLOUT_META: Record<string, { icon: string; title: string }> = {
  note: { icon: 'ⓘ', title: '注意' },
  info: { icon: 'ℹ', title: '信息' },
  tip: { icon: '✦', title: '提示' },
  success: { icon: '✓', title: '成功' },
  question: { icon: '?', title: '问题' },
  warning: { icon: '⚠', title: '警告' },
  danger: { icon: '✕', title: '危险' },
  example: { icon: '▸', title: '示例' },
  quote: { icon: '❝', title: '引用' },
}

/**
 * Obsidian callouts: `> [!note] 标题` + quoted body. Collapsible forms use
 * `[!note]-` (closed) and `[!note]+` (open).
 */
const calloutExtension = {
  name: 'callout',
  level: 'block' as const,
  start(src: string) {
    const match = /^>\s*\[!/m.exec(src)
    return match ? match.index : undefined
  },
  tokenizer(this: any, src: string) {
    const head = /^>\s*\[!(\w+)\]([+-]?)[ \t]*(.*)(?:\n|$)/.exec(src)
    if (!head) return undefined
    const type = head[1].toLowerCase()
    if (!CALLOUT_META[type]) return undefined
    let consumed = head[0]
    let rest = src.slice(consumed.length)
    const bodyLines: string[] = []
    while (/^>/.test(rest)) {
      const line = /^>[ \t]?(.*)(?:\n|$)/.exec(rest)
      if (!line) break
      bodyLines.push(line[1])
      consumed += line[0]
      rest = rest.slice(line[0].length)
    }
    const tokens: Token[] = []
    this.lexer.blockTokens(bodyLines.join('\n'), tokens)
    return {
      type: 'callout',
      raw: consumed,
      calloutType: type,
      title: head[3].trim(),
      fold: head[2],
      tokens,
    }
  },
  renderer(
    this: any,
    token: { calloutType: string; title: string; fold: string; tokens: Token[] },
  ) {
    const meta = CALLOUT_META[token.calloutType]
    const title = `${meta.icon} ${token.title || meta.title}`
    const body = this.parser.parse(token.tokens)
    if (token.fold) {
      return `<details class="md-callout md-callout--${token.calloutType}"${token.fold === '+' ? ' open' : ''}><summary class="md-callout__title">${title}</summary><div class="md-callout__body">${body}</div></details>`
    }
    return `<div class="md-callout md-callout--${token.calloutType}"><div class="md-callout__title">${title}</div><div class="md-callout__body">${body}</div></div>`
  },
  childTokens: ['tokens'],
}

const EMBED_IMAGE_RE = /\.(png|jpe?g|gif|webp|svg|bmp)$/i

/**
 * `[[wiki]]` links and `![[embed]]` embeds. Image embeds resolve to images;
 * other targets render as chips (cross-document jump is not wired yet).
 */
const wikiExtension = {
  name: 'wiki',
  level: 'inline' as const,
  start(src: string) {
    const embedIndex = src.indexOf('![[')
    const linkIndex = src.indexOf('[[')
    const candidates = [embedIndex, linkIndex].filter((index) => index >= 0)
    return candidates.length ? Math.min(...candidates) : undefined
  },
  tokenizer(src: string) {
    const embed = /^!\[\[([^[\]\n]+)\]\]/.exec(src)
    if (embed) {
      return { type: 'wiki', raw: embed[0], target: embed[1].trim(), embed: true }
    }
    const link = /^\[\[([^[\]\n]+)\]\]/.exec(src)
    if (link) {
      return { type: 'wiki', raw: link[0], target: link[1].trim(), embed: false }
    }
    return undefined
  },
  renderer(token: { target: string; embed: boolean }) {
    if (token.embed && EMBED_IMAGE_RE.test(token.target) && isSafePreviewImageHref(token.target)) {
      const src = token.target.replace(/"/g, '&quot;')
      return `<img src="${src}" alt="${escapeHTML(token.target)}" class="markdown-image md-embed-image" ${PREVIEW_IMAGE_ATTRIBUTES}>`
    }
    const label = `${token.embed ? '!' : ''}[[${escapeHTML(token.target)}]]`
    return `<span class="md-wiki${token.embed ? ' is-embed' : ''}" title="${escapeHTML(token.target)}">${label}</span>`
  },
}

const previewMarked = new Marked({
  breaks: true,
  gfm: true,
  renderer: createPreviewMarkdownRenderer(),
})
previewMarked.use(markedKatex({ throwOnError: false, nonStandard: true }))
previewMarked.use({ hooks: { postprocess: wrapPreviewTables } })
previewMarked.use({ extensions: [highlightExtension, calloutExtension, wikiExtension] })

function preprocessMathDelimiters(rawText: string): string {
  if (!rawText || typeof rawText !== 'string') return ''
  return rawText
    .replace(/\\\[([\s\S]*?)\\\]/g, '$$$$$1$$$$')
    .replace(/\\\(([\s\S]*?)\\\)/g, '$$$1$$')
}

export function renderDocumentPreviewMarkdown(
  markdown: string,
  sanitize: (html: string) => string = sanitizeDocumentPreviewHTML,
): string {
  const mathSafe = preprocessMathDelimiters(markdown)
  return sanitize(previewMarked.parse(safeMarkdownToHTML(mathSafe)) as string)
}
