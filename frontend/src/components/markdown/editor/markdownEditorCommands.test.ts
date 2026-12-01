import assert from 'node:assert/strict'
import test from 'node:test'
import {
  minimalChange,
  scanHeadings,
  toggleCodeBlock,
  toggleInline,
  toggleLinePrefix,
  type TextEdit,
} from './markdownEditorCommands'

function apply(doc: string, edit: TextEdit): string {
  const changes = [...edit.changes].sort((left, right) => right.from - left.from)
  let next = doc
  for (const change of changes) {
    next = next.slice(0, change.from) + change.insert + next.slice(change.to)
  }
  return next
}

test('bold applied twice to the same selection removes the markers', () => {
  const first = toggleInline('hello', 0, 5, '**', '**', 'bold')
  const bolded = apply('hello', first)
  assert.equal(bolded, '**hello**')
  assert.deepEqual(first.selection, { anchor: 2, head: 7 })

  const second = toggleInline(bolded, first.selection.anchor, first.selection.head, '**', '**', 'bold')
  const restored = apply(bolded, second)
  assert.equal(restored, 'hello')
  assert.ok(!restored.includes('****'))
  assert.deepEqual(second.selection, { anchor: 0, head: 5 })
})

test('bold removes markers when the whole wrapped text is selected', () => {
  const edit = toggleInline('**hello**', 0, 9, '**', '**', 'bold')
  assert.equal(apply('**hello**', edit), 'hello')
})

test('empty selection inserts a placeholder and selects it', () => {
  const edit = toggleInline('', 0, 0, '**', '**', 'bold')
  assert.equal(apply('', edit), '**bold**')
  assert.deepEqual(edit.selection, { anchor: 2, head: 6 })
})

test('cursor between a marker pair removes the pair', () => {
  const edit = toggleInline('**bold**', 2, 2, '**', '**', 'bold')
  assert.equal(apply('**bold**', edit), 'bold')
  assert.deepEqual(edit.selection, { anchor: 0, head: 0 })
})

test('cursor inside an italic pair removes the pair', () => {
  const edit = toggleInline('*a*', 1, 1, '*', '*', 'italic')
  assert.equal(apply('*a*', edit), 'a')
})

test('cursor inside bold-italic removes only the bold level', () => {
  const edit = toggleInline('***bold***', 3, 3, '**', '**', 'bold')
  assert.equal(apply('***bold***', edit), '*bold*')
})

test('italic inside bold adds italic without tearing the bold markers', () => {
  const doc = '**bold**'
  const first = toggleInline(doc, 2, 6, '*', '*', 'italic')
  const italic = apply(doc, first)
  assert.equal(italic, '***bold***')
  assert.deepEqual(first.selection, { anchor: 3, head: 7 })

  const second = toggleInline(italic, first.selection.anchor, first.selection.head, '*', '*', 'italic')
  assert.equal(apply(italic, second), '**bold**')
})

test('italic applied to a fully selected bold word adds italic, twice restores bold', () => {
  const doc = '**bold**'
  const first = toggleInline(doc, 0, doc.length, '*', '*', 'italic')
  const italic = apply(doc, first)
  assert.equal(italic, '***bold***')
  const second = toggleInline(italic, first.selection.anchor, first.selection.head, '*', '*', 'italic')
  assert.equal(apply(italic, second), '**bold**')
})

test('bold and italic handle a triple-marker selection by removing their own level', () => {
  const doc = '***bold italic***'
  const italic = toggleInline(doc, 0, doc.length, '*', '*', 'italic')
  assert.equal(apply(doc, italic), '**bold italic**')
  const bold = toggleInline(doc, 0, doc.length, '**', '**', 'bold')
  assert.equal(apply(doc, bold), '*bold italic*')
})

test('wiki link pair is unwrapped when selected inside or wholesale', () => {
  assert.equal(apply('[[wiki]]', toggleInline('[[wiki]]', 2, 6, '[[', ']]', 'wiki')), 'wiki')
  assert.equal(apply('[[wiki]]', toggleInline('[[wiki]]', 0, 8, '[[', ']]', 'wiki')), 'wiki')
})

