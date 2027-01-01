/**
 * 首页活动页的纯逻辑：把 `/dashboard/timeline` 的对象级节点喂给 git-graph 几何
 * （`gitGraph.ts`，复刻 `docs/02-需求与设计/05-首页看板/index.html`），
 * 并把展开出来的子事件排成行内明细。
 *
 * 映射口径：对象 = 提交；**时间总线**按时间串起所有动作，
 * 一条动作若属于某件材料（`thread_id`，即文档），它挂到那件材料的支线上——
 * 分支就是"那个时间点横向还在做的事"，支线起点自动接在分叉处，末端并回总线。
 * 没有单一材料的动作（跨材料的复习队列、没引用任何文档的会话）留在总线。
 */
import { assignLanes, buildRowSvg, graphWidth, type GraphCommit, type GraphRow, type RowSvg } from './gitGraph'
import { moduleColor, type ActivityEvent, type ModuleKey } from './landingBoard'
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

/** 反向映射：抽屉事件按模块色键分组，进图前翻回后端模块名。 */
const ACTIVITY_MODULE: Record<ModuleKey, TimelineModule> = {
  review: 'review',
  reading: 'reading',
  knowledge: 'ingest',
  chat: 'chat',
  agent: 'agent',
  skills: 'skill',
}

/** 一屏先给这么多行，剩下的按「展开更多」放开截断（原型没有截断，这是我们的一屏约束）。 */
export const TIMELINE_ROW_LIMIT = 40

/** 时间总线的 ref 键。分支键是材料 id，两者共用原型的泳道分配算法。 */
export const TIMELINE_TRUNK = 'trunk'

/** 一屏最多开几条支线：超出的材料并回总线，图不会横向无限变宽。 */
export const TIMELINE_BRANCH_LIMIT = 6

/** 总线线色：中性灰，压在所有材料分支之下（变量定义见 `linear-feature.css`）。 */
export const TIMELINE_TRUNK_COLOR = 'var(--wr-activity-trunk, #9b9a97)'

/** 一条支线：一件材料在图上占的泳道。 */
export interface TimelineBranch {
  /** 材料 id，同时是 `GraphCommit.refs[0]` 的键。 */
  key: string
  /** 支线标签，取后端给的材料标题；缺失时页面退回显示对象自己的标题。 */
  title: string
  /** 这件材料最早的动作属于哪个模块，决定支线色（入库=绿、精读=紫……）。 */
  module: TimelineModule
  /** 挂在这条支线上的对象数。 */
  count: number
}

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
  /** 本页真正开出来的支线，按动作数从多到少。 */
  branches: TimelineBranch[]
  /** 因为超出 `TIMELINE_BRANCH_LIMIT` 而并回总线的材料条数。 */
  branchOverflow: number
}

/**
 * 支线选择：按材料聚合对象节点，开给动作最多的前 `limit` 件。
 * 聚合口径与后端一致——文档、读它的精读会话、引用它的问答与智能体会话、
 * 那次会话加载的技能共享 `thread_id`；复习会话只在评分卡来源集中到一件材料时才归属，
 * 跨材料的今日队列不带 `thread_id`，自然留在总线。只碰过一次的动作为材料不单开一线——
 * 一条只有一个点的支线不是"横向在做的事"，只是噪声。
 * 排序用「动作数 → 最近时间 → id」，保证同样的数据每次画出同样的图。
 */
export function timelineBranches(nodes: TimelineNode[], limit = TIMELINE_BRANCH_LIMIT): TimelineBranch[] {
  const agg = new Map<string, { title: string; module: TimelineModule; oldest: number; count: number }>()
  for (const node of nodes) {
    if (node.parent_id || !node.thread_id) continue
    const at = Date.parse(node.at)
    const time = Number.isNaN(at) ? 0 : at
    const current = agg.get(node.thread_id)
    if (!current) {
      agg.set(node.thread_id, {
        title: node.thread_title || '',
        module: node.module,
        oldest: time,
        count: 1,
      })
      continue
    }
    current.count += 1
    // 支线色跟着材料的"来源动作"：一篇文档的支线是入库那支绿，不是后来问答的蓝。
    if (time < current.oldest) {
      current.oldest = time
      current.module = node.module
    }
    if (!current.title && node.thread_title) current.title = node.thread_title
  }
  return [...agg.entries()]
    .filter(([, value]) => value.count >= 2)
    .sort((a, b) => b[1].count - a[1].count || b[1].oldest - a[1].oldest || (a[0] < b[0] ? -1 : 1))
    .slice(0, limit)
    .map(([key, value]) => ({ key, title: value.title, module: value.module, count: value.count }))
}

