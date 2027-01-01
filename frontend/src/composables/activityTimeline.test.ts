import assert from 'node:assert/strict'
import test from 'node:test'
import {
  TIMELINE_BRANCH_LIMIT,
  TIMELINE_LANE_KEY,
  activityTimelineNodes,
  buildTimelineGraph,
  groupChildren,
  timelineCommits,
  timelineCountKey,
  timelineExpandable,
  timelineHidden,
  timelineRoute,
  timelineRowSvg,
  timelineTone,
} from './activityTimeline.ts'
import { graphLaneX } from './gitGraph.ts'
import type { TimelineNode } from '@/api/dashboard'
import type { ActivityEvent } from './landingBoard.ts'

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

test('没有材料归属的动作全排在总线上，一条线串到底', () => {
  const graph = buildTimelineGraph([
    node('document:d-1', { at: '2026-12-27T12:00:00Z' }),
    node('chat_session:c-1', { module: 'chat', kind: 'chat_session', at: '2026-12-27T11:00:00Z' }),
    node('document:d-2', { at: '2026-12-27T10:00:00Z' }),
    node('chat_session:c-2', { module: 'chat', kind: 'chat_session', at: '2026-12-27T09:00:00Z' }),
  ])
  assert.deepEqual(graph.lanes, ['ingest', 'chat'], '图例仍按后端模块顺序列')
  assert.deepEqual(graph.days[0].rows.map((row) => row.graph.lane), [0, 0, 0, 0])
  assert.equal(graph.laneCount, 1)
  assert.deepEqual(graph.branches, [])
  assert.equal(graph.branchOverflow, 0)
  assert.deepEqual(
    Object.values(TIMELINE_LANE_KEY),
    ['review', 'reading', 'knowledge', 'chat', 'agent', 'skills'],
    '后端模块名与前端 token 键的映射不能漂',
  )
})

test('同一件材料的动作分出支线：起点接分叉处，末端并回总线', () => {
  const nodes = [
    node('document:d-9', { at: '2026-12-27T12:00:00Z' }),
    node('chat_session:c-1', {
      module: 'chat', kind: 'chat_session', thread_id: 'd-1', thread_title: '退款制度',
      at: '2026-12-27T11:00:00Z',
    }),
    node('reading_run:r-1', {
      module: 'reading', kind: 'reading_run', thread_id: 'd-1', thread_title: '退款制度',
      at: '2026-12-27T10:00:00Z',
    }),
    node('document:d-1', { thread_id: 'd-1', thread_title: '退款制度', at: '2026-12-27T09:00:00Z' }),
    node('document:d-0', { at: '2026-12-27T08:00:00Z' }),
  ]
  const graph = buildTimelineGraph(nodes)
  const rows = graph.days[0].rows

  assert.deepEqual(rows.map((row) => row.graph.lane), [0, 1, 1, 1, 0], '支线占 1 道，总线让到 0 道')
  assert.equal(graph.laneCount, 2)
  assert.deepEqual(
    timelineCommits(nodes).map((commit) => [commit.refs[0], commit.parents]),
    [
      ['trunk', ['document:d-0']],
      ['d-1', ['reading_run:r-1']],
      ['d-1', ['document:d-1']],
      ['d-1', ['document:d-0']],
      ['trunk', []],
    ],
    '支线第一个动作的父落在当时的总线节点上，这就是分叉；后来那条总线动作从分叉点继续',
  )
  assert.deepEqual(graph.branches.map((branch) => [branch.key, branch.title, branch.module, branch.count]),
    [['d-1', '退款制度', 'ingest', 3]], '支线色跟这条线上最早的动作（入库），不是跟后来的问答')
  assert.deepEqual(rows[4].graph.converging, [1], '最老那行把支线并回总线')
  assert.equal(rows[0].graph.color, 'var(--wr-activity-trunk, #9b9a97)', '总线是中性灰')
  assert.equal(rows[1].graph.color, 'var(--wr-mod-knowledge, #07c05f)', '支线用材料来源模块的颜色')
})

test('最新动作落在支线上时，总线仍然占最左道', () => {
  const nodes = [
    node('reading_run:r-1', {
      module: 'reading', kind: 'reading_run', thread_id: 'd-1', thread_title: '退款制度',
      at: '2026-12-27T13:00:00Z',
    }),
    node('review_session:rs-1', {
      module: 'review', kind: 'review_session', at: '2026-12-27T12:00:00Z',
    }),
    node('document:d-1', { thread_id: 'd-1', thread_title: '退款制度', at: '2026-12-27T11:00:00Z' }),
    node('document:d-0', { at: '2026-12-27T10:00:00Z' }),
  ]
  const graph = buildTimelineGraph(nodes)
  const rows = graph.days[0].rows

  assert.deepEqual(rows.map((row) => row.graph.lane), [1, 0, 1, 0], '总线换回 0 道，支线让到右边')
  assert.equal(graph.laneCount, 2)
  assert.equal(rows[0].graph.color, 'var(--wr-mod-knowledge, #07c05f)', '支线色跟着材料的来源动作（入库那支绿），不是后来的问答紫')
  assert.equal(rows[1].graph.color, 'var(--wr-activity-trunk, #9b9a97)')
  assert.equal(rows[3].graph.color, 'var(--wr-activity-trunk, #9b9a97)', '汇合的总线节点跟总线色，不跟并进来的支线色')
  assert.deepEqual(rows[3].graph.converging, [1], '支线从右边并回总线')
  const svg = timelineRowSvg(rows[3], graph, '#141414')
  assert.equal(svg.nodeX, graphLaneX(0), '汇合节点落在总线泳道')
  assert.ok(
    svg.segments.some((seg) => seg.color === 'var(--wr-mod-knowledge, #07c05f)' && seg.d.includes('C')),
    '支线用曲线并回总线，颜色仍是支线色',
  )
  assert.ok(
    svg.segments.some((seg) => seg.color === 'var(--wr-activity-trunk, #9b9a97)' && seg.d.startsWith('M 12 0')),
    '总线在换号后仍画在 0 道',
  )
})

