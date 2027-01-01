/**
 * Git-graph 泳道图几何：算法与绘制常量逐条复刻原型
 * `docs/02-需求与设计/05-首页看板/index.html`（提交时间线 · git-graph style）。
 *
 * 只放纯函数与常量，不碰响应式，也不产 HTML 字符串——组件拿结构化图元自己渲染，
 * 单测（`gitGraph.test.ts`）才能直接断言路径与节点。
 *
 * 与原型一致的地方（改动需同步原型口径）：
 * - 行高 30、泳道间距 14、左内缩 12、线宽 2、`X(i) = 12 + i * 14`
 * - 泳道分配：active-lane 槽位数组单遍扫描，`lanes[i]` = 该泳道下一个期望出现的 id
 * - 绘制：穿行直线、本泳道上/下半线、汇入三次贝塞尔（控制点在 h*0.25）、
 *   出弯贝塞尔（控制点在 h*0.75）、合并空心环 r5 / 2.4 描边、普通实心点 r4.6 / 1.2 描边、
 *   HEAD 外圈光环 r8 / 0.45 透明度、r11 透明热区
 */

/** 原型 `ROW_H`：一行的高度。 */
export const GRAPH_ROW_H = 30
/** 原型 `STEP`：相邻泳道的水平间距。 */
export const GRAPH_STEP = 14
/** 原型 `PAD_L`：第一条泳道距 SVG 左边的内缩。 */
export const GRAPH_PAD_L = 12
/** 原型 `PALETTE[0]`：拿不到泳道色时的兜底线色。 */
export const GRAPH_FALLBACK_COLOR = '#569cd6'

/** 原型里一条「提交」的最小输入形状；WellRead 侧由活动节点映射而来。 */
export interface GraphCommit {
  /** 唯一 id，父引用也用它（原型的短 hash）。 */
  id: string
  /** 所属分支名（WellRead 用模块键），决定泳道色与徽章。 */
  refs: string[]
  /** 父节点，第一项是主线延续（WellRead 用同模块里更近的那条）。 */
  parents: string[]
}

export interface GraphRow {
  commit: GraphCommit
  /** 本行节点所在泳道。 */
  lane: number
  /** 在本行收敛汇入的其它泳道（画汇入贝塞尔）。 */
  converging: number[]
  /** 本行向其它泳道分出去的父线（画出弯贝塞尔）。 */
  mergeOut: number[]
  /** 本行开始时的槽位快照（决定哪些泳道要画线穿过本行）。 */
  top: (string | null)[]
  /** 与 `top` 同下标的泳道色快照。 */
  topC: (string | undefined)[]
  /** 本行泳道色。 */
  color: string
  /** 上方是否有线连进本行节点。 */
  hasTop: boolean
  isMerge: boolean
  isHead: boolean
}

export interface GraphSegment {
  d: string
  color: string
  width: number
}

export interface GraphNode {
  cx: number
  cy: number
  r: number
  fill: string
  stroke: string
  strokeWidth: number
  opacity?: number
}

export interface RowSvg {
  width: number
  height: number
  segments: GraphSegment[]
  nodes: GraphNode[]
  /** 节点横坐标，热区与外部定位都用它。 */
  nodeX: number
}

/** 原型 `X(i)`：泳道 i 的横坐标。 */
export const graphLaneX = (lane: number): number => GRAPH_PAD_L + lane * GRAPH_STEP

/** 原型 `W`：整列宽度，至少留 4 条泳道的位置。 */
export const graphWidth = (laneCount: number): number =>
  Math.max(laneCount + 1, 4) * GRAPH_STEP + GRAPH_PAD_L

/**
 * 原型 `assignLanes`：按 git log 顺序（新→旧）单遍分配泳道，O(n)。
 *
 * @param branchColors 分支名 → 颜色（原型的 `BRANCH_COLORS`，WellRead 传模块色）
 * @param palette 无分支色时的轮转调色板（原型的 `PALETTE`）
 * @param options.pinLaneZero 命中该分支名的提交优先用 0 道，其它提交新开道时跳过 0 道
 *   （WellRead 用它把时间总线钉在原型 main 的最左道；不传则保持原型行为）
 */
