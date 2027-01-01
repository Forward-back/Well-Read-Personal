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
 * 决策条两张卡的纯逻辑（遗忘风险 / 待复习队列）。
 * owner 定稿 2026-12-31：数据全部来自现有接口，前端不重算 FSRS 风险。
 * ------------------------------------------------------------------------- */

/** 一次取回待复习卡供两张卡共用。 */
export const DUE_CARD_LIMIT = 12
// 两张卡共用同一套行节奏，行数必须一致，否则卡高不齐。
export const RISK_ROW_LIMIT = 4
export const QUEUE_ROW_LIMIT = 4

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

/* ---------------------------------------------------------------------------
 * 抽屉的活动流水（owner 定稿 2026-12-31 A 案：图谱是抽屉里唯一时间线，
 * 明细收进行内展开）。节点 = 事件，材料 = 支线：时间走总线，同一件材料的动作
 * 分出一条支线，读模型与活动页共用（`activityTimeline.ts`）。
 * 泳道几何与绘制在 `gitGraph.ts`（照 `docs/02-需求与设计/05-首页看板/index.html`），
 * 本文件只负责把 `/dashboard/day` 摊平成事件；每个对象都带真实时间，
 * 复习会话、技能调用同样进时间线，不再有「无时间汇总」。
 * ------------------------------------------------------------------------- */

/** 一次最多画这么多条，其余走「展开全部」。 */
export const ACTIVITY_LIMIT = 40

export type ActivityKind =
  | 'review_session'
  | 'review_card'
  | 'reading_run'
  | 'document'
  | 'chat_session'
  | 'agent_session'
  | 'skill_usage'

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
  /** 这件动作属于哪件材料（文档 id）；空值是「走总线」，不是缺字段。 */
  threadId?: string
  threadTitle?: string
}

const timeOf = (iso?: string): number => {
  const ms = iso ? new Date(iso).getTime() : Number.NaN
  return Number.isNaN(ms) ? 0 : ms
}

/** 精读 run 的后端 `at` 缺失时的兜底：取当天最后一个章节动作。 */
function lastSectionAt(sections: DayReadingSection[]): string {
  let best = ''
  for (const row of sections) if (row.last_at && timeOf(row.last_at) > timeOf(best)) best = row.last_at
  return best
}

/** 会话 `at` 缺失时的兜底：取当天最后一条提问的时刻。 */
function lastMessageAt(items: DayQuestion[]): string {
  let best = ''
  for (const row of items) if (row.created_at && timeOf(row.created_at) > timeOf(best)) best = row.created_at
  return best
}

function threadOf(row: { thread_id?: string; thread_title?: string }): Pick<ActivityEvent, 'threadId' | 'threadTitle'> {
  return row.thread_id ? { threadId: row.thread_id, threadTitle: row.thread_title } : {}
}

/** 把 `/dashboard/day` 的各分组摊平成一条按时间倒序的事件流。 */
export function buildActivityEvents(detail: DayDetail | null): ActivityEvent[] {
  if (!detail) return []
  const rows: ActivityEvent[] = []
  for (const session of detail.review.sessions) {
    if (!session.at) continue
    rows.push({
      id: `review_session:${session.id}`,
      kind: 'review_session',
      module: 'review',
      at: session.at,
      title: session.title,
      path: itemRoute(session),
      badge: session.status,
      count: session.count,
      ...threadOf(session),
    })
  }
  for (const card of detail.review.cards) {
    if (!card.reviewed_at) continue
    rows.push({
      id: `review_card:${card.card_id}`,
      kind: 'review_card',
      module: 'review',
      at: card.reviewed_at,
      title: card.question,
      path: `/platform/review?tab=cards&card=${encodeURIComponent(card.card_id)}`,
      badge: card.rating,
      ...threadOf(card),
    })
  }
  for (const run of detail.reading) {
    const at = run.at || lastSectionAt(run.sections)
    if (!at) continue
    rows.push({
      id: `reading_run:${run.run_id}`,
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
      ...threadOf(run),
    })
  }
  for (const doc of detail.knowledge) {
    if (!doc.created_at) continue
    rows.push({
      id: `document:${doc.id}`,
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
      // 文档就是它自己的材料支线：下游动作挂在这个 thread 上。
      threadId: doc.thread_id || doc.id,
      threadTitle: doc.thread_title || doc.title,
    })
  }
  for (const chat of detail.chats) {
    const at = chat.at || lastMessageAt(chat.items)
    if (!at) continue
    const agent = chat.surface === 'agent'
    const kind = agent ? 'agent_session' : 'chat_session'
    rows.push({
      id: `${kind}:${chat.session_id}`,
      kind,
      module: agent ? 'agent' : 'chat',
      at,
      title: chat.title,
      path: agent
        ? `/platform/agent?session=${encodeURIComponent(chat.session_id)}`
        : `/platform/chat/${encodeURIComponent(chat.session_id)}`,
      count: chat.questions,
      messages: chat.items,
      truncated: chat.truncated,
      ...threadOf(chat),
    })
  }
  for (const usage of detail.skills) {
    for (const [index, call] of (usage.calls ?? []).entries()) {
      if (!call.at) continue
      rows.push({
        id: `skill_usage:${usage.skill_name}#${index}`,
        kind: 'skill_usage',
        module: 'skills',
        at: call.at,
        title: usage.skill_name,
        path: '/platform/skills',
        ...threadOf(call),
      })
    }
  }
  return rows.sort((a, b) => timeOf(b.at) - timeOf(a.at))
}