/**
 * 对象节点 → 原型的提交序列（新→旧）。子事件不进图，它们渲染在父行的展开明细里。
 * 父边规则：总线节点的父是上一个总线节点；支线节点的父是同材料上一个节点，
 * 材料第一次出现时父落在当时的总线节点上，于是分叉与并回都由 `assignLanes` 画出来。
 */
export function timelineCommits(
  nodes: TimelineNode[],
  branches: TimelineBranch[] = timelineBranches(nodes),
): GraphCommit[] {
  const objects = nodes.filter((node) => !node.parent_id)
  const open = new Set(branches.map((branch) => branch.key))
  const lastInThread = new Map<string, string>()
  let trunkHead = ''
  const commits: GraphCommit[] = []
  for (let i = objects.length - 1; i >= 0; i -= 1) {
    const node = objects[i]
    const thread = node.thread_id && open.has(node.thread_id) ? node.thread_id : ''
    const parent = thread
      ? lastInThread.get(thread) || trunkHead
      : trunkHead
    commits.unshift({
      id: node.id,
      refs: [thread || TIMELINE_TRUNK],
      parents: parent ? [parent] : [],
    })
    if (thread) lastInThread.set(thread, node.id)
    else trunkHead = node.id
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
  const branches = timelineBranches(objects)
  // 泳道色：总线走中性灰，材料支线走该材料来源模块的颜色。
  const colors: Record<string, string> = { [TIMELINE_TRUNK]: TIMELINE_TRUNK_COLOR }
  for (const branch of branches) colors[branch.key] = moduleColor(TIMELINE_LANE_KEY[branch.module])
  const commits = timelineCommits(objects, branches)
  const { rows, laneCount } = assignLanes(commits, colors, undefined, {
    // 原型里 main 钉在最左道：总线优先占 0 道，支线从 1 道起，分叉/并回自然画在右边。
    pinLaneZero: commits.some((commit) => commit.refs[0] === TIMELINE_TRUNK) ? TIMELINE_TRUNK : undefined,
  })
  // 节点色按提交自己的 ref 取：汇合行此前沿用泳道色，可能是支线色。
  for (const row of rows) {
    const color = colors[row.commit.refs[0]]
    if (color) row.color = color
  }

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

  const threadCount = new Set(
    objects.filter((node) => !node.parent_id && node.thread_id).map((node) => node.thread_id as string),
  ).size
  return {
    days,
    lanes,
    laneCount,
    width: graphWidth(laneCount),
    branches,
    branchOverflow: Math.max(0, threadCount - branches.length),
  }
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

/**
 * 抽屉的 `/dashboard/day` 事件 → 活动页同一套对象节点，于是首页抽屉与活动页
 * 共用「总线 + 材料支线」的读模型：同一件材料的动作在两边走同一条支线，不会各画各的。
 * 事件 id 本身就是 `kind:rawId`，与后端节点 id 同构，组件按同一把键取事件明细。
 */
export function activityTimelineNodes(events: ActivityEvent[]): TimelineNode[] {
  const pad = (value: number) => String(value).padStart(2, '0')
  return events.map((event) => {
    const at = new Date(event.at)
    const date = Number.isNaN(at.getTime())
      ? ''
      : `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}`
    const node: TimelineNode = {
      id: event.id,
      kind: event.kind,
      module: ACTIVITY_MODULE[event.module],
      title: event.title,
      at: event.at,
      date,
    }
    if (event.count) node.count = event.count
    // 卡片评分是 sub（由前端本地化），其余对象的状态是 status。
    if (event.kind === 'review_card') node.sub = event.badge
    else if (event.badge) node.status = event.badge
    if (event.threadId) {
      node.thread_id = event.threadId
      node.thread_title = event.threadTitle ?? ''
    }
    return node
  })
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
