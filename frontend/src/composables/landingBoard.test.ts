import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildCells,
  buildActivityEvents,
  buildQueueRows,
  buildRiskRows,
  QUEUE_ROW_LIMIT,
  RISK_ROW_LIMIT,
  dayMarks,
  dayTotal,
  itemModule,
  itemRoute,
  levelOf,
  moduleColor,
} from './landingBoard.ts'
import type { DailyUsage, DashboardItem, DayDetail } from '@/api/dashboard'
import type { ReviewCard } from '@/api/review'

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

function dayDetail(over: Partial<DayDetail> = {}): DayDetail {
  return {
    date: '2026-12-31',
    zone: 'Asia/Shanghai',
    stats: usage('2026-12-31'),
    review: { cards: [], sessions: [], truncated: false },
    reading: [],
    knowledge: [],
    chats: [],
    skills: [],
    ...over,
  }
}

const NOTES = { questions: 0, conclusions: 0, terms: 0, contradictions: 0, self_tests: 0, feynman: 0, annotations: 0 }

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

const t = (key: string) => key

function card(id: string, over: Partial<ReviewCard> = {}): ReviewCard {
  return {
    id,
    question: `题干 ${id}`,
    answer: '',
    status: 'learning',
    group_id: 'g1',
    review_level: 2,
    stability: 4,
    forget_streak: 0,
    due_at: '2026-12-31T10:00:00Z',
    lapses: 0,
    review_count: 3,
    interval_days: 4,
    reps: 3,
    ...over,
  } as ReviewCard
}

test('risk rows keep only backend-flagged cards, severe first, capped', () => {
  const rows = buildRiskRows([
    card('ok', { vulnerability: 'observe' }),
    card('warn1', { vulnerability: 'warning', due_at: '2027-01-02T00:00:00Z' }),
    card('sev1', { vulnerability: 'severe', vulnerability_reason: '', due_at: '2027-01-05T00:00:00Z' }),
    card('sev2', { vulnerability: 'severe', due_at: '2027-01-01T00:00:00Z' }),
    card('none'),
  ], t)
  assert.deepEqual(rows.map((r) => r.key), ['sev2', 'sev1', 'warn1'])
  assert.equal(rows[0].severe, true)
  // 后端没给原因时用文案兜底，不让副信息空着
  assert.equal(rows[1].reason, 'welcomeHome.risk.fallback')
  assert.equal(rows[0].path, '/platform/review?card=sev2')
  assert.equal(buildRiskRows(Array.from({ length: 9 }, (_, i) => card(`c${i}`, { vulnerability: 'warning' })), t).length, RISK_ROW_LIMIT)
})

test('queue rows sort by due time and pass the review level through', () => {
  const rows = buildQueueRows([
    card('late', { due_at: '2027-01-09T00:00:00Z', review_level: 4 }),
    card('soon', { due_at: '2026-12-31T06:00:00Z', review_level: 0 }),
  ], 5)
  assert.deepEqual(rows.map((r) => [r.key, r.level]), [['soon', 0], ['late', 4]])
  assert.equal(buildQueueRows(Array.from({ length: 8 }, (_, i) => card(`q${i}`)), QUEUE_ROW_LIMIT).length, QUEUE_ROW_LIMIT)
})