export function assignLanes(
  commits: GraphCommit[],
  branchColors: Record<string, string> = {},
  palette: string[] = [GRAPH_FALLBACK_COLOR, '#ce9178', '#b5cea8', '#9cdcdc', '#c586c0', '#e5a06a'],
  options: { pinLaneZero?: string } = {},
): { rows: GraphRow[]; laneCount: number } {
  const pinnedRef = options.pinLaneZero
  const lanes: (string | null)[] = pinnedRef ? [null] : []
  const laneColors: (string | undefined)[] = pinnedRef ? [undefined] : []
  let paletteIdx = 0
  const byId = new Map(commits.map((commit) => [commit.id, commit]))
  const pinned = (commit?: GraphCommit): boolean =>
    Boolean(pinnedRef && commit && commit.refs.includes(pinnedRef))

  const colorOf = (commit?: GraphCommit): string => {
    if (commit) {
      for (const ref of commit.refs) {
        if (branchColors[ref]) return branchColors[ref]
      }
    }
    const next = palette[paletteIdx % palette.length]
    paletteIdx += 1
    return next ?? GRAPH_FALLBACK_COLOR
  }

  const allocLane = (commit?: GraphCommit): number => {
    let idx: number
    if (pinned(commit) && lanes[0] === null) {
      idx = 0
    } else {
      // 0 道留给被钉住的分支，其它提交从 1 道起找空槽。
      idx = lanes.indexOf(null, pinnedRef ? 1 : 0)
      if (idx === -1) {
        idx = lanes.length
        lanes.push(null)
        laneColors.push(undefined)
      }
    }
    laneColors[idx] = colorOf(commit)
    lanes[idx] = null
    return idx
  }

  const rows: GraphRow[] = []
  for (let index = 0; index < commits.length; index += 1) {
    const commit = commits[index]
    const top = lanes.slice()
    const topC = laneColors.slice()
    const inLanes: number[] = []
    for (let i = 0; i < lanes.length; i += 1) {
      if (lanes[i] === commit.id) inLanes.push(i)
    }
    if (!inLanes.length) inLanes.push(allocLane(commit))
    const my = inLanes[0]
    const converging = inLanes.slice(1)
    // 并入的泳道在此收敛，槽位释放
    for (const i of converging) lanes[i] = null
    const parents = commit.parents
    lanes[my] = parents[0] ?? null
    const mergeOut: number[] = []
    for (let k = 1; k < parents.length; k += 1) {
      let j = lanes.indexOf(parents[k])
      if (j === -1) j = allocLane(byId.get(parents[k]))
      lanes[j] = parents[k]
      mergeOut.push(j)
    }
    rows.push({
      commit,
      lane: my,
      converging,
      mergeOut,
      top,
      topC,
      color: laneColors[my] ?? GRAPH_FALLBACK_COLOR,
      hasTop: top[my] === commit.id,
      isMerge: parents.length > 1,
      isHead: index === 0,
    })
  }

  return { rows, laneCount: lanes.length }
}

/**
 * 原型 `rowSvg`：把一行画成结构化图元。
 *
 * @param nodeStroke 节点描边色（原型是 `#141414`，亮色主题传画布色）
 * @param nodeFill 合并节点的空心底色（原型是页面底色 `#1e1e1e`）
 */
export function buildRowSvg(
  row: GraphRow,
  laneCount: number,
  options: { nodeStroke: string; nodeFill: string },
): RowSvg {
  const h = GRAPH_ROW_H
  const width = graphWidth(laneCount)
  const xm = graphLaneX(row.lane)
  const segments: GraphSegment[] = []
  const nodes: GraphNode[] = []

  for (let i = 0; i < row.top.length; i += 1) {
    if (row.top[i] == null) continue
    const color = row.topC[i] ?? GRAPH_FALLBACK_COLOR
    const x = graphLaneX(i)
    if (i === row.lane) {
      if (row.hasTop) segments.push({ d: `M ${x} 0 L ${x} ${h / 2}`, color, width: 2 })
      if (row.commit.parents.length) segments.push({ d: `M ${x} ${h / 2} L ${x} ${h}`, color, width: 2 })
    } else if (row.converging.includes(i)) {
      segments.push({
        d: `M ${x} 0 C ${x} ${h * 0.25} ${xm} ${h * 0.25} ${xm} ${h / 2}`,
        color,
        width: 2,
      })
    } else {
      segments.push({ d: `M ${x} 0 L ${x} ${h}`, color, width: 2 })
    }
  }

  for (const j of row.mergeOut) {
    const x = graphLaneX(j)
    segments.push({
      d: `M ${xm} ${h / 2} C ${xm} ${h * 0.75} ${x} ${h * 0.75} ${x} ${h}`,
      color: row.color,
      width: 2,
    })
  }

  if (row.isMerge) {
    nodes.push({ cx: xm, cy: h / 2, r: 5, fill: options.nodeFill, stroke: row.color, strokeWidth: 2.4 })
  } else {
    nodes.push({ cx: xm, cy: h / 2, r: 4.6, fill: row.color, stroke: options.nodeStroke, strokeWidth: 1.2 })
  }
  if (row.isHead) {
    nodes.push({ cx: xm, cy: h / 2, r: 8, fill: 'none', stroke: row.color, strokeWidth: 1, opacity: 0.45 })
  }

  return { width, height: h, segments, nodes, nodeX: xm }
}

/** 原型 `relTime`：刚刚 / N 分钟前 / N 小时前 / 昨天 / 前天 / N 天前（按日历日差）。 */
export function graphRelTime(
  value: number,
  labels: { now: string; minutes: string; hours: string; yesterday: string; twoDays: string; days: string },
  floor = 'hour12' as const,
): string {
  void floor
  const min = (Date.now() - value) / 60000
  if (min < 1) return labels.now
  if (min < 60) return labels.minutes.replace('{n}', String(Math.floor(min)))
  if (min < 60 * 24) return labels.hours.replace('{n}', String(Math.floor(min / 60)))
  const startOfDay = (time: number) => {
    const date = new Date(time)
    date.setHours(0, 0, 0, 0)
    return date.getTime()
  }
  const dayDiff = Math.round((startOfDay(Date.now()) - startOfDay(value)) / 86400000)
  if (dayDiff === 1) return labels.yesterday
  if (dayDiff === 2) return labels.twoDays
  return labels.days.replace('{n}', String(dayDiff))
}
