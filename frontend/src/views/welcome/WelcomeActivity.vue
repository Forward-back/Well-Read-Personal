<script setup lang="ts">
/**
 * 首页活动页：跨天的对象级活动图谱（`/dashboard/timeline`）。
 *
 * 与当日抽屉同一套图形语言（车道 + 形状 + 断口线），区别只在数据范围：
 * 抽屉答「这一天做了什么」，本页答「这些东西是什么时候留下的」。
 * 行内展开才去取子事件，所以首屏只有一次请求；几何与配色逻辑都在
 * `composables/activityTimeline.ts`，这里只做渲染与状态。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ChevronRightIcon, RefreshIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import PageTopbar from '@/components/layout/PageTopbar.vue'
import MagicBlurFade from '@/components/magicui/MagicBlurFade.vue'
import { getTimeline, getTimelineChildren, type TimelineNode, type TimelineSnapshot } from '@/api/dashboard'
import { moduleColor } from '@/composables/landingBoard'
import {
  TIMELINE_LANE_KEY,
  TIMELINE_ORDER,
  buildTimelineGraph,
  timelineCountKey,
  timelineExpandable,
  timelineHidden,
  timelineLaneMark,
  timelineLaneX,
  timelineLinkPath,
  timelineRoute,
  timelineShapePath,
  type TimelineGraph,
} from '@/composables/activityTimeline'

const router = useRouter()
const { t } = useI18n()
const translate = (key: string, options?: Record<string, unknown>) =>
  t(key, options as Record<string, never>)

const RANGES = [7, 30, 90] as const
/** 图例点一下直接进对应功能页，路径与各页现有入口一致。 */
const LANE_PATH: Record<string, string> = {
  review: '/platform/review',
  reading: '/platform/reading',
  ingest: '/platform/knowledge-bases',
  chat: '/platform/creatChat',
  agent: '/platform/agent',
  skill: '/platform/skills',
}
const rangeDays = ref<number>(30)
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

const state = ref<'loading' | 'ready' | 'error'>('loading')
const snapshot = ref<TimelineSnapshot | null>(null)

/** 展开状态与子事件缓存：key 是父节点 id，value 是那次子请求的结果。 */
const expanded = ref<Set<string>>(new Set())
const kids = ref<Map<string, { state: 'loading' | 'ready' | 'error'; items: TimelineNode[]; truncated: boolean }>>(new Map())

const showAll = ref(false)
const hidden = computed(() => (showAll.value ? 0 : timelineHidden(snapshot.value?.nodes ?? [])))
const useGraph = computed<TimelineGraph>(() =>
  buildTimelineGraph(
    snapshot.value?.nodes ?? [],
    showAll.value ? Number.MAX_SAFE_INTEGER : undefined,
  ),
)

const laneCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const node of snapshot.value?.nodes ?? []) {
    if (node.parent_id) continue
    counts.set(node.module, (counts.get(node.module) ?? 0) + 1)
  }
  return TIMELINE_ORDER
    .filter((module) => counts.has(module))
    .map((module) => ({ module, key: TIMELINE_LANE_KEY[module], count: counts.get(module) ?? 0 }))
})

const clockTime = (iso: string) => {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(date)
}

const dayLabel = (date: string) => {
  const today = new Date()
  const iso = (value: Date) =>
    `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
  if (date === iso(today)) return translate('welcomeActivity.dayToday')
  if (date === iso(new Date(today.getTime() - 86400000))) return translate('welcomeActivity.dayYesterday')
  const parsed = new Date(`${date}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) return date
  return new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric', weekday: 'short' }).format(parsed)
}

