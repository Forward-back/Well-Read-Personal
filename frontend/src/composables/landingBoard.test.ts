import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildCells,
  activityLinkPath,
  activityShapePath,
  buildActivityEvents,
  buildActivityExtras,
  buildActivityGraph,
  buildQueueRows,
  buildRiskRows,
  buildRunRows,
  buildWeekReading,
  QUEUE_ROW_LIMIT,
  RISK_ROW_LIMIT,
  dayMarks,
  dayTotal,
  itemModule,
  itemRoute,
  levelOf,
  moduleColor,
  startOfWeekMs,
} from './landingBoard.ts'
import type { DailyUsage, DashboardItem, DayDetail } from '@/api/dashboard'
import type { ReadingHistoryItem } from '@/api/reading'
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

test('week window starts on Monday local time', () => {
  // 2026-12-31 是周四，本周起点应为 2026-12-28 周一 00:00
  const weekStart = startOfWeekMs(new Date('2026-12-31T15:30:00').getTime())
  assert.equal(new Date(weekStart).getDay(), 1)
  assert.equal(new Date(weekStart).getHours(), 0)
  assert.equal(weekStart, new Date('2026-12-28T00:00:00').getTime())
  // 周日归属于上一周（周一制）
  assert.equal(startOfWeekMs(new Date('2027-01-03T09:00:00').getTime()), new Date('2026-12-28T00:00:00').getTime())
})

test('week reading ignores runs from earlier weeks', () => {
  const weekStart = new Date('2026-12-28T00:00:00').getTime()
  const runs = [
    { id: 'old', title: '旧', updated_at: '2026-12-27T23:59:59', read_sections: 9, total_sections: 9 },
    { id: 'mon', title: '周一', updated_at: '2026-12-28T10:00:00', read_sections: 2, total_sections: 5 },
    { id: 'wed', title: '周三', updated_at: '2026-12-30T10:00:00', read_sections: 3, total_sections: 4 },
  ] as unknown as ReadingHistoryItem[]
  const week = buildWeekReading(runs, weekStart, t)
  assert.deepEqual([week.runs, week.sections, week.activeDays], [2, 5, 2])
  assert.equal(week.latestTitle, '周三')
  assert.equal(week.progress, '3/4')
  assert.equal(week.latestPath, '/platform/reading?run_id=wed')
  const empty = buildWeekReading([runs[0]], weekStart, t)
  assert.equal(empty.runs, 0)
  // A-form：本周无记录但历史有 run 时，卡片退到「上次那条」，不能空着。
  assert.equal(empty.inWeek, false)
  assert.equal(empty.latestTitle, '旧')
  assert.equal(empty.latestPath, '/platform/reading?run_id=old')
  assert.equal(empty.lastSeenAt, '2026-12-27T23:59:59')
  assert.equal(empty.progress, '9/9')
  const none = buildWeekReading([], weekStart, t)
  assert.equal(none.inWeek, false)
  assert.equal(none.latestTitle, 'welcomeHome.weekReading.none')
  assert.equal(none.latestPath, '/platform/reading')
  assert.equal(none.lastSeenAt, null)
})

test('run rows fill the card with the newest runs and flag the ones outside this week', () => {
  const weekStart = new Date('2026-12-28T00:00:00').getTime()
  const runs = [
    { id: 'a', title: 'A', updated_at: '2026-12-29T10:00:00', read_sections: 2, total_sections: 8 },
    { id: 'b', title: 'B', updated_at: '2026-12-30T10:00:00', read_sections: 3, total_sections: 4 },
    { id: 'c', title: 'C', updated_at: '2026-12-20T10:00:00', read_sections: 1, total_sections: 6 },
  ] as unknown as ReadingHistoryItem[]
  const rows = buildRunRows(runs, weekStart, 4)
  // 新的在前；本周的排完再用历史条补位，补进来的必须标 stale，视图才敢改文案。
  assert.deepEqual(rows.map((r) => [r.key, r.stale]), [['b', false], ['a', false], ['c', true]])
  assert.deepEqual([rows[0].read, rows[0].total, rows[0].path], [3, 4, '/platform/reading?run_id=b'])
  assert.deepEqual(buildRunRows([], weekStart), [])
  assert.equal(buildRunRows(runs, weekStart, 1)[0].key, 'b')
})

test('activity events follow time and skip objects the backend gives no clock for', () => {
  const detail = dayDetail({
    review: {
      cards: [
        { card_id: 'c1', question: 'Q1', rating: 'fuzzy', reviewed_at: '2026-12-31T09:00:00' },
        { card_id: 'c2', question: '无时间', rating: 'easy' } as never,
      ],
      sessions: [{ date: '2026-12-31', kind: 'review_session', id: 's1', title: '会话', count: 4 }],
      truncated: false,
    },
    reading: [{
      run_id: 'r1', title: 'Run', status: 'finished', steps: 3,
      sections: [
        { section_id: 's1', actions: 2, last_at: '2026-12-31T10:30:00' },
        { section_id: 's2', actions: 1, last_at: '2026-12-31T11:00:00' },
      ],
      notes: NOTES, annotations: [], annotations_truncated: false,
    }],
    knowledge: [{
      id: 'd1', title: 'Doc', knowledge_base_id: 'k1', parse_status: 'completed', chunks: 12,
      created_at: '2026-12-31T08:00:00',
    }],
    chats: [
      {
        session_id: 'h1', title: 'Chat', surface: 'chat', questions: 2, truncated: false,
        items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T13:00:00' }],
      },
      { session_id: 'h2', title: '无消息', surface: 'chat', questions: 0, items: [], truncated: false },
    ],
    skills: [{ skill_name: 'grill', count: 3, sessions: ['h1'] }],
  })
  const events = buildActivityEvents(detail)
  assert.deepEqual(
    events.map((e) => [e.module, e.kind, e.at]),
    [
      ['chat', 'chat_session', '2026-12-31T13:00:00'],
      ['reading', 'reading_run', '2026-12-31T11:00:00'],
      ['review', 'review_card', '2026-12-31T09:00:00'],
      ['knowledge', 'document', '2026-12-31T08:00:00'],
    ],
  )
  assert.equal(events[2].path, '/platform/review?tab=cards&card=c1')
  assert.equal(events[1].count, 3)
  assert.deepEqual(buildActivityEvents(null), [])
})

