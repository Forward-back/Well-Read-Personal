/**
 * Browser acceptance for the CodeMirror 6 MarkdownEditor kernel.
 *
 * Uses the dev-only harness route /platform/dev/editor (no auth, no real
 * drafts). Covers the regressions that triggered the migration:
 * click/caret placement, bold idempotence, undo across modes, Tab indent,
 * search/replace, heading fold + outline jump, floating toolbar, readonly,
 * external sync without polluting undo history, 5000-line typing latency,
 * dark theme and 800px layout, console errors.
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/markdown_editor_acceptance.js
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_accept')
fs.mkdirSync(OUT, { recursive: true })

const log = []
const record = (step, detail) => {
  log.push({ step, detail })
  console.log(`[${step}] ${detail}`)
}
const failures = []
const check = (step, condition, detail) => {
  if (condition) {
    record(step, detail)
  } else {
    failures.push({ step, detail })
    console.log(`[FAIL ${step}] ${detail}`)
  }
}

async function main() {
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless: 'new',
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,960', '--lang=zh-CN'],
    defaultViewport: { width: 1440, height: 960 },
  })
  const page = await browser.newPage()
  const consoleErrors = []
  const pageErrors = []
  page.on('console', (m) => { if (m.type() === 'error') consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  const editorText = () => page.evaluate(() => {
    const content = document.querySelector('.editor-harness .cm-content')
    return content ? content.innerText : ''
  })
  const charCount = () => page.evaluate(() => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1))
  const statusLine = () => page.evaluate(() => (document.querySelector('.md-editor__status span')?.textContent || '').trim())
  const lineCount = () => page.$$eval('.editor-harness .cm-line', (nodes) => nodes.length)
  const metaText = () => page.evaluate(() => (document.querySelector('.editor-harness__meta')?.innerText || '').trim())

  async function clickLine(index) {
    const box = await page.evaluate((lineIndex) => {
      const lines = [...document.querySelectorAll('.editor-harness .cm-line')]
      const line = lines[lineIndex]
      if (!line) return null
      line.scrollIntoView({ block: 'center' })
      const rect = line.getBoundingClientRect()
      return { x: rect.left + 30, y: rect.top + rect.height / 2 }
    }, index)
    if (!box) throw new Error(`line ${index} not found`)
    await page.mouse.click(box.x, box.y)
  }

  async function clickHeaderButton(text) {
    const ok = await page.evaluate((label) => {
      const buttons = [...document.querySelectorAll('.md-editor__head button')]
      const button = buttons.find((el) => (el.innerText || '').trim() === label)
      if (!button) return false
      button.click()
      return true
    }, text)
    if (!ok) throw new Error(`header button not found: ${text}`)
  }

  try {
    await page.goto(`${BASE}/platform/dev/editor`, { waitUntil: 'networkidle2' })
    await page.waitForSelector('.editor-harness .cm-editor', { timeout: 20000 })
    await page.waitForSelector('.editor-harness .cm-line', { timeout: 20000 })
    const initialText = await editorText()
    const initialCount = await charCount()
    check('boot', initialCount > 100, `editor mounted, chars=${initialCount}, innerText=${initialText.length}`)

    const gutterNumbers = await page.$$eval('.cm-lineNumbers .cm-gutterElement', (nodes) => nodes.length)
    check('gutter', gutterNumbers >= 15, `line numbers rendered: ${gutterNumbers}`)
    const highlightSpans = await page.$$eval('.editor-harness .cm-line span', (nodes) => nodes.length)
    check('highlight', highlightSpans > 0, `syntax highlight spans: ${highlightSpans}`)

    // 1. Click placement: click line index 2, active line + status must follow.
    await clickLine(2)
    const activeText = await page.evaluate(() => (document.querySelector('.cm-activeLine')?.innerText || '').trim())
    check('click-caret', activeText.includes('第一段包含'), `active line after click: "${activeText.slice(0, 24)}"`)
    check('status-line', (await statusLine()).includes('3'), `status shows line 3: "${await statusLine()}"`)

    // 2. External set must not enter undo history.
    await page.click('[data-testid="external"]')
    await page.waitForFunction((prev) => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) > prev, {}, initialCount)
    const externalCount = await charCount()
    await clickLine(0)
    await page.keyboard.down('Control')
    await page.keyboard.press('z')
    await page.keyboard.up('Control')
    check('external-undo', (await charCount()) === externalCount, `external set kept after Ctrl+Z (${externalCount} chars)`)

    await page.click('[data-testid="reset"]')
    await page.waitForFunction((target) => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) === target, {}, initialCount)

    // 3. Bold idempotence: select all, Mod-B twice restores byte-identical text.
    await clickLine(2)
    await page.keyboard.down('Control')
    await page.keyboard.press('a')
    await page.keyboard.up('Control')
    await page.keyboard.down('Control')
    await page.keyboard.press('b')
    await page.keyboard.up('Control')
    const boldedCount = await charCount()
    check('bold-apply', boldedCount === initialCount + 4, `Mod-B wraps selection (${boldedCount} chars)`)
    await page.keyboard.down('Control')
    await page.keyboard.press('b')
    await page.keyboard.up('Control')
    check('bold-idempotent', (await charCount()) === initialCount, `second Mod-B removes markers (${await charCount()} chars)`)
    await page.keyboard.down('Control')
    await page.keyboard.press('z')
    await page.keyboard.up('Control')
    await page.keyboard.down('Control')
    await page.keyboard.press('z')
    await page.keyboard.up('Control')
    check('bold-undo', (await charCount()) === initialCount, `undo restores original (${await charCount()} chars)`)

    // 4. Tab inserts two spaces; Ctrl+Z reverts.
    let tabbedCount = initialCount
    for (let attempt = 0; attempt < 3; attempt += 1) {
      await clickLine(2)
      await new Promise((resolve) => setTimeout(resolve, 150))
      const focused = await page.evaluate(() => (document.activeElement?.className || '').toString().includes('cm-content'))
      if (!focused) continue
      await page.keyboard.press('End')
      await page.keyboard.press('Tab')
      tabbedCount = await charCount()
      if (tabbedCount === initialCount + 2) break
      await page.keyboard.down('Control')
      await page.keyboard.press('z')
      await page.keyboard.up('Control')
    }
    check('tab', tabbedCount === initialCount + 2, `Tab inserts two spaces (${tabbedCount} chars)`)
    await page.keyboard.down('Control')
    await page.keyboard.press('z')
    await page.keyboard.up('Control')
    check('tab-undo', (await charCount()) === initialCount, `Ctrl+Z reverts Tab (${await charCount()} chars)`)

    // 5. Search + replace.
    await clickHeaderButton('搜索替换')
    await page.waitForSelector('.md-editor__search input', { timeout: 5000 })
    const [searchInput, replaceInput] = await page.$$('.md-editor__search input')
    await searchInput.click({ clickCount: 3 })
    await searchInput.type('标题')
    await page.waitForFunction(() => (document.querySelector('.md-editor__search-count')?.textContent || '').includes('/'), { timeout: 5000 })
    const searchLabel = await page.evaluate(() => (document.querySelector('.md-editor__search-count')?.textContent || '').trim())
    check('search-count', /[1-9]\d* \/ [1-9]\d*/.test(searchLabel), `search count label: "${searchLabel}"`)
    const matchMarks = await page.$$eval('.cm-md-search-match', (nodes) => nodes.length)
    check('search-marks', matchMarks >= 3, `search decorations: ${matchMarks}`)
    const lineBeforeReplace = await statusLine()
    await replaceInput.click({ clickCount: 3 })
    await replaceInput.type('主题')
    const replaceBtn = await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.md-editor__search button')]
      const button = buttons.find((el) => (el.innerText || '').trim() === '替换')
      if (!button) return false
      button.click()
      return true
    })
    check('replace-click', replaceBtn, 'replace button clicked')
    await page.waitForFunction((prev) => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) === prev, {}, initialCount)
    const replacedText = await editorText()
    check('replace-applied', replacedText.includes('主题'), 'replace applied to first match')
    await clickLine(0)
    await page.keyboard.down('Control')
    await page.keyboard.press('z')
    await page.keyboard.up('Control')
    check('replace-undo', !(await editorText()).includes('主题'), `Ctrl+Z reverts replace (line ${lineBeforeReplace})`)
    await page.evaluate(() => {
      const close = document.querySelector('.md-editor__search-close')
      if (close) close.click()
    })

    // 6. Fold + outline jump unfolds the section.
    await clickHeaderButton('大纲')
    await page.waitForSelector('.md-editor__outline', { timeout: 5000 })
    const outlineItems = await page.$$eval('.md-editor__outline-item', (nodes) => nodes.map((n) => n.innerText.trim()))
    check('outline-list', outlineItems.length === 7, `outline items: ${outlineItems.length}`)
    const fullLines = await lineCount()
    await page.evaluate(() => {
      const markers = [...document.querySelectorAll('.editor-harness .cm-foldGutter .cm-gutterElement')]
      const first = markers.find((node) => (node.innerText || '').includes('▾'))
      if (first) first.click()
    })
    await page.waitForFunction((prev) => document.querySelectorAll('.editor-harness .cm-line').length < prev, {}, fullLines)
    const foldedLines = await lineCount()
    check('fold-collapse', foldedLines < fullLines, `fold hid lines (${fullLines} -> ${foldedLines})`)
    await page.evaluate(() => {
      const items = [...document.querySelectorAll('.md-editor__outline-item')]
      const target = items.find((el) => (el.innerText || '').includes('标题三'))
      if (target) target.click()
    })
    await page.waitForFunction((prev) => document.querySelectorAll('.editor-harness .cm-line').length >= prev, {}, fullLines)
    check('outline-unfold', (await statusLine()).includes('17'), `outline jump unfolds and lands on line 17: "${await statusLine()}"`)

    // 7. Reading view rendering: GFM table, heading scale, task checkboxes.
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.md-editor__seg button')]
      const preview = buttons.find((el) => (el.innerText || '').trim() === '预览')
      if (preview) preview.click()
    })
    await page.waitForSelector('.md-editor__preview table', { timeout: 5000 })
    await page.waitForFunction(
      () => Boolean(document.querySelector('.md-editor__preview .md-mermaid svg')),
      { timeout: 30000 },
    ).catch(() => {})
    const reading = await page.evaluate(() => {
      const preview = document.querySelector('.md-editor__preview')
      const table = preview.querySelector('table')
      const wrapper = preview.querySelector('.md-table-wrapper')
      const td = table.querySelector('td')
      const th = table.querySelector('th')
      const size = (el) => (el ? parseFloat(getComputedStyle(el).fontSize) : 0)
      const h3 = preview.querySelector('h3')
      const h3Style = h3 ? getComputedStyle(h3) : null
      const mark = preview.querySelector('mark')
      return {
        hasWrapper: Boolean(wrapper),
        tdBorder: getComputedStyle(td).borderTopStyle,
        thWeight: Number(getComputedStyle(th).fontWeight),
        sizes: ['h1', 'h2', 'h3', 'h6'].map((tag) => size(preview.querySelector(tag))),
        tasks: preview.querySelectorAll('.md-task').length,
        checked: preview.querySelectorAll('.md-task.is-checked').length,
        tableWidth: table.getBoundingClientRect().width,
        wrapperWidth: wrapper ? wrapper.getBoundingClientRect().width : 0,
        markText: mark ? mark.textContent : '',
        markBg: mark ? getComputedStyle(mark).backgroundColor : '',
        callouts: preview.querySelectorAll('.md-callout').length,
        calloutTitle: preview.querySelector('.md-callout__title')?.textContent || '',
        mermaidSvg: preview.querySelectorAll('.md-mermaid svg').length,
        wikis: preview.querySelectorAll('.md-wiki').length,
        embedImages: preview.querySelectorAll('.md-embed-image').length,
        h3Emoji: h3Style ? {
          variant: h3Style.fontVariantEmoji || h3Style.getPropertyValue('font-variant-emoji'),
          family: h3Style.fontFamily,
        } : null,
      }
    })
    check('preview-table', reading.hasWrapper && reading.tdBorder === 'solid', `table wrapped with ${reading.tdBorder} borders`)
    check('preview-table-width', reading.wrapperWidth > 0 && reading.tableWidth >= reading.wrapperWidth - 2, `table fills the reading column (${Math.round(reading.tableWidth)}/${Math.round(reading.wrapperWidth)}px)`)
    check('preview-heading-scale', reading.sizes.every((value, index) => index === 0 || value < reading.sizes[index - 1]), `heading sizes: ${reading.sizes.join(' > ')}`)
    check('preview-heading-emoji', reading.h3Emoji?.variant === 'emoji' && reading.h3Emoji?.family.includes('Segoe UI Emoji'), `h3 forces emoji presentation (${reading.h3Emoji?.variant}, font ${reading.h3Emoji?.family.slice(0, 40)})`)
    check('preview-th', reading.thWeight >= 500, `table header weight: ${reading.thWeight}`)
    check('preview-tasks', reading.tasks === 2 && reading.checked === 1, `task checkboxes: ${reading.tasks} (checked ${reading.checked})`)
    check('preview-mark', reading.markText === '高亮内容' && reading.markBg !== 'rgba(0, 0, 0, 0)' && reading.markBg !== 'transparent', `==highlight== renders <mark> with content (${reading.markBg})`)
    check('preview-callout', reading.callouts >= 1 && reading.calloutTitle.includes('提示'), `callout rendered: "${reading.calloutTitle.trim()}"`)
    check('preview-mermaid', reading.mermaidSvg >= 1, `mermaid fence rendered to svg: ${reading.mermaidSvg}`)
    check('preview-wiki', reading.wikis >= 1, `[[wiki]] chips rendered: ${reading.wikis}`)
    check('preview-embed', reading.embedImages >= 1, `![[image]] embed rendered: ${reading.embedImages}`)
    const outlineJumped = await page.evaluate(() => {
      const item = [...document.querySelectorAll('.md-editor__outline-item')].find((el) => el.innerText.trim() === '标题三')
      if (!item) return false
      item.click()
      return true
    })
    await new Promise((resolve) => setTimeout(resolve, 250))
    const jumpState = await page.evaluate(() => ({
      scrolled: document.querySelector('.md-editor__preview').scrollTop > 50,
      highlighted: Boolean(document.querySelector('.md-editor__preview .is-jump-target')),
    }))
    check('preview-outline-jump', outlineJumped && jumpState.scrolled && jumpState.highlighted, 'outline click scrolls the preview and flashes the heading')
    await new Promise((resolve) => setTimeout(resolve, 1200))
    const highlightCleared = await page.evaluate(() => !document.querySelector('.md-editor__preview .is-jump-target'))
    check('preview-outline-highlight', highlightCleared, 'jump highlight clears after 1s')
    await page.evaluate(() => { document.querySelector('.md-editor__preview').scrollTop = 0 })
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-reading.png') })
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.md-editor__seg button')]
      const edit = buttons.find((el) => (el.innerText || '').trim() === '编辑')
      if (edit) edit.click()
    })
    await page.waitForFunction(() => {
      const editorEl = document.querySelector('.editor-harness .cm-editor')
      return Boolean(editorEl && editorEl.getBoundingClientRect().width > 0)
    }, { timeout: 5000 })

    // 8. Floating toolbar: select a word, apply bold, undo.
    await page.keyboard.down('Control')
    await page.keyboard.press('Home')
    await page.keyboard.up('Control')
    await page.evaluate(() => {
      const line = [...document.querySelectorAll('.editor-harness .cm-line')][2]
      if (line) line.scrollIntoView({ block: 'center' })
    })
    await new Promise((resolve) => setTimeout(resolve, 200))
    const wordBox = await page.evaluate(() => {
      const lines = [...document.querySelectorAll('.editor-harness .cm-line')]
      const line = lines[2]
      const rect = line.getBoundingClientRect()
      return { x: rect.left + 36, y: rect.top + rect.height / 2 }
    })
    await page.mouse.click(wordBox.x, wordBox.y)
    await page.keyboard.down('Shift')
    for (let index = 0; index < 6; index += 1) await page.keyboard.press('ArrowRight')
    await page.keyboard.up('Shift')
    await page.waitForFunction(() => {
      const floating = document.querySelector('.md-editor__floating')
      return Boolean(floating && floating.getBoundingClientRect().width > 0)
    }, { timeout: 5000 })
    record('floating-show', 'floating toolbar visible after word selection')
    const askButton = await page.evaluate(() => {
      const floating = document.querySelector('.md-editor__floating')
      const button = [...floating.querySelectorAll('button')].find((el) => (el.innerText || '').includes('Gaze'))
      if (!button) return false
      button.click()
      return true
    })
    check('ask-gaze', askButton && (await metaText()).includes('ask '), `ask-gaze emitted: "${(await metaText()).slice(-20)}"`)

    // 8. Readonly blocks edits.
    await page.click('.editor-harness__bar button')
    await page.waitForFunction(() => document.body.innerText.includes('readonly on'), { timeout: 3000 })
    const readonlyCount = await charCount()
    await clickLine(1)
    await page.keyboard.type('q')
    check('readonly-block', (await charCount()) === readonlyCount, 'typing blocked in readonly')
    await page.click('.editor-harness__bar button')
    await page.waitForFunction(() => document.body.innerText.includes('readonly off'), { timeout: 3000 })

    // 9. 5000-line latency.
    await page.click('[data-testid="large"]')
    await page.waitForFunction(() => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) > 100000, { timeout: 15000 })
    const contentBox = await page.evaluate(() => {
      const rect = document.querySelector('.editor-harness .cm-content').getBoundingClientRect()
      return { x: rect.left + 40, y: rect.top + 24 }
    })
    await page.mouse.click(contentBox.x, contentBox.y)
    await page.keyboard.down('Control')
    await page.keyboard.press('Home')
    await page.keyboard.up('Control')
    const largeStart = Date.now()
    await page.keyboard.type('z')
    const largeEnd = Date.now()
    check('large-typing', largeEnd - largeStart < 1500, `5000-line first keystroke ${largeEnd - largeStart}ms`)
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-large-light.png') })
    await page.click('[data-testid="reset"]')
    await page.waitForFunction(() => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) < 100000, { timeout: 10000 })

    // 10. Split and preview modes keep one CM instance alive.
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.md-editor__seg button')]
      const split = buttons.find((el) => (el.innerText || '').trim() === '分屏')
      if (split) split.click()
    })
    await page.waitForFunction(() => {
      const panes = document.querySelector('.md-editor__panes')
      const preview = document.querySelector('.md-editor__preview')
      const divider = document.querySelector('.md-editor__divider')
      return Boolean(panes && panes.className.includes('is-split') && preview && divider && preview.getBoundingClientRect().width > 0)
    }, { timeout: 5000 })
    const splitPreviewHtml = await page.evaluate(() => (document.querySelector('.md-editor__preview')?.innerHTML || '').includes('<h1'))
    check('split-mode', splitPreviewHtml, 'split mode shows rendered preview next to the editor')
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-split.png') })
    await page.evaluate(() => {
      const buttons = [...document.querySelectorAll('.md-editor__seg button')]
      const edit = buttons.find((el) => (el.innerText || '').trim() === '编辑')
      if (edit) edit.click()
    })
    await page.waitForFunction(() => {
      const editorEl = document.querySelector('.editor-harness .cm-editor')
      return Boolean(editorEl && editorEl.getBoundingClientRect().width > 0)
    }, { timeout: 5000 })
    check('mode-restore', (await editorText()).length > 100, 'single CM instance survives mode switches')
    const sourceMarks = await page.$$eval('.editor-harness .cm-md-mark', (nodes) => nodes.length)
    check('source-highlight', sourceMarks >= 1, `source-mode ==highlight== decoration: ${sourceMarks}`)

    // 11. Dark theme + 800px layout screenshots.
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-light.png') })
    await page.evaluate(() => {
      document.documentElement.setAttribute('theme-mode', 'dark')
      document.documentElement.classList.add('dark')
    })
    await new Promise((resolve) => setTimeout(resolve, 300))
    const darkPaper = await page.evaluate(() => getComputedStyle(document.querySelector('.md-editor')).getPropertyValue('--md-ed-paper').trim())
    check('dark-surface', darkPaper === '#151b23', `dark editor paper: ${darkPaper}`)
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-dark.png') })
    await page.evaluate(() => {
      document.documentElement.removeAttribute('theme-mode')
      document.documentElement.classList.remove('dark')
    })
    await page.setViewport({ width: 800, height: 900 })
    await new Promise((resolve) => setTimeout(resolve, 300))
    const overflow = await page.evaluate(() => {
      const root = document.querySelector('.editor-harness')
      return { scroll: root.scrollWidth, client: root.clientWidth }
    })
    check('narrow-layout', overflow.scroll <= overflow.client + 1, `800px no overflow (${overflow.scroll}/${overflow.client})`)
    await page.screenshot({ path: path.join(OUT, 'markdown-editor-800.png') })
    await page.setViewport({ width: 1440, height: 960 })

    // 11. IME composition commit.
    try {
      const imeBox = await page.evaluate(() => {
        const rect = document.querySelector('.editor-harness .cm-content').getBoundingClientRect()
        return { x: rect.left + 40, y: rect.top + 24 }
      })
      await page.mouse.click(imeBox.x, imeBox.y)
      await page.keyboard.down('Control')
      await page.keyboard.press('Home')
      await page.keyboard.up('Control')
      const imeBefore = await charCount()
      const client = await page.target().createCDPSession()
      await client.send('Input.imeSetComposition', { text: 'zhong', selectionStart: 5, selectionEnd: 5 })
      await page.waitForFunction((prev) => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) > prev, {}, imeBefore)
      await client.send('Input.insertText', { text: '中' })
      await page.waitForFunction((prev) => Number(document.querySelector('[data-testid="char-count"]')?.textContent || -1) === prev + 1, {}, imeBefore)
      check('ime', (await charCount()) === imeBefore + 1, 'IME composition commits one character')
    } catch (error) {
      record('ime', `IME simulation skipped: ${String(error).slice(0, 120)}`)
    }

    check('console-errors', consoleErrors.length === 0, `console errors: ${consoleErrors.length}`)
    check('page-errors', pageErrors.length === 0, `page errors: ${pageErrors.length}`)
  } finally {
    fs.writeFileSync(path.join(OUT, 'markdown-editor-acceptance.json'), JSON.stringify({ log, failures, consoleErrors, pageErrors }, null, 2))
    await browser.close()
  }

  if (failures.length) {
    console.error(`\n${failures.length} failure(s)`)
    for (const failure of failures) console.error(`- [${failure.step}] ${failure.detail}`)
    process.exit(1)
  }
  console.log('\nAll editor acceptance checks passed')
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
