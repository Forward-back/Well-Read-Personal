export type EditorSelection = { anchor: number; head: number }

export type TextChange = { from: number; to: number; insert: string }

export type TextEdit = { changes: TextChange[]; selection: EditorSelection }

export type LinePrefixKind = 'h2' | 'bullet' | 'quote'

export type Heading = { index: number; level: number; text: string }

const FENCE_RE = /^\s*(`{3,}|~{3,})/
const HEADING_RE = /^(\s*)(#{1,6})\s+(.*)$/
const UNORDERED_RE = /^(\s*)[-*+]\s+/
const ORDERED_RE = /^(\s*)\d+\.\s+/
const QUOTE_RE = /^(\s*)>\s?/

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function starRun(text: string, start: number, step: 1 | -1): number {
  let count = 0
  let index = start
  while (index >= 0 && index < text.length && text[index] === '*') {
    count += 1
    index += step
  }
  return count
}

function leadingStars(text: string): number {
  let count = 0
  while (text[count] === '*') count += 1
  return count
}

function trailingStars(text: string): number {
  let count = 0
  while (text[text.length - 1 - count] === '*') count += 1
  return count
}

/**
 * Unwrap the complete marker pair that encloses an empty cursor on the same
 * line, so toggling bold/italic with the caret inside already-marked text
 * removes the markers instead of nesting a second pair.
 */
function enclosingPairEdit(
  doc: string,
  cursor: number,
  before: string,
  after: string,
  italic: boolean,
): TextEdit | null {
  const adjacentLeft = italic
    ? starRun(doc, cursor - 1, -1) % 2 === 1
    : cursor >= before.length && doc.slice(cursor - before.length, cursor) === before
  if (adjacentLeft) {
    const close = doc.indexOf(after, cursor)
    if (
      close !== -1 &&
      !doc.slice(cursor, close).includes('\n') &&
      (!italic || starRun(doc, close, 1) % 2 === 1)
    ) {
      const anchor = cursor - before.length
      return {
        changes: [
          { from: anchor, to: cursor, insert: '' },
          { from: close, to: close + after.length, insert: '' },
        ],
        selection: { anchor, head: anchor },
      }
    }
  }

  const adjacentRight = italic
    ? starRun(doc, cursor, 1) % 2 === 1
    : doc.slice(cursor, cursor + after.length) === after
  if (adjacentRight && cursor >= before.length) {
    const open = doc.lastIndexOf(before, cursor - before.length)
    if (
      open !== -1 &&
      !doc.slice(open + before.length, cursor).includes('\n') &&
      (!italic || starRun(doc, open, 1) % 2 === 1)
    ) {
      const anchor = cursor - before.length
      return {
        changes: [
          { from: open, to: open + before.length, insert: '' },
          { from: cursor, to: cursor + after.length, insert: '' },
        ],
        selection: { anchor, head: anchor },
      }
    }
  }
  return null
}

/**
 * Toggle an inline marker pair around the selection.
 *
 * Only complete pairs are unwrapped. A one-sided marker directly around the
 * selection (or inside it) is completed instead, so a half-typed `[[` never
 * gets wrapped into a nested pair. Asterisks follow CommonMark nesting: an odd
 * run outside the selection is italic, so only one star is removed, while bold
 * removes two and leaves an enclosing italic intact.
 */
export function toggleInline(
  doc: string,
  from: number,
  to: number,
  before: string,
  after: string,
  placeholder: string,
): TextEdit {
  const start = clamp(from, 0, doc.length)
  const end = clamp(to, start, doc.length)
  const selected = doc.slice(start, end)
  const italic = before === '*' && after === '*'

  if (italic) {
    const leftRun = starRun(doc, start - 1, -1)
    const rightRun = starRun(doc, end, 1)
    if (leftRun > 0 && rightRun > 0 && leftRun % 2 === 1 && rightRun % 2 === 1) {
      return {
        changes: [
          { from: start - 1, to: start, insert: '' },
          { from: end, to: end + 1, insert: '' },
        ],
        selection: { anchor: start - 1, head: end - 1 },
      }
    }
  } else {
    const opensOutside = start >= before.length && doc.slice(start - before.length, start) === before
    const closesOutside = doc.slice(end, end + after.length) === after
    if (opensOutside && closesOutside) {
      return {
        changes: [
          { from: start - before.length, to: start, insert: '' },
          { from: end, to: end + after.length, insert: '' },
        ],
        selection: { anchor: start - before.length, head: end - before.length },
      }
    }
  }

  if (italic) {
    const leading = leadingStars(selected)
    const trailing = trailingStars(selected)
    if (leading > 0 && trailing > 0 && leading % 2 === 1 && trailing % 2 === 1 && leading + trailing <= selected.length) {
      return {
        changes: [
          { from: start, to: start + 1, insert: '' },
          { from: end - 1, to: end, insert: '' },
        ],
        selection: { anchor: start, head: end - 2 },
      }
    }
  } else if (selected.length >= before.length + after.length && selected.startsWith(before) && selected.endsWith(after)) {
    return {
      changes: [
        { from: start, to: start + before.length, insert: '' },
        { from: end - after.length, to: end, insert: '' },
      ],
      selection: { anchor: start, head: end - before.length - after.length },
    }
  }

  if (start === end) {
    const enclosing = enclosingPairEdit(doc, start, before, after, italic)
    if (enclosing) return enclosing
  }

  const opensBefore = start >= before.length && doc.slice(start - before.length, start) === before
  const closesAfter = doc.slice(end, end + after.length) === after
  const opensInside = selected.startsWith(before)
  const closesInside = selected.endsWith(after)

  if (opensBefore && !closesAfter) {
    return {
      changes: [{ from: end, to: end, insert: after }],
      selection: { anchor: start, head: end },
    }
  }
  if (!opensBefore && closesAfter) {
    return {
      changes: [{ from: start, to: start, insert: before }],
      selection: { anchor: start + before.length, head: end + before.length },
    }
  }
  if (opensInside && !closesInside) {
    return {
      changes: [{ from: end, to: end, insert: after }],
      selection: { anchor: start, head: end },
    }
  }
  if (!opensInside && closesInside) {
    return {
      changes: [{ from: start, to: start, insert: before }],
      selection: { anchor: start + before.length, head: end + before.length },
    }
  }

  const content = selected || placeholder
  return {
    changes: [{ from: start, to: end, insert: before + content + after }],
    selection: { anchor: start + before.length, head: start + before.length + content.length },
  }
}

function lastLineEnd(doc: string, from: number, to: number): { start: number; end: number } {
  const start = from === 0 ? 0 : doc.lastIndexOf('\n', from - 1) + 1
  let end: number
  if (to > from && doc[to - 1] === '\n') end = to - 1
  else {
    const newline = doc.indexOf('\n', to)
    end = newline === -1 ? doc.length : newline
  }
  return { start, end: Math.max(start, end) }
}

function splitLine(line: string): { indent: string; body: string } {
  const match = /^(\s*)(.*)$/.exec(line)
  return { indent: match?.[1] ?? '', body: match?.[2] ?? '' }
}

function headingParts(line: string): { indent: string; level: number; body: string } | null {
  const match = HEADING_RE.exec(line)
  if (!match) return null
  return { indent: match[1] ?? '', level: (match[2] ?? '').length, body: match[3] ?? '' }
}

function stripListMarker(line: string): string | null {
  const unordered = UNORDERED_RE.exec(line)
  if (unordered) return `${unordered[1] ?? ''}${line.slice(unordered[0].length)}`
  const ordered = ORDERED_RE.exec(line)
  if (ordered) return `${ordered[1] ?? ''}${line.slice(ordered[0].length)}`
  return null
}

function stripQuoteMarker(line: string): string | null {
  const match = QUOTE_RE.exec(line)
  if (!match) return null
  return `${match[1] ?? ''}${line.slice(match[0].length)}`
}

/**
 * Toggle a line-level Markdown prefix across every non-empty line touched by
 * the selection. Indentation is preserved; empty lines are left untouched.
 */
export function toggleLinePrefix(doc: string, from: number, to: number, kind: LinePrefixKind): TextEdit {
  const start = clamp(from, 0, doc.length)
  const end = clamp(to, start, doc.length)
  const block = lastLineEnd(doc, start, end)
  const source = doc.slice(block.start, block.end)
  const lines = source.split('\n')
  const nonEmpty = lines.filter((line) => line.trim().length > 0)

  let nextLines: string[] = lines
  if (kind === 'h2') {
    const allH2 = nonEmpty.length > 0 && nonEmpty.every((line) => headingParts(line)?.level === 2)
    nextLines = lines.map((line) => {
      if (!line.trim()) return line
      const heading = headingParts(line)
      if (allH2) {
        if (!heading) return line
        return heading.indent + heading.body
      }
      if (heading) return `${heading.indent}## ${heading.body}`
      const { indent, body } = splitLine(line)
      return `${indent}## ${body}`
    })
  } else if (kind === 'bullet') {
    const allBullet = nonEmpty.length > 0 && nonEmpty.every((line) => UNORDERED_RE.test(line))
    nextLines = lines.map((line) => {
      if (!line.trim()) return line
      if (allBullet) {
        const match = UNORDERED_RE.exec(line)
        return `${match?.[1] ?? ''}${line.slice(match?.[0].length ?? 0)}`
      }
      const stripped = stripListMarker(line) ?? line
      const { indent, body } = splitLine(stripped)
      return `${indent}- ${body}`
    })
  } else {
    const allQuote = nonEmpty.length > 0 && nonEmpty.every((line) => QUOTE_RE.test(line))
    nextLines = lines.map((line) => {
      if (!line.trim()) return line
      if (allQuote) {
        const match = QUOTE_RE.exec(line)
        return `${match?.[1] ?? ''}${line.slice(match?.[0].length ?? 0)}`
      }
      const stripped = stripQuoteMarker(line) ?? line
      const { indent, body } = splitLine(stripped)
      return `${indent}> ${body}`
    })
  }

  const nextBlock = nextLines.join('\n')
  if (nextBlock === source) {
    return { changes: [], selection: { anchor: start, head: end } }
  }
  if (start === end) {
    const delta = nextLines[0].length - lines[0].length
    return {
      changes: [{ from: block.start, to: block.end, insert: nextBlock }],
      selection: { anchor: start + delta, head: start + delta },
    }
  }
  return {
    changes: [{ from: block.start, to: block.end, insert: nextBlock }],
    selection: { anchor: block.start, head: block.start + nextBlock.length },
  }
}

