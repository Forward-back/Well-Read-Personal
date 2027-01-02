/** 提问目录：只列用户提问；刻度采样、圆柱投影、搜索过滤和滚动映射都从这里取。 */

export const ACTIVE_QUESTION_TOP_OFFSET_PX = 72
export const PROMPT_PREVIEW_MAX_CHARS = 200

/** 每条刻度 11px 命中高：2px 线 + 上下 4.5px。 */
export const RAIL_TICK_PITCH_PX = 11
/** 刻度最多 20 条，更长的会话均匀采样。 */
export const RAIL_MAX_TICKS = 20
export const RAIL_MIN_TICKS = 3
/** 目录垂直居中，最多占容器高的 70%，上下留给输入区和边缘。 */
export const RAIL_MAX_HEIGHT_SHARE = 0.7
export const RAIL_NEIGHBORS = 3
export const RAIL_SEARCH_NEIGHBORS = 12
const RAIL_WHEEL_HALF_ARC = 1.06
const WHEEL_STEP_PX = 48
const NOTCH_DELTA = 120

export type ChatMessageLike = {
  id?: string
  role?: string
  content?: string
  images?: unknown[]
  attachments?: unknown[]
  created_at?: string
}

export type PromptOutlineItem = {
  id: string
  /** 折叠空白后的提问文本；只有图片或附件时为空。 */
  text: string
  hasAttachments: boolean
  createdAt: string
  /** 该提问之后第一条回答的纯文本摘要，最多 200 字。 */
  reply: string
}

export type PromptAnchor = {
  id: string
  offsetTop: number
  offsetBottom: number
}

export type PromptMatch = { start: number; end: number }

export type PromptSearchResult = {
  item: PromptOutlineItem
  matches: PromptMatch[]
}

export function isChatOverflowing(scrollHeight: number, clientHeight: number): boolean {
  return scrollHeight > clientHeight
}

export function shouldShowQuestionMinimap(overflowing: boolean, promptCount: number): boolean {
  return overflowing && promptCount >= 2
}

export function normalizePromptText(content: string | undefined): string {
  return (content ?? '').replace(/\s+/g, ' ').trim()
}

