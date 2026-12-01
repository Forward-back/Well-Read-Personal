import {
  EditorState,
  StateEffect,
  StateField,
  type Range,
  type Extension,
} from '@codemirror/state'
import {
  Decoration,
  type DecorationSet,
  EditorView,
  MatchDecorator,
  ViewPlugin,
  type ViewUpdate,
  drawSelection,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers,
} from '@codemirror/view'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { markdown, markdownLanguage, markdownKeymap } from '@codemirror/lang-markdown'
import { HighlightStyle, foldGutter, foldService, syntaxHighlighting } from '@codemirror/language'
import { tags } from '@lezer/highlight'

const HEADING_LINE_RE = /^(#{1,6})\s+/

/** Fold headings down to the next heading of the same or higher level. */
export const headingFoldService = foldService.of((state, lineStart) => {
  const line = state.doc.lineAt(lineStart)
  const start = HEADING_LINE_RE.exec(line.text)
  if (!start) return null
  const level = start[1].length
  let end = state.doc.length
  for (let number = line.number + 1; number <= state.doc.lines; number += 1) {
    const next = state.doc.line(number)
    const nextHeading = HEADING_LINE_RE.exec(next.text)
    if (nextHeading && nextHeading[1].length <= level) {
      end = next.from - 1
      break
    }
  }
  return end > line.to ? { from: line.to, to: end } : null
})

const wikiDecorator = new MatchDecorator({
  regexp: /\[\[[^[\]\n]+\]\]/g,
  decoration: Decoration.mark({ class: 'cm-md-wiki' }),
})

export const wikiLinkPlugin = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet
    constructor(view: EditorView) {
      this.decorations = wikiDecorator.createDeco(view)
    }
    update(update: ViewUpdate) {
      this.decorations = wikiDecorator.updateDeco(update, this.decorations)
    }
  },
  { decorations: (plugin) => plugin.decorations },
)

const markDecorator = new MatchDecorator({
  regexp: /==[^\s=][^=\n]*?==/g,
  decoration: Decoration.mark({ class: 'cm-md-mark' }),
})

export const markHighlightPlugin = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet
    constructor(view: EditorView) {
      this.decorations = markDecorator.createDeco(view)
    }
    update(update: ViewUpdate) {
      this.decorations = markDecorator.updateDeco(update, this.decorations)
    }
  },
  { decorations: (plugin) => plugin.decorations },
)

export const setSearchQueryEffect = StateEffect.define<string>()

export const searchQueryField = StateField.define<string>({
  create: () => '',
  update(value, transaction) {
    for (const effect of transaction.effects) {
      if (effect.is(setSearchQueryEffect)) value = effect.value
    }
    return value
  },
})

const searchMatchMark = Decoration.mark({ class: 'cm-md-search-match' })

function buildSearchDecorations(state: EditorState): DecorationSet {
  const query = state.field(searchQueryField, false)
  if (!query) return Decoration.none
  const needle = query.toLowerCase()
  const haystack = state.doc.toString().toLowerCase()
  const ranges: Array<Range<Decoration>> = []
  let index = haystack.indexOf(needle)
  while (index >= 0 && ranges.length < 500) {
    ranges.push(searchMatchMark.range(index, index + needle.length))
    index = haystack.indexOf(needle, index + needle.length)
  }
  return Decoration.set(ranges)
}

export const searchMatchPlugin = ViewPlugin.fromClass(
  class {
    decorations: DecorationSet
    constructor(view: EditorView) {
      this.decorations = buildSearchDecorations(view.state)
    }
    update(update: ViewUpdate) {
      if (update.docChanged || update.transactions.some((tr) => tr.effects.some((e) => e.is(setSearchQueryEffect)))) {
        this.decorations = buildSearchDecorations(update.state)
      }
    }
  },
  { decorations: (plugin) => plugin.decorations },
)

