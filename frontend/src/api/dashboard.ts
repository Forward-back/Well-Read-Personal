/**
 * 首页看板聚合接口。只读：一次请求拿回一段日历窗口的每日投入与可跳转对象，
 * 替代首页逐接口拼装（见 docs/06-架构决策/0021-落地页改为个人看板与总跳转台.md）。
 */
import { get } from '@/utils/request'

export interface ReviewDayCounts {
  reviewed: number
  easy: number
  remembered: number
  fuzzy: number
  forgot: number
  sessions: number
  new_cards: number
  /** 0-100；当天没有评分卡片时为 null。 */
  retention: number | null
}

export interface ReadingDayCounts {
  runs: number
  finished: number
  interrupted: number
  open: number
  steps: number
}

export interface IngestDayCounts {
  documents: number
  completed: number
  failed: number
  pending: number
  chunks: number
}

export interface ChatDayCounts {
  sessions: number
  questions: number
  answers: number
  citations: number
}

export interface AgentDayCounts {
  workspaces: number
  sessions: number
}

export interface DailyUsage {
  date: string
  review: ReviewDayCounts
  reading: ReadingDayCounts
  ingest: IngestDayCounts
  chat: ChatDayCounts
  agent: AgentDayCounts
}

export type DashboardItemKind =
  | 'review_session'
  | 'review_card'
  | 'reading_run'
  | 'document'
  | 'chat_session'
  | 'agent_session'

export interface DashboardItem {
  date: string
  kind: DashboardItemKind
  id: string
  title: string
  status?: string
  count?: number
  knowledge_base_id?: string
  session_id?: string
}

export interface DashboardSnapshot {
  from: string
  to: string
  zone: string
  days: DailyUsage[]
  items: DashboardItem[]
  /** items 命中后端上限、更早对象被丢弃时为 true。 */
  truncated: boolean
}

export interface DashboardQuery {
  from?: string
  to?: string
  days?: number
  zone?: string
}

export function getDashboardDaily(query: DashboardQuery = {}) {
  const params = new URLSearchParams()
  if (query.from) params.set('from', query.from)
  if (query.to) params.set('to', query.to)
  if (query.days) params.set('days', String(query.days))
  if (query.zone) params.set('tz', query.zone)
  const suffix = params.toString()
  return get<{ success: boolean; data: DashboardSnapshot }>(
    `/api/v1/dashboard/daily${suffix ? `?${suffix}` : ''}`,
  )
}
