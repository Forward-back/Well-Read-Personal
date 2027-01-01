<script setup lang="ts">
/**
 * 首页日历板的当日明细抽屉。
 *
 * 外壳复用设置面的 `SettingDrawer`（标题/副标题/图标/可拖宽/宽度持久化/Esc 与遮罩关闭），
 * 这样首页抽屉与其余页面的抽屉是同一套视觉与交互，不再自造头部。
 *
 * 内容：概览 → 曲线 → 当天活动流水。流水与活动页共用同一套 git-graph 读模型
 * （`composables/activityTimeline.ts` + `gitGraph.ts`）：时间走总线，同一件材料的动作
 * 分出一条支线，复习会话与技能调用也按真实时间落进流水。视觉照
 * `docs/02-需求与设计/05-首页看板/index.html`，并按界面规范收口（文字 ≥12px、圆角 ≤4px）。
 * 抽屉 teleport 到 body，所以这里的样式只吃 `--td-*` 与全局 `--wr-*`，不吃 `.landing` 作用域下的 `--kb-*`。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { ChevronRightIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { DayDetail, DayReadingAnnotation, TimelineNode } from '@/api/dashboard'
import { GRAPH_ROW_H } from '@/composables/gitGraph'
import {
  ACTIVITY_LIMIT,
  buildActivityEvents,
  moduleColor,
  type ActivityEvent,
  type BoardCell,
  type ModuleKey,
} from '@/composables/landingBoard'
import {
  TIMELINE_LANE_KEY,
  TIMELINE_TRUNK,
  TIMELINE_TRUNK_COLOR,
  activityTimelineNodes,
  buildTimelineGraph,
  timelineRowSvg,
  timelineTone,
  type TimelineBranch,
  type TimelineRow,
} from '@/composables/activityTimeline'

echarts.use([BarChart, GridComponent, TooltipComponent, CanvasRenderer])

const props = defineProps<{
  visible: boolean
  date: string
  cell: BoardCell | null
  detail: DayDetail | null
  state: 'loading' | 'ready' | 'error'
  trend: Array<{ date: string; total: number }>
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'pick', date: string): void
  (e: 'open', path: string): void
  (e: 'retry'): void
}>()

const { t } = useI18n()
const translate = (key: string, options?: Record<string, unknown>) =>
  t(key, options as Record<string, never>)

const MODULE_LABEL: Record<ModuleKey, string> = {
  review: 'welcomeHome.cal.legend.review',
  reading: 'welcomeHome.cal.legend.reading',
  knowledge: 'welcomeHome.cal.legend.knowledge',
  chat: 'welcomeHome.cal.legend.chat',
  agent: 'welcomeHome.cal.legend.agent',
  skills: 'welcomeHome.cal.legend.skills',
}
const STATUS_LABEL: Record<string, string> = {
  active: 'welcomeHome.drawer.statusOpen',
  finished: 'welcomeHome.drawer.statusFinished',
  completed: 'welcomeHome.drawer.statusFinished',
  failed: 'welcomeHome.drawer.statusFailed',
  processing: 'welcomeHome.drawer.statusProcessing',
  pending: 'welcomeHome.drawer.statusPending',
  stopped: 'welcomeHome.drawer.statusStopped',
  abandoned: 'welcomeHome.drawer.statusStopped',
  interrupted: 'welcomeHome.drawer.statusStopped',
  expired: 'welcomeHome.drawer.statusExpired',
  open: 'welcomeHome.drawer.statusOpen',
}
const RATING_LABEL: Record<string, string> = {
  easy: 'welcomeHome.drawer.ratingEasy',
  remembered: 'welcomeHome.drawer.ratingRemembered',
  fuzzy: 'welcomeHome.drawer.ratingFuzzy',
  forgot: 'welcomeHome.drawer.ratingForgot',
}

const moduleLabel = (key: ModuleKey) => translate(MODULE_LABEL[key])
/** 时间线节点用的是后端模块名（ingest / skill），借 token 键翻回同一套文案。 */
const laneLabel = (row: TimelineRow) => moduleLabel(TIMELINE_LANE_KEY[row.node.module])
const statusLabel = (status?: string) =>
  status ? translate(STATUS_LABEL[status] ?? 'welcomeHome.drawer.statusOpen') : ''
