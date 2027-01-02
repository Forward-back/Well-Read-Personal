import assert from 'node:assert/strict'
import test from 'node:test'

import {
  ACTIVE_QUESTION_TOP_OFFSET_PX,
  PROMPT_PREVIEW_MAX_CHARS,
  RAIL_MAX_TICKS,
  RAIL_TICK_PITCH_PX,
  activeQuestionId,
  answerPreviewText,
  collectPromptOutline,
  filterPromptOutline,
  highlightSegments,
  isChatOverflowing,
  offsetFromScrollContent,
  promptAgeText,
  promptDisplayText,
  railPointerScale,
  railTickCapacity,
  railWheelDepth,
  railWheelHeight,
  railWheelSteps,
  railWheelY,
  searchRowDisplay,
  selectRailTicks,
  shouldShowQuestionMinimap,
  truncatePreview,
} from './chatQuestionMinimap.ts'

test('isChatOverflowing is false when content fits or matches the viewport', () => {
  assert.equal(isChatOverflowing(800, 800), false)
  assert.equal(isChatOverflowing(799, 800), false)
  assert.equal(isChatOverflowing(801, 800), true)
})

test('shouldShowQuestionMinimap requires overflow and at least two prompts', () => {
  assert.equal(shouldShowQuestionMinimap(true, 1), false)
  assert.equal(shouldShowQuestionMinimap(true, 2), true)
  assert.equal(shouldShowQuestionMinimap(true, 0), false)
  assert.equal(shouldShowQuestionMinimap(false, 4), false)
})

test('collectPromptOutline keeps only user prompts and pairs each with the next answer', () => {
  const prompts = collectPromptOutline([
    { role: 'assistant', id: 'a0', content: 'welcome' },
    { role: 'user', content: 'no id yet' },
    { role: 'user', id: 'u1', content: '  first\nquestion ', images: [{}], created_at: '2027-01-01T10:00:00Z' },
    { role: 'assistant', id: 'a1', content: '## Answer one\n**bold**' },
    { role: 'assistant', id: 'a1b', content: 'second answer' },
    { role: 'user', id: 'u2', content: '', attachments: [{}] },
    { role: 'system', id: 's1', content: 'note' },
  ])
  assert.deepEqual(prompts.map((p) => p.id), ['u1', 'u2'])
  assert.equal(prompts[0].text, 'first question')
  assert.equal(prompts[0].hasAttachments, true)
  assert.equal(prompts[0].createdAt, '2027-01-01T10:00:00Z')
  assert.equal(prompts[0].reply, 'Answer one bold')
  assert.equal(prompts[1].text, '')
  assert.equal(prompts[1].hasAttachments, true)
  assert.equal(prompts[1].reply, '')
})

test('prompt reply previews are cut to the rail preview cap', () => {
  const long = 'x'.repeat(PROMPT_PREVIEW_MAX_CHARS + 50)
  const prompts = collectPromptOutline([
    { role: 'user', id: 'u1', content: 'q' },
    { role: 'assistant', id: 'a1', content: long },
  ])
  assert.equal(prompts[0].reply.length, PROMPT_PREVIEW_MAX_CHARS)
})

test('truncatePreview cuts on a code point boundary', () => {
  assert.equal(truncatePreview('abcd', 4), 'abcd')
  assert.equal(truncatePreview('abcdef', 4), 'abcd')
  // emoji is a surrogate pair; cutting at 3 must not leave half of it
  assert.equal(truncatePreview('ab😀cd', 3), 'ab')
  assert.equal(truncatePreview('ab😀cd', 4), 'ab😀')
})

test('answerPreviewText strips markdown and stays empty when there is no answer yet', () => {
  assert.equal(
    answerPreviewText('## Hello\n**world** and [link](https://x)'),
    'Hello world and link',
  )
  assert.equal(answerPreviewText('   '), '')
  assert.equal(answerPreviewText(undefined), '')
})

