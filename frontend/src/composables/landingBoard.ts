/**
 * 首页日历板的纯逻辑：模块色、每日强度、格子排布、跳转映射。
 *
 * 这里不依赖 Vue，也不发请求，方便 `tsx --test` 直接覆盖（同 sessionActivityState.ts
 * 的做法）。颜色与阈值口径来自
 * docs/03-进度与交接/阶段记录/2026-12-30-落地页内容审查与改版建议.md §0。
 */
import type {
  DailyUsage, DashboardItem, DashboardItemKind, DayDetail, DayQuestion, DayReadingSection,
} from '@/api/dashboard'
import type { ReviewCard } from '@/api/review'
import type { ReadingHistoryItem } from '@/api/reading'

/** 文案注入函数（页面传 `$t` / `translate`），保持本文件无 Vue、无请求。 */
type Translate = (key: string, params?: Record<string, string | number>) => string

/**
 * 模块色：只用于数据可视化与类型标记，不改各页主操作色。
 *
 * 颜色取 `--wr-mod-*`（在 `.landing` 上定义，亮暗两套），hex 只是变量缺失时的兜底，
 * 这样调板或改主题不必回来改这里。
 */
export const MODULE_VARS = {
  chat: '--wr-mod-chat',
  knowledge: '--wr-mod-knowledge',
  reading: '--wr-mod-reading',
  review: '--wr-mod-review',
  skills: '--wr-mod-skills',
  agent: '--wr-mod-agent',
} as const

/** hex 兜底值，与 `--wr-mod-*` 的亮色默认一致。 */
export const MODULE_FALLBACK = {
  chat: '#2f6fed',
  knowledge: '#07c05f',
  reading: '#7a5af8',
  review: '#b76e00',
  skills: '#0f7b6c',
  agent: '#0f4a85',
} as const

export type ModuleKey = keyof typeof MODULE_VARS

/** 给 CSS / ECharts 用的颜色表达式。 */
export function moduleColor(key: ModuleKey): string {
  return `var(${MODULE_VARS[key]}, ${MODULE_FALLBACK[key]})`
}

export interface BoardMark {
  key: ModuleKey
  color: string
  count: number
}

export interface BoardCell {
  date: string
  day: number
  /** 0 = 周一 … 6 = 周日，用于周一起始的网格对齐。 */
  weekday: number
  isToday: boolean
  /** 晚于今天：日期数字压暗，不算断档。 */
  isFuture: boolean
  /** 窗口内没有数据（含未来日）：画斜纹，不画 0。 */
  isGap: boolean
  total: number
  /** 0-4 的强度档，用于格子底色。 */
  level: number
  marks: BoardMark[]
  usage: DailyUsage | null
}

/**
 * 「今天做了多少件事」的单一口径：评分卡片 + 精读任务 + 入库文档 +
 * 提问次数 + 智能体会话。技能没有按日活动数据，故意不计入。
 */
export function dayTotal(usage: DailyUsage | null): number {
  if (!usage) return 0
  return (
    usage.review.reviewed +
    usage.reading.runs +
    usage.ingest.documents +
    usage.chat.questions +
    usage.agent.sessions
  )
}

/** 有活动的模块，按投入量倒序；数量为 0 的模块不出现。 */
export function dayMarks(usage: DailyUsage | null): BoardMark[] {
  if (!usage) return []
  const marks: BoardMark[] = [
    { key: 'review', color: moduleColor('review'), count: usage.review.reviewed },
    { key: 'reading', color: moduleColor('reading'), count: usage.reading.runs },
    { key: 'knowledge', color: moduleColor('knowledge'), count: usage.ingest.documents },
    { key: 'chat', color: moduleColor('chat'), count: usage.chat.questions },
    { key: 'agent', color: moduleColor('agent'), count: usage.agent.sessions },
  ]
  return marks.filter((mark) => mark.count > 0).sort((a, b) => b.count - a.count)
}