const KIND_LABEL: Record<string, string> = {
  review_session: 'welcomeActivity.kindReviewSession',
  review_card: 'welcomeActivity.kindReviewCard',
  reading_run: 'welcomeActivity.kindReadingRun',
  reading_step: 'welcomeActivity.kindReadingStep',
  document: 'welcomeActivity.kindDocument',
  chunk: 'welcomeActivity.kindChunk',
  chat_session: 'welcomeActivity.kindChatSession',
  agent_session: 'welcomeActivity.kindAgentSession',
  question: 'welcomeActivity.kindQuestion',
  skill_usage: 'welcomeActivity.kindSkillUsage',
}
const STATUS_LABEL: Record<string, string> = {
  finished: 'welcomeActivity.statusFinished',
  completed: 'welcomeActivity.statusFinished',
  failed: 'welcomeActivity.statusFailed',
  processing: 'welcomeActivity.statusProcessing',
  pending: 'welcomeActivity.statusPending',
  interrupted: 'welcomeActivity.statusInterrupted',
  stopped: 'welcomeActivity.statusStopped',
  abandoned: 'welcomeActivity.statusStopped',
  expired: 'welcomeActivity.statusInterrupted',
  open: 'welcomeActivity.statusOpen',
  enabled: 'welcomeActivity.statusEnabled',
  disabled: 'welcomeActivity.statusDisabled',
}
const SUB_LABEL: Record<string, string> = {
  easy: 'welcomeActivity.ratingEasy',
  remembered: 'welcomeActivity.ratingRemembered',
  fuzzy: 'welcomeActivity.ratingFuzzy',
  forgot: 'welcomeActivity.ratingForgot',
  round: 'welcomeActivity.stepRound',
  question: 'welcomeActivity.stepQuestion',
  answer: 'welcomeActivity.stepAnswer',
  ask_user: 'welcomeActivity.stepAskUser',
  structure: 'welcomeActivity.stepStructure',
  synthesis: 'welcomeActivity.stepSynthesis',
  self_test: 'welcomeActivity.stepSelfTest',
  finish: 'welcomeActivity.stepFinish',
  degraded: 'welcomeActivity.stepDegraded',
  text: 'welcomeActivity.chunkText',
  parent_text: 'welcomeActivity.chunkParentText',
  image_ocr: 'welcomeActivity.chunkImageOcr',
  image_caption: 'welcomeActivity.chunkImageCaption',
  faq: 'welcomeActivity.chunkFaq',
  summary: 'welcomeActivity.chunkSummary',
  table_summary: 'welcomeActivity.chunkTableSummary',
  table_column: 'welcomeActivity.chunkTableColumn',
  enabled: 'welcomeActivity.statusEnabled',
  disabled: 'welcomeActivity.statusDisabled',
}

const kindLabel = (node: TimelineNode) => translate(KIND_LABEL[node.kind] ?? 'welcomeActivity.kindDocument')
const statusLabel = (value?: string) => (value ? translate(STATUS_LABEL[value] ?? 'welcomeActivity.statusOpen') : '')
const subLabel = (value?: string) => (value ? translate(SUB_LABEL[value] ?? 'welcomeActivity.subOther', { sub: value }) : '')

/** 状态不只靠颜色：文字先说清楚，tone 只是再上一层底色。 */
const GOOD = new Set(['easy', 'remembered', 'finished', 'completed', 'enabled'])
const WARN = new Set(['fuzzy', 'stopped', 'abandoned', 'interrupted', 'expired', 'disabled', 'processing', 'pending'])
const BAD = new Set(['forgot', 'failed'])
const tagTone = (code?: string): string => {
  if (!code) return 'is-plain'
  if (GOOD.has(code)) return 'is-good'
  if (WARN.has(code)) return 'is-warn'
  if (BAD.has(code)) return 'is-bad'
  return 'is-plain'
}

const countText = (node: TimelineNode) =>
  node.count ? translate(timelineCountKey(node), { n: node.count }) : ''

async function load(): Promise<void> {
  state.value = 'loading'
  try {
    const response = await getTimeline({ days: rangeDays.value, zone })
    snapshot.value = response.data
    expanded.value = new Set()
    kids.value = new Map()
    state.value = 'ready'
  } catch {
    state.value = 'error'
  }
}

