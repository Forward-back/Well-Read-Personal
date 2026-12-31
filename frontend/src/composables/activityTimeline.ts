/**
 * 首页活动页的纯逻辑：把 `/dashboard/timeline` 的对象级节点排成车道图，
 * 并把展开出来的子事件排成行内明细。
 *
 * 这里只有函数与常量，不碰响应式，方便单测（见 activityTimeline.test.ts）。
 * 车道几何复用抽屉那一套（`laneX` / `ACTIVITY_*`），所以两处图形是同一语言。
 */
import {
  ACTIVITY_LANE,
  ACTIVITY_PAD,
  ACTIVITY_ROW,
  laneX,
  nodeShapePath,
  type ModuleKey,
  type NodeShape,
} from './landingBoard'
import type { TimelineKind, TimelineModule, TimelineNode } from '@/api/dashboard'

/** 后端模块 → 前端车道色 token 的键（`knowledge` / `skills` 是既有 token 名）。 */
export const TIMELINE_LANE_KEY: Record<TimelineModule, ModuleKey> = {
  review: 'review',
  reading: 'reading',
  ingest: 'knowledge',
  chat: 'chat',
  agent: 'agent',
  skill: 'skills',
}

/** 车道左右顺序固定，不按出现顺序，换一天也不会跳。 */
export const TIMELINE_ORDER: TimelineModule[] = ['review', 'reading', 'ingest', 'chat', 'agent', 'skill']

/** 形状编码：同一模块内对象与事件也分得开，色弱与暗色下不只靠颜色。 */
export const TIMELINE_SHAPE: Record<TimelineKind, NodeShape> = {
  review_session: 'diamond',
  review_card: 'circle',
  reading_run: 'diamond',
  reading_step: 'circle',
  document: 'square',
  chunk: 'square',
  chat_session: 'tri-up',
  question: 'tri-up',
  agent_session: 'tri-down',
  skill_usage: 'tri-down',
}

/** 超过这个间隔，车道线画成断口，表示中间那天没做事。 */
export const TIMELINE_GAP_MINUTES = 90

/** 一屏先给这么多行，剩下的按「展开更多」加载（其实是放开截断）。 */
export const TIMELINE_ROW_LIMIT = 60

export interface TimelineRow {
  node: TimelineNode
  lane: number
  /** 上一行（更新的一行）的车道；null 表示这是第一行，没有入线。 */
  inFrom: number | null
  gapBefore: boolean
  railTo: boolean
  railGap: boolean
}

export interface TimelineDay {
  date: string
  rows: TimelineRow[]
  /** 当天对象节点数（不含展开出来的子事件）。 */
  total: number
}

export interface TimelineGraph {
  days: TimelineDay[]
  lanes: TimelineModule[]
  width: number
}

const timeOf = (value: string): number => {
  const ms = new Date(value).getTime()
  return Number.isNaN(ms) ? 0 : ms
}

/** 断档判定：跨天，或同天内间隔超过 TIMELINE_GAP_MINUTES。 */
function isGap(from: TimelineNode, to: TimelineNode): boolean {
  if (from.date !== to.date) return true
  return (timeOf(from.at) - timeOf(to.at)) / 60000 > TIMELINE_GAP_MINUTES
}

/**
 * 对象节点 → 按天分组的车道图。子事件（带 parent_id）不进图，它们渲染在父行的
 * 展开明细里。`limit` 只截对象行的条数，天分组在截断之后做，所以不会出现空天。
 */
export function buildTimelineGraph(
  nodes: TimelineNode[],
  limit = TIMELINE_ROW_LIMIT,
): TimelineGraph {
  const objects = nodes.filter((node) => !node.parent_id)
  const shown = objects.slice(0, limit)
  const lanes = TIMELINE_ORDER.filter((module) => shown.some((node) => node.module === module))
  const laneOf = (module: TimelineModule) => Math.max(0, lanes.indexOf(module))

  const rows: TimelineRow[] = shown.map((node, index) => {
    const prev = shown[index - 1] ?? null
    const next = shown[index + 1] ?? null
    return {
      node,
      lane: laneOf(node.module),
      inFrom: prev ? laneOf(prev.module) : null,
      gapBefore: prev ? isGap(prev, node) : false,
      railTo: Boolean(next),
      railGap: next ? isGap(node, next) : false,
    }
  })

  const days: TimelineDay[] = []
  for (const row of rows) {
    const last = days[days.length - 1]
    if (last && last.date === row.node.date) {
      last.rows.push(row)
      last.total += 1
    } else {
      days.push({ date: row.node.date, rows: [row], total: 1 })
    }
  }

  return {
    days,
    lanes,
    width: Math.max(1, lanes.length) * ACTIVITY_LANE + ACTIVITY_PAD,
  }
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

/** 节点形状路径。子事件半径小一档，画成空芯，视觉上明确从属。 */
export function timelineShapePath(node: TimelineNode, x: number, y: number): string {
  return nodeShapePath(TIMELINE_SHAPE[node.kind] ?? 'circle', x, y, node.parent_id ? 3.6 : 5)
}

export const timelineLaneX = (lane: number): number => laneX(lane)
export const timelineRowHeight = ACTIVITY_ROW

/** 三次贝塞尔：同车道自然退化成竖线，与抽屉那套画法一致。 */
export function timelineLinkPath(row: TimelineRow): string {
  if (row.inFrom === null) return ''
  const x1 = laneX(row.inFrom)
  const x2 = laneX(row.lane)
  const y1 = 0
  const y2 = ACTIVITY_ROW / 2
  const d = (y2 - y1) * 0.8
  return `M ${x1} ${y1} C ${x1} ${y1 + d} ${x2} ${y2 - d} ${x2} ${y2}`
}

/** 每个模块在图例里的代表形状：取该模块的对象级 kind，与行内节点同形。 */
export const TIMELINE_LANE_KIND: Record<TimelineModule, TimelineKind> = {
  review: 'review_session',
  reading: 'reading_run',
  ingest: 'document',
  chat: 'chat_session',
  agent: 'agent_session',
  skill: 'skill_usage',
}

export function timelineLaneMark(module: TimelineModule, x = 5.5, y = 5.5, r = 4.6): string {
  return nodeShapePath(TIMELINE_SHAPE[TIMELINE_LANE_KIND[module]], x, y, r)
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
export const TIMELINE_EXPANDABLE: ReadonlySet<TimelineKind> = new Set<TimelineKind>([
  'review_session',
  'reading_run',
  'document',
  'chat_session',
  'agent_session',
])

export function timelineExpandable(node: TimelineNode): boolean {
  return TIMELINE_EXPANDABLE.has(node.kind)
}