const ratingLabel = (rating: string) => translate(RATING_LABEL[rating] ?? 'welcomeHome.drawer.ratingFuzzy')

const headDate = computed(() => {
  if (!props.date) return ''
  const date = new Date(`${props.date}T00:00:00`)
  if (Number.isNaN(date.getTime())) return props.date
  return new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric', weekday: 'long' }).format(date)
})

const clockTime = (iso: string) => {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(date)
}

/** 概览条：格子上的数字拆成五个模块，每块都能点进去。 */
const overview = computed(() => {
  const stats = props.detail?.stats ?? props.cell?.usage
  if (!stats) return []
  const rows: Array<{ key: ModuleKey; count: number; path: string; extra: string }> = [
    { key: 'review', count: stats.review.reviewed, path: '/platform/review', extra: stats.review.retention !== null
      ? translate('welcomeHome.drawer.retention', { value: stats.review.retention }) : '' },
    { key: 'reading', count: stats.reading.runs, path: '/platform/reading', extra: stats.reading.steps
      ? translate('welcomeHome.drawer.steps', { value: stats.reading.steps }) : '' },
    { key: 'knowledge', count: stats.ingest.documents, path: '/platform/knowledge-bases', extra: stats.ingest.chunks
      ? translate('welcomeHome.drawer.chunks', { value: stats.ingest.chunks }) : '' },
    { key: 'chat', count: stats.chat.questions, path: '/platform/creatChat', extra: stats.chat.citations
      ? translate('welcomeHome.drawer.citations', { value: stats.chat.citations }) : '' },
    { key: 'agent', count: stats.agent.sessions, path: '/platform/agent', extra: '' },
    { key: 'skills', count: props.detail?.skills.reduce((sum, row) => sum + row.count, 0) ?? 0,
      path: '/platform/skills', extra: '' },
  ]
  return rows.filter((row) => row.count > 0)
})

const totalLabel = computed(() => translate('welcomeHome.drawer.total', { n: props.cell?.total ?? 0 }))