async function toggle(node: TimelineNode): Promise<void> {
  const next = new Set(expanded.value)
  if (next.has(node.id)) {
    next.delete(node.id)
    expanded.value = next
    return
  }
  next.add(node.id)
  expanded.value = next
  if (kids.value.get(node.id)?.state === 'ready') return
  await loadKids(node)
}

/** 子事件只在第一次展开时取；失败后重试要能再发一次。 */
async function loadKids(node: TimelineNode): Promise<void> {
  const map = new Map(kids.value)
  map.set(node.id, { state: 'loading', items: [], truncated: false })
  kids.value = map
  try {
    const response = await getTimelineChildren(node.id, zone)
    map.set(node.id, { state: 'ready', items: response.data.items ?? [], truncated: response.data.truncated })
  } catch {
    map.set(node.id, { state: 'error', items: [], truncated: false })
  }
  kids.value = new Map(map)
}

const retryKids = (node: TimelineNode) => loadKids(node)

const open = (path: string) => router.push(path)

onMounted(load)
watch(rangeDays, load)
</script>

<template>
  <div class="activity">
    <PageTopbar :title="$t('welcomeActivity.title')" :meta="$t('welcomeActivity.subtitle')">
      <template #title>
        <MagicBlurFade :text="$t('welcomeActivity.title')" />
      </template>
      <template #actions>
        <t-radio-group v-model="rangeDays" variant="default-filled" size="small">
          <t-radio-button v-for="day in RANGES" :key="day" :value="day">
            {{ $t('welcomeActivity.range', { n: day }) }}
          </t-radio-button>
        </t-radio-group>
        <t-tooltip :content="$t('welcomeActivity.refresh')" placement="bottom">
          <t-button variant="text" theme="default" size="small" class="header-action-btn"
            :disabled="state === 'loading'" @click="load">
            <template #icon><RefreshIcon size="16px" /></template>
          </t-button>
        </t-tooltip>
      </template>
    </PageTopbar>

    <div class="activity__body">
      <p v-if="state === 'error'" class="activity__state">
        {{ $t('welcomeActivity.error') }}
        <button type="button" class="activity__retry" @click="load">{{ $t('welcomeActivity.retry') }}</button>
      </p>

      <template v-else>
        <div v-if="laneCounts.length" class="activity__legend" :aria-label="$t('welcomeActivity.legendAria')">
          <button v-for="lane in laneCounts" :key="lane.module" type="button" class="activity__lane"
            @click="open(LANE_PATH[lane.module])">
            <svg width="11" height="11" viewBox="0 0 11 11" aria-hidden="true">
              <path :d="timelineLaneMark(lane.module)" :fill="moduleColor(lane.key)" />
            </svg>
            <span>{{ $t(`welcomeActivity.lane.${lane.module}`) }}</span>
            <span class="activity__lane-count">{{ lane.count }}</span>
          </button>
        </div>

        <p v-if="state === 'loading'" class="activity__state">{{ $t('welcomeActivity.loading') }}</p>
        <p v-else-if="!useGraph.days.length" class="activity__state">{{ $t('welcomeActivity.empty') }}</p>

        <section v-for="day in useGraph.days" :key="day.date" class="day">
          <header class="day__head">
            <h2 class="day__date">{{ dayLabel(day.date) }}</h2>
            <span class="day__total">{{ $t('welcomeActivity.dayTotal', { n: day.total }) }}</span>
          </header>

          <ol class="tl" :style="{ '--tl-w': `${useGraph.width}px` }">
            <li v-for="row in day.rows" :key="row.node.id" class="tl__row">
              <span class="tl__col">
                <span v-if="row.railTo" class="tl__rail" :class="{ 'is-gap': row.railGap }"
                  :style="{ left: `${timelineLaneX(row.lane)}px`, background: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }"></span>
                <svg class="tl__g" :width="useGraph.width" :height="30" aria-hidden="true">
                  <path v-if="row.inFrom !== null" class="tl__link" :class="{ 'is-gap': row.gapBefore }"
                    :d="timelineLinkPath(row)" :stroke="moduleColor(TIMELINE_LANE_KEY[row.node.module])" pathLength="1" />
                  <path class="tl__node" :d="timelineShapePath(row.node, timelineLaneX(row.lane), 15)"
                    :fill="row.node.parent_id ? 'none' : moduleColor(TIMELINE_LANE_KEY[row.node.module])"
                    :stroke="moduleColor(TIMELINE_LANE_KEY[row.node.module])" stroke-width="1.4" />
                </svg>
              </span>

              <div class="tl__main">
                <div class="tl__line">
                  <span class="tl__time">{{ clockTime(row.node.at) }}</span>
                  <span class="tl__kind" :style="{ color: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }">
                    {{ kindLabel(row.node) }}
                  </span>
                  <button type="button" class="tl__open" :title="row.node.title"
                    @click="open(timelineRoute(row.node))">{{ row.node.title }}</button>
                  <span v-if="statusLabel(row.node.status)" class="tl__tag"
                    :class="tagTone(row.node.status)">{{ statusLabel(row.node.status) }}</span>
                  <span v-if="subLabel(row.node.sub)" class="tl__tag"
                    :class="tagTone(row.node.sub)">{{ subLabel(row.node.sub) }}</span>
                  <span v-if="countText(row.node)" class="tl__meta">{{ countText(row.node) }}</span>
                  <button v-if="timelineExpandable(row.node)" type="button" class="tl__toggle"
                    :aria-expanded="expanded.has(row.node.id)" :aria-label="$t('welcomeActivity.expand')"
                    @click="toggle(row.node)">
                    <ChevronRightIcon size="13px" aria-hidden="true" />
                  </button>
                </div>

                <div v-if="expanded.has(row.node.id)" class="tl__kids">
                  <p v-if="kids.get(row.node.id)?.state === 'loading'" class="tl__kid-state">
                    {{ $t('welcomeActivity.kidsLoading') }}
                  </p>
                  <p v-else-if="kids.get(row.node.id)?.state === 'error'" class="tl__kid-state">
                    {{ $t('welcomeActivity.kidsError') }}
                    <button type="button" class="activity__retry" @click="retryKids(row.node)">{{ $t('welcomeActivity.retry') }}</button>
                  </p>
                  <p v-else-if="!kids.get(row.node.id)?.items.length" class="tl__kid-state">
                    {{ $t('welcomeActivity.kidsEmpty') }}
                  </p>
                  <ul v-else class="tl__kid-list">
                    <li v-for="kid in kids.get(row.node.id)?.items" :key="kid.id" class="tl__kid">
                      <svg width="11" height="11" viewBox="0 0 11 11" aria-hidden="true">
                        <path :d="timelineShapePath(kid, 5.5, 5.5)"
                          :fill="moduleColor(TIMELINE_LANE_KEY[kid.module])" />
                      </svg>
                      <span class="tl__time">{{ clockTime(kid.at) }}</span>
                      <button type="button" class="tl__open" :title="kid.title" @click="open(timelineRoute(kid))">
                        {{ kid.title }}
                      </button>
                      <span v-if="subLabel(kid.sub)" class="tl__tag" :class="tagTone(kid.sub)">{{ subLabel(kid.sub) }}</span>
                      <span v-if="statusLabel(kid.status)" class="tl__tag" :class="tagTone(kid.status)">
                        {{ statusLabel(kid.status) }}
                      </span>
                    </li>
                  </ul>
                  <p v-if="kids.get(row.node.id)?.truncated" class="tl__kid-state">
                    {{ $t('welcomeActivity.kidsTruncated') }}
                  </p>
                </div>
              </div>
            </li>
          </ol>
        </section>

        <div v-if="hidden > 0" class="activity__more">
          <t-button variant="text" theme="default" size="small" @click="showAll = true">
            {{ $t('welcomeActivity.more', { n: hidden }) }}
          </t-button>
        </div>
        <p v-else-if="snapshot?.truncated" class="activity__state">{{ $t('welcomeActivity.truncated') }}</p>
      </template>
    </div>
  </div>
