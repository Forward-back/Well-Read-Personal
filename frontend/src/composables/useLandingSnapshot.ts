/**
 * 首页仪表台快照。
 *
 * 首页是自用运营看板（monitoring + action），不是产品宣传页：所有数字都来自
 * 现有接口，进页面取一次 + 手动刷新，不轮询（owner 定稿 2026-12-30，见
 * docs/03-进度与交接/阶段记录/2026-12-30-落地页内容审查与改版建议.md §13）。
 *
 * 状态口径：加载中用骨架，接口失败该块显示「不可用 · 重试」，绝不用假数字占位。
 * 纯函数（阈值色、时间格式化、继续列表组装）单独导出，便于 `node --test` 覆盖。
 */
import { computed, ref } from 'vue'
import { getReviewQueue, getReviewStats, listReviewCards } from '@/api/review'
import type { ReviewCard, ReviewDueForecast } from '@/api/review'
import { listKnowledgeBases, listKnowledgeFiles } from '@/api/knowledge-base'
import { listKnowledgeTrash } from '@/api/knowledge-base/trash'
import { listReadingHistory } from '@/api/reading'
import type { ReadingHistoryItem } from '@/api/reading'
import { getSessionsList } from '@/api/chat'

export type BlockState = 'loading' | 'ready' | 'error'
export type Tone = 'neutral' | 'warn' | 'danger'

/** 阈值色口径（owner 定稿）：待复习 >20 橙、>50 红；解析失败 >0 红；连续 0 天不标红。 */
export const DUE_WARN_THRESHOLD = 20
export const DUE_DANGER_THRESHOLD = 50

export interface ReviewSnapshot {
  due: number
  newCount: number
  newLimit: number
  limit: number
  completedToday: number
  streak: number
  totalCards: number
  /** 统计窗口（90 天）内评分次数、保持率（0-1）与四档评分分布；没有评分时首页退回卡片总量。 */
  reviewed: number
  retention: number
  ratingDistribution: { easy: number; remembered: number; fuzzy: number; forgot: number }
  dueForecast: ReviewDueForecast[]
}

export interface IngestSnapshot {
  bases: number
  documents: number
  chunks: number
  processing: number
  processingBases: number
  /** 解析失败文档数；逐库 count 查询，任一库失败则整项标为不可用。 */
  failed: number
  failedKnown: boolean
  trash: number
}

export type ResumeKind = 'reading' | 'review' | 'chat' | 'kb'

export interface ResumeRow {
  key: string
  kind: ResumeKind
  title: string
  meta: string
  at: string | null
  path: string
  /** 进行中（精读未结束 / 队列有到期卡）用强调点，已完成用弱化点。 */
  active: boolean
}

type Translate = (key: string, named?: Record<string, string | number>) => string

export function toneForDue(value: number): Tone {
  if (value > DUE_DANGER_THRESHOLD) return 'danger'
  if (value > DUE_WARN_THRESHOLD) return 'warn'
  return 'neutral'
}

export function toneForFailed(value: number, known = true): Tone {
  if (!known) return 'neutral'
  return value > 0 ? 'danger' : 'neutral'
}

/** 连续天数只是节奏，不是故障：任何取值都不标色。 */
export function toneForStreak(): Tone {
  return 'neutral'
}

/** 相对时间：刚刚 / N 分钟前 / N 小时前 / 昨天 / N 天前 / M-D。 */
export function formatRelative(iso: string | null | undefined, nowMs: number, translate: Translate): string {
  if (!iso) return ''
  const then = Date.parse(iso)
  if (Number.isNaN(then)) return ''
  const diffMin = Math.round((nowMs - then) / 60000)
  if (diffMin < 1) return translate('welcomeHome.time.justNow')
  if (diffMin < 60) return translate('welcomeHome.time.minutes', { n: diffMin })
  const hours = Math.floor(diffMin / 60)
  if (hours < 24) return translate('welcomeHome.time.hours', { n: hours })
  const days = Math.floor(hours / 24)
  if (days === 1) return translate('welcomeHome.time.yesterday')
  if (days < 7) return translate('welcomeHome.time.days', { n: days })
  const d = new Date(then)
  return `${d.getMonth() + 1}-${d.getDate()}`
}