const expanded = ref<Set<string>>(new Set())
function toggle(key: string): void {
  const next = new Set(expanded.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  expanded.value = next
}

/**
 * 时间线：抽屉的日明细事件 → 活动页同一套对象节点（总线 + 材料支线）。
 * 行、SVG 图元与分支标签全部走 `activityTimeline.ts`，不在这里另起一套几何。
 */
const events = computed(() => buildActivityEvents(props.detail))
const nodes = computed(() => activityTimelineNodes(events.value))
const showAll = ref(false)
const graph = computed(() => buildTimelineGraph(
  nodes.value,
  showAll.value ? Number.MAX_SAFE_INTEGER : ACTIVITY_LIMIT,
))
const rows = computed<TimelineRow[]>(() => graph.value.days.flatMap((day) => day.rows))
const eventById = computed(() => new Map(events.value.map((event) => [event.id, event])))
const eventOf = (row: TimelineRow): ActivityEvent => eventById.value.get(row.node.id) as ActivityEvent
const hidden = computed(() => Math.max(0, events.value.length - rows.value.length))
const rowSvg = computed(() => {
  const map = new Map<string, ReturnType<typeof timelineRowSvg>>()
  for (const row of rows.value) {
    map.set(row.node.id, timelineRowSvg(row, graph.value, 'var(--wr-activity-node-stroke)'))
  }
  return map
})

/** ref 键 → 支线信息；总线上的行不在这张表里。 */
const branchByKey = computed<Map<string, TimelineBranch>>(() =>
  new Map(graph.value.branches.map((branch) => [branch.key, branch])),
)
/** 一行落在哪条线上：材料 id，或者 `trunk`。 */
const rowKey = (row: TimelineRow): string => row.graph.commit.refs[0] ?? TIMELINE_TRUNK
/** 支线徽章的文字：材料标题，后端没给标题时退回该行对象自己的标题。 */
const branchLabel = (row: TimelineRow): string => {
  const branch = branchByKey.value.get(rowKey(row))
  return branch ? branch.title || row.node.title : ''
}
/** 悬停或聚焦某行时只亮它所在的那条线，其余降透明：支线从哪分出来、并回哪儿，一眼能追。 */
const hoverKey = ref('')

const badgeText = (row: TimelineRow): string => {
  const node = row.node
  if (node.kind === 'review_card') return node.sub ? ratingLabel(node.sub) : ''
  return statusLabel(node.status)
}
const toneCode = (node: TimelineNode): string | undefined =>
  node.kind === 'review_card' ? node.sub : node.status
const toneClass = (code?: string) => `is-${timelineTone(code)}`

const metaText = (node: TimelineNode): string => {
  if (!node.count) return ''
  switch (node.kind) {
    case 'review_session':
      return translate('welcomeHome.drawer.cards', { n: node.count })
    case 'reading_run':
      return translate('welcomeHome.drawer.steps', { value: node.count })
    case 'document':
      return translate('welcomeHome.drawer.chunks', { value: node.count })
    case 'chat_session':
    case 'agent_session':
      return translate('welcomeHome.drawer.questions', { n: node.count })
    default:
      return ''
  }
}

const noteSummary = (event: ActivityEvent): string => {
  const notes = event.notes
  if (!notes) return ''
  const parts: string[] = []
  if (notes.questions) parts.push(translate('welcomeHome.drawer.noteQuestion', { n: notes.questions }))
  if (notes.conclusions) parts.push(translate('welcomeHome.drawer.noteConclusion', { n: notes.conclusions }))
  if (notes.terms) parts.push(translate('welcomeHome.drawer.noteTerm', { n: notes.terms }))
  if (notes.contradictions) parts.push(translate('welcomeHome.drawer.noteContradiction', { n: notes.contradictions }))
  return parts.join(' · ')
}

const hasDetail = (event: ActivityEvent): boolean => Boolean(
  event.error
    || event.sections?.length
    || event.annotations?.length
    || event.messages?.length
    || noteSummary(event),
)

/** 批注深链：有知识库 id 时直达那一块，缺知识库 id 时退回这条事件自己的落点。 */
const annotationPath = (note: DayReadingAnnotation, event: ActivityEvent): string =>
  note.knowledge_base_id && note.knowledge_id
    ? `/platform/knowledge-bases/${encodeURIComponent(note.knowledge_base_id)}?knowledge_id=${encodeURIComponent(note.knowledge_id)}${note.chunk_id ? `&chunk_id=${encodeURIComponent(note.chunk_id)}` : ''}`
    : event.path

/** 智能体会话的落点自带 `?session=`，消息参数不能再拼一个问号。 */
const messagePath = (event: ActivityEvent, messageID: string): string =>
  `${event.path}${event.path.includes('?') ? '&' : '?'}message_id=${encodeURIComponent(messageID)}`

/** 整段窗口都没有投入时，曲线只是噪音。 */
const trendHasData = computed(() => props.trend.some((row) => row.total > 0))
const hasAnyDetail = computed(() => events.value.length > 0)

const chartEl = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let observer: ResizeObserver | null = null
let themeObserver: MutationObserver | null = null

function cssVar(name: string, fallback: string): string {
  if (typeof window === 'undefined') return fallback
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim()
  return value || fallback
}

function renderChart() {
  if (!chartEl.value || !props.trend.length) return
  if (!chart) {
    chart = echarts.init(chartEl.value)
    chart.on('click', (params) => {
      const row = props.trend[Number(params.dataIndex)]
      if (row) emit('pick', row.date)
    })
    observer = new ResizeObserver(() => chart?.resize())
    observer.observe(chartEl.value)
    // 抽屉挂在 body 上，主题切换时重画一次，否则柱条还是上一个主题的颜色。
    themeObserver = new MutationObserver(() => renderChart())
    themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'theme-mode'] })
  }
  const text = cssVar('--td-text-color-secondary', '#787774')
  const primary = cssVar('--td-text-color-primary', '#292929')
  const border = cssVar('--td-component-stroke', '#e1e4e8')
  const surface = cssVar('--td-bg-color-container', '#ffffff')
  const quiet = cssVar('--td-bg-color-container-hover', '#f2f3f5')
  // 曲线画的是「当天总投入」，不属于任何单个模块，所以用页面主操作色而不是模块色。
  const accent = cssVar('--td-brand-color', '#07c05f')
  const selected = props.date
  chart.setOption({
    animation: false,
    grid: { left: 4, right: 8, top: 18, bottom: 20, containLabel: true },
    textStyle: { color: text, fontSize: 12 },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: surface,
      borderColor: border,
      textStyle: { color: primary, fontSize: 12 },
      formatter: (points: Array<{ dataIndex: number }>) => {
        const point = Array.isArray(points) ? points[0] : points
        const row = props.trend[point?.dataIndex ?? 0]
        if (!row) return ''
        return `${row.date}<br/>${translate('welcomeHome.drawer.total', { n: row.total })}`
      },
    },
    xAxis: {
      type: 'category',
      data: props.trend.map((row) => row.date.slice(8)),
      axisLabel: { color: text, fontSize: 12, interval: 2 },
      axisLine: { lineStyle: { color: border } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      axisLabel: { color: text, fontSize: 12 },
      axisLine: { show: false },
      axisTick: { show: false },
      splitLine: { lineStyle: { color: border } },
    },
    series: [{
      type: 'bar',
      data: props.trend.map((row) => ({
        value: row.total,
        itemStyle: { color: row.date === selected ? accent : quiet, borderRadius: 2 },
      })),
      barMaxWidth: 14,
    }],
  }, true)
}

