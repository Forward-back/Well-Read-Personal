import assert from 'node:assert/strict'
import test from 'node:test'
import {
  TIMELINE_LANE_KEY,
  buildTimelineGraph,
  groupChildren,
  timelineBranchColors,
  timelineCommits,
  timelineCountKey,
  timelineExpandable,
  timelineHidden,
  timelineRoute,
  timelineRowSvg,
  timelineTone,
} from './activityTimeline.ts'
import { graphLaneX, graphWidth } from './gitGraph.ts'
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

test('泳道按后端模块顺序排，同模块连成一条线，空出来的泳道会被复用', () => {
  const graph = buildTimelineGraph([
    node('document:d-1', { at: '2026-12-27T12:00:00Z' }),
    node('chat_session:c-1', { module: 'chat', kind: 'chat_session', at: '2026-12-27T11:00:00Z' }),
    node('document:d-2', { at: '2026-12-27T10:00:00Z' }),
    node('chat_session:c-2', { module: 'chat', kind: 'chat_session', at: '2026-12-27T09:00:00Z' }),
  ])
  assert.deepEqual(graph.lanes, ['ingest', 'chat'])
  assert.deepEqual(graph.days[0].rows.map((row) => row.graph.lane), [0, 1, 0, 1])
  assert.equal(graph.laneCount, 2)
  assert.equal(graph.width, graphWidth(2))
  assert.deepEqual(
    Object.values(TIMELINE_LANE_KEY),
    ['review', 'reading', 'knowledge', 'chat', 'agent', 'skills'],
    '后端模块名与前端 token 键的映射不能漂',
  )
  assert.equal(timelineBranchColors(['ingest'])['ingest'], 'var(--wr-mod-knowledge, #07c05f)')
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
  assert.deepEqual(timelineCommits(nodes).map((commit) => commit.id), ['reading_run:r-1'])
  assert.deepEqual([...groupChildren(nodes).keys()], ['reading_run:r-1'])
  assert.equal(groupChildren(nodes).get('reading_run:r-1')?.length, 1)
})

test('跨天分行，日期分组不改变泳道', () => {
  const graph = buildTimelineGraph([
    node('document:d-3', { at: '2026-12-27T12:00:00Z', date: '2026-12-27' }),
    node('document:d-2', { at: '2026-12-27T11:00:00Z', date: '2026-12-27' }),
    node('document:d-1', { at: '2026-12-26T11:00:00Z', date: '2026-12-26' }),
  ])
  assert.deepEqual(graph.days.map((day) => [day.date, day.rows.length, day.total]), [
    ['2026-12-27', 2, 2],
    ['2026-12-26', 1, 1],
  ])
  assert.deepEqual(graph.days.flatMap((day) => day.rows.map((row) => row.graph.lane)), [0, 0, 0])
})

test('limit 只截对象行并报告剩余', () => {
  const nodes = Array.from({ length: 5 }, (_, i) => node(`document:d-${i}`, {
    at: `2026-12-27T0${5 - i}:00:00Z`,
  }))
  nodes.push(node('document:d-0/0/c-1', { kind: 'chunk', parent_id: 'document:d-0' }))
  const graph = buildTimelineGraph(nodes, 3)
  assert.equal(graph.days[0].rows.length, 3)
  assert.equal(timelineHidden(nodes, 3), 2)
})

test('每行的节点横坐标落在自己的泳道上', () => {
  const graph = buildTimelineGraph([
    node('chat_session:c-1', { module: 'chat', kind: 'chat_session' }),
    node('document:d-1'),
  ])
  for (const day of graph.days) {
    for (const row of day.rows) {
      const svg = timelineRowSvg(row, graph, '#141414')
      assert.equal(svg.nodeX, graphLaneX(row.graph.lane))
      assert.equal(svg.nodes[0]?.stroke, '#141414')
      // 原型只在有活跃上游泳道时画线段
      assert.equal(svg.segments.length > 0, row.graph.top.some((slot) => slot != null))
    }
  }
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

test('状态色分档：好/警示/坏/中性', () => {
  assert.equal(timelineTone('finished'), 'good')
  assert.equal(timelineTone('fuzzy'), 'warn')
  assert.equal(timelineTone('failed'), 'bad')
  assert.equal(timelineTone(undefined), 'plain')
  assert.equal(timelineTone('unknown-code'), 'plain')
})