function timeValue(iso: string | null | undefined, nowMs: number): number {
  const then = iso ? Date.parse(iso) : NaN
  return Number.isNaN(then) ? nowMs : then
}

/**
 * 继续列表：四类全放（精读 / 复习 / 问答 / 知识库），每类最多 2 行，空类不占位，
 * 合并按更新时间倒序，整表最多 8 行。
 */
export function buildResumeRows(input: {
  reading: ReadingHistoryItem[]
  dueCards: ReviewCard[]
  sessions: Array<{ id: string; title?: string; updated_at?: string; created_at?: string; reading_run_id?: string }>
  bases: Array<{ id: string; name?: string; knowledge_count?: number; updated_at?: string; created_at?: string }>
}, translate: Translate, nowMs: number): ResumeRow[] {
  const rows: ResumeRow[] = []

  input.reading
    .slice()
    .sort((a, b) => timeValue(b.updated_at, nowMs) - timeValue(a.updated_at, nowMs))
    .slice(0, 2)
    .forEach((run) => {
      const finished = run.status === 'finished' || run.phase === 'done'
      const chapters = run.total_sections ? `${run.read_sections}/${run.total_sections} ${translate('welcomeHome.resume.chapters')}` : translate('welcomeHome.resume.noChapters')
      const materials = run.documents?.length
        ? ` · ${translate('welcomeHome.resume.materials', { n: run.documents.length })}`
        : ''
      rows.push({
        key: `reading-${run.id}`,
        kind: 'reading',
        title: run.title || translate('welcomeHome.resume.readingFallback'),
        meta: `${chapters} · ${finished ? translate('welcomeHome.resume.readingDone') : translate('welcomeHome.resume.readingActive')}${materials}`,
        at: run.updated_at || run.created_at,
        path: `/platform/reading?run_id=${encodeURIComponent(run.id)}`,
        active: !finished,
      })
    })

  input.dueCards
    .slice(0, 2)
    .forEach((card) => {
      rows.push({
        key: `review-${card.id}`,
        kind: 'review',
        title: card.question,
        meta: translate('welcomeHome.resume.reviewDue'),
        at: card.due_at || card.updated_at,
        path: '/platform/review',
        active: true,
      })
    })

  input.sessions
    .filter((session) => !session.reading_run_id)
    .slice()
    .sort((a, b) => timeValue(b.updated_at || b.created_at, nowMs) - timeValue(a.updated_at || a.created_at, nowMs))
    .slice(0, 2)
    .forEach((session) => {
      rows.push({
        key: `chat-${session.id}`,
        kind: 'chat',
        title: session.title || translate('welcomeHome.resume.chatFallback'),
        meta: translate('welcomeHome.resume.chatMeta'),
        at: session.updated_at || session.created_at || null,
        path: `/platform/chat/${encodeURIComponent(session.id)}`,
        active: false,
      })
    })

  input.bases
    .slice()
    .sort((a, b) => timeValue(b.updated_at || b.created_at, nowMs) - timeValue(a.updated_at || a.created_at, nowMs))
    .slice(0, 2)
    .forEach((base) => {
      const docs = Number(base.knowledge_count ?? 0)
      rows.push({
        key: `kb-${base.id}`,
        kind: 'kb',
        title: base.name || translate('welcomeHome.resume.kbFallback'),
        meta: translate('welcomeHome.resume.kbDocs', { n: docs }),
        at: base.updated_at || base.created_at || null,
        path: `/platform/knowledge-bases/${encodeURIComponent(base.id)}`,
        active: false,
      })
    })

  return rows
    .sort((a, b) => timeValue(b.at, nowMs) - timeValue(a.at, nowMs))
    .slice(0, 8)
}

import {
  DUE_CARD_LIMIT,
  buildQueueRows,
  buildRiskRows,
} from './landingBoard'
import type { QueueRow, RiskRow } from './landingBoard'

