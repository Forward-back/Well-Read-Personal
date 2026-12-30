import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildCells,
  dayMarks,
  dayTotal,
  itemModule,
  itemRoute,
  levelOf,
  moduleColor,
} from './landingBoard.ts'
import type { DailyUsage, DashboardItem } from '@/api/dashboard'

function usage(date: string, over: Partial<DailyUsage> = {}): DailyUsage {
  return {
    date,
    review: { reviewed: 0, easy: 0, remembered: 0, fuzzy: 0, forgot: 0, sessions: 0, new_cards: 0, retention: null },
    reading: { runs: 0, finished: 0, interrupted: 0, open: 0, steps: 0 },
    ingest: { documents: 0, completed: 0, failed: 0, pending: 0, chunks: 0 },
    chat: { sessions: 0, questions: 0, answers: 0, citations: 0 },
    agent: { workspaces: 0, sessions: 0 },
    ...over,
  }
}

test('dayTotal counts one unit per acted object and ignores skills', () => {
  assert.equal(dayTotal(usage('2026-12-30', {
    review: { ...usage('').review, reviewed: 5 },
    reading: { ...usage('').reading, runs: 1, steps: 7 },
    ingest: { ...usage('').ingest, documents: 2, chunks: 40 },
    chat: { ...usage('').chat, questions: 3, answers: 3 },
    agent: { ...usage('').agent, sessions: 1 },
  })), 12)
  assert.equal(dayTotal(null), 0)
})

test('dayMarks drops idle modules and leads with the biggest投入', () => {
  const marks = dayMarks(usage('2026-12-30', {
    review: { ...usage('').review, reviewed: 2 },
    chat: { ...usage('').chat, questions: 9 },
  }))
  assert.deepEqual(marks.map((mark) => mark.key), ['chat', 'review'])
  // 颜色走全局 token，hex 只作缺失时的兜底，teleport 出去的抽屉也取得到。
  assert.equal(marks[0].color, 'var(--wr-mod-chat, #2f6fed)')
  assert.equal(moduleColor('reading'), 'var(--wr-mod-reading, #7a5af8)')
  assert.deepEqual(dayMarks(usage('2026-12-30')), [])
})

test('levelOf splits the window maximum into four visible bands', () => {
  assert.equal(levelOf(0, 10), 0)
  assert.equal(levelOf(2, 10), 1)
  assert.equal(levelOf(6, 10), 3)
  assert.equal(levelOf(10, 10), 4)
  assert.equal(levelOf(3, 0), 0)
})

test('buildCells pads the grid so the first day lands on its weekday (Monday first)', () => {
  // 2026-12-28 is a Monday, 2026-12-29 a Tuesday.
  const cells = buildCells([
    usage('2026-12-28', { review: { ...usage('').review, reviewed: 4 } }),
    usage('2026-12-29'),
  ], '2026-12-28')
  assert.equal(cells.length, 2, 'a Monday start needs no leading blanks')
  assert.equal(cells[0].isToday, true)
  assert.equal(cells[0].isFuture, false)
  assert.equal(cells[0].level, 4, 'the window peak is the darkest band')
  assert.equal(cells[1].isGap, true, 'an idle day stays a gap, not a zero')
  assert.equal(cells[1].isFuture, true, 'a day after today is future, not a hatched gap')
  // 2026-12-29 is a Tuesday, so a window starting there gets one blank column.
  const shifted = buildCells([usage('2026-12-29')], '2026-12-29')
  assert.equal(shifted.length, 2)
  assert.equal(shifted[0].date, 'pad-0')
  assert.equal(shifted[1].weekday, 1)
})

test('every dashboard item routes to a functional page', () => {
  const base = { date: '2026-12-30', title: 'x' } as DashboardItem
  assert.equal(itemRoute({ ...base, kind: 'reading_run', id: 'r 1' }), '/platform/reading?run_id=r%201')
  assert.equal(itemRoute({ ...base, kind: 'chat_session', id: 's-1' }), '/platform/chat/s-1')
  assert.equal(itemRoute({ ...base, kind: 'agent_session', id: 'a-1' }), '/platform/agent?session=a-1')
  assert.equal(
    itemRoute({ ...base, kind: 'document', id: 'k-1', knowledge_base_id: 'kb-1' }),
    '/platform/knowledge-bases/kb-1?knowledge_id=k-1',
  )
  assert.equal(itemRoute({ ...base, kind: 'document', id: 'k-1' }), '/platform/knowledge-bases')
  assert.equal(itemRoute({ ...base, kind: 'review_card', id: 'c-1' }), '/platform/review?tab=cards&card=c-1')
})

test('itemModule maps kinds onto the locked module colours', () => {
  assert.equal(itemModule({ kind: 'review_session' } as DashboardItem), 'review')
  assert.equal(itemModule({ kind: 'document' } as DashboardItem), 'knowledge')
  assert.equal(itemModule({ kind: 'agent_session' } as DashboardItem), 'agent')
})
