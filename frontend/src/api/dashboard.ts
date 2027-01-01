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

/** 对象归属的材料（文档 id 与标题）。空 `thread_id` 表示这件动作不针对单一材料。 */
export interface ThreadRef {
  thread_id?: string
  thread_title?: string
}

export interface DashboardItem {
  date: string
  kind: DashboardItemKind
  id: string
  title: string
  status?: string
  count?: number
  /** 对象在当天的真实时间：复习会话是创建时刻，抽屉据此把它排进时间线。 */
  at?: string
  knowledge_base_id?: string
  session_id?: string
  thread_id?: string
  thread_title?: string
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
export interface DayReviewCard extends ThreadRef {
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

/** 当天动过的旧章节；`title` 由后端从 run 的 plan sections 解析，旧 run 没有时退回 section_id。 */
export interface DayReadingSection {
  section_id: string
  /** 章节标题：后端从 run 的 plan sections 解析；旧 run 可能没有，退回显示 id。 */
  title?: string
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
  /** 文档所在知识库，批注跳转用它拼 `/platform/knowledge-bases/:kbId`。 */
  knowledge_base_id?: string
}

export interface DayReadingRun extends ThreadRef {
  run_id: string
  title: string
  status: string
  session_id?: string
  /** 当天最后一次动作的时刻（创建或最后一个步骤），抽屉按它把 run 放进时间线。 */
  at?: string
  steps: number
  sections: DayReadingSection[]
  notes: DayReadingNotes
  annotations: DayReadingAnnotation[]
  annotations_truncated: boolean
}

export interface DayDocument extends ThreadRef {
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

export interface DayConversation extends ThreadRef {
  session_id: string
  title: string
  surface: string
  /** 当天第一次使用该会话的时刻；会话早于当天创建时也按这个时间落进时间线。 */
  at?: string
  questions: number
  items: DayQuestion[]
  truncated: boolean
}

/** 一次技能调用：技能调用本身没有独立对象，逐次时间才是它在时间线上的位置。 */
export interface DaySkillCall extends ThreadRef {
  at: string
  session_id?: string
}

export interface DaySkillUsage {
  skill_name: string
  count: number
  sessions: string[]
  calls?: DaySkillCall[]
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

/* ---------------------------------------------------------------------------
 * 活动图谱（首页 → 活动页）。对象级时间线，跨天，newest-first。
 * 节点 id 形如 `kind:rawId`，子节点 id 形如 `kind:rawId/i/rawChildId`；
 * 展开子事件是第二次请求，只在点开那一行时才发。
 * ------------------------------------------------------------------------- */

export type TimelineKind =
  | 'review_session'
  | 'review_card'
  | 'reading_run'
  | 'reading_step'
  | 'document'
  | 'chunk'
  | 'chat_session'
  | 'agent_session'
  | 'question'
  | 'skill_usage'

/** 车道与图例由模块决定，同一模块下的节点同色。 */
export type TimelineModule = 'review' | 'reading' | 'ingest' | 'chat' | 'agent' | 'skill'

export interface TimelineNode {
  id: string
  parent_id?: string
  kind: TimelineKind
  module: TimelineModule
  title: string
  /** 枚举值（评分、步骤动作、分块类型、技能开关态），由前端本地化。 */
  sub?: string
  status?: string
  at: string
  date: string
  count?: number
  truncated?: boolean
  knowledge_base_id?: string
  session_id?: string
  /**
   * 这条动作属于哪件材料（文档 id）。空值是有意义的：它没有单一材料，排在时间总线上。
   * 前端据此开支线，见 `composables/activityTimeline.ts` 的 `timelineBranches`。
   */
  thread_id?: string
  /** 支线的标签，通常是材料标题。 */
  thread_title?: string
}

export interface TimelineSnapshot {
  from: string
  to: string
  zone: string
  nodes: TimelineNode[]
  truncated: boolean
}

export interface TimelineChildren {
  id: string
  kind: TimelineKind
  items: TimelineNode[]
  truncated: boolean
}

export function getTimeline(query: { days?: number; zone?: string } = {}) {
  const params = new URLSearchParams()
  if (query.days) params.set('days', String(query.days))
  if (query.zone) params.set('tz', query.zone)
  const suffix = params.toString()
  return get<{ success: boolean; data: TimelineSnapshot }>(
    `/api/v1/dashboard/timeline${suffix ? `?${suffix}` : ''}`,
  )
}

export function getTimelineChildren(id: string, zone?: string) {
  const params = new URLSearchParams({ id })
  if (zone) params.set('tz', zone)
  return get<{ success: boolean; data: TimelineChildren }>(
    `/api/v1/dashboard/timeline/node?${params.toString()}`,
  )
}
