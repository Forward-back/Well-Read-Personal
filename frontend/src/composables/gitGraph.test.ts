import assert from 'node:assert/strict'
import test from 'node:test'
import {
  GRAPH_ROW_H,
  assignLanes,
  buildRowSvg,
  graphLaneX,
  graphRelTime,
  graphWidth,
  type GraphCommit,
} from './gitGraph.ts'

const commit = (id: string, parents: string[] = [], refs: string[] = []): GraphCommit => ({ id, parents, refs })
const OPTS = { nodeStroke: '#ffffff', nodeFill: '#141414' }

test('同一条分支的连续提交复用同一条泳道', () => {
  const { rows, laneCount } = assignLanes(
    [commit('a', ['b'], ['m']), commit('b', ['c'], ['m']), commit('c', [], ['m'])],
    { m: '#07c05f' },
  )
  assert.deepEqual(rows.map((row) => row.lane), [0, 0, 0])
  assert.equal(laneCount, 1)
  assert.equal(rows[0].color, '#07c05f', '分支色取自 refs，不按出现顺序轮转')
})

test('pinLaneZero 把主分支钉在 0 道，支线从 1 道起', () => {
  const commits = [
    commit('b1', ['b0'], ['topic']),
    commit('t1', ['t0'], ['main']),
    commit('b0', ['t0'], ['topic']),
    commit('t0', [], ['main']),
  ]
  const colors = { main: '#569cd6', topic: '#ce9178' }
  const pinned = assignLanes(commits, colors, undefined, { pinLaneZero: 'main' })
  assert.deepEqual(pinned.rows.map((row) => row.lane), [1, 0, 1, 0])
  const converge = pinned.rows[3]
  assert.deepEqual(converge.converging, [1], '支线从右边并回 0 道的总线')
  const svg = buildRowSvg(converge, pinned.laneCount, OPTS)
  assert.equal(svg.nodeX, graphLaneX(0), '汇合的总线节点留在 0 道')
  assert.ok(svg.segments.some((seg) => seg.color === '#ce9178' && seg.d.includes('C')), '支线曲线并回总线')
  const unpinned = assignLanes(commits, colors)
  assert.equal(unpinned.rows[0].lane, 0, '不传 pinLaneZero 时保持原型：首行拿 0 道')
})

test('合并提交另开泳道，两条泳道等同一个父提交时收敛', () => {
  const { rows } = assignLanes(
    [
      commit('m', ['a', 'b'], ['main']),
      commit('a', ['c'], ['main']),
      commit('b', ['c'], ['topic']),
      commit('c', [], ['main']),
    ],
    { main: '#569cd6', topic: '#ce9178' },
  )
  const byId = new Map(rows.map((row) => [row.commit.id, row]))
  assert.equal(byId.get('m')?.isMerge, true)
  assert.deepEqual(byId.get('m')?.mergeOut, [1])
  assert.equal(byId.get('b')?.lane, 1)
  assert.equal(byId.get('c')?.lane, 0, '汇合点落在左边那条')
  assert.deepEqual(byId.get('c')?.converging, [1])
})

test('节点是实心圆，HEAD 行外面再套一圈', () => {
  const { rows, laneCount } = assignLanes([commit('a', ['b'], ['m']), commit('b', [], ['m'])], { m: '#07c05f' })
  const svg = buildRowSvg(rows[0], laneCount, OPTS)
  assert.equal(svg.nodes.length, 2)
  assert.equal(svg.nodes[0]?.r, 4.6)
  assert.equal(svg.nodes[0]?.fill, '#07c05f')
  assert.equal(svg.nodes[0]?.stroke, OPTS.nodeStroke)
  assert.equal(svg.nodes[1]?.r, 8)
  assert.equal(svg.nodeX, graphLaneX(0))
  assert.equal(svg.height, GRAPH_ROW_H)
  assert.equal(svg.width, graphWidth(laneCount))
})

test('合并节点画空心圆，汇合行画收弯', () => {
  const { rows, laneCount } = assignLanes(
    [
      commit('m', ['a', 'b'], ['main']),
      commit('a', ['c'], ['main']),
      commit('b', ['c'], ['topic']),
      commit('c', [], ['main']),
    ],
    { main: '#569cd6', topic: '#ce9178' },
  )
  const byId = new Map(rows.map((row) => [row.commit.id, row]))
  const merge = buildRowSvg(byId.get('m')!, laneCount, OPTS)
  assert.equal(merge.nodes[0]?.fill, OPTS.nodeFill, '合并节点内部是画布色')
  assert.ok(merge.segments.some((seg) => seg.d.includes('C')), '出弯是曲线')
  const join = buildRowSvg(byId.get('c')!, laneCount, OPTS)
  assert.ok(join.segments.some((seg) => seg.d.startsWith('M') && seg.d.includes('C')), '汇入是曲线')
})

test('线段只画在已有泳道快照上：首行不画线，末行画入线那半段', () => {
  const { rows, laneCount } = assignLanes([commit('a', ['b'], ['m']), commit('b', [], ['m'])], { m: '#07c05f' })
  const x = graphLaneX(0)
  const head = buildRowSvg(rows[0], laneCount, OPTS)
  const tail = buildRowSvg(rows[1], laneCount, OPTS)
  // 原型即如此：首行没有上游快照（top 为空），下半段由下一行的 0→h/2 接上
  assert.deepEqual(head.segments, [])
  assert.deepEqual(tail.segments.map((seg) => seg.d), [`M ${x} 0 L ${x} ${GRAPH_ROW_H / 2}`])
})

test('泳道宽度与横坐标照原型公式', () => {
  assert.equal(graphLaneX(0), 12)
  assert.equal(graphLaneX(3), 12 + 3 * 14)
  assert.equal(graphWidth(1), 4 * 14 + 12, '不足 4 条泳道也按 4 条留位')
  assert.equal(graphWidth(6), 7 * 14 + 12)
})

test('相对时间按刚刚/分钟/小时/昨天/前天/天分档', () => {
  const labels = {
    now: 'now', minutes: '{n}m', hours: '{n}h', yesterday: 'yd', twoDays: '2yd', days: '{n}d',
  }
  const noon = () => {
    const date = new Date()
    date.setHours(12, 0, 0, 0)
    return date.getTime()
  }
  const day = 86400000
  assert.equal(graphRelTime(Date.now(), labels), 'now')
  assert.equal(graphRelTime(Date.now() - 5 * 60000, labels), '5m')
  assert.equal(graphRelTime(Date.now() - 3 * 3600000, labels), '3h')
  assert.equal(graphRelTime(noon() - day, labels), 'yd')
  assert.equal(graphRelTime(noon() - 2 * day, labels), '2yd')
  assert.equal(graphRelTime(noon() - 5 * day, labels), '5d')
})