</template>

<style scoped>
.activity {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-bottom: 32px;
}
.activity__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.activity__state {
  margin: 0;
  font-size: 13px;
  color: var(--td-text-color-secondary);
}
.activity__retry {
  border: 0;
  background: none;
  padding: 0;
  margin-left: 4px;
  font: inherit;
  color: var(--td-brand-color, #07c05f);
  cursor: pointer;
}
.activity__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  padding-bottom: 2px;
}
.activity__lane {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  font-size: 12px;
  color: var(--td-text-color-secondary);
  cursor: pointer;
}
.activity__lane:hover {
  color: var(--td-text-color-primary);
}
.activity__lane-count {
  font-variant-numeric: tabular-nums;
  color: var(--td-text-color-placeholder);
}
.day {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.day__head {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 6px 0 4px;
  border-bottom: 1px solid var(--td-component-stroke);
}
.day__date {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--td-text-color-primary);
}
.day__total {
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.tl {
  list-style: none;
  margin: 0;
  padding: 0;
}
.tl__row {
  display: grid;
  grid-template-columns: var(--tl-w, 78px) minmax(0, 1fr);
}
.tl__col {
  position: relative;
}
.tl__rail {
  position: absolute;
  top: 15px;
  bottom: 0;
  width: 1.5px;
  margin-left: -0.75px;
  border-radius: 1px;
  opacity: 0.5;
}
.tl__rail.is-gap {
  bottom: 9px;
}
.tl__g {
  display: block;
  overflow: visible;
}
.tl__link {
  fill: none;
  stroke-width: 1.5;
  stroke-linecap: round;
  opacity: 0.72;
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: tl-draw 0.45s ease-out forwards;
}
.tl__link.is-gap {
  stroke-dasharray: 2 3;
  stroke-dashoffset: 0;
  animation: none;
  opacity: 0.45;
}
@keyframes tl-draw {
  to { stroke-dashoffset: 0; }
}
.tl__main {
  min-width: 0;
  border-bottom: 1px solid var(--td-component-stroke);
  padding-left: 2px;
}
.tl__row:last-child .tl__main {
  border-bottom: 0;
}
.tl__line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  min-width: 0;
}
.tl__time {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.tl__kind {
  flex: none;
  font-size: 12px;
}
.tl__open {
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
.tl__open:hover {
  color: var(--td-brand-color, #07c05f);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.tl__tag {
  flex: none;
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 3px;
  border: 1px solid transparent;
}
.tl__tag.is-good {
  color: var(--td-success-color, #096d48);
  background: color-mix(in srgb, var(--td-success-color, #096d48) 10%, transparent);
}
.tl__tag.is-warn {
  color: var(--td-warning-color, #895503);
  background: color-mix(in srgb, var(--td-warning-color, #895503) 12%, transparent);
}
.tl__tag.is-bad {
  color: var(--td-error-color, #b5200d);
  background: color-mix(in srgb, var(--td-error-color, #b5200d) 10%, transparent);
}
.tl__tag.is-plain {
  color: var(--td-text-color-secondary);
  border-color: var(--td-component-stroke);
}
.tl__meta {
  flex: none;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.tl__toggle {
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
.tl__toggle:hover {
  color: var(--td-text-color-primary);
  background: var(--td-bg-color-container-hover);
}
.tl__toggle[aria-expanded='true'] svg {
  transform: rotate(90deg);
}
.tl__kids {
  padding: 0 0 8px;
}
.tl__kid-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.tl__kid {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
  min-width: 0;
  padding-left: 4px;
}
.tl__kid svg {
  flex: none;
}
.tl__kid-state {
  margin: 0;
  padding: 2px 0 2px 4px;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.activity__more {
  display: flex;
  justify-content: center;
}

@media (prefers-reduced-motion: reduce) {
  .tl__link {
    animation: none;
    stroke-dashoffset: 0;
  }
}
</style>