test('agent-surface conversations get their own lane kind', () => {
  const detail = dayDetail({
    chats: [{
      session_id: 'a1', title: 'Agent', surface: 'agent', questions: 1, truncated: false,
      items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T12:00:00' }],
    }],
  })
  const [event] = buildActivityEvents(detail)
  assert.deepEqual([event.module, event.kind], ['agent', 'agent_session'])
})

test('objects without a timestamp still show up as a summary', () => {
  const detail = dayDetail({
    review: {
      cards: [],
      sessions: [
        { date: '2026-12-31', kind: 'review_session', id: 's1', title: 'A' },
        { date: '2026-12-31', kind: 'review_session', id: 's2', title: 'B' },
      ],
      truncated: false,
    },
    skills: [{ skill_name: 'grill', count: 3, sessions: [] }, { skill_name: 'tdd', count: 2, sessions: [] }],
  })
  assert.deepEqual(buildActivityExtras(detail), [
    { key: 'extraSessions', module: 'review', count: 2, path: '/platform/review' },
    { key: 'extraSkills', module: 'skills', count: 5, path: '/platform/skills' },
  ])
  assert.deepEqual(buildActivityExtras(dayDetail()), [])
})

test('graph lanes stay in module order and mark the time gaps', () => {
  const events = buildActivityEvents(dayDetail({
    review: {
      cards: [{ card_id: 'c1', question: 'Q1', rating: 'fuzzy', reviewed_at: '2026-12-31T09:00:00' }],
      sessions: [],
      truncated: false,
    },
    reading: [{
      run_id: 'r1', title: 'Run', status: 'finished', steps: 3,
      sections: [{ section_id: 's1', actions: 1, last_at: '2026-12-31T11:00:00' }],
      notes: NOTES, annotations: [], annotations_truncated: false,
    }],
    knowledge: [{
      id: 'd1', title: 'Doc', knowledge_base_id: 'k1', parse_status: 'completed', chunks: 12,
      created_at: '2026-12-31T08:00:00',
    }],
    chats: [{
      session_id: 'h1', title: 'Chat', surface: 'chat', questions: 2, truncated: false,
      items: [{ message_id: 'm1', excerpt: 'e', created_at: '2026-12-31T13:00:00' }],
    }],
  }))
  const graph = buildActivityGraph(events)
  assert.deepEqual(graph.lanes, ['review', 'reading', 'knowledge', 'chat'])
  assert.deepEqual(
    graph.rows.map((r) => [r.lane, r.inFrom, r.gapBefore, r.railTo, r.railGap]),
    [
      [3, null, false, true, true], // 13:00 → 11:00 已过断档阈值
      [1, 3, true, true, true], // 11:00 → 09:00 同上
      [0, 1, true, true, false], // 09:00 → 08:00 在阈值内，竖线不断
      [2, 0, false, false, false],
    ],
  )
  assert.equal(graph.hidden, 0)
  assert.ok(graph.width > graph.lanes.length * 20)
  assert.equal(buildActivityGraph(events, 2).hidden, 2)
})

test('lane links are straight inside one lane and curved across lanes', () => {
  const events = buildActivityEvents(dayDetail({
    review: {
      cards: [
        { card_id: 'c1', question: 'A', rating: 'easy', reviewed_at: '2026-12-31T10:00:00' },
        { card_id: 'c2', question: 'B', rating: 'easy', reviewed_at: '2026-12-31T09:00:00' },
      ],
      sessions: [],
      truncated: false,
    },
  }))
  const graph = buildActivityGraph(events)
  const [first, second] = graph.rows
  assert.equal(first.inFrom, null)
  assert.equal(second.inFrom, 0)
  assert.equal(activityLinkPath(first), '')
  // 同车道：所有 x 坐标相同，三次曲线退化成竖线
  const link = activityLinkPath(second)
  const xs = link.match(/-?\d+(\.\d+)?/g)!.filter((_, i) => i % 2 === 0)
  assert.equal(new Set(xs).size, 1)
  assert.ok(link.startsWith('M'))
  assert.ok(link.includes('C'))
})

test('node shapes differ per event kind so colour is never the only cue', () => {
  const paths = (['review_card', 'reading_run', 'document', 'chat_session', 'agent_session'] as const)
    .map((kind) => activityShapePath(kind, 10, 15, 5))
  assert.equal(new Set(paths).size, 5)
  assert.ok(paths[0].includes('a 5 5'))
  assert.ok(paths[1].startsWith('M 10 10'))
})
