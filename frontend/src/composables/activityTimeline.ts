/**
 * 首页活动页的纯逻辑：把 `/dashboard/timeline` 的对象级节点喂给 git-graph 几何
 * （`gitGraph.ts`，复刻 `docs/02-需求与设计/05-首页看板/index.html`），
 * 并把展开出来的子事件排成行内明细。
 *
 * 映射口径：模块 = 分支（决定泳道色与徽章），对象 = 提交，
 * 同模块里更近的那条对象 = 父节点，所以每个模块是一条直线泳道；
 * 真正的汇入/出弯只在数据出现分叉时才会画出来，算法本身照原型保留。
 */
import { assignLanes, buildRowSvg, graphWidth, type GraphCommit, type GraphRow, type RowSvg } from './gitGraph'
import { moduleColor, type ModuleKey } from './landingBoard'
import type { TimelineModule, TimelineNode } from '@/api/dashboard'

/** 后端模块 → 前端车道色 token 的键（`knowledge` / `skills` 是既有 token 名）。 */
export const TIMELINE_LANE_KEY: Record<TimelineModule, ModuleKey> = {
  review: 'review',
  reading: 'reading',
  ingest: 'knowledge',
  chat: 'chat',
  agent: 'agent',
  skill: 'skills',
}

/** 分支色表：模块键 → 颜色 token 解析结果，等价于原型的 `BRANCH_COLORS`。 */
export function timelineBranchColors(modules: TimelineModule[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const module of modules) out[module] = moduleColor(TIMELINE_LANE_KEY[module])
  return out
}

/** 一屏先给这么多行，剩下的按「展开更多」放开截断（原型没有截断，这是我们的一屏约束）。 */
export const TIMELINE_ROW_LIMIT = 60

export interface TimelineRow {
  node: TimelineNode
  graph: GraphRow
}

export interface TimelineDay {
  date: string
  rows: TimelineRow[]
  /** 当天对象节点数（不含展开出来的子事件）。 */
  total: number
}

export interface TimelineGraph {
  days: TimelineDay[]
  /** 出现过的模块，按固定顺序，图例与分支色表都用它。 */
  lanes: TimelineModule[]
  laneCount: number
  width: number
}

/**
 * 对象节点 → 原型的提交序列（新→旧）。子事件不进图，它们渲染在父行的展开明细里。
 * 每个模块的父引用指向同模块里更靠后（更早发生）的那条，构成直线泳道。
 */
export function timelineCommits(nodes: TimelineNode[]): GraphCommit[] {
  const objects = nodes.filter((node) => !node.parent_id)
  const nextOlder = new Map<TimelineModule, string>()
  const commits: GraphCommit[] = []
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    const node = objects[i]
    const older = nextOlder.get(node.module)
    commits.unshift({ id: node.id, refs: [node.module], parents: older ? [older] : [] })
    nextOlder.set(node.module, node.id)
  }
  return commits
}

/**
 * 对象节点 → 按天分组的泳道图。`limit` 只截对象行，天分组在截断之后做，所以不会出现空天。
 * 日期分隔行会打断竖向泳道线（原型即如此），因此不需要额外的"断档"画法。
 */
export function buildTimelineGraph(
  nodes: TimelineNode[],
  limit = TIMELINE_ROW_LIMIT,
): TimelineGraph {
  const objects = nodes.filter((node) => !node.parent_id).slice(0, limit)
  const byId = new Map(objects.map((node) => [node.id, node]))
  const lanes = (Object.keys(TIMELINE_LANE_KEY) as TimelineModule[]).filter((module) =>
    objects.some((node) => node.module === module),
  )
  const { rows, laneCount } = assignLanes(
    timelineCommits(objects),
    timelineBranchColors(lanes.length ? lanes : (Object.keys(TIMELINE_LANE_KEY) as TimelineModule[])),
  )

  const days: TimelineDay[] = []
  for (const graph of rows) {
    const node = byId.get(graph.commit.id)
    if (!node) continue
    const last = days[days.length - 1]
    if (last && last.date === node.date) {
      last.rows.push({ node, graph })
      last.total += 1
    } else {
      days.push({ date: node.date, rows: [{ node, graph }], total: 1 })
    }
  }

  return { days, lanes, laneCount, width: graphWidth(laneCount) }
}

/** 一行的 SVG 图元。`nodeStroke` 亮色传画布色、暗色传原型 `#141414`。 */
export function timelineRowSvg(row: TimelineRow, graph: TimelineGraph, nodeStroke: string): RowSvg {
  return buildRowSvg(row.graph, graph.laneCount, {
    nodeStroke,
    nodeFill: nodeStroke,
  })
}