/** 按窗口内最大投入分成 4 档；0 投入永远是 0 档。 */
export function levelOf(total: number, max: number): number {
  if (total <= 0 || max <= 0) return 0
  const ratio = total / max
  if (ratio > 0.75) return 4
  if (ratio > 0.5) return 3
  if (ratio > 0.25) return 2
  return 1
}

/**
 * 周一起始的日历格。`days` 必须按日期升序；返回的格子数 = 前置空格 + 天数，
 * 调用方直接用 CSS grid 排布。
 */
export function buildCells(days: DailyUsage[], todayIso: string): BoardCell[] {
  const max = days.reduce((peak, day) => Math.max(peak, dayTotal(day)), 0)
  const todayAt = new Date(`${todayIso}T00:00:00`).getTime()
  const cells: BoardCell[] = []
  days.forEach((usage) => {
    const weekday = (new Date(`${usage.date}T00:00:00`).getDay() + 6) % 7
    const total = dayTotal(usage)
    cells.push({
      date: usage.date,
      day: Number(usage.date.slice(8, 10)),
      weekday,
      isToday: usage.date === todayIso,
      isFuture: new Date(`${usage.date}T00:00:00`).getTime() > todayAt,
      isGap: total === 0,
      total,
      level: levelOf(total, max),
      marks: dayMarks(usage),
      usage,
    })
  })
  if (!cells.length) return cells
  const leading: BoardCell[] = []
  for (let i = 0; i < cells[0].weekday; i += 1) {
    leading.push({
      date: `pad-${i}`,
      day: 0,
      weekday: i,
      isToday: false,
      isFuture: false,
      isGap: true,
      total: 0,
      level: 0,
      marks: [],
      usage: null,
    })
  }
  return [...leading, ...cells]
}

export const ITEM_MODULE: Record<DashboardItemKind, ModuleKey> = {
  review_session: 'review',
  review_card: 'review',
  reading_run: 'reading',
  document: 'knowledge',
  chat_session: 'chat',
  agent_session: 'agent',
}

export function itemModule(item: DashboardItem): ModuleKey {
  return ITEM_MODULE[item.kind] ?? 'knowledge'
}

/** 每条明细都能落到功能页；参数名与功能页现有读取口径一致。 */
export function itemRoute(item: DashboardItem): string {
  switch (item.kind) {
    case 'reading_run':
      return `/platform/reading?run_id=${encodeURIComponent(item.id)}`
    case 'chat_session':
      return `/platform/chat/${encodeURIComponent(item.id)}`
    case 'agent_session':
      return `/platform/agent?session=${encodeURIComponent(item.id)}`
    case 'document':
      return item.knowledge_base_id
        ? `/platform/knowledge-bases/${encodeURIComponent(item.knowledge_base_id)}?knowledge_id=${encodeURIComponent(item.id)}`
        : '/platform/knowledge-bases'
    case 'review_card':
      return `/platform/review?tab=cards&card=${encodeURIComponent(item.id)}`
    default:
      return '/platform/review'
  }
}

/** 抽屉分组的固定顺序，与日历色点一致。 */
export const MODULE_ORDER: ModuleKey[] = ['review', 'reading', 'knowledge', 'chat', 'agent', 'skills']

/* ---------------------------------------------------------------------------
 * 决策条三张卡的纯逻辑（遗忘风险 / 待复习队列 / 本周精读）。
 * owner 定稿 2026-12-31：数据全部来自现有接口，前端不重算 FSRS 风险。
 * ------------------------------------------------------------------------- */

/** 一次取回待复习卡供两张卡共用。 */
export const DUE_CARD_LIMIT = 12
// 三张卡共用同一套行节奏，行数必须一致，否则卡高不齐。
export const RISK_ROW_LIMIT = 4
export const QUEUE_ROW_LIMIT = 4
export const RUN_ROW_LIMIT = 4