test('half wiki markers are completed instead of nested', () => {
  assert.equal(apply('[[foo', toggleInline('[[foo', 2, 5, '[[', ']]', 'wiki')), '[[foo]]')
  assert.equal(apply('foo]]', toggleInline('foo]]', 0, 3, '[[', ']]', 'wiki')), '[[foo]]')
  assert.equal(apply('[[foo', toggleInline('[[foo', 0, 5, '[[', ']]', 'wiki')), '[[foo]]')
  assert.equal(apply('foo]]', toggleInline('foo]]', 0, 5, '[[', ']]', 'wiki')), '[[foo]]')
})

test('line prefix toggles H2, list and quote across multiple lines preserving indent', () => {
  const lines = '  a\n    b'
  const h2 = toggleLinePrefix(lines, 0, lines.length, 'h2')
  assert.equal(apply(lines, h2), '  ## a\n    ## b')
  assert.equal(apply('  ## a\n    ## b', toggleLinePrefix('  ## a\n    ## b', 2, 12, 'h2')), '  a\n    b')

  const bullet = toggleLinePrefix('a\n\nb', 0, 4, 'bullet')
  assert.equal(apply('a\n\nb', bullet), '- a\n\n- b')
  assert.equal(apply('- a\n\n- b', toggleLinePrefix('- a\n\n- b', 0, 7, 'bullet')), 'a\n\nb')

  const quote = toggleLinePrefix('a\nb', 0, 3, 'quote')
  assert.equal(apply('a\nb', quote), '> a\n> b')
  assert.equal(apply('> a\n> b', toggleLinePrefix('> a\n> b', 0, 7, 'quote')), 'a\nb')
})

test('H2 replaces another heading level and toggles off only H2', () => {
  assert.equal(apply('### title', toggleLinePrefix('### title', 0, 9, 'h2')), '## title')
  assert.equal(apply('## title', toggleLinePrefix('## title', 3, 3, 'h2')), 'title')
  assert.equal(apply('1. item', toggleLinePrefix('1. item', 0, 7, 'bullet')), '- item')
})

test('code block wraps the selected lines and unwraps them again', () => {
  const doc = 'line1\nline2'
  const wrappedEdit = toggleCodeBlock(doc, 0, doc.length, 'code')
  const wrapped = apply(doc, wrappedEdit)
  assert.equal(wrapped, '```\nline1\nline2\n```\n')

  const unwrappedEdit = toggleCodeBlock(wrapped, 0, wrapped.length, 'code')
  assert.equal(apply(wrapped, unwrappedEdit), doc)
})

test('code block unwraps while the cursor is inside the fence', () => {
  const wrapped = '```\nline1\nline2\n```\n'
  const edit = toggleCodeBlock(wrapped, 8, 8, 'code')
  assert.equal(apply(wrapped, edit), 'line1\nline2')
  assert.deepEqual(edit.selection, { anchor: 4, head: 4 })
})

test('empty line code block inserts a placeholder block', () => {
  const edit = toggleCodeBlock('', 0, 0, 'code')
  assert.equal(apply('', edit), '```\ncode\n```\n')
  assert.deepEqual(edit.selection, { anchor: 4, head: 8 })
})

test('outline skips headings inside fenced code and trims closing hashes', () => {
  const doc = '# A\n```\n# not a heading\n```\n## B ##\n'
  const headings = scanHeadings(doc)
  assert.deepEqual(headings, [
    { index: 0, level: 1, text: 'A' },
    { index: 4, level: 2, text: 'B' },
  ])
})

test('minimalChange returns null for echoes and trims to the changed span', () => {
  assert.equal(minimalChange('same', 'same'), null)
  assert.deepEqual(minimalChange('abc', 'abcX'), { from: 3, to: 3, insert: 'X' })
  assert.deepEqual(minimalChange('hello', 'hallo'), { from: 1, to: 2, insert: 'a' })
  assert.deepEqual(minimalChange('ab', 'ba'), { from: 0, to: 2, insert: 'ba' })
})