test('promptDisplayText uses trimmed text, else the placeholder', () => {
  const item = { id: 'u1', text: 'hello world', hasAttachments: true, createdAt: '', reply: '' }
  assert.equal(promptDisplayText(item, '(附件)'), 'hello world')
  assert.equal(promptDisplayText({ ...item, text: '' }, '(附件)'), '(附件)')
})

test('railTickCapacity fits 70% of the pane at an 11px pitch, min 3 and max 20', () => {
  assert.equal(RAIL_TICK_PITCH_PX, 11)
  assert.equal(RAIL_MAX_TICKS, 20)
  assert.equal(railTickCapacity(0), 3)
  assert.equal(railTickCapacity(200), 12)
  assert.equal(railTickCapacity(400), 20)
  assert.equal(railTickCapacity(800), 20)
})

test('selectRailTicks keeps every prompt when it fits under the cap', () => {
  const items = [{ id: 'a' }, { id: 'b' }, { id: 'c' }]
  assert.deepEqual(selectRailTicks(items, [], 20).map((item) => item.id), ['a', 'b', 'c'])
})

test('selectRailTicks samples evenly and keeps both ends', () => {
  const items = Array.from({ length: 50 }, (_, index) => ({ id: `p${index}` }))
  const ticks = selectRailTicks(items, [], 6)
  assert.equal(ticks.length, 6)
  assert.equal(ticks[0].id, 'p0')
  assert.equal(ticks[ticks.length - 1].id, 'p49')
})

test('selectRailTicks keeps the active or previewed prompt in the sample', () => {
  const items = Array.from({ length: 50 }, (_, index) => ({ id: `p${index}` }))
  const ticks = selectRailTicks(items, ['p17'], 6)
  assert.ok(ticks.some((tick) => tick.id === 'p17'))
  assert.ok(ticks.some((tick) => tick.id === 'p0'))
  assert.ok(ticks.some((tick) => tick.id === 'p49'))
})

test('railWheelY spreads slots over the rail height', () => {
  assert.equal(railWheelHeight(4), 44)
  assert.equal(railWheelY(0, 4), 0)
  assert.ok(Math.abs(railWheelY(4, 4) - 44) < 1e-9)
  for (let slot = 1; slot <= 4; slot++) {
    assert.ok(railWheelY(slot, 4) > railWheelY(slot - 1, 4))
  }
  assert.equal(railWheelHeight(0), 0)
})

test('railPointerScale swells the tick under the pointer and fades within a pitch', () => {
  assert.equal(railPointerScale(50, null), 1)
  assert.ok(Math.abs(railPointerScale(50, 50) - 2.5) < 1e-9)
  assert.ok(railPointerScale(50, 50) > railPointerScale(55, 50))
  assert.ok(railPointerScale(55, 50) > railPointerScale(80, 50))
  assert.ok(railPointerScale(120, 50) < 1.01)
})

test('railWheelDepth is largest in the middle and shrinks toward both ends', () => {
  const count = 8
  const middle = railWheelDepth(3, count)
  assert.ok(middle > 0.9)
  assert.ok(railWheelDepth(0, count) < middle)
  assert.ok(railWheelDepth(7, count) < middle)
})

test('railWheelSteps turns a mouse notch into one prompt and keeps trackpad fractions', () => {
  assert.equal(railWheelSteps({ deltaMode: 0, deltaY: 100, wheelDeltaY: -120 }, 5), 1)
  assert.equal(railWheelSteps({ deltaMode: 0, deltaY: -100, wheelDeltaY: 120 }, 5), -1)
  assert.equal(railWheelSteps({ deltaMode: 0, deltaY: 24 }, 5), 0.5)
  assert.equal(railWheelSteps({ deltaMode: 1, deltaY: 3 }, 5), 1)
  assert.equal(railWheelSteps({ deltaMode: 2, deltaY: 1 }, 5), 5)
})

