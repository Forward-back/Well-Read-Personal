<script setup lang="ts">
/**
 * 首页日历板的当日明细抽屉。
 *
 * 外壳复用设置面的 `SettingDrawer`（标题/副标题/图标/可拖宽/宽度持久化/Esc 与遮罩关闭），
 * 这样首页抽屉与其余页面的抽屉是同一套视觉与交互，不再自造头部。
 *
 * 内容按模块分区：概览 → 曲线 → 复习 → 精读 → 知识库 → 问答 → 技能。
 * 每条对象都能跳进功能页；抽屉 teleport 到 body，所以这里的样式只吃 `--td-*`
 * 与全局 `--wr-mod-*`，不吃 `.landing` 作用域下的 `--kb-*`。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { ChevronRightIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { DayDetail } from '@/api/dashboard'
import {
  ACTIVITY_LIMIT,
  ACTIVITY_ROW,
  activityLinkPath,
  activityShapePath,
  buildActivityEvents,
  buildActivityExtras,
  buildActivityGraph,
  laneX,
  moduleColor,
  type ActivityEvent,
  type ActivityKind,
  type BoardCell,
  type GraphRow,
  type ModuleKey,
} from '@/composables/landingBoard'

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
  finished: 'welcomeHome.drawer.statusFinished',
  completed: 'welcomeHome.drawer.statusFinished',
  failed: 'welcomeHome.drawer.statusFailed',
  processing: 'welcomeHome.drawer.statusProcessing',
  pending: 'welcomeHome.drawer.statusPending',
  stopped: 'welcomeHome.drawer.statusStopped',
  abandoned: 'welcomeHome.drawer.statusStopped',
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

/** 复习卡片直达卡片视图并定位到那一张（消费端见 ReviewV3.vue 的 ?card=）。 */
/** 车道图例用模块的代表形状，与时间线节点的编码一致。 */
const LANE_SHAPE: Record<ModuleKey, ActivityKind> = {
  review: 'review_card',
  reading: 'reading_run',
  knowledge: 'document',
  chat: 'chat_session',
  agent: 'agent_session',
  skills: 'review_card',
}
const laneMark = (module: ModuleKey) => activityShapePath(LANE_SHAPE[module], 5.5, 5.5, 4.6)

/** 时间线：图谱是抽屉里唯一的时间轴，明细收进行内展开。 */
const events = computed(() => buildActivityEvents(props.detail))
const extras = computed(() => buildActivityExtras(props.detail))
const showAll = ref(false)
const graph = computed(() =>
  buildActivityGraph(events.value, showAll.value ? events.value.length : ACTIVITY_LIMIT),
)

const nodePath = (row: GraphRow) =>
  activityShapePath(row.event.kind, laneX(row.lane), ACTIVITY_ROW / 2, 5)

const badgeText = (event: ActivityEvent): string => {
  if (event.kind === 'review_card') return event.badge ? ratingLabel(event.badge) : ''
  if (event.kind === 'document' || event.kind === 'reading_run') return statusLabel(event.badge)
  return ''
}

const metaText = (event: ActivityEvent): string => {
  if (event.kind === 'review_card') return ''
  if (event.kind === 'reading_run') return translate('welcomeHome.drawer.steps', { value: event.count ?? 0 })
  if (event.kind === 'document') return translate('welcomeHome.drawer.chunks', { value: event.count ?? 0 })
  return translate('welcomeHome.drawer.questions', { n: event.count ?? 0 })
}

