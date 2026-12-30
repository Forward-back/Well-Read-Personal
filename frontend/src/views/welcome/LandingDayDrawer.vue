<script setup lang="ts">
/**
 * 首页日历板的当日明细抽屉。
 *
 * 职责：把一格里的数字拆开看——模块分布、近 14 天曲线、当天可跳转对象。
 * 曲线上的柱子可以点击，用来换一天，避免抽屉变成死胡同。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { ChevronRightIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import type { DashboardItem } from '@/api/dashboard'
import type { BoardCell } from '@/composables/landingBoard'
import { groupItems, itemModule, itemRoute, MODULE_COLORS } from '@/composables/landingBoard'

echarts.use([BarChart, GridComponent, TooltipComponent, CanvasRenderer])

const props = defineProps<{
  visible: boolean
  cell: BoardCell | null
  items: DashboardItem[]
  trend: Array<{ date: string; total: number }>
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'pick', date: string): void
  (e: 'open', path: string): void
}>()

const { t } = useI18n()
const translate = (key: string, options?: Record<string, unknown>) =>
  t(key, options as Record<string, never>)

const MODULE_LABEL: Record<string, string> = {
  review: 'welcomeHome.cal.legend.review',
  reading: 'welcomeHome.cal.legend.reading',
  knowledge: 'welcomeHome.cal.legend.knowledge',
  chat: 'welcomeHome.cal.legend.chat',
  agent: 'welcomeHome.cal.legend.agent',
  skills: 'welcomeHome.cal.legend.skills',
}
const KIND_LABEL: Record<string, string> = {
  review_session: 'welcomeHome.drawer.kindSession',
  review_card: 'welcomeHome.drawer.kindCard',
  reading_run: 'welcomeHome.drawer.kindReading',
  document: 'welcomeHome.drawer.kindDocument',
  chat_session: 'welcomeHome.drawer.kindChat',
  agent_session: 'welcomeHome.drawer.kindAgent',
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
}

const moduleLabel = (key: string) => translate(MODULE_LABEL[key] ?? 'welcomeHome.cal.legend.knowledge')
const kindLabel = (item: DashboardItem) => translate(KIND_LABEL[item.kind] ?? 'welcomeHome.drawer.kindDocument')
const statusLabel = (item: DashboardItem) =>
  item.status ? translate(STATUS_LABEL[item.status] ?? 'welcomeHome.drawer.statusOpen') : ''

const moduleColor = (key: string) => MODULE_COLORS[key as keyof typeof MODULE_COLORS] ?? MODULE_COLORS.knowledge

const groups = computed(() => groupItems(props.items))

/** 一天可能有几十条同类对象（例如批量问答），默认只列前 8 条，其余按需展开。 */
const GROUP_PREVIEW = 8
const expandedGroups = ref<Set<number>>(new Set())

function visibleItems(group: DashboardItem[], index: number): DashboardItem[] {
  return expandedGroups.value.has(index) ? group : group.slice(0, GROUP_PREVIEW)
}

function toggleGroup(index: number): void {
  const next = new Set(expandedGroups.value)
  if (next.has(index)) next.delete(index)
  else next.add(index)
  expandedGroups.value = next
}

/** 整段窗口都没有投入时，曲线只是噪音，直接不画。 */
const trendHasData = computed(() => props.trend.some((row) => row.total > 0))

const headDate = computed(() => {
  if (!props.cell) return ''
  const date = new Date(`${props.cell.date}T00:00:00`)
  if (Number.isNaN(date.getTime())) return props.cell.date
  return new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric', weekday: 'long' }).format(date)
})

/** 模块分布行：日历点之外还给出精确数量与去处。 */
const breakdown = computed(() => {
  const usage = props.cell?.usage
  if (!usage) return []
  const rows = [
    { key: 'review', count: usage.review.reviewed, path: '/platform/review', extra: usage.review.retention !== null
      ? translate('welcomeHome.drawer.retention', { value: usage.review.retention }) : '' },
    { key: 'reading', count: usage.reading.runs, path: '/platform/reading', extra: usage.reading.steps
      ? translate('welcomeHome.drawer.steps', { value: usage.reading.steps }) : '' },
    { key: 'knowledge', count: usage.ingest.documents, path: '/platform/knowledge-bases', extra: usage.ingest.chunks
      ? translate('welcomeHome.drawer.chunks', { value: usage.ingest.chunks }) : '' },
    { key: 'chat', count: usage.chat.questions, path: '/platform/creatChat', extra: usage.chat.citations
      ? translate('welcomeHome.drawer.citations', { value: usage.chat.citations }) : '' },
    { key: 'agent', count: usage.agent.sessions, path: '/platform/agent', extra: '' },
  ]
  return rows.filter((row) => row.count > 0)
})

const chartEl = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let observer: ResizeObserver | null = null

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
  }
  const text = cssVar('--td-text-color-secondary', '#787774')
  const primary = cssVar('--td-text-color-primary', '#292929')
  const border = cssVar('--td-component-stroke', '#e1e4e8')
  const surface = cssVar('--td-bg-color-container', '#ffffff')
  const selected = props.cell?.date
  chart.setOption({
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
        itemStyle: {
          color: row.date === selected ? cssVar('--landing-accent-ink', '#07c05f') : cssVar('--kb-surface-3', '#eceef1'),
          borderRadius: 2,
        },
      })),
      barMaxWidth: 14,
    }],
  }, true)
}

function disposeChart() {
  observer?.disconnect()
  observer = null
  chart?.dispose()
  chart = null
}