export interface RiskRow {
  key: string
  title: string
  /** 后端 `vulnerability_reason` 原句，不在前端重算规则。 */
  reason: string
  dueAt: string | null
  severe: boolean
  path: string
}

export interface QueueRow {
  key: string
  title: string
  dueAt: string | null
  level: number
}

export interface WeekReading {
  runs: number
  /** 本周读过的章节数（后端只有 read_sections，没有耗时字段，别写成时长）。 */
  sections: number
  activeDays: number
  latestTitle: string
  latestPath: string
  /** 最近一次的章节进度，形如 `3/12`；无记录为空串。 */
  progress: string
  latestRead: number
  latestTotal: number
  /** 本周是否真有记录；false 时上面的 latest* 取的是历史最近一条（卡片要改口径显示）。 */
  inWeek: boolean
  lastSeenAt: string | null
}

function severityRank(card: ReviewCard): number {
  return card.vulnerability === 'severe' ? 0 : card.vulnerability === 'warning' ? 1 : 9
}

/**
 * 遗忘风险卡：消费 `/review/cards` 已附带的 `vulnerability` /
 * `vulnerability_reason`（`app/internal/application/service/review.go:435`
 * `attachReviewCardLevels`），首页不复制 FSRS 算法。高危排前，同级按到期时间。
 */
export function buildRiskRows(
  cards: ReviewCard[],
  translate: Translate,
  limit = RISK_ROW_LIMIT,
): RiskRow[] {
  return cards
    .filter((card) => card.vulnerability === 'severe' || card.vulnerability === 'warning')
    .sort((a, b) => severityRank(a) - severityRank(b) || String(a.due_at).localeCompare(String(b.due_at)))
    .slice(0, limit)
    .map((card) => ({
      key: card.id,
      title: card.question || translate('welcomeHome.risk.untitled'),
      reason: card.vulnerability_reason || translate('welcomeHome.risk.fallback'),
      dueAt: card.due_at || null,
      severe: card.vulnerability === 'severe',
      path: `/platform/review?card=${encodeURIComponent(card.id)}`,
    }))
}

/** 待复习队列预览：按到期时间升序取前几条，卡名即题干。 */
export function buildQueueRows(cards: ReviewCard[], limit = QUEUE_ROW_LIMIT): QueueRow[] {
  return [...cards]
    .sort((a, b) => String(a.due_at).localeCompare(String(b.due_at)))
    .slice(0, limit)
    .map((card) => ({
      key: card.id,
      title: card.question,
      dueAt: card.due_at || null,
      level: card.review_level,
    }))
}

/** 自然周起点（周一 00:00 本地），与日历周口径一致（周日挪到索引 6）。 */
export function startOfWeekMs(nowMs: number): number {
  const now = new Date(nowMs)
  const offset = (now.getDay() + 6) % 7
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() - offset, 0, 0, 0, 0).getTime()
}

export interface RunRow {
  key: string
  title: string
  path: string
  /** `updated_at` 的日期部分，交给 `shortDate` 渲染。 */
  date: string
  read: number
  total: number
  /** 该条不在本周内：卡片仍要显示它（否则空周只剩一行），但行尾要标「上次」。 */
  stale: boolean
}

/**
 * 精读卡的行：按更新时间倒序取前几条，本周的排前面；
 * 本周为空时用历史最近几条把卡撑满，`stale` 让视图改口径。
 */
export function buildRunRows(
  runs: ReadingHistoryItem[],
  weekStartMs: number,
  limit = RUN_ROW_LIMIT,
): RunRow[] {
  return [...runs]
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime())
    .slice(0, limit)
    .map((run) => ({
      key: run.id,
      title: run.title,
      path: `/platform/reading?run_id=${encodeURIComponent(run.id)}`,
      date: run.updated_at,
      read: run.read_sections || 0,
      total: run.total_sections || 0,
      stale: new Date(run.updated_at).getTime() < weekStartMs,
    }))
}

