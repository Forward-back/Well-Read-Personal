/**
 * 首页日历板的纯逻辑：模块色、每日强度、格子排布、跳转映射。
 *
 * 这里不依赖 Vue，也不发请求，方便 `tsx --test` 直接覆盖（同 sessionActivityState.ts
 * 的做法）。颜色与阈值口径来自
 * docs/03-进度与交接/阶段记录/2026-12-30-落地页内容审查与改版建议.md §0。
 */
import type { DailyUsage, DashboardItem, DashboardItemKind } from '@/api/dashboard'

/** 模块色：只用于数据可视化与类型标记，不改各页主操作色。 */
export const MODULE_COLORS = {
  chat: '#2f6fed',
  knowledge: '#07c05f',
  reading: '#7a5af8',
  review: '#b76e00',
  skills: '#0f7b6c',
  agent: '#0F4A85',
} as const

export type ModuleKey = keyof typeof MODULE_COLORS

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
    { key: 'review', color: MODULE_COLORS.review, count: usage.review.reviewed },
    { key: 'reading', color: MODULE_COLORS.reading, count: usage.reading.runs },
    { key: 'knowledge', color: MODULE_COLORS.knowledge, count: usage.ingest.documents },
    { key: 'chat', color: MODULE_COLORS.chat, count: usage.chat.questions },
    { key: 'agent', color: MODULE_COLORS.agent, count: usage.agent.sessions },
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
  const cells: BoardCell[] = []
  days.forEach((usage) => {
    const weekday = (new Date(`${usage.date}T00:00:00`).getDay() + 6) % 7
    const total = dayTotal(usage)
    cells.push({
      date: usage.date,
      day: Number(usage.date.slice(8, 10)),
      weekday,
      isToday: usage.date === todayIso,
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
        ? `/platform/knowledge-bases/${encodeURIComponent(item.knowledge_base_id)}?knowledge=${encodeURIComponent(item.id)}`
        : '/platform/knowledge-bases'
    default:
      return '/platform/review'
  }
}

/** 抽屉里的分组顺序：与日历点一致，投入多的在前。 */
export function groupItems(items: DashboardItem[]): DashboardItem[][] {
  const order: ModuleKey[] = ['review', 'reading', 'knowledge', 'chat', 'agent']
  const buckets = new Map<ModuleKey, DashboardItem[]>()
  items.forEach((item) => {
    const key = itemModule(item)
    const bucket = buckets.get(key)
    if (bucket) bucket.push(item)
    else buckets.set(key, [item])
  })
  const groups: DashboardItem[][] = []
  order.forEach((key) => {
    const bucket = buckets.get(key)
    if (bucket?.length) groups.push(bucket.sort(
      (a, b) => (b.count ?? 0) - (a.count ?? 0) || a.title.localeCompare(b.title),
    ))
  })
  return groups
}