function isFence(line: string): boolean {
  return /^\s*(`{3,}|~{3,})\s*$/.test(line)
}

function docLines(doc: string): Array<{ from: number; to: number; text: string }> {
  const lines: Array<{ from: number; to: number; text: string }> = []
  let from = 0
  for (const text of doc.split('\n')) {
    lines.push({ from, to: from + text.length, text })
    from += text.length + 1
  }
  return lines
}

/**
 * Wrap the touched block in a fenced code block, or remove the enclosing
 * fence when the selection (or cursor) already sits inside one.
 */
export function toggleCodeBlock(doc: string, from: number, to: number, placeholder: string): TextEdit {
  const start = clamp(from, 0, doc.length)
  const end = clamp(to, start, doc.length)
  const lines = docLines(doc)
  let first = 0
  while (first < lines.length - 1 && lines[first].to < start) first += 1
  let last = first
  while (last < lines.length - 1 && lines[last].to < end - (end > start ? 1 : 0)) last += 1
  last = Math.max(first, last)

  if (start === end && !lines[first].text.trim()) {
    const insert = '```\n' + placeholder + '\n```\n'
    return {
      changes: [{ from: start, to: end, insert }],
      selection: { anchor: start + 4, head: start + 4 + placeholder.length },
    }
  }

  let open = -1
  let inside = false
  for (let index = 0; index < first; index += 1) {
    if (isFence(lines[index].text)) inside = !inside
  }
  if (inside) {
    for (let index = first - 1; index >= 0; index -= 1) {
      if (isFence(lines[index].text)) {
        open = index
        break
      }
    }
  }
  let close = -1
  if (open >= 0) {
    for (let index = first; index < lines.length; index += 1) {
      if (isFence(lines[index].text)) {
        close = index
        break
      }
    }
  } else if (first !== last && isFence(lines[first].text) && isFence(lines[last].text)) {
    open = first
    close = last
  }

  if (open >= 0 && close > open) {
    const openLine = lines[open]
    const closeLine = lines[close]
    const changes: TextChange[] = []
    const openTo = openLine.to < doc.length ? openLine.to + 1 : openLine.to
    changes.push({ from: openLine.from, to: openTo, insert: '' })
    // Remove the newline that precedes the closing fence; when nothing but that
    // fence's own trailing newline follows, drop it too so wrapping and
    // unwrapping round-trips exactly.
    let closeFrom =
      closeLine.from > 0 && doc[closeLine.from - 1] === '\n' ? closeLine.from - 1 : closeLine.from
    closeFrom = Math.max(closeFrom, openTo)
    let closeTo = closeLine.to
    if (closeLine.to === doc.length || (closeLine.to + 1 === doc.length && doc[closeLine.to] === '\n')) {
      closeTo = doc.length
    }
    changes.push({ from: closeFrom, to: closeTo, insert: '' })
    const contentStart = openLine.to < doc.length ? openLine.to + 1 : openLine.to
    const contentEnd = closeLine.from > contentStart ? closeLine.from - 1 : contentStart
    const anchor = start >= contentStart ? start - contentStart : 0
    const head = end >= contentStart ? end - contentStart : 0
    const length = Math.max(0, contentEnd - contentStart)
    return {
      changes,
      selection: {
        anchor: openLine.from + clamp(anchor, 0, length),
        head: openLine.from + clamp(head, 0, length),
      },
    }
  }

  const firstLine = lines[first]
  const lastLine = lines[last]
  const trailing = lastLine.to === doc.length ? '\n```\n' : '\n```'
  return {
    changes: [
      { from: firstLine.from, to: firstLine.from, insert: '```\n' },
      { from: lastLine.to, to: lastLine.to, insert: trailing },
    ],
    selection: {
      anchor: firstLine.from + 4,
      head: firstLine.from + 4 + (lastLine.to - firstLine.from),
    },
  }
}