/** 本周精读进度：只统计自然周内更新过的 run。 */
export function buildWeekReading(
  runs: ReadingHistoryItem[],
  weekStartMs: number,
  translate: Translate,
): WeekReading {
  const inWeek = runs
    .filter((run) => new Date(run.updated_at).getTime() >= weekStartMs)
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime())
  const latest = inWeek[0] ?? null
  // 本周没有记录时，退到「全部 run 里最近的一条」，让卡片仍然指向一个真实任务而不是空话。
  const lastEver = latest ?? [...runs]
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime())[0] ?? null
  return {
    runs: inWeek.length,
    sections: inWeek.reduce((sum, run) => sum + (run.read_sections || 0), 0),
    activeDays: new Set(inWeek.map((run) => run.updated_at.slice(0, 10))).size,
    latestTitle: lastEver?.title || translate('welcomeHome.weekReading.none'),
    latestPath: lastEver ? `/platform/reading?run_id=${encodeURIComponent(lastEver.id)}` : '/platform/reading',
    progress: lastEver ? `${lastEver.read_sections || 0}/${lastEver.total_sections || 0}` : '',
    latestRead: lastEver?.read_sections || 0,
    latestTotal: lastEver?.total_sections || 0,
    inWeek: Boolean(latest),
    lastSeenAt: lastEver?.updated_at || null,
  }
}

/* ---------------------------------------------------------------------------
 * 抽屉的 git 图谱活动流水（owner 定稿 2026-12-31 A 案：图谱是抽屉里唯一时间线，
 * 明细收进行内展开）。时间线只收有可用时间戳的对象；车道 = 模块，节点形状 = 事件类型。
 * 复习会话与技能调用后端不给时间，走 buildActivityExtras 汇总，不假装在轴上。
 * ------------------------------------------------------------------------- */

/** 图谱几何：SVG 单元高度与车道间距，CSS 里的同名数值必须跟着改。 */
export const ACTIVITY_ROW = 30
export const ACTIVITY_LANE = 22
export const ACTIVITY_PAD = 11
/** 一次最多画这么多条，其余走「展开全部」。 */
export const ACTIVITY_LIMIT = 40
/** 相邻两条间隔超过这个分钟数，连线断口。 */
export const ACTIVITY_GAP_MINUTES = 90

export type ActivityKind = 'review_card' | 'reading_run' | 'document' | 'chat_session' | 'agent_session'

/** 一条时间线事件。`badge`/`count` 是原始码，本地化在组件里做，保持本文件无依赖。 */
export interface ActivityEvent {
  id: string
  kind: ActivityKind
  module: ModuleKey
  at: string
  title: string
  path: string
  badge?: string
  count?: number
  error?: string
  sections?: DayReadingSection[]
  notes?: DayDetail['reading'][number]['notes']
  annotations?: DayDetail['reading'][number]['annotations']
  messages?: DayQuestion[]
  truncated?: boolean
}

/** 没有时间的对象：不进时间线，但仍然是当天真实发生的事，给一行可点的汇总。 */
export interface ActivityExtra {
  /** 直接就是 i18n 键名（`welcomeHome.drawer.<key>`），视图侧不要再做一次映射。 */
  key: 'extraSessions' | 'extraSkills'
  module: ModuleKey
  count: number
  path: string
}

const timeOf = (iso?: string): number => {
  const ms = iso ? new Date(iso).getTime() : Number.NaN
  return Number.isNaN(ms) ? 0 : ms
}

/** 精读 run 在当天的时间取最后一个章节动作——后端没有 run 级时间戳。 */
function lastSectionAt(sections: DayReadingSection[]): string {
  let best = ''
  for (const row of sections) if (row.last_at && timeOf(row.last_at) > timeOf(best)) best = row.last_at
  return best
}

function lastMessageAt(items: DayQuestion[]): string {
  let best = ''
  for (const row of items) if (row.created_at && timeOf(row.created_at) > timeOf(best)) best = row.created_at
  return best
}