test('支线只开给动过两次以上的材料，且数量有上限', () => {
  const nodes: TimelineNode[] = []
  // 8 件材料各两条动作，外加一件只有一条动作的。
  for (let t = 0; t < 8; t += 1) {
    nodes.push(node(`document:t-${t}-1`, { thread_id: `t-${t}`, thread_title: `材料 ${t}`, at: `2026-12-27T1${t % 10}:00:00Z` }))
    nodes.push(node(`document:t-${t}-0`, { thread_id: `t-${t}`, at: `2026-12-26T1${t % 10}:00:00Z` }))
  }
  nodes.push(node('document:solo', { thread_id: 'solo', thread_title: '只碰了一次', at: '2026-12-27T23:00:00Z' }))
  const graph = buildTimelineGraph(nodes)

  assert.equal(graph.branches.length, TIMELINE_BRANCH_LIMIT, `一屏最多 ${TIMELINE_BRANCH_LIMIT} 条支线`)
  assert.ok(!graph.branches.some((branch) => branch.key === 'solo'), '单次动作为材料单开一线是噪声')
  assert.equal(graph.branchOverflow, 3, '没开成线的 3 件材料（含只碰一次那件）都算并回总线')
  assert.ok(graph.days.every((day) => day.rows.length > 0))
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

test('抽屉的日明细事件翻成活动页同构节点：支线、状态与本地日期都在', () => {
  const events: ActivityEvent[] = [
    {
      id: 'chat_session:h1', kind: 'chat_session', module: 'chat', at: '2026-12-31T13:00:00',
      title: 'Chat', path: '/platform/chat/h1', count: 2, threadId: 'd-1', threadTitle: '退款制度',
    },
    {
      id: 'review_session:s1', kind: 'review_session', module: 'review', at: '2026-12-31T09:30:00',
      title: '今日复习', path: '/platform/review', badge: 'completed', count: 4,
    },
    {
      id: 'review_card:c1', kind: 'review_card', module: 'review', at: '2026-12-31T09:00:00',
      title: 'Q1', path: '/platform/review?tab=cards&card=c1', badge: 'fuzzy',
    },
    {
      id: 'skill_usage:grill#0', kind: 'skill_usage', module: 'skills', at: '2026-12-31T09:45:00',
      title: 'grill', path: '/platform/skills', threadId: 'd-1', threadTitle: '退款制度',
    },
  ]
  const byId = new Map(activityTimelineNodes(events).map((item) => [item.id, item]))
  assert.equal(byId.get('chat_session:h1')?.module, 'chat')
  assert.equal(byId.get('skill_usage:grill#0')?.module, 'skill')
  assert.equal(byId.get('review_session:s1')?.status, 'completed')
  assert.equal(byId.get('review_card:c1')?.sub, 'fuzzy')
  assert.equal(byId.get('review_card:c1')?.status, undefined, '评分是 sub，不是状态')
  assert.equal(byId.get('chat_session:h1')?.thread_id, 'd-1')
  assert.equal(byId.get('skill_usage:grill#0')?.thread_title, '退款制度')
  assert.equal(byId.get('chat_session:h1')?.date, '2026-12-31', '日期取本地日历日，与活动页分隔行口径一致')
  assert.equal(byId.get('review_session:s1')?.count, 4)
})

test('抽屉节点进同一张总线+支线图：同一件材料两边走同一条线', () => {
  const events: ActivityEvent[] = [
    {
      id: 'chat_session:h1', kind: 'chat_session', module: 'chat', at: '2026-12-31T13:00:00',
      title: 'Chat', path: '/platform/chat/h1', threadId: 'd-1', threadTitle: '退款制度',
    },
    {
      id: 'review_session:s1', kind: 'review_session', module: 'review', at: '2026-12-31T12:00:00',
      title: '今日复习', path: '/platform/review', badge: 'completed',
    },
    {
      id: 'document:d-1', kind: 'document', module: 'knowledge', at: '2026-12-31T08:00:00',
      title: 'Doc', path: '/platform/knowledge-bases/kb-1?knowledge_id=d-1', threadId: 'd-1', threadTitle: '退款制度',
    },
  ]
  const graph = buildTimelineGraph(activityTimelineNodes(events))
  const rows = graph.days[0].rows
  assert.deepEqual(rows.map((row) => row.graph.lane), [1, 0, 1], '支线 1 道，总线钉回 0 道')
  assert.deepEqual(graph.branches.map((branch) => [branch.key, branch.title, branch.module]),
    [['d-1', '退款制度', 'ingest']])
  assert.equal(graph.days[0].date, '2026-12-31')
})

test('状态色分档：好/警示/坏/中性', () => {
  assert.equal(timelineTone('finished'), 'good')
  assert.equal(timelineTone('fuzzy'), 'warn')
  assert.equal(timelineTone('failed'), 'bad')
  assert.equal(timelineTone(undefined), 'plain')
  assert.equal(timelineTone('unknown-code'), 'plain')
})