/** Collect ATX headings for the outline, skipping fenced code blocks. */
export function scanHeadings(doc: string): Heading[] {
  const headings: Heading[] = []
  let fenceChar = ''
  doc.split('\n').forEach((line, index) => {
    const fence = FENCE_RE.exec(line)
    if (fence) {
      const char = (fence[1] ?? '').charAt(0)
      if (!fenceChar) fenceChar = char
      else if (fenceChar === char) fenceChar = ''
      return
    }
    if (fenceChar) return
    const match = /^(#{1,6})\s+(.*)$/.exec(line)
    if (!match) return
    const text = (match[2] ?? '').replace(/\s+#+\s*$/, '').trim()
    if (!text) return
    headings.push({ index, level: (match[1] ?? '').length, text })
  })
  return headings
}

/** Single-range minimal diff used when a parent writes a value back. */
export function minimalChange(oldText: string, newText: string): TextChange | null {
  if (oldText === newText) return null
  let prefix = 0
  const limit = Math.min(oldText.length, newText.length)
  while (prefix < limit && oldText[prefix] === newText[prefix]) prefix += 1
  let oldEnd = oldText.length
  let newEnd = newText.length
  while (oldEnd > prefix && newEnd > prefix && oldText[oldEnd - 1] === newText[newEnd - 1]) {
    oldEnd -= 1
    newEnd -= 1
  }
  return { from: prefix, to: oldEnd, insert: newText.slice(prefix, newEnd) }
}