/** 状态不只靠颜色：文字已经写了是什么，tone 只是再上一层底色。 */
const GOOD = new Set(['easy', 'remembered', 'finished', 'completed'])
const WARN = new Set(['fuzzy', 'stopped', 'abandoned', 'interrupted', 'expired'])
const BAD = new Set(['forgot', 'failed'])
const tagTone = (event: ActivityEvent): string => {
  const code = event.badge ?? ''
  if (GOOD.has(code)) return 'is-good'
  if (WARN.has(code)) return 'is-warn'
  if (BAD.has(code)) return 'is-bad'
  return 'is-plain'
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

/** 整段窗口都没有投入时，曲线只是噪音。 */
const trendHasData = computed(() => props.trend.some((row) => row.total > 0))
const hasAnyDetail = computed(() => events.value.length + extras.value.length > 0)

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

        <section v-if="graph.rows.length" class="setting-drawer__section">
          <h4 class="setting-drawer__section-title">
            {{ t('welcomeHome.drawer.flow') }}
            <span class="day__count">{{ events.length }}</span>
          </h4>
          <div class="flow__lanes">
            <span v-for="module in graph.lanes" :key="module" class="flow__lane">
              <svg width="11" height="11" viewBox="0 0 11 11" aria-hidden="true">
                <path :d="laneMark(module)" :fill="moduleColor(module)" />
              </svg>
              <span>{{ moduleLabel(module) }}</span>
            </span>
          </div>
          <ol class="flow" :style="{ '--flow-w': `${graph.width}px` }">
            <li v-for="(row, index) in graph.rows" :key="row.event.id" class="flow__row">
              <span class="flow__col">
                <span
                  v-if="row.railTo"
                  class="flow__rail"
                  :class="{ 'is-gap': row.railGap }"
                  :style="{ left: `${laneX(row.lane)}px`, background: moduleColor(row.event.module) }"
                ></span>
                <svg class="flow__g" :width="graph.width" :height="ACTIVITY_ROW" aria-hidden="true">
                  <path
                    v-if="row.inFrom !== null"
                    class="flow__link"
                    :class="{ 'is-gap': row.gapBefore }"
                    :d="activityLinkPath(row)"
                    :stroke="moduleColor(row.event.module)"
                    pathLength="1"
                    :style="{ animationDelay: `${Math.min(index, 12) * 26}ms` }"
                  />
                  <path class="flow__node" :d="nodePath(row)" :fill="moduleColor(row.event.module)" />
                </svg>
              </span>
              <div class="flow__main">
                <div class="flow__line">
                  <span class="flow__time">{{ clockTime(row.event.at) }}</span>
                  <button type="button" class="flow__open" @click="emit('open', row.event.path)">
                    {{ row.event.title }}
                  </button>
                  <span v-if="badgeText(row.event)" class="flow__tag" :class="tagTone(row.event)">
                    {{ badgeText(row.event) }}
                  </span>
                  <span v-if="metaText(row.event)" class="flow__meta">{{ metaText(row.event) }}</span>
                  <button
                    v-if="hasDetail(row.event)"
                    type="button"
                    class="flow__toggle"
                    :aria-expanded="expanded.has(row.event.id)"
                    :aria-label="t('welcomeHome.drawer.detailToggle')"
                    @click="toggle(row.event.id)"
                  >
                    <ChevronRightIcon size="13px" aria-hidden="true" />
                  </button>
                </div>
                <div v-if="expanded.has(row.event.id)" class="flow__detail">
                  <p v-if="row.event.error" class="flow__error">{{ row.event.error }}</p>
                  <p v-if="row.event.sections?.length" class="day__chips">
                    <span v-for="sec in row.event.sections.slice(0, 8)" :key="sec.section_id" class="day__chip">
                      {{ sec.section_id }} · {{ sec.actions }}
                    </span>
                  </p>
                  <p v-if="noteSummary(row.event)" class="day__notes">{{ noteSummary(row.event) }}</p>
                  <ul v-if="row.event.annotations?.length" class="day__quotes">
                    <li v-for="note in row.event.annotations" :key="note.id">
                      <button type="button" @click="emit('open', note.knowledge_id
                        ? `/platform/knowledge-bases/${encodeURIComponent(note.knowledge_id)}?knowledge_id=${encodeURIComponent(note.knowledge_id)}${note.chunk_id ? `&chunk_id=${encodeURIComponent(note.chunk_id)}` : ''}`
                        : row.event.path)">
                        「{{ note.quote }}」<span v-if="note.comment"> — {{ note.comment }}</span>
                      </button>
                    </li>
                  </ul>
                  <ul v-if="row.event.messages?.length" class="day__quotes">
                    <li v-for="msg in row.event.messages" :key="msg.message_id">
                      <button type="button" @click="emit('open', `${row.event.path}?message_id=${encodeURIComponent(msg.message_id)}`)">
                        <span class="day__time">{{ clockTime(msg.created_at) }}</span>{{ msg.excerpt }}
                      </button>
                    </li>
                  </ul>
                  <p v-if="row.event.truncated" class="flow__more">{{ t('welcomeHome.drawer.truncated') }}</p>
                </div>
              </div>
            </li>
          </ol>
          <div v-if="graph.hidden" class="day__more">
            <button type="button" @click="showAll = true">
              {{ t('welcomeHome.drawer.more', { n: graph.hidden }) }}
            </button>
          </div>
          <div v-else-if="events.length > ACTIVITY_LIMIT" class="day__more">
            <button type="button" @click="showAll = false">{{ t('welcomeHome.drawer.less') }}</button>
          </div>
          <ul v-if="extras.length" class="flow__extras">
            <li v-for="row in extras" :key="row.key">
              <button type="button" @click="emit('open', row.path)">
                <span class="day__dot" :style="{ background: moduleColor(row.module) }" aria-hidden="true"></span>
                {{ t(`welcomeHome.drawer.${row.key}`, { n: row.count }) }}
              </button>
            </li>
          </ul>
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
}
.day__retry:hover {
  color: var(--td-text-color-primary);
  border-color: var(--td-component-border);
}
.day__mods,
.day__list,
.day__quotes {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.day__mods button,
.day__list button {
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
}
.day__mods button:hover,
.day__list button:hover {
  background: var(--td-bg-color-container-hover);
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
.day__item-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.day__item-meta {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.day__time {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
  margin-right: 8px;
}
.day__count {
  font-size: 12px;
  font-weight: 500;
  color: var(--td-text-color-placeholder);
}
.day__list--cards button {
  font-size: 12.5px;
}
.day__tag {
  flex: none;
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 3px;
  border: 1px solid transparent;
}
.day__tag.is-easy,
.day__tag.is-remembered {
  color: var(--td-success-color, #096d48);
  background: color-mix(in srgb, var(--td-success-color, #096d48) 10%, transparent);
}
.day__tag.is-fuzzy {
  color: var(--td-warning-color, #895503);
  background: color-mix(in srgb, var(--td-warning-color, #895503) 12%, transparent);
}
.day__tag.is-forgot {
  color: var(--td-error-color, #b5200d);
  background: color-mix(in srgb, var(--td-error-color, #b5200d) 10%, transparent);
}
.day__group {
  padding-bottom: 4px;
}
.day__chips,
.day__notes {
  margin: 0;
  padding: 0 8px 2px 24px;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.day__chip {
  border: 1px solid var(--td-component-stroke);
  border-radius: 3px;
  padding: 0 5px;
  font-variant-numeric: tabular-nums;
}
.day__quotes {
  padding-left: 24px;
}
.day__quotes button {
  display: block;
  width: 100%;
  text-align: left;
  border: 0;
  background: none;
  padding: 3px 8px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  border-radius: 3px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.day__quotes button:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
}
.day__error-line {
  margin: 0;
  padding: 0 8px 4px 24px;
  font-size: 12px;
  color: var(--td-error-color, #b5200d);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.day__more button {
  border: 0;
  background: transparent;
  padding: 5px 8px;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
  border-radius: 4px;
}
.day__more button:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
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
/* git 图谱活动流水：车道宽度与行高来自 landingBoard 的 ACTIVITY_* 常量 */
.flow__lanes {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  padding: 0 0 6px;
}
.flow__lane {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--td-text-color-secondary);
}
.flow {
  list-style: none;
  margin: 0;
  padding: 0;
}
.flow__row {
  display: grid;
  grid-template-columns: var(--flow-w, 78px) minmax(0, 1fr);
}
.flow__col {
  position: relative;
}
.flow__rail {
  position: absolute;
  top: 15px;
  bottom: 0;
  width: 1.5px;
  margin-left: -0.75px;
  border-radius: 1px;
  opacity: 0.5;
}
.flow__rail.is-gap {
  bottom: 9px;
}
.flow__g {
  display: block;
  overflow: visible;
}
.flow__link {
  fill: none;
  stroke-width: 1.5;
  stroke-linecap: round;
  opacity: 0.72;
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: flow-draw 0.45s ease-out forwards;
}
.flow__link.is-gap {
  stroke-dasharray: 2 3;
  stroke-dashoffset: 0;
  animation: none;
  opacity: 0.45;
}
@keyframes flow-draw {
  to { stroke-dashoffset: 0; }
}
.flow__node {
  stroke: var(--td-bg-color-container, #ffffff);
  stroke-width: 1;
}
.flow__main {
  min-width: 0;
  border-bottom: 1px solid var(--td-component-stroke);
  padding-left: 2px;
}
.flow__row:last-child .flow__main {
  border-bottom: 0;
}
.flow__line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  min-width: 0;
}
.flow__time {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.flow__open {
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
  text-align: left;
  color: var(--td-text-color-primary);
  cursor: pointer;
}
.flow__open:hover {
  color: var(--td-brand-color, #07c05f);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.flow__tag {
  flex: none;
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 3px;
  border: 1px solid transparent;
}
.flow__tag.is-good {
  color: var(--td-success-color, #096d48);
  background: color-mix(in srgb, var(--td-success-color, #096d48) 10%, transparent);
}
.flow__tag.is-warn {
  color: var(--td-warning-color, #895503);
  background: color-mix(in srgb, var(--td-warning-color, #895503) 12%, transparent);
}
.flow__tag.is-bad {
  color: var(--td-error-color, #b5200d);
  background: color-mix(in srgb, var(--td-error-color, #b5200d) 10%, transparent);
}
.flow__tag.is-plain {
  color: var(--td-text-color-secondary);
  border-color: var(--td-component-stroke);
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
  border: 0;
  background: none;
  padding: 2px;
  border-radius: 3px;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
}
.flow__toggle:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
}
.flow__toggle[aria-expanded="true"] svg {
  transform: rotate(90deg);
}
.flow__detail {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 0 0 8px;
}
.flow__detail .day__chips,
.flow__detail .day__notes,
.flow__detail .day__quotes,
.flow__detail .flow__error,
.flow__detail .flow__more {
  padding-left: 4px;
}
.flow__error {
  margin: 0;
  font-size: 12px;
  color: var(--td-error-color, #b5200d);
  overflow-wrap: anywhere;
}
.flow__more {
  margin: 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.flow__extras {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.flow__extras button {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  border: 1px solid var(--td-component-stroke);
  background: transparent;
  border-radius: 4px;
  padding: 4px 9px;
  font: inherit;
  font-size: 12.5px;
  color: var(--td-text-color-secondary);
  cursor: pointer;
}
.flow__extras button:hover {
  color: var(--td-text-color-primary);
  border-color: var(--td-component-border);
}
@media (prefers-reduced-motion: reduce) {
  .day__sk {
    animation: none;
  }
  .flow__link {
    animation: none;
    stroke-dashoffset: 0;
  }
}
</style>