/** 被 limit 截掉的行数（页面据此决定「展开更多」是否出现）。 */
export function timelineHidden(nodes: TimelineNode[], limit = TIMELINE_ROW_LIMIT): number {
  return Math.max(0, nodes.filter((node) => !node.parent_id).length - limit)
}

/** 子事件按父节点 id 归档，展开时直接取。 */
export function groupChildren(nodes: TimelineNode[]): Map<string, TimelineNode[]> {
  const map = new Map<string, TimelineNode[]>()
  for (const node of nodes) {
    if (!node.parent_id) continue
    const list = map.get(node.parent_id)
    if (list) list.push(node)
    else map.set(node.parent_id, [node])
  }
  return map
}

/** 深链：参数名与各功能页现有读取口径一致（见 landingBoard.itemRoute）。 */
export function timelineRoute(node: TimelineNode): string {
  const raw = node.id.slice(node.id.indexOf(':') + 1)
  const parentRaw = node.parent_id ? node.parent_id.slice(node.parent_id.indexOf(':') + 1) : ''
  switch (node.kind) {
    case 'reading_run':
      return `/platform/reading?run_id=${encodeURIComponent(raw)}`
    case 'reading_step':
      return parentRaw
        ? `/platform/reading?run_id=${encodeURIComponent(parentRaw)}`
        : '/platform/reading'
    case 'chat_session':
      return `/platform/chat/${encodeURIComponent(raw)}`
    case 'question':
      return `/platform/chat/${encodeURIComponent(parentRaw || node.session_id || '')}`
    case 'agent_session':
      return `/platform/agent?session=${encodeURIComponent(raw)}`
    case 'skill_usage':
      return `/platform/skills`
    case 'document':
      return node.knowledge_base_id
        ? `/platform/knowledge-bases/${encodeURIComponent(node.knowledge_base_id)}?knowledge_id=${encodeURIComponent(raw)}`
        : '/platform/knowledge-bases'
    case 'chunk':
      return node.knowledge_base_id
        ? `/platform/knowledge-bases/${encodeURIComponent(node.knowledge_base_id)}?knowledge_id=${encodeURIComponent(parentRaw)}`
        : '/platform/knowledge-bases'
    case 'review_card':
      return `/platform/review?tab=cards&card=${encodeURIComponent(raw)}`
    default:
      return '/platform/review'
  }
}

/** 行内计数文案的 i18n 键：不同 kind 的 count 含义不同，不能共用一句。 */
export function timelineCountKey(node: TimelineNode): string {
  switch (node.kind) {
    case 'reading_run':
      return 'welcomeActivity.countSteps'
    case 'reading_step':
      return 'welcomeActivity.countActions'
    case 'document':
    case 'chunk':
      return 'welcomeActivity.countChunks'
    case 'chat_session':
    case 'agent_session':
    case 'question':
      return 'welcomeActivity.countQuestions'
    case 'review_session':
      return 'welcomeActivity.countCards'
    default:
      return 'welcomeActivity.countTimes'
  }
}

/** 可展开 = 后端说这一类有子事件。技能与分块本身就是叶子。 */
export const TIMELINE_EXPANDABLE: ReadonlySet<TimelineNode['kind']> = new Set<TimelineNode['kind']>([
  'review_session',
  'reading_run',
  'document',
  'chat_session',
  'agent_session',
])

export function timelineExpandable(node: TimelineNode): boolean {
  return TIMELINE_EXPANDABLE.has(node.kind)
}

/**
 * 子事件行的状态方块字母与底色，对应原型的 `.st A/M/D`：
 * 好=绿、警示=黄、坏=红、中性=灰，字母取语义首字（i18n 由页面传入）。
 */
export type StatusTone = 'good' | 'warn' | 'bad' | 'plain'

const GOOD = new Set(['easy', 'remembered', 'finished', 'completed', 'enabled'])
const WARN = new Set(['fuzzy', 'stopped', 'abandoned', 'interrupted', 'expired', 'disabled', 'processing', 'pending'])
const BAD = new Set(['forgot', 'failed'])

export function timelineTone(code?: string): StatusTone {
  if (!code) return 'plain'
  if (GOOD.has(code)) return 'good'
  if (WARN.has(code)) return 'warn'
  if (BAD.has(code)) return 'bad'
  return 'plain'
}