/** 把 `/dashboard/day` 的五个分组摊平成一条按时间倒序的事件流。 */
export function buildActivityEvents(detail: DayDetail | null): ActivityEvent[] {
  if (!detail) return []
  const rows: ActivityEvent[] = []
  for (const card of detail.review.cards) {
    if (!card.reviewed_at) continue
    rows.push({
      id: `rc:${card.card_id}`,
      kind: 'review_card',
      module: 'review',
      at: card.reviewed_at,
      title: card.question,
      path: `/platform/review?tab=cards&card=${encodeURIComponent(card.card_id)}`,
      badge: card.rating,
    })
  }
  for (const run of detail.reading) {
    const at = lastSectionAt(run.sections)
    if (!at) continue
    rows.push({
      id: `rd:${run.run_id}`,
      kind: 'reading_run',
      module: 'reading',
      at,
      title: run.title,
      path: `/platform/reading?run_id=${encodeURIComponent(run.run_id)}`,
      badge: run.status,
      count: run.steps,
      sections: run.sections,
      notes: run.notes,
      annotations: run.annotations,
      truncated: run.annotations_truncated,
    })
  }
  for (const doc of detail.knowledge) {
    if (!doc.created_at) continue
    rows.push({
      id: `kn:${doc.id}`,
      kind: 'document',
      module: 'knowledge',
      at: doc.created_at,
      title: doc.title,
      path: doc.knowledge_base_id
        ? `/platform/knowledge-bases/${encodeURIComponent(doc.knowledge_base_id)}?knowledge_id=${encodeURIComponent(doc.id)}`
        : '/platform/knowledge-bases',
      badge: doc.parse_status,
      count: doc.chunks,
      error: doc.error_message,
    })
  }
  for (const chat of detail.chats) {
    const at = lastMessageAt(chat.items)
    if (!at) continue
    const agent = chat.surface === 'agent'
    rows.push({
      id: `ch:${chat.session_id}`,
      kind: agent ? 'agent_session' : 'chat_session',
      module: agent ? 'agent' : 'chat',
      at,
      title: chat.title,
      path: `/platform/chat/${encodeURIComponent(chat.session_id)}`,
      badge: agent ? chat.surface : undefined,
      count: chat.questions,
      messages: chat.items,
      truncated: chat.truncated,
    })
  }
  return rows.sort((a, b) => timeOf(b.at) - timeOf(a.at))
}

export function buildActivityExtras(detail: DayDetail | null): ActivityExtra[] {
  if (!detail) return []
  const out: ActivityExtra[] = []
  const sessions = detail.review.sessions.length
    if (sessions) out.push({ key: 'extraSessions', module: 'review', count: sessions, path: '/platform/review' })
  const calls = detail.skills.reduce((sum, row) => sum + row.count, 0)
    if (calls) out.push({ key: 'extraSkills', module: 'skills', count: calls, path: '/platform/skills' })
  return out
}

export interface GraphRow {
  event: ActivityEvent
  /** 本行所在车道（0 起）。 */
  lane: number
  /** 上一条（更新的一条）的车道，null 表示第一行，没有入线。入线永远画在本行的行高内，
   *  所以行内展开明细把行撑高也不会把线扯断——撑高的那一段交给 `rail` 竖着接住。 */
  inFrom: number | null
  /** 入线是否画成断口（与上一条之间超过 ACTIVITY_GAP_MINUTES）。 */
  gapBefore: boolean
  /** 本行是否要把车道竖线继续往下画（最后一行不画）。 */
  railTo: boolean
  /** 竖线是否在底部留一个断口（下一条就是断档时）。 */
  railGap: boolean
}

export interface ActivityGraph {
  rows: GraphRow[]
  /** 出现过的模块，按 MODULE_ORDER 固定排，决定车道左右顺序。 */
  lanes: ModuleKey[]
  /** 被 ACTIVITY_LIMIT 截掉的条数。 */
  hidden: number
  /** SVG 单元宽度。 */
  width: number
}