function disposeChart() {
  observer?.disconnect()
  observer = null
  themeObserver?.disconnect()
  themeObserver = null
  chart?.dispose()
  chart = null
}

watch(() => [props.visible, props.date, props.state], async () => {
  if (!props.visible) {
    disposeChart()
    return
  }
  expanded.value = new Set()
  showAll.value = false
  hoverKey.value = ''
  await nextTick()
  renderChart()
})

onBeforeUnmount(disposeChart)
</script>

<template>
  <SettingDrawer
    :visible="props.visible"
    :title="headDate"
    :description="totalLabel"
    icon="calendar"
    width="520px"
    :min-width="420"
    :max-width="820"
    storage-key="wr_landing_day"
    hide-footer
    @update:visible="(value: boolean) => { if (!value) emit('close') }"
  >
    <div class="day">
      <div v-if="props.state === 'loading'" class="day__loading" aria-busy="true">
        <span v-for="n in 4" :key="n" class="day__sk"></span>
      </div>
      <div v-else-if="props.state === 'error'" class="day__notice">
        <p class="day__error">{{ t('welcomeHome.drawer.error') }}</p>
        <button class="day__retry" type="button" @click="emit('retry')">{{ t('welcomeHome.drawer.retry') }}</button>
      </div>
      <template v-else>
        <section v-if="overview.length" class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('welcomeHome.drawer.modules') }}</h4>
          <ul class="day__mods">
            <li v-for="row in overview" :key="row.key">
              <button type="button" @click="emit('open', row.path)">
                <span class="day__dot" :style="{ background: moduleColor(row.key) }" aria-hidden="true"></span>
                <span class="day__mod-name">{{ moduleLabel(row.key) }}</span>
                <span class="day__mod-extra">{{ row.extra }}</span>
                <span class="day__mod-count">{{ row.count }}</span>
                <ChevronRightIcon size="13px" aria-hidden="true" />
              </button>
            </li>
          </ul>
        </section>

        <section v-if="trendHasData" class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">{{ t('welcomeHome.drawer.trend') }}</h4>
          <div ref="chartEl" class="day__chart"></div>
        </section>

        <p v-if="!hasAnyDetail" class="day__idle">{{ t('welcomeHome.drawer.idle') }}</p>

        <section v-if="rows.length" class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">
            {{ t('welcomeHome.drawer.flow') }}
            <span class="day__count">{{ events.length }}</span>
          </h4>
          <div class="flow__legend">
            <span class="flow__lane">
              <span class="flow__ldot" :style="{ background: TIMELINE_TRUNK_COLOR }" aria-hidden="true"></span>
              {{ t('welcomeHome.drawer.trunk') }}
            </span>
            <span v-for="branch in graph.branches" :key="branch.key" class="flow__lane flow__lane--branch"
              :title="branch.title || branch.key">
              <span class="flow__ldot" :style="{ background: moduleColor(TIMELINE_LANE_KEY[branch.module]) }"
                aria-hidden="true"></span>
              <span class="flow__lname">{{ branch.title || branch.key }}</span>
            </span>
          </div>
          <ol class="flow" :style="{ '--flow-w': `${graph.width}px` }">
            <li v-for="row in rows" :key="row.node.id" class="flow__rowwrap">
              <div
                class="flow__row"
                :class="{ 'is-fade': hoverKey !== '' && rowKey(row) !== hoverKey }"
                @mouseenter="hoverKey = rowKey(row)"
                @mouseleave="hoverKey = ''"
                @focusin="hoverKey = rowKey(row)"
                @focusout="hoverKey = ''"
              >
                <span class="flow__col">
                  <svg class="flow__g" :width="graph.width" :height="GRAPH_ROW_H" aria-hidden="true">
                    <path v-for="(seg, s) in (rowSvg.get(row.node.id)?.segments ?? [])" :key="s" :d="seg.d"
                      :stroke="seg.color" :stroke-width="seg.width" fill="none" />
                    <circle v-for="(nd, k) in (rowSvg.get(row.node.id)?.nodes ?? [])" :key="k" :cx="nd.cx"
                      :cy="nd.cy" :r="nd.r" :fill="nd.fill" :stroke="nd.stroke" :stroke-width="nd.strokeWidth"
                      :opacity="nd.opacity" />
                  </svg>
                </span>
                <div class="flow__main">
                  <span class="flow__time">{{ clockTime(row.node.at) }}</span>
                  <button type="button" class="flow__title" :title="row.node.title"
                    @click="emit('open', eventOf(row).path)">
                    {{ row.node.title }}
                  </button>
                  <span class="flow__badges">
                    <span v-if="branchLabel(row)" class="flow__badge flow__badge--branch"
                      :style="{ borderColor: row.graph.color }" :title="branchLabel(row)">
                      <span class="flow__bdot" :style="{ background: row.graph.color }" aria-hidden="true"></span>
                      {{ branchLabel(row) }}
                    </span>
                    <span v-else class="flow__badge flow__badge--branch"
                      :style="{ borderColor: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }">
                      <span class="flow__bdot" :style="{ background: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }"
                        aria-hidden="true"></span>
                      {{ laneLabel(row) }}
                    </span>
                    <span v-if="badgeText(row)" class="flow__badge" :class="toneClass(toneCode(row.node))">
                      {{ badgeText(row) }}
                    </span>
                  </span>
                  <span v-if="metaText(row.node)" class="flow__meta">{{ metaText(row.node) }}</span>
                  <button
                    v-if="hasDetail(eventOf(row))"
                    type="button"
                    class="flow__toggle"
                    :aria-expanded="expanded.has(row.node.id)"
                    :aria-label="t('welcomeHome.drawer.detailToggle')"
                    @click="toggle(row.node.id)"
                  >
                    <ChevronRightIcon size="13px" aria-hidden="true" />
                  </button>
                </div>
              </div>
              <div v-if="expanded.has(row.node.id)" class="flow__detail"
                :style="{ borderLeftColor: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }">
                <div class="flow__dhead">
                  <span class="flow__dtime">{{ clockTime(row.node.at) }}</span>
                  <button type="button" class="flow__dgo" @click="emit('open', eventOf(row).path)">
                    {{ t('welcomeHome.drawer.open') }}
                  </button>
                  <span class="flow__dmeta">
                    {{ laneLabel(row) }}<template v-if="metaText(row.node)"> · {{ metaText(row.node) }}</template>
                  </span>
                </div>
                <p v-if="eventOf(row).error" class="flow__error">{{ eventOf(row).error }}</p>
                <p v-if="eventOf(row).sections?.length" class="flow__chips">
                  <span v-for="sec in eventOf(row).sections!.slice(0, 8)" :key="sec.section_id" class="flow__chip"
                    :title="sec.title ? sec.section_id : undefined">
                    {{ sec.title || sec.section_id }} · {{ sec.actions }}
                  </span>
                </p>
                <p v-if="noteSummary(eventOf(row))" class="flow__notes">{{ noteSummary(eventOf(row)) }}</p>
                <ul v-if="eventOf(row).annotations?.length" class="flow__files">
                  <li v-for="note in eventOf(row).annotations" :key="note.id">
                    <button type="button" class="flow__file" @click="emit('open', annotationPath(note, eventOf(row)))">
                      <span class="flow__ftext" :title="note.quote + (note.comment ? ' — ' + note.comment : '')">「{{ note.quote }}」<span v-if="note.comment" class="flow__fsub"> — {{ note.comment }}</span></span>
                    </button>
                  </li>
                </ul>
                <ul v-if="eventOf(row).messages?.length" class="flow__files">
                  <li v-for="msg in eventOf(row).messages" :key="msg.message_id">
                    <button type="button" class="flow__file"
                      @click="emit('open', messagePath(eventOf(row), msg.message_id))">
                      <span class="flow__ftime">{{ clockTime(msg.created_at) }}</span>
                      <span class="flow__ftext" :title="msg.excerpt">{{ msg.excerpt }}</span>
                    </button>
                  </li>
                </ul>
                <p v-if="eventOf(row).truncated" class="flow__dhint">{{ t('welcomeHome.drawer.truncated') }}</p>
              </div>
            </li>
          </ol>
          <div v-if="hidden > 0" class="day__more">
            <button type="button" @click="showAll = true">
              {{ t('welcomeHome.drawer.more', { n: hidden }) }}
            </button>
          </div>
          <div v-else-if="events.length > ACTIVITY_LIMIT" class="day__more">
            <button type="button" @click="showAll = false">{{ t('welcomeHome.drawer.less') }}</button>
          </div>
        </section>
      </template>
    </div>
  </SettingDrawer>