export function answerPreviewText(content: string | undefined): string {
  const normalized = (content ?? '')
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[#>*_~-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
  return normalized
}

/** 在码点边界截断，避免留下半个代理对。 */
export function truncatePreview(text: string, maxChars: number): string {
  if (text.length <= maxChars) return text
  const last = text.charCodeAt(maxChars - 1)
  const end = last >= 0xd800 && last <= 0xdbff ? maxChars - 1 : maxChars
  return text.slice(0, end).trimEnd()
}

export function collectPromptOutline(messages: ChatMessageLike[]): PromptOutlineItem[] {
  const prompts: PromptOutlineItem[] = []
  for (let index = 0; index < messages.length; index++) {
    const message = messages[index]
    if (message.role !== 'user' || !message.id) continue

    let reply = ''
    for (let next = index + 1; next < messages.length; next++) {
      const following = messages[next]
      if (following.role === 'user') break
      if (following.role === 'assistant') {
        reply = truncatePreview(answerPreviewText(following.content), PROMPT_PREVIEW_MAX_CHARS)
        break
      }
    }

    prompts.push({
      id: message.id,
      text: normalizePromptText(message.content),
      hasAttachments:
        (message.images?.length ?? 0) > 0 || (message.attachments?.length ?? 0) > 0,
      createdAt: message.created_at ?? '',
      reply,
    })
  }
  return prompts
}

export function promptDisplayText(item: PromptOutlineItem, attachmentPlaceholder: string): string {
  return item.text.length > 0 ? item.text : attachmentPlaceholder
}

/** 容器高度能放下的刻度数：70% 高、11px 一条，最少 3 条、最多 20 条。 */
export function railTickCapacity(listHeight: number): number {
  const fit = Math.floor((listHeight * RAIL_MAX_HEIGHT_SHARE) / RAIL_TICK_PITCH_PX)
  return Math.min(RAIL_MAX_TICKS, Math.max(RAIL_MIN_TICKS, fit))
}

/** 超过上限时均匀采样，保留首尾、当前条以及聚焦/预览中的条。 */
export function selectRailTicks<T extends { id: string }>(
  items: readonly T[],
  keepIds: ReadonlyArray<string | null | undefined>,
  maxTicks: number,
): T[] {
  if (maxTicks <= 0) return []
  if (items.length <= maxTicks) return [...items]

  const maxIndex = items.length - 1
  const sampled = new Set<number>()
  for (let slot = 0; slot < maxTicks; slot += 1) {
    sampled.add(Math.round((slot * maxIndex) / (maxTicks - 1)))
  }

  const kept = new Set<number>([0, maxIndex])
  for (const id of keepIds) {
    if (id == null) continue
    const index = items.findIndex((item) => item.id === id)
    if (index >= 0) kept.add(index)
  }
  for (const keep of kept) {
    if (sampled.has(keep)) continue
    sampled.add(keep)
    // 只挪走没被保留的中间刻度，避免采样暗示错误的会话首尾。
    let evict: number | null = null
    let evictDistance = Number.POSITIVE_INFINITY
    for (const index of sampled) {
      const distance = Math.abs(index - keep)
      if (!kept.has(index) && distance < evictDistance) {
        evict = index
        evictDistance = distance
      }
    }
    if (evict !== null) sampled.delete(evict)
  }

  const ordered: T[] = []
  for (const index of Array.from(sampled).sort((left, right) => left - right)) {
    const item = items[index]
    if (item) ordered.push(item)
  }
  return ordered
}

// 刻度按圆柱投影排布：中间疏、两端密，配合 depth 缩放出放大镜效果。
export function railWheelHeight(count: number): number {
  return count * RAIL_TICK_PITCH_PX
}

export function railWheelY(slot: number, count: number): number {
  if (count <= 0) return 0
  const half = railWheelHeight(count) / 2
  const angle = ((slot * 2) / count - 1) * RAIL_WHEEL_HALF_ARC
  return half * (1 + Math.sin(angle) / Math.sin(RAIL_WHEEL_HALF_ARC))
}

export function railWheelDepth(slot: number, count: number): number {
  if (count <= 0) return 0
  return Math.cos((((slot + 0.5) * 2) / count - 1) * RAIL_WHEEL_HALF_ARC)
}

/** 指针附近刻度放大：像放大镜一样跟手，中心最多 2.5 倍、约一条刻度间距外衰减。 */
export const RAIL_POINTER_GAIN = 1.5
export const RAIL_POINTER_SIGMA_PX = RAIL_TICK_PITCH_PX

export function railPointerScale(tickCenterY: number, pointerY: number | null): number {
  if (pointerY === null) return 1
  const dy = tickCenterY - pointerY
  return 1 + RAIL_POINTER_GAIN * Math.exp(-0.5 * (dy / RAIL_POINTER_SIGMA_PX) ** 2)
}

type WheelStepEvent = { deltaMode: number; deltaY: number; wheelDeltaY?: number }

/** 行模式和 Chromium 鼠标滚轮一格 = 一条；触摸板保留小数位移累加。 */
export function railWheelSteps(event: WheelStepEvent, pageSize: number): number {
  const { deltaMode, deltaY } = event
  if (deltaMode === 2) return deltaY * pageSize
  if (deltaMode === 1) return Math.sign(deltaY) * Math.max(1, Math.round(Math.abs(deltaY) / 3))
  if (typeof event.wheelDeltaY === 'number') {
    const notches = Math.abs(event.wheelDeltaY) / NOTCH_DELTA
    if (notches > 0 && Number.isInteger(notches)) return Math.sign(deltaY) * notches
  }
  return deltaY / WHEEL_STEP_PX
}

/** 只在提问文本的前 200 字里找；整句命中就只标整句，否则按空格分词全含。 */
export function filterPromptOutline(
  items: readonly PromptOutlineItem[],
  query: string,
): PromptSearchResult[] {
  const phrase = query.trim().toLocaleLowerCase()
  if (!phrase) return []
  const words = [...new Set(phrase.split(/\s+/))]
  const results: PromptSearchResult[] = []
  for (const item of items) {
    const label = truncatePreview(item.text, PROMPT_PREVIEW_MAX_CHARS)
    const lower = label.toLocaleLowerCase()
    const terms = lower.includes(phrase) ? [phrase] : words
    if (!terms.every((term) => lower.includes(term))) continue
    const matches = terms.map((term) => {
      const start = lower.indexOf(term)
      return { start, end: start + term.length }
    })
    results.push({ item, matches })
  }
  return results
}

export type PromptRowDisplay = { text: string; marks: PromptMatch[] }

const LEADING_ELLIPSIS = '…'

/** 命中位置太靠后时从命中前截断并加省略号；否则保留句首。 */
export function searchRowDisplay(
  label: string,
  matches: readonly PromptMatch[],
  maxPrefix = 24,
): PromptRowDisplay {
  const marks: PromptMatch[] = []
  for (const range of [...matches].sort((a, b) => a.start - b.start)) {
    const last = marks[marks.length - 1]
    if (last && range.start <= last.end) last.end = Math.max(last.end, range.end)
    else marks.push({ ...range })
  }
  const mark = marks[0]
  if (!mark || mark.start <= maxPrefix) return { text: label, marks }
  const space = label.indexOf(' ', mark.start - maxPrefix)
  const cut = space !== -1 && space < mark.start ? space + 1 : mark.start
  const shift = LEADING_ELLIPSIS.length - cut
  return {
    text: LEADING_ELLIPSIS + label.slice(cut),
    marks: marks.map(({ start, end }) => ({ start: start + shift, end: end + shift })),
  }
}

export type HighlightPart = { text: string; mark: boolean }

/** 把一行文字按命中区间切成高亮片段。 */
export function highlightSegments(text: string, marks: readonly PromptMatch[]): HighlightPart[] {
  const parts: HighlightPart[] = []
  let cursor = 0
  for (const { start, end } of marks) {
    const from = Math.max(cursor, Math.min(start, text.length))
    const to = Math.max(from, Math.min(end, text.length))
    if (from > cursor) parts.push({ text: text.slice(cursor, from), mark: false })
    if (to > from) parts.push({ text: text.slice(from, to), mark: true })
    cursor = to
  }
  if (cursor < text.length) parts.push({ text: text.slice(cursor), mark: false })
  return parts
}

export function promptAgeText(
  createdAt: string | undefined,
  now: number,
  locale: string,
): string {
  if (!createdAt) return ''
  const time = Date.parse(createdAt)
  if (!Number.isFinite(time)) return ''
  const seconds = Math.round((time - now) / 1000)
  const abs = Math.abs(seconds)
  let unit: Intl.RelativeTimeFormatUnit = 'second'
  let value = seconds
  if (abs >= 86400) {
    unit = 'day'
    value = Math.round(seconds / 86400)
  } else if (abs >= 3600) {
    unit = 'hour'
    value = Math.round(seconds / 3600)
  } else if (abs >= 60) {
    unit = 'minute'
    value = Math.round(seconds / 60)
  }
  try {
    return new Intl.RelativeTimeFormat(locale, { numeric: 'auto' }).format(value, unit)
  } catch {
    return ''
  }
}

export function offsetFromScrollContent(
  anchorTop: number,
  containerTop: number,
  scrollTop: number,
): number {
  return anchorTop - containerTop + scrollTop
}

/** 滚动到顶偏移之前最后一条提问就是当前条；都不在阈值上方时取第一条。 */
export function activeQuestionId(
  items: Array<{ id: string; offsetTop: number }>,
  scrollTop: number,
  topOffsetPx: number = ACTIVE_QUESTION_TOP_OFFSET_PX,
): string | null {
  if (items.length === 0) return null
  const threshold = scrollTop + topOffsetPx
  let activeId: string | null = null
  for (const item of items) {
    if (item.offsetTop <= threshold) activeId = item.id
  }
  return activeId ?? items[0].id
}
