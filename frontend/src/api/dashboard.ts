/**
 * 首页看板聚合接口。只读，两个端点分工明确：
 * `/dashboard/daily` 只回日历窗口内的每日计数（首页一次拉取），
 * `/dashboard/day` 回某一天的计数与当天对象（点开格子才拉）。
 * 见 docs/06-架构决策/0021-落地页改为个人看板与总跳转台.md。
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

/** 当天被评分的卡片，可直接跳复习页定位。 */
export interface DayReviewCard {
  card_id: string
  question: string
  group_id?: string
  rating: string
  reviewed_at: string
}

export interface DayReviewDetail {
  cards: DayReviewCard[]
  sessions: DashboardItem[]
  truncated: boolean
}

/** 章节标题由前端从精读大纲解析，后端只给当天动过的 section 与动作数。 */
export interface DayReadingSection {
  section_id: string
  actions: number
  last_at: string
}

export interface DayReadingNotes {
  questions: number
  conclusions: number
  terms: number
  contradictions: number
  self_tests: number
  feynman: number
  annotations: number
}

export interface DayReadingAnnotation {
  id: string
  run_id: string
  quote: string
  comment: string
  knowledge_id?: string
  chunk_id?: string
}

export interface DayReadingRun {
  run_id: string
  title: string
  status: string
  session_id?: string
  steps: number
  sections: DayReadingSection[]
  notes: DayReadingNotes
  annotations: DayReadingAnnotation[]
  annotations_truncated: boolean
}

export interface DayDocument {
  id: string
  title: string
  knowledge_base_id: string
  parse_status: string
  error_message?: string
  chunks: number
  created_at: string
}

export interface DayQuestion {
  message_id: string
  excerpt: string
  created_at: string
}

export interface DayConversation {
  session_id: string
  title: string
  surface: string
  questions: number
  items: DayQuestion[]
  truncated: boolean
}

export interface DaySkillUsage {
  skill_name: string
  count: number
  sessions: string[]
}

export interface DayDetail {
  date: string
  zone: string
  stats: DailyUsage
  review: DayReviewDetail
  reading: DayReadingRun[]
  knowledge: DayDocument[]
  chats: DayConversation[]
  skills: DaySkillUsage[]
}

export function getDashboardDay(date: string, zone?: string) {
  const params = new URLSearchParams({ date })
  if (zone) params.set('tz', zone)
  return get<{ success: boolean; data: DayDetail }>(
    `/api/v1/dashboard/day?${params.toString()}`,
  )
}