/** 事件流 → 车道图。车道顺序按 MODULE_ORDER 固定，不按出现顺序，换一天也不会左右跳。 */
export function buildActivityGraph(events: ActivityEvent[], limit = ACTIVITY_LIMIT): ActivityGraph {
  const shown = events.slice(0, limit)
  const lanes = MODULE_ORDER.filter((module) => shown.some((event) => event.module === module))
  const laneOf = (module: ModuleKey) => Math.max(0, lanes.indexOf(module))
  const gap = (from: ActivityEvent, to: ActivityEvent) =>
    (timeOf(from.at) - timeOf(to.at)) / 60000 > ACTIVITY_GAP_MINUTES
  const rows: GraphRow[] = shown.map((event, index) => {
    const prev = shown[index - 1] ?? null
    const next = shown[index + 1] ?? null
    const gapBefore = prev ? gap(prev, event) : false
    return {
      event,
      lane: laneOf(event.module),
      inFrom: prev ? laneOf(prev.module) : null,
      gapBefore,
      railTo: Boolean(next),
      railGap: next ? gap(event, next) : false,
    }
  })
  return { rows, lanes, hidden: Math.max(0, events.length - shown.length), width: lanes.length * ACTIVITY_LANE + ACTIVITY_PAD }
}

/** 车道中心 x 坐标。 */
export function laneX(lane: number): number {
  return ACTIVITY_PAD + lane * ACTIVITY_LANE
}

/** 三次贝塞尔：同车道自然退化成竖线，所以只有一条画法。 */
function cubic(x1: number, y1: number, x2: number, y2: number): string {
  const d = (y2 - y1) * 0.8
  return `M ${x1} ${y1} C ${x1} ${y1 + d} ${x2} ${y2 - d} ${x2} ${y2}`
}

/** 入线：从上一行的车道顶端走到本行节点（0 → 行中线）。 */
export function activityLinkPath(row: GraphRow): string {
  if (row.inFrom === null) return ''
  return cubic(laneX(row.inFrom), 0, laneX(row.lane), ACTIVITY_ROW / 2)
}

export type NodeShape = 'circle' | 'diamond' | 'square' | 'tri-up' | 'tri-down'

/** 形状编码：颜色之外再给一层可辨身份，暗色与色弱下仍然分得开。 */
export const ACTIVITY_SHAPE: Record<ActivityKind, NodeShape> = {
  review_card: 'circle',
  reading_run: 'diamond',
  document: 'square',
  chat_session: 'tri-up',
  agent_session: 'tri-down',
}

/** 按形状画节点路径。活动页的节点种类更多，形状由 kind 映射表给出，画法共用这一份。 */
export function nodeShapePath(shape: NodeShape, x: number, y: number, r: number): string {
  switch (shape) {
    case 'diamond':
      return `M ${x} ${y - r} L ${x + r} ${y} L ${x} ${y + r} L ${x - r} ${y} Z`
    case 'square': {
      const h = r * 0.82
      return `M ${x - h} ${y - h} L ${x + h} ${y - h} L ${x + h} ${y + h} L ${x - h} ${y + h} Z`
    }
    case 'tri-up':
      return `M ${x} ${y - r} L ${x + r} ${y + r * 0.75} L ${x - r} ${y + r * 0.75} Z`
    case 'tri-down':
      return `M ${x} ${y + r} L ${x + r} ${y - r * 0.75} L ${x - r} ${y - r * 0.75} Z`
    default:
      return `M ${x - r} ${y} a ${r} ${r} 0 1 0 ${r * 2} 0 a ${r} ${r} 0 1 0 ${-r * 2} 0`
  }
}

export function activityShapePath(kind: ActivityKind, x: number, y: number, r: number): string {
  return nodeShapePath(ACTIVITY_SHAPE[kind], x, y, r)
}