test('activity events put every object on the clock and carry its material thread', () => {
  const detail = dayDetail({
    review: {
      cards: [
        { card_id: 'c1', question: 'Q1', rating: 'fuzzy', reviewed_at: '2026-12-31T09:00:00', thread_id: 'k-1', thread_title: '退款制度' },
        { card_id: 'c2', question: '无时间', rating: 'easy' } as never,
      ],
      sessions: [
        {
          date: '2026-12-31', kind: 'review_session', id: 's1', title: '今日复习', status: 'completed', count: 4,
          at: '2026-12-31T09:30:00', thread_id: 'k-1', thread_title: '退款制度',
        },
        { date: '2026-12-31', kind: 'review_session', id: 's2', title: '无时间会话' },
      ],
      truncated: false,
    },
    reading: [{
      run_id: 'r1', title: 'Run', status: 'finished', steps: 3, at: '2026-12-31T11:00:00',
      thread_id: 'k-1', thread_title: '退款制度',
      sections: [{ section_id: 's1', actions: 2, last_at: '2026-12-31T10:30:00' }],
      notes: NOTES, annotations: [], annotations_truncated: false,
    }],
    knowledge: [{
      id: 'd1', title: 'Doc', knowledge_base_id: 'k1', parse_status: 'completed', chunks: 12,
      created_at: '2026-12-31T08:00:00',
    }],
    chats: [
      {
        session_id: 'h1', title: 'Chat', surface: 'chat', questions: 2, truncated: false,
        at: '2026-12-31T13:00:00', thread_id: 'k-1', thread_title: '退款制度',
        items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T12:00:00' }],
      },
      { session_id: 'h2', title: '无消息', surface: 'chat', questions: 0, items: [], truncated: false },
      { session_id: 'a1', title: 'Agent', surface: 'agent', questions: 1, items: [], truncated: false, at: '2026-12-31T12:30:00' },
    ],
    skills: [
      {
        skill_name: 'grill', count: 2, sessions: ['h1'],
        calls: [
          { at: '2026-12-31T09:45:00', session_id: 'h1', thread_id: 'k-1', thread_title: '退款制度' },
          { at: '2026-12-31T09:50:00', session_id: 'h1' },
        ],
      },
      { skill_name: 'tdd', count: 1, sessions: [], calls: [] },
    ],
  })
  const events = buildActivityEvents(detail)
  assert.deepEqual(
    events.map((e) => [e.kind, e.module, e.at]),
    [
      ['chat_session', 'chat', '2026-12-31T13:00:00'],
      ['agent_session', 'agent', '2026-12-31T12:30:00'],
      ['reading_run', 'reading', '2026-12-31T11:00:00'],
      ['skill_usage', 'skills', '2026-12-31T09:50:00'],
      ['skill_usage', 'skills', '2026-12-31T09:45:00'],
      ['review_session', 'review', '2026-12-31T09:30:00'],
      ['review_card', 'review', '2026-12-31T09:00:00'],
      ['document', 'knowledge', '2026-12-31T08:00:00'],
    ],
  )
  const byKind = (kind: string, index = 0) =>
    events.filter((e) => e.kind === kind)[index]
  assert.deepEqual([byKind('review_session').threadId, byKind('review_session').count], ['k-1', 4])
  assert.equal(byKind('review_session').path, '/platform/review')
  assert.deepEqual([byKind('skill_usage').threadId, byKind('skill_usage').threadTitle], [undefined, undefined])
  assert.deepEqual([byKind('skill_usage', 1).threadId, byKind('skill_usage', 1).threadTitle], ['k-1', '退款制度'])
  assert.equal(byKind('skill_usage', 1).id, 'skill_usage:grill#0')
  // 文档就是自己的材料：后端没给 thread 时前端也按自身补齐，下游动作才能挂上来。
  assert.deepEqual([byKind('document').threadId, byKind('document').threadTitle], ['d1', 'Doc'])
  assert.equal(byKind('agent_session').path, '/platform/agent?session=a1')
  assert.deepEqual(byKind('review_card').path, '/platform/review?tab=cards&card=c1')
  // 缺时刻的对象被跳过，不再伪装成汇总项。
  assert.ok(!events.some((e) => e.id === 'review_session:s2' || e.id === 'review_card:c2' || e.id === 'chat_session:h2' || e.title === 'tdd'))
  assert.deepEqual(buildActivityEvents(null), [])
})

test('reading runs and conversations fall back to their last action when at is missing', () => {
  const detail = dayDetail({
    reading: [{
      run_id: 'r1', title: 'Run', status: 'finished', steps: 3,
      sections: [
        { section_id: 's1', actions: 2, last_at: '2026-12-31T10:30:00' },
        { section_id: 's2', actions: 1, last_at: '2026-12-31T11:00:00' },
      ],
      notes: NOTES, annotations: [], annotations_truncated: false,
    }],
    chats: [{
      session_id: 'h1', title: 'Chat', surface: 'chat', questions: 1, truncated: false,
      items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T13:00:00' }],
    }],
  })
  const events = buildActivityEvents(detail)
  assert.deepEqual(events.map((e) => e.at), ['2026-12-31T13:00:00', '2026-12-31T11:00:00'])
  assert.equal(events[0].path, '/platform/chat/h1')
})

test('agent conversations get their own lane kind and route', () => {
  const detail = dayDetail({
    chats: [{
      session_id: 'a1', title: 'Agent', surface: 'agent', questions: 1, truncated: false,
      items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T12:00:00' }],
    }],
  })
  const [event] = buildActivityEvents(detail)
  assert.deepEqual([event.module, event.kind, event.path], ['agent', 'agent_session', '/platform/agent?session=a1'])
})