export const markdownHighlightStyle = HighlightStyle.define([
  { tag: tags.heading1, color: 'var(--md-ed-accent)', fontWeight: '700' },
  {
    tag: [tags.heading2, tags.heading3, tags.heading4, tags.heading5, tags.heading6],
    color: 'var(--md-ed-ink)',
    fontWeight: '700',
  },
  { tag: tags.strong, color: 'var(--md-ed-ink)', fontWeight: '700' },
  { tag: tags.emphasis, color: 'var(--md-ed-body)', fontStyle: 'italic' },
  { tag: tags.strikethrough, color: 'var(--md-ed-muted)', textDecoration: 'line-through' },
  { tag: tags.monospace, color: 'var(--md-ed-accent)', backgroundColor: 'var(--md-ed-code-bg)' },
  { tag: tags.link, color: 'var(--md-ed-accent)', textDecoration: 'underline' },
  { tag: tags.url, color: 'var(--md-ed-muted)' },
  { tag: tags.quote, color: 'var(--md-ed-body)' },
  { tag: [tags.processingInstruction, tags.contentSeparator], color: 'var(--md-ed-muted)' },
])

export const markdownEditorTheme = EditorView.theme({
  '&': {
    height: '100%',
    backgroundColor: 'transparent',
    color: 'var(--md-ed-ink)',
  },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': {
    fontFamily: "ui-monospace, 'Cascadia Code', Consolas, 'JetBrains Mono', Menlo, monospace",
    fontSize: '13.5px',
    lineHeight: '22px',
    overflow: 'auto',
    scrollbarWidth: 'none',
  },
  '.cm-scroller::-webkit-scrollbar': { display: 'none' },
  '.cm-content': {
    caretColor: 'var(--md-ed-accent)',
    padding: '10px 0 40vh',
  },
  '.cm-line': { padding: '0 16px 0 12px' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--md-ed-accent)', borderLeftWidth: '2px' },
  '.cm-selectionBackground, ::selection': {
    backgroundColor: 'color-mix(in srgb, var(--md-ed-accent) 28%, transparent) !important',
  },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground': {
    backgroundColor: 'color-mix(in srgb, var(--md-ed-accent) 32%, transparent) !important',
  },
  '.cm-activeLine': { backgroundColor: 'var(--md-ed-accent-soft)' },
  '.cm-activeLineGutter': {
    backgroundColor: 'var(--md-ed-accent-soft)',
    color: 'var(--md-ed-accent)',
  },
  '.cm-gutters': {
    backgroundColor: 'color-mix(in srgb, var(--md-ed-ink) 3%, var(--md-ed-paper))',
    borderRight: '1px solid var(--md-ed-soft-line)',
    color: 'var(--md-ed-muted)',
  },
  '.cm-lineNumbers .cm-gutterElement': { minWidth: '30px', padding: '0 6px 0 6px' },
  '.cm-foldGutter .cm-gutterElement': {
    padding: '0 2px 0 6px',
    color: 'var(--md-ed-muted)',
    cursor: 'pointer',
  },
  '.cm-foldGutter .cm-gutterElement:hover': { color: 'var(--md-ed-accent)' },
  '.cm-foldPlaceholder': {
    backgroundColor: 'var(--md-ed-accent-soft)',
    border: '1px solid var(--md-ed-soft-line)',
    borderRadius: '3px',
    color: 'var(--md-ed-accent)',
    margin: '0 4px',
    padding: '0 4px',
  },
  '.cm-panels': { backgroundColor: 'var(--md-ed-paper)', color: 'var(--md-ed-ink)' },
  '.cm-tooltip': {
    border: '1px solid var(--md-ed-accent)',
    backgroundColor: 'var(--md-ed-paper)',
    color: 'var(--md-ed-ink)',
  },
})

/** Core behaviour shared by edit and split modes. */
export function createBaseExtensions(): Extension[] {
  return [
    history(),
    drawSelection(),
    highlightActiveLine(),
    highlightActiveLineGutter(),
    lineNumbers(),
    foldGutter({ openText: '▾', closedText: '▸' }),
    headingFoldService,
    markdown({ base: markdownLanguage }),
    syntaxHighlighting(markdownHighlightStyle),
    wikiLinkPlugin,
    markHighlightPlugin,
    searchQueryField,
    searchMatchPlugin,
    markdownEditorTheme,
    EditorView.lineWrapping,
    keymap.of([...markdownKeymap, ...defaultKeymap, ...historyKeymap]),
  ]
}