watch(() => [props.visible, props.cell?.date, props.trend.length], async () => {
  if (!props.visible) {
    disposeChart()
    return
  }
  expandedGroups.value = new Set()
  await nextTick()
  renderChart()
})

onBeforeUnmount(disposeChart)
</script>

<template>
  <t-drawer
    :visible="props.visible"
    :header="null"
    :footer="null"
    placement="right"
    size="440px"
    :close-on-overlay-click="true"
    :close-on-esc-keydown="true"
    @update:visible="(value: boolean) => { if (!value) emit('close') }"
  >
    <div v-if="props.cell" class="day">
      <header class="day__head">
        <div>
          <p class="day__date">{{ headDate }}</p>
          <h3 class="day__title">{{ translate('welcomeHome.drawer.total', { n: props.cell.total }) }}</h3>
        </div>
        <button class="day__close" type="button" :aria-label="translate('welcomeHome.drawer.close')" @click="emit('close')">
          <span aria-hidden="true">×</span>
        </button>
      </header>

      <section v-if="breakdown.length" class="day__block">
        <h4 class="day__label">{{ translate('welcomeHome.drawer.modules') }}</h4>
        <ul class="day__mods">
          <li v-for="row in breakdown" :key="row.key">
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

      <section v-if="trendHasData" class="day__block">
        <h4 class="day__label">{{ translate('welcomeHome.drawer.trend') }}</h4>
        <div ref="chartEl" class="day__chart"></div>
      </section>

      <section class="day__block">
        <h4 class="day__label">{{ translate('welcomeHome.drawer.items') }}</h4>
        <p v-if="!groups.length" class="day__none">{{ translate('welcomeHome.drawer.noItems') }}</p>
        <ul v-for="(group, index) in groups" :key="index" class="day__list">
          <li v-for="item in visibleItems(group, index)" :key="`${item.kind}-${item.id}`">
            <button type="button" @click="emit('open', itemRoute(item))">
              <span class="day__dot" :style="{ background: moduleColor(itemModule(item)) }" aria-hidden="true"></span>
              <span class="day__item-kind">{{ kindLabel(item) }}</span>
              <span class="day__item-title">{{ item.title }}</span>
              <span class="day__item-meta">
                <template v-if="item.count > 1">×{{ item.count }}</template>
                <template v-if="statusLabel(item)"> · {{ statusLabel(item) }}</template>
              </span>
            </button>
          </li>
          <li v-if="group.length > GROUP_PREVIEW" class="day__more">
            <button type="button" @click="toggleGroup(index)">
              {{ expandedGroups.has(index)
                ? translate('welcomeHome.drawer.less')
                : translate('welcomeHome.drawer.more', { n: group.length - GROUP_PREVIEW }) }}
            </button>
          </li>
        </ul>
        <p v-if="props.items.length >= 800" class="day__none">{{ translate('welcomeHome.drawer.truncated') }}</p>
      </section>

      <p v-if="!props.cell.total" class="day__idle">{{ translate('welcomeHome.drawer.idle') }}</p>
    </div>
  </t-drawer>
</template>

<style scoped>
.day {
  display: flex;
  flex-direction: column;
  gap: 22px;
  padding: 4px 0 24px;
}
.day__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--kb-hairline, #e1e4e8);
}
.day__date {
  margin: 0;
  font-size: 13px;
  color: var(--kb-ink-subtle, #787774);
}
.day__title {
  margin: 4px 0 0;
  font-size: 19px;
  font-weight: 600;
  color: var(--kb-ink, #292929);
}
.day__close {
  border: 1px solid var(--kb-hairline, #e1e4e8);
  background: transparent;
  border-radius: 4px;
  width: 26px;
  height: 26px;
  font-size: 16px;
  line-height: 1;
  color: var(--kb-ink-subtle, #787774);
  cursor: pointer;
}
.day__close:hover {
  color: var(--kb-ink, #292929);
  border-color: var(--kb-hairline-strong, #cfd3d9);
}
.day__block {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.day__label {
  margin: 0;
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0.02em;
  color: var(--kb-ink-subtle, #787774);
}
.day__mods,
.day__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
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
  color: var(--kb-ink, #292929);
  font-size: 13px;
}
.day__mods button:hover,
.day__list button:hover {
  background: var(--kb-surface-2, #f5f6f7);
}
.day__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}
.day__mod-name,
.day__item-kind {
  flex: none;
  color: var(--kb-ink-subtle, #787774);
  min-width: 52px;
}
.day__mod-extra {
  flex: 1;
  font-size: 12px;
  color: var(--kb-ink-muted, #9b9a97);
}
.day__mod-count {
  font-variant-numeric: tabular-nums;
  font-weight: 600;
}
.day__item-title {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.day__item-meta {
  font-size: 12px;
  color: var(--kb-ink-muted, #9b9a97);
  font-variant-numeric: tabular-nums;
}
.day__list {
  border-top: 1px solid var(--kb-hairline, #e1e4e8);
  padding-top: 6px;
}
.day__more button {
  border: 0;
  background: transparent;
  padding: 6px 8px;
  font-size: 12px;
  color: var(--kb-ink-muted, #9b9a97);
  cursor: pointer;
  border-radius: 4px;
}
.day__more button:hover {
  color: var(--kb-ink, #292929);
  background: var(--kb-surface-2, #f5f6f7);
}
.day__chart {
  height: 132px;
  width: 100%;
}
.day__none,
.day__idle {
  margin: 0;
  font-size: 13px;
  color: var(--kb-ink-muted, #9b9a97);
}
.day__idle {
  padding-top: 4px;
  border-top: 1px solid var(--kb-hairline, #e1e4e8);
}
</style>
