import assert from 'node:assert/strict'
import test from 'node:test'
import {
  TIMELINE_LANE_KEY,
  TIMELINE_ORDER,
  buildTimelineGraph,
  groupChildren,
  timelineCountKey,
  timelineExpandable,
  timelineHidden,
  timelineLaneMark,
  timelineLinkPath,
  timelineRoute,
  timelineShapePath,
} from './activityTimeline.ts'
import type { TimelineNode } from '@/api/dashboard'

function node(id: string, over: Partial<TimelineNode> = {}): TimelineNode {
  return {
    id,
    kind: 'document',
    module: 'ingest',
    title: '标题',
    at: '2026-12-27T10:00:00Z',
    date: '2026-12-27',
    ...over,
  }
}

test('车道顺序按固定表排，不按出现顺序', () => {
  const graph = buildTimelineGraph([
    node('skill_usage:u-1', { module: 'skill', kind: 'skill_usage' }),
    node('chat_session:c-1', { module: 'chat', kind: 'chat_session' }),
    node('review_session:rs-1', { module: 'review', kind: 'review_session' }),
  ])
  assert.deepEqual(graph.lanes, ['review', 'chat', 'skill'])
  assert.equal(graph.days[0].rows[0].lane, 2, '技能在最右')
  assert.equal(graph.days[0].rows[2].lane, 0, '复习在最左')
  assert.equal(graph.width, 3 * 22 + 11)
  assert.deepEqual(
    TIMELINE_ORDER.map((module) => TIMELINE_LANE_KEY[module]),
    ['review', 'reading', 'knowledge', 'chat', 'agent', 'skills'],
    '后端模块名与前端 token 键的映射不能漂',
  )
})

test('子事件不进图，只按父节点归档', () => {
  const nodes = [
    node('reading_run:r-1', { module: 'reading', kind: 'reading_run' }),
    node('reading_run:r-1/0/s-1', {
      module: 'reading', kind: 'reading_step', parent_id: 'reading_run:r-1',
    }),
  ]
  const graph = buildTimelineGraph(nodes)
  assert.equal(graph.days[0].rows.length, 1)
  assert.equal(graph.days[0].total, 1)
  assert.deepEqual([...groupChildren(nodes).keys()], ['reading_run:r-1'])
  assert.equal(groupChildren(nodes).get('reading_run:r-1')?.length, 1)
})

test('跨天分行并画断口，同天短间隔不断', () => {
  const nodes = [
    node('document:d-3', { at: '2026-12-27T12:00:00Z', date: '2026-12-27' }),
    node('document:d-2', { at: '2026-12-27T11:00:00Z', date: '2026-12-27' }),
    node('document:d-1', { at: '2026-12-26T11:00:00Z', date: '2026-12-26' }),
  ]
  const graph = buildTimelineGraph(nodes)
  assert.deepEqual(graph.days.map((day) => day.date), ['2026-12-27', '2026-12-26'])
  assert.equal(graph.days[0].rows[1].gapBefore, false, '同天 60 分钟不算断档')
  assert.equal(graph.days[0].rows[1].railGap, true, '跨天要留断口')
  assert.equal(graph.days[0].rows[1].railTo, true)
  assert.equal(graph.days[1].rows[0].railTo, false, '最后一行不再往下画竖线')
})

test('入线只从上一行的车道出发', () => {
  const nodes = [
    node('chat_session:c-2', { module: 'chat', kind: 'chat_session', at: '2026-12-27T11:00:00Z' }),
    node('review_session:rs-1', { module: 'review', kind: 'review_session', at: '2026-12-27T10:00:00Z' }),
  ]
  const graph = buildTimelineGraph(nodes)
  assert.equal(graph.days[0].rows[0].inFrom, null)
  assert.equal(timelineLinkPath(graph.days[0].rows[0]), '')
  assert.match(timelineLinkPath(graph.days[0].rows[1]), /^M 33 0 C/)
})

test('limit 截对象行并报告剩余', () => {
  const nodes = Array.from({ length: 5 }, (_, i) => node(`document:d-${i}`, {
    at: `2026-12-27T0${5 - i}:00:00Z`,
  }))
  nodes.push(node('document:d-0/0/c-1', { kind: 'chunk', parent_id: 'document:d-0' }))
  const graph = buildTimelineGraph(nodes, 3)
  assert.equal(graph.days[0].rows.length, 3)
  assert.equal(timelineHidden(nodes, 3), 2)
})

test('深链按 kind 走各功能页现有参数口径', () => {
  assert.equal(
    timelineRoute(node('document:k-1', { knowledge_base_id: 'kb-1' })),
    '/platform/knowledge-bases/kb-1?knowledge_id=k-1',
  )
  assert.equal(
    timelineRoute(node('chunk:k-1/0/ck-1', { kind: 'chunk', parent_id: 'document:k-1', knowledge_base_id: 'kb-1' })),
    '/platform/knowledge-bases/kb-1?knowledge_id=k-1',
  )
  assert.equal(timelineRoute(node('reading_run:r-1', { module: 'reading', kind: 'reading_run' })),
    '/platform/reading?run_id=r-1')
  assert.equal(
    timelineRoute(node('reading_run:r-1/0/s-1', { module: 'reading', kind: 'reading_step', parent_id: 'reading_run:r-1' })),
    '/platform/reading?run_id=r-1',
  )
  assert.equal(timelineRoute(node('chat_session:c-1', { module: 'chat', kind: 'chat_session' })),
    '/platform/chat/c-1')
  assert.equal(
    timelineRoute(node('chat_session:c-1/0/m-2', { module: 'chat', kind: 'question', parent_id: 'chat_session:c-1' })),
    '/platform/chat/c-1',
  )
  assert.equal(timelineRoute(node('review_card:ck-1', { module: 'review', kind: 'review_card' })),
    '/platform/review?tab=cards&card=ck-1')
  assert.equal(timelineRoute(node('document:d-1')), '/platform/knowledge-bases', '缺 kb id 时退回列表页')
})

test('计数文案与可展开集合', () => {
  assert.equal(timelineCountKey(node('reading_run:r-1', { module: 'reading', kind: 'reading_run' })),
    'welcomeActivity.countSteps')
  assert.equal(timelineCountKey(node('document:d-1')), 'welcomeActivity.countChunks')
  assert.equal(timelineCountKey(node('review_session:rs-1', { module: 'review', kind: 'review_session' })),
    'welcomeActivity.countCards')
  assert.equal(timelineCountKey(node('skill_usage:u-1', { module: 'skill', kind: 'skill_usage' })),
    'welcomeActivity.countTimes')
  assert.ok(timelineExpandable(node('chat_session:c-1', { module: 'chat', kind: 'chat_session' })))
  assert.ok(!timelineExpandable(node('chunk:d-1/0/ck-1', { kind: 'chunk', parent_id: 'document:d-1' })))
})

test('节点形状：对象实心、子事件半径更小', () => {
  const parent = node('document:d-1')
  const child = node('chunk:d-1/0/ck-1', { kind: 'chunk', parent_id: 'document:d-1' })
  assert.notEqual(timelineShapePath(parent, 11, 15), timelineShapePath(child, 11, 15))
  assert.match(timelineShapePath(parent, 11, 15), /^M /)
  assert.match(timelineLaneMark('review'), /^M /)
  assert.match(timelineLaneMark('agent'), /^M /)
})