</template>

<style scoped>
.day {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding-bottom: 24px;
}
.day__loading {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 8px 0;
}
.day__sk {
  display: block;
  height: 16px;
  border-radius: 3px;
  background: linear-gradient(90deg, var(--td-bg-color-container-hover) 0%, var(--td-bg-color-component) 40%, var(--td-bg-color-container-hover) 80%);
  background-size: 200% 100%;
  animation: day-shimmer 1.4s ease-in-out infinite;
}
.day__sk:nth-child(2) { width: 70%; }
.day__sk:nth-child(3) { width: 85%; }
@keyframes day-shimmer {
  from { background-position: 120% 0; }
  to { background-position: -20% 0; }
}
.day__notice {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 0;
}
.day__error {
  margin: 0;
  font-size: 13px;
  color: var(--td-error-color, #b5200d);
}
.day__retry {
  align-self: flex-start;
  border: 1px solid var(--td-component-stroke);
  background: transparent;
  border-radius: 4px;
  padding: 4px 10px;
  font: inherit;
  font-size: 12.5px;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.day__retry:hover {
  color: var(--td-text-color-primary);
  border-color: var(--td-component-border);
}
}

.day__mods {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.day__mods button {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 7px 8px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  text-align: left;
  cursor: pointer;
  color: var(--td-text-color-primary);
  font-size: 13px;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.day__mods button:hover {
  background: var(--td-bg-color-container-hover);
}
}

.day__dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
  flex: none;
}
.day__mod-name {
  flex: none;
  min-width: 52px;
}
.day__mod-extra {
  flex: 1;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.day__mod-count {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.day__count {
  font-size: 12px;
  font-weight: 500;
  color: var(--td-text-color-placeholder);
}
.day__more button {
  border: 0;
  background: transparent;
  padding: 5px 8px;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
  border-radius: 4px;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.day__more button:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
}
}

.day__chart {
  height: 132px;
  width: 100%;
}
.day__idle {
  margin: 0;
  padding: 4px 0 8px;
  font-size: 13px;
  color: var(--td-text-color-placeholder);
}

/* ---------- git 图谱活动流水：几何与行样式与活动页同源 ---------- */
.flow__legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  padding: 0 0 6px;
}
.flow__lane {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--td-text-color-secondary);
}
.flow__lane--branch {
  max-width: 150px;
}
.flow__ldot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
}
.flow__lname {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.flow {
  list-style: none;
  margin: 0;
  padding: 0;
}
.flow__row {
  display: grid;
  grid-template-columns: var(--flow-w, 68px) minmax(0, 1fr);
  align-items: stretch;
  transition: background 0.1s, opacity 0.12s;
}@media (hover: hover) and (pointer: fine) {
.flow__row:hover {
  background: var(--td-bg-color-container-hover);
}
}

/* 悬停某行时只有它所在那条线上的行保持全亮。 */
.flow__row.is-fade {
  opacity: 0.24;
}
.flow__col {
  position: relative;
  display: block;
}
.flow__g {
  display: block;
  overflow: visible;
}
.flow__main {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: 30px;
  padding-right: 8px;
  border-bottom: 1px solid var(--td-component-stroke);
}
.flow__rowwrap:last-child .flow__main {
  border-bottom: 0;
}
.flow__time {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.flow__title {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  border: 0;
  background: none;
  padding: 2px 0;
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  text-align: left;
  color: var(--td-text-color-primary);
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.flow__title:hover {
  color: var(--td-brand-color, #07c05f);
  text-decoration: underline;
  text-underline-offset: 2px;
}
}

.flow__badges {
  display: flex;
  gap: 4px;
  flex-shrink: 0;
  align-items: center;
}
.flow__badge {
  font-size: 12px;
  line-height: 1;
  padding: 3px 7px;
  border-radius: 4px;
  white-space: nowrap;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: 1px solid var(--td-component-stroke);
  color: var(--td-text-color-secondary);
}
.flow__badge--branch {
  color: var(--td-text-color-primary);
  /* 支线徽章装的是材料标题，长名字必须截断而不是把行挤没。 */
  max-width: 112px;
  overflow: hidden;
  text-overflow: ellipsis;
}
.flow__bdot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}
.flow__badge.is-good {
  color: var(--td-success-color, #096d48);
  border-color: color-mix(in srgb, var(--td-success-color, #096d48) 45%, transparent);
}
.flow__badge.is-warn {
  color: var(--td-warning-color, #895503);
  border-color: color-mix(in srgb, var(--td-warning-color, #895503) 45%, transparent);
}
.flow__badge.is-bad {
  color: var(--td-error-color, #b5200d);
  border-color: color-mix(in srgb, var(--td-error-color, #b5200d) 45%, transparent);
}
.flow__meta {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.flow__toggle {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 24px;
  min-height: 24px;
  border: 0;
  background: none;
  padding: 2px;
  border-radius: 3px;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.flow__toggle:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
}
}

.flow__toggle[aria-expanded="true"] svg {
  transform: rotate(90deg);
}

/* ---------- 行内明细面板：原型 d-panel ---------- */
.flow__detail {
  display: flex;
  flex-direction: column;
  gap: 4px;
  background: var(--td-bg-color-container-hover);
  border: 1px solid var(--td-component-stroke);
  border-left: 3px solid var(--td-brand-color);
  border-radius: 3px;
  margin: 2px 0 4px;
  padding: 10px 14px;
  animation: flow-detail-in 0.16s var(--wr-ease-out, cubic-bezier(0.23, 1, 0.32, 1)) both;
}
.flow__dhead {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 6px;
}
.flow__dtime {
  background: var(--td-bg-color-secondarycontainer, var(--td-bg-color-container));
  padding: 2px 7px;
  border-radius: 3px;
  font-size: 12px;
  font-family: 'Consolas', 'SF Mono', Menlo, monospace;
  color: var(--td-text-color-primary);
}
.flow__dgo {
  background: var(--td-brand-color, #07c05f);
  border: none;
  color: var(--td-text-color-anti, #fff);
  font-size: 12px;
  padding: 3px 10px;
  border-radius: 3px;
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.flow__dgo:hover {
  filter: brightness(1.08);
}
}

.flow__dmeta {
  color: var(--td-text-color-secondary);
  font-size: 12px;
}
.flow__error {
  margin: 0;
  font-size: 12px;
  color: var(--td-error-color, #b5200d);
  overflow-wrap: anywhere;
}
.flow__chips {
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 6px;
  font-size: 12px;
  color: var(--td-text-color-secondary);
}
.flow__chip {
  border: 1px solid var(--td-component-stroke);
  border-radius: 3px;
  padding: 1px 6px;
  font-variant-numeric: tabular-nums;
}
.flow__notes {
  margin: 0;
  font-size: 12px;
  color: var(--td-text-color-secondary);
}
.flow__files {
  list-style: none;
  margin: 0;
  padding: 0;
}
.flow__file {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 4px 0;
  border: 0;
  border-bottom: 1px dashed var(--td-component-stroke);
  background: none;
  font: inherit;
  font-size: 12px;
  text-align: left;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: transform 0.12s ease;
}
.flow__files li:last-child .flow__file {
  border-bottom: 0;
}@media (hover: hover) and (pointer: fine) {
.flow__file:hover {
  color: var(--td-text-color-primary);
}
}

.flow__ftime {
  flex: none;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.flow__ftext {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.flow__fsub {
  color: var(--td-text-color-placeholder);
}
.flow__dhint {
  margin: 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
@keyframes flow-detail-in {
  from { opacity: 0; }
  to { opacity: 1; }
}
.day__retry:focus-visible,
.day__mods button:focus-visible,
.day__more button:focus-visible,
.flow__title:focus-visible,
.flow__toggle:focus-visible,
.flow__dgo:focus-visible,
.flow__file:focus-visible {
  outline: 2px solid var(--td-brand-color, #07c05f);
  outline-offset: 1px;
}
.day__retry:active,
.day__mods button:active,
.day__more button:active,
.flow__title:active,
.flow__toggle:active,
.flow__dgo:active,
.flow__file:active {
  transform: scale(0.98);
}
@media (prefers-reduced-motion: reduce) {
  .day__sk,
  .flow__detail {
    animation: none;
  }
  .day__retry,
  .day__mods button,
  .day__more button,
  .flow__title,
  .flow__toggle,
  .flow__dgo,
  .flow__file {
    transition: none;
  }
  .day__retry:active,
  .day__mods button:active,
  .day__more button:active,
  .flow__title:active,
  .flow__toggle:active,
  .flow__dgo:active,
  .flow__file:active {
    transform: none;
  }
}
</style>