export { DUE_CARD_LIMIT, RISK_ROW_LIMIT, QUEUE_ROW_LIMIT } from './landingBoard'
export { buildQueueRows, buildRiskRows } from './landingBoard'
export type { QueueRow, RiskRow } from './landingBoard'
function asArray<T>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : []
}

function num(value: unknown): number {
  const n = Number(value)
  return Number.isFinite(n) ? n : 0
}

export function useLandingSnapshot(translate: Translate) {
  const review = ref<ReviewSnapshot | null>(null)
  const ingest = ref<IngestSnapshot | null>(null)
  const reviewState = ref<BlockState>('loading')
  const ingestState = ref<BlockState>('loading')
  const resumeState = ref<BlockState>('loading')
  const loadedAt = ref<number | null>(null)
  const refreshing = ref(false)

  const dueCards = ref<ReviewCard[]>([])
  const newCards = ref<ReviewCard[]>([])
  const readingRuns = ref<ReadingHistoryItem[]>([])
  const sessions = ref<Array<{ id: string; title?: string; updated_at?: string; created_at?: string; reading_run_id?: string }>>([])
  const bases = ref<Array<{ id: string; name?: string; knowledge_count?: number; updated_at?: string; created_at?: string }>>([])
  /** `/review/cards?due_only` 的卡，带 `vulnerability`，供遗忘风险与队列预览共用。 */
  const dueCardDetails = ref<ReviewCard[]>([])
  const cardsState = ref<BlockState>('loading')

  const resumeRows = computed(() => buildResumeRows({
    reading: readingRuns.value,
    dueCards: dueCards.value,
    sessions: sessions.value,
    bases: bases.value,
  }, translate, Date.now()))

  const riskRows = computed(() => buildRiskRows(dueCardDetails.value, translate))
  const queueRows = computed(() => buildQueueRows(dueCardDetails.value))
  /** 风险卡总数（不是被截断后的 riskRows 长度），供 KPI 数字与「全部 n 张」用。 */
  const riskTotal = computed(() => dueCardDetails.value.filter(
    (card) => card.vulnerability === 'severe' || card.vulnerability === 'warning',
  ).length)

  async function load(): Promise<void> {
    refreshing.value = true
    const startedAt = Date.now()

    const queueCall = getReviewQueue()
    const statsCall = getReviewStats(90)
    const cardsCall = listReviewCards({ due_only: true, limit: DUE_CARD_LIMIT })
    const basesCall = listKnowledgeBases()
    const readingCall = listReadingHistory(20)
    const sessionsCall = getSessionsList(1, 6)
    const trashCall = listKnowledgeTrash({ page: 1, page_size: 1 })

    const [queueRes, statsRes, cardsRes, basesRes, readingRes, sessionsRes, trashRes] = await Promise.allSettled([
      queueCall, statsCall, cardsCall, basesCall, readingCall, sessionsCall, trashCall,
    ])

    // ── 复习 ──────────────────────────────────────────────────────────────
    if (queueRes.status === 'fulfilled' || statsRes.status === 'fulfilled') {
      const queue = queueRes.status === 'fulfilled' ? (queueRes.value?.data ?? null) : null
      const stats = statsRes.status === 'fulfilled' ? (statsRes.value?.data ?? null) : null
      dueCards.value = asArray<ReviewCard>(queue?.due)
      newCards.value = asArray<ReviewCard>(queue?.new)
      review.value = {
        due: queue ? num(queue.due?.length) : 0,
        newCount: queue ? num(queue.new?.length) : 0,
        newLimit: queue ? num(queue.new_limit) : 0,
        limit: queue ? num(queue.limit) : 0,
        completedToday: queue ? num(queue.completed_today) : 0,
        streak: num(stats?.streak_days ?? queue?.streak_days),
        totalCards: num(stats?.total_cards),
        reviewed: num(stats?.reviewed),
        retention: num(stats?.retention),
        ratingDistribution: {
          easy: num(stats?.rating_distribution?.easy),
          remembered: num(stats?.rating_distribution?.remembered),
          fuzzy: num(stats?.rating_distribution?.fuzzy),
          forgot: num(stats?.rating_distribution?.forgot),
        },
        dueForecast: asArray<ReviewDueForecast>(stats?.due_forecast),
      }
      reviewState.value = queueRes.status === 'fulfilled' ? 'ready' : 'error'
    } else {
      dueCards.value = []
      newCards.value = []
      review.value = null
      reviewState.value = 'error'
    }

    // ── 知识库与入库 ──────────────────────────────────────────────────────
    let baseRows: Array<Record<string, unknown>> = []
    if (basesRes.status === 'fulfilled') {
      baseRows = asArray<Record<string, unknown>>(basesRes.value?.data)
      bases.value = baseRows.map((row) => ({
        id: String(row.id ?? ''),
        name: typeof row.name === 'string' ? row.name : undefined,
        knowledge_count: num(row.knowledge_count),
        updated_at: typeof row.updated_at === 'string' ? row.updated_at : undefined,
        created_at: typeof row.created_at === 'string' ? row.created_at : undefined,
      })).filter((row) => row.id)
    } else {
      bases.value = []
    }

    if (basesRes.status === 'fulfilled') {
      const documents = baseRows.reduce((sum, row) => sum + num(row.knowledge_count), 0)
      const chunks = baseRows.reduce((sum, row) => sum + num(row.chunk_count), 0)
      const processing = baseRows.reduce((sum, row) => sum + num(row.processing_count), 0)
      const processingBases = baseRows.filter((row) => row.is_processing === true).length
      // 失败数没有聚合接口，逐库 count 查询（page_size=1 只取 total）。
      const failedCounts = await Promise.allSettled(
        baseRows.map((row) => listKnowledgeFiles(String(row.id ?? ''), { page: 1, page_size: 1, parse_status: 'failed' })),
      )
      const failedResults = failedCounts.filter((item) => item.status === 'fulfilled')
      const failed = failedResults.reduce(
        (sum, item) => sum + num((item.value as unknown as { total?: number } | undefined)?.total),
        0,
      )
      const trashRes2 = trashRes.status === 'fulfilled' ? trashRes.value : null
      ingest.value = {
        bases: baseRows.length,
        documents,
        chunks,
        processing,
        processingBases,
        failed,
        failedKnown: baseRows.length > 0 && failedResults.length === baseRows.length,
        trash: num(trashRes2?.data?.total),
      }
      ingestState.value = trashRes.status === 'fulfilled' ? 'ready' : 'error'
    } else {
      ingest.value = null
      ingestState.value = 'error'
    }

    // ── 继续列表 ──────────────────────────────────────────────────────────
    readingRuns.value = readingRes.status === 'fulfilled' ? asArray<ReadingHistoryItem>(readingRes.value?.data) : []
    sessions.value = sessionsRes.status === 'fulfilled'
      ? asArray<{ id: string; title?: string; updated_at?: string; created_at?: string; reading_run_id?: string }>(sessionsRes.value?.data)
      : []
    resumeState.value = readingRes.status === 'fulfilled' || sessionsRes.status === 'fulfilled' || basesRes.status === 'fulfilled' ? 'ready' : 'error'

    // ── 待复习卡明细（风险 + 队列预览共用一次请求） ──────────────────────
    if (cardsRes.status === 'fulfilled') {
      dueCardDetails.value = asArray<ReviewCard>(cardsRes.value?.data)
      cardsState.value = 'ready'
    } else {
      // 接口挂了退回队列接口里的 due 数组：没有 vulnerability，风险卡会显示为空并标注不可用。
      dueCardDetails.value = dueCards.value
      cardsState.value = 'error'
    }

    loadedAt.value = startedAt
    refreshing.value = false
  }

  return {
    review,
    ingest,
    resumeRows,
    reviewState,
    ingestState,
    resumeState,
    loadedAt,
    refreshing,
    dueCards,
    newCards,
    riskRows,
    riskTotal,
    queueRows,
    cardsState,
    refresh: load,
  }
}