const outline = (texts: string[]) => texts.map((text, index) => ({
  id: `p${index}`,
  text,
  hasAttachments: false,
  createdAt: '',
  reply: '',
}))

test('filterPromptOutline matches a phrase case-insensitively and marks it', () => {
  const items = outline(['Make the rail calmer', 'Fix the sidebar', 'Track the RAIL width'])
  const results = filterPromptOutline(items, 'rail')
  assert.deepEqual(results.map((result) => result.item.id), ['p0', 'p2'])
  assert.deepEqual(results[1].matches, [{ start: 10, end: 14 }])
  assert.equal(filterPromptOutline(items, '   ').length, 0)
})

test('filterPromptOutline needs every word when the phrase does not match', () => {
  const items = outline(['Make the rail calmer', 'rail only'])
  const results = filterPromptOutline(items, 'rail calmer')
  assert.deepEqual(results.map((result) => result.item.id), ['p0'])
})

test('searchRowDisplay starts at the match with a leading ellipsis when it sits far into the label', () => {
  const label = 'a very long prompt that keeps going and finally mentions kubernetes somewhere late'
  const start = label.indexOf('kubernetes')
  const display = searchRowDisplay(label, [{ start, end: start + 10 }], 24)
  assert.ok(display.text.startsWith('…'))
  assert.ok(display.text.includes('kubernetes'))
  const [mark] = display.marks
  assert.equal(display.text.slice(mark.start, mark.end), 'kubernetes')
})

test('searchRowDisplay keeps the opening words when the match fits early', () => {
  const label = 'rail calmer when the chat is long'
  const display = searchRowDisplay(label, [{ start: 0, end: 4 }], 24)
  assert.equal(display.text, label)
  assert.deepEqual(display.marks, [{ start: 0, end: 4 }])
})

test('searchRowDisplay merges overlapping marks', () => {
  const label = 'abc def ghi'
  const display = searchRowDisplay(label, [{ start: 0, end: 5 }, { start: 4, end: 7 }], 24)
  assert.deepEqual(display.marks, [{ start: 0, end: 7 }])
})

test('highlightSegments splits a label around its marks', () => {
  const parts = highlightSegments('Track the RAIL width', [{ start: 10, end: 14 }])
  assert.deepEqual(parts, [
    { text: 'Track the ', mark: false },
    { text: 'RAIL', mark: true },
    { text: ' width', mark: false },
  ])
  assert.deepEqual(highlightSegments('plain', []), [{ text: 'plain', mark: false }])
})

test('promptAgeText renders relative ages and skips invalid input', () => {
  const now = Date.parse('2027-01-02T12:00:00Z')
  assert.equal(promptAgeText('', now, 'en'), '')
  assert.equal(promptAgeText('not-a-date', now, 'en'), '')
  assert.equal(promptAgeText('2027-01-02T11:59:50Z', now, 'en'), '10 seconds ago')
  assert.equal(promptAgeText('2027-01-02T11:45:00Z', now, 'en'), '15 minutes ago')
  assert.equal(promptAgeText('2027-01-02T10:00:00Z', now, 'en'), '2 hours ago')
  assert.equal(promptAgeText('2026-12-31T12:00:00Z', now, 'en'), '2 days ago')
})

test('offsetFromScrollContent is viewport-relative plus scrollTop', () => {
  assert.equal(offsetFromScrollContent(120, 40, 80), 160)
})

test('activeQuestionId picks the last prompt at or above the top offset', () => {
  const items = [
    { id: 'u1', offsetTop: 0 },
    { id: 'u2', offsetTop: 400 },
    { id: 'u3', offsetTop: 800 },
  ]
  assert.equal(activeQuestionId(items, 0), 'u1')
  assert.equal(activeQuestionId(items, 400 - ACTIVE_QUESTION_TOP_OFFSET_PX), 'u2')
  assert.equal(activeQuestionId(items, 900), 'u3')
  assert.equal(activeQuestionId([], 0), null)
})
