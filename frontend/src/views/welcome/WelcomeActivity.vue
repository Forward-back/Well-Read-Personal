<script setup lang="ts">
/**
 * 首页活动页：跨天的对象级活动图谱（`/dashboard/timeline`）。
 *
 * 视觉与几何严格照 `docs/02-需求与设计/05-首页看板/index.html`（git-graph 提交时间线原型）：
 * 泳道 + 每行独立 SVG + 实心节点圆 + 日期分隔折叠 + 行内明细面板 + 节点 tooltip +
 * 图例 chip 过滤 + 搜索降透明度。对象当提交；时间走总线，同一件材料的动作开支线，
 * 悬停一行只亮它所在的那条线（看来源链）。
 * 几何算法在 `composables/gitGraph.ts`，数据映射在 `composables/activityTimeline.ts`。
 *
 * 与原型有意为之的两处偏差（受界面规范 §3.1/§6 约束）：文字最小 12px、圆角上限 4px。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { RefreshIcon } from 'tdesign-icons-vue-next'
import { useI18n } from 'vue-i18n'
import PageTopbar from '@/components/layout/PageTopbar.vue'
import MagicBlurFade from '@/components/magicui/MagicBlurFade.vue'
import { getTimeline, getTimelineChildren, type TimelineNode, type TimelineSnapshot } from '@/api/dashboard'
import { graphRelTime, graphLaneX } from '@/composables/gitGraph'
import { moduleColor } from '@/composables/landingBoard'
import {
  TIMELINE_LANE_KEY,
  TIMELINE_TRUNK,
  buildTimelineGraph,
  timelineCountKey,
  timelineExpandable,
  timelineHidden,
  timelineRoute,
  timelineRowSvg,
  timelineTone,
  type TimelineBranch,
  type TimelineGraph,
  type TimelineRow,
} from '@/composables/activityTimeline'

const router = useRouter()
const { t } = useI18n()
const translate = (key: string, options?: Record<string, unknown>) =>
  t(key, options as Record<string, never>)

const RANGES = [7, 30, 90] as const
const rangeDays = ref<number>(30)
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

const state = ref<'loading' | 'ready' | 'error'>('loading')
const snapshot = ref<TimelineSnapshot | null>(null)

const expanded = ref<Set<string>>(new Set())
const kids = ref<Map<string, { state: 'loading' | 'ready' | 'error'; items: TimelineNode[]; truncated: boolean }>>(new Map())

const showAll = ref(false)
const query = ref('')
const offModules = ref<Set<string>>(new Set())
const collapsed = ref<Set<string>>(new Set())
/** 悬停或聚焦某行时只亮它所在的那条线，其余降透明：这一行的来源链一眼可见。 */
const hoverKey = ref('')

const useGraph = computed<TimelineGraph>(() =>
  buildTimelineGraph(
    snapshot.value?.nodes ?? [],
    showAll.value ? Number.MAX_SAFE_INTEGER : undefined,
  ),
)

/** 节点圆描边：亮色画布白、暗色原型的 #141414，token 在 linear-feature.css 按主题给。 */
const nodeStroke = 'var(--wr-activity-node-stroke)'

/** 每行的 SVG 图元只算一次（模板里线段与节点两遍渲染共用）。 */
const rowSvg = computed<Map<string, ReturnType<typeof timelineRowSvg>>>(() => {
  const map = new Map<string, ReturnType<typeof timelineRowSvg>>()
  for (const day of useGraph.value.days) {
    for (const row of day.rows) map.set(row.node.id, timelineRowSvg(row, useGraph.value, nodeStroke))
  }
  return map
})

const hidden = computed(() =>
  showAll.value ? 0 : timelineHidden(snapshot.value?.nodes ?? []),
)

/** 图例 chip：模块 + 该窗口内的对象条数，点击切换过滤（原型行为）。 */
const laneCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const node of snapshot.value?.nodes ?? []) {
    if (node.parent_id) continue
    counts.set(node.module, (counts.get(node.module) ?? 0) + 1)
  }
  return useGraph.value.lanes.map((module) => ({ module, count: counts.get(module) ?? 0 }))
})

const allObjects = computed(() =>
  useGraph.value.days.flatMap((day) => day.rows),
)

/** ref 键 → 支线信息；总线上的行不在这张表里。 */
const branchByKey = computed<Map<string, TimelineBranch>>(() =>
  new Map(useGraph.value.branches.map((branch) => [branch.key, branch])),
)

/** 一行落在哪条线上：材料 id，或者 `trunk`。 */
const rowKey = (row: TimelineRow): string => row.graph.commit.refs[0] ?? TIMELINE_TRUNK

/** 支线徽章的文字：材料标题，后端没给标题时退回该行对象自己的标题。 */
const branchLabel = (row: TimelineRow): string => {
  const branch = branchByKey.value.get(rowKey(row))
  return branch ? branch.title || row.node.title : ''
}

/** 每条支线上最早的那个动作：hover 时整条线一起亮，靠它反查同线的行。 */
const rowsByKey = computed<Map<string, Set<string>>>(() => {
  const map = new Map<string, Set<string>>()
  for (const row of allObjects.value) {
    const key = rowKey(row)
    const ids = map.get(key)
    if (ids) ids.add(row.node.id)
    else map.set(key, new Set([row.node.id]))
  }
  return map
})

const matches = (row: TimelineRow): boolean => {
  if (offModules.value.has(row.node.module)) return false
  const q = query.value.trim().toLowerCase()
  if (!q) return true
  return `${row.node.title} ${kindLabel(row.node)} ${row.node.status ?? ''} ${row.node.sub ?? ''}`
    .toLowerCase()
    .includes(q)
}

const filtering = computed(() => query.value.trim() !== '' || offModules.value.size > 0)
const matchCount = computed(() => allObjects.value.filter(matches).length)

const clockTime = (iso: string) => {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', hour12: false }).format(date)
}

const relTime = (iso: string) => {
  const ms = new Date(iso).getTime()
  if (Number.isNaN(ms)) return ''
  return graphRelTime(ms, {
    now: translate('welcomeActivity.relNow'),
    minutes: translate('welcomeActivity.relMinutes'),
    hours: translate('welcomeActivity.relHours'),
    yesterday: translate('welcomeActivity.relYesterday'),
    twoDays: translate('welcomeActivity.relTwoDays'),
    days: translate('welcomeActivity.relDays'),
  })
}

const monthDay = (date: string) => {
  const parsed = new Date(`${date}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) return date
  return new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric' }).format(parsed)
}

/** 原型的日期分隔写法：今天 · 12月31日 / 昨天 · 12月30日 / 12月29日 周二。 */
const dayLabel = (date: string) => {
  const today = new Date()
  const iso = (value: Date) =>
    `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
  const md = monthDay(date)
  if (date === iso(today)) return translate('welcomeActivity.dayTodayMd', { md })
  if (date === iso(new Date(today.getTime() - 86400000))) return translate('welcomeActivity.dayYesterdayMd', { md })
  const parsed = new Date(`${date}T00:00:00`)
  if (Number.isNaN(parsed.getTime())) return date
  const weekday = new Intl.DateTimeFormat(undefined, { weekday: 'short' }).format(parsed)
  return `${md} ${weekday}`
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
/** 明细行状态方块里的字母（原型是 A/M/D）。 */
const ST_LETTER: Record<string, string> = {
  review_card: 'welcomeActivity.stCard',
  reading_step: 'welcomeActivity.stStep',
  question: 'welcomeActivity.stQuestion',
  chunk: 'welcomeActivity.stChunk',
  skill_usage: 'welcomeActivity.stUse',
}

const kindLabel = (node: TimelineNode) => translate(KIND_LABEL[node.kind] ?? 'welcomeActivity.kindDocument')
const statusLabel = (value?: string) => (value ? translate(STATUS_LABEL[value] ?? 'welcomeActivity.statusOpen') : '')
const subLabel = (value?: string) => (value ? translate(SUB_LABEL[value] ?? 'welcomeActivity.subOther', { sub: value }) : '')
const stLetter = (node: TimelineNode) => translate(ST_LETTER[node.kind] ?? 'welcomeActivity.stUse')
const toneClass = (code?: string) => `is-${timelineTone(code)}`

const countText = (node: TimelineNode) =>
  node.count ? translate(timelineCountKey(node), { n: node.count }) : ''

/** 明细头那行灰字：模块 · 完整时间 · 计数 · 子事件数，对应原型的 d-meta。 */
const detailMeta = (node: TimelineNode) => {
  const date = new Date(node.at)
  const pad = (n: number) => String(n).padStart(2, '0')
  const full = Number.isNaN(date.getTime())
    ? node.at
    : `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
  const parts = [translate(`welcomeActivity.lane.${node.module}`), full]
  if (countText(node)) parts.push(countText(node))
  return parts.join(' · ')
}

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

function toggleRow(node: TimelineNode): void {
  const next = new Set(expanded.value)
  if (next.has(node.id)) {
    next.delete(node.id)
    expanded.value = next
    return
  }
  next.add(node.id)
  expanded.value = next
  if (kids.value.get(node.id)?.state === 'ready') return
  void loadKids(node)
}

/** 有子事件的行点开明细，叶子行直接进原页面（原型里行点击就是展开）。 */
const onRowClick = (node: TimelineNode): void => {
  if (timelineExpandable(node)) toggleRow(node)
  else open(node)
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

function toggleModule(module: string): void {
  const next = new Set(offModules.value)
  if (next.has(module)) next.delete(module)
  else if (offModules.value.size < useGraph.value.lanes.length - 1) next.add(module)
  offModules.value = next
}

function toggleDay(date: string): void {
  const next = new Set(collapsed.value)
  if (next.has(date)) next.delete(date)
  else next.add(date)
  collapsed.value = next
}

const open = (node: TimelineNode) => router.push(timelineRoute(node))

const rowDelay = (index: number) => `${Math.min(index * 14, 650)}ms`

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

    <p v-if="state === 'error'" class="activity__state">
      {{ $t('welcomeActivity.error') }}
      <button type="button" class="activity__retry" @click="load">{{ $t('welcomeActivity.retry') }}</button>
    </p>

    <section v-else class="tl">
      <header class="tl__hd">
        <div class="tl__hdrow">
          <input v-model="query" class="tl__search" type="text"
            :placeholder="$t('welcomeActivity.search')" :aria-label="$t('welcomeActivity.search')" />
          <span v-if="filtering" class="tl__match">
            {{ $t('welcomeActivity.match', { n: matchCount, total: allObjects.length }) }}
          </span>
          <div class="tl__legend" :aria-label="$t('welcomeActivity.legendAria')">
            <button v-for="lane in laneCounts" :key="lane.module" type="button" class="tl__chip"
              :class="{ 'is-off': offModules.has(lane.module) }" :aria-pressed="!offModules.has(lane.module)"
              @click="toggleModule(lane.module)">
              <span class="tl__chipdot" :style="{ background: moduleColor(TIMELINE_LANE_KEY[lane.module]) }"></span>
              {{ $t(`welcomeActivity.lane.${lane.module}`) }} {{ lane.count }}
            </button>
          </div>
          <span class="tl__stats">
            {{ $t('welcomeActivity.stats', { n: allObjects.length, lanes: useGraph.laneCount }) }}
          </span>
        </div>
      </header>

      <p v-if="useGraph.branches.length" class="tl__hint">
        {{ $t('welcomeActivity.branchHint', { n: useGraph.branches.length }) }}<template
          v-if="useGraph.branchOverflow">{{ $t('welcomeActivity.branchOverflow', { n: useGraph.branchOverflow }) }}</template>
      </p>

      <p v-if="state === 'loading'" class="activity__state">{{ $t('welcomeActivity.loading') }}</p>
      <p v-else-if="!useGraph.days.length" class="activity__state">{{ $t('welcomeActivity.empty') }}</p>

      <div v-else class="tl__graph" :style="{ '--tl-w': `${useGraph.width}px` }">
        <template v-for="day in useGraph.days" :key="day.date">
          <div class="tl__sep" role="button" tabindex="0" :class="{ 'is-collapsed': collapsed.has(day.date) }"
            @click="toggleDay(day.date)" @keydown.enter.prevent="toggleDay(day.date)">
            <span class="tl__chev" aria-hidden="true">▾</span>
            <span>{{ dayLabel(day.date) }}</span>
            <span class="tl__sepcount">{{ $t('welcomeActivity.dayTotal', { n: day.total }) }}</span>
          </div>

          <template v-if="!collapsed.has(day.date)">
            <div v-for="(row, i) in day.rows" :key="row.node.id" class="tl__rowwrap">
              <div class="tl__row" :class="{ 'is-dim': filtering && !matches(row), 'is-fade': hoverKey !== '' && rowKey(row) !== hoverKey }"
                :style="{ animationDelay: rowDelay(i) }" role="button" tabindex="0"
                @click="onRowClick(row.node)" @keydown.enter.prevent="onRowClick(row.node)"
                @mouseenter="hoverKey = rowKey(row)" @mouseleave="hoverKey = ''"
                @focusin="hoverKey = rowKey(row)" @focusout="hoverKey = ''">
                <div class="tl__g">
                  <svg :width="useGraph.width" :height="30" :viewBox="`0 0 ${useGraph.width} 30`" aria-hidden="true">
                    <path v-for="(seg, s) in (rowSvg.get(row.node.id)?.segments ?? [])" :key="s" :d="seg.d"
                      :stroke="seg.color" :stroke-width="seg.width" fill="none" />
                    <circle v-for="(nd, k) in (rowSvg.get(row.node.id)?.nodes ?? [])" :key="k" :cx="nd.cx"
                      :cy="nd.cy" :r="nd.r" :fill="nd.fill" :stroke="nd.stroke" :stroke-width="nd.strokeWidth"
                      :opacity="nd.opacity" />
                  </svg>
                  <t-tooltip trigger="hover" placement="right" :overlay-inner-style="{ maxWidth: '340px' }">
                    <template #content>
                      <div class="tl__tip">
                        <div class="tl__tipmsg">{{ row.node.title }}</div>
                        <div class="tl__tipdim">{{ kindLabel(row.node) }} · {{ row.node.id }}</div>
                        <div class="tl__tipdim">{{ detailMeta(row.node).split(' · ').slice(1).join(' · ') }}</div>
                        <div class="tl__tipline">
                          <span v-if="countText(row.node)">{{ countText(row.node) }}</span>
                          <span v-if="statusLabel(row.node.status)">{{ statusLabel(row.node.status) }}</span>
                          <span v-if="subLabel(row.node.sub)">{{ subLabel(row.node.sub) }}</span>
                        </div>
                      </div>
                    </template>
                    <span class="tl__hit" :style="{ left: `${graphLaneX(row.graph.lane) - 11}px` }"
                      :aria-label="row.node.title"></span>
                  </t-tooltip>
                </div>
                <div class="tl__main">
                  <span class="tl__title" :title="row.node.title">{{ row.node.title }}</span>
                  <span class="tl__badges">
                    <span v-if="branchLabel(row)" class="tl__badge tl__badge--branch"
                      :style="{ borderColor: row.graph.color }" :title="branchLabel(row)">
                      <span class="tl__bdot" :style="{ background: row.graph.color }"></span>
                      {{ branchLabel(row) }}
                    </span>
                    <span v-else class="tl__badge tl__badge--branch"
                      :style="{ borderColor: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }">
                      <span class="tl__bdot" :style="{ background: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }"></span>
                      {{ $t(`welcomeActivity.lane.${row.node.module}`) }}
                    </span>
                    <span v-if="statusLabel(row.node.status)" class="tl__badge" :class="toneClass(row.node.status)">
                      {{ statusLabel(row.node.status) }}
                    </span>
                  </span>
                  <span class="tl__kind">{{ kindLabel(row.node) }}</span>
                </div>
                <div class="tl__time">{{ relTime(row.node.at) }}</div>
              </div>

              <div v-if="expanded.has(row.node.id)" class="tl__detail"
                :style="{ borderLeftColor: moduleColor(TIMELINE_LANE_KEY[row.node.module]) }">
                <div class="tl__dhead">
                  <span class="tl__dtime">{{ clockTime(row.node.at) }}</span>
                  <button type="button" class="tl__dgo" @click.stop="open(row.node)">
                    {{ $t('welcomeActivity.open') }}
                  </button>
                  <span class="tl__dmeta">{{ detailMeta(row.node) }}</span>
                </div>
                <p v-if="kids.get(row.node.id)?.state === 'loading'" class="tl__dstate">
                  {{ $t('welcomeActivity.kidsLoading') }}
                </p>
                <p v-else-if="kids.get(row.node.id)?.state === 'error'" class="tl__dstate">
                  {{ $t('welcomeActivity.kidsError') }}
                  <button type="button" class="activity__retry" @click.stop="loadKids(row.node)">
                    {{ $t('welcomeActivity.retry') }}
                  </button>
                </p>
                <p v-else-if="!kids.get(row.node.id)?.items.length" class="tl__dstate">
                  {{ $t('welcomeActivity.kidsEmpty') }}
                </p>
                <ul v-else class="tl__files">
                  <li v-for="kid in kids.get(row.node.id)?.items" :key="kid.id" class="tl__file"
                    @click.stop="open(kid)">
                    <span class="tl__st" :class="toneClass(kid.sub || kid.status)">{{ stLetter(kid) }}</span>
                    <span class="tl__fpath" :title="kid.title">{{ kid.title }}</span>
                    <span v-if="subLabel(kid.sub)" class="tl__fsub">{{ subLabel(kid.sub) }}</span>
                    <span class="tl__ftime">{{ clockTime(kid.at) }}</span>
                  </li>
                </ul>
                <p v-if="kids.get(row.node.id)?.truncated" class="tl__dhint">
                  {{ $t('welcomeActivity.kidsTruncated') }}
                </p>
              </div>
            </div>
          </template>
        </template>
      </div>

      <footer class="tl__foot">
        <div v-if="hidden > 0" class="tl__more">
          <t-button variant="text" theme="default" size="small" @click="showAll = true">
            {{ $t('welcomeActivity.more', { n: hidden }) }}
          </t-button>
        </div>
        <p v-else-if="snapshot?.truncated" class="tl__hint">{{ $t('welcomeActivity.truncated') }}</p>
        <p v-else class="tl__hint">{{ $t('welcomeActivity.hint') }}</p>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.activity {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-bottom: 32px;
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

/* ---------- 面板外壳：原型 #app 的窄栏卡片 ---------- */
.tl {
  display: flex;
  flex-direction: column;
  flex: 0 0 auto;
  max-width: 860px;
  margin: 0 auto;
  width: 100%;
  border: 1px solid var(--td-component-stroke);
  border-radius: 4px;
  background: var(--td-bg-color-container);
  overflow: hidden;
}
.tl__hd {
  background: var(--td-bg-color-container-hover);
  border-bottom: 1px solid var(--td-component-stroke);
  padding: 10px 14px;
}
.tl__hdrow {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.tl__search {
  flex: 1 1 180px;
  min-width: 140px;
  max-width: 300px;
  background: var(--td-bg-color-secondarycontainer, var(--td-bg-color-container));
  border: 1px solid var(--td-component-stroke);
  color: var(--td-text-color-primary);
  padding: 4px 10px;
  border-radius: 3px;
  font-size: 12px;
  outline: none;
}
.tl__search:focus {
  border-color: var(--td-brand-color);
}
.tl__match,
.tl__stats {
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.tl__stats {
  margin-left: auto;
}
.tl__legend {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.tl__chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  padding: 2px 9px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 4px;
  background: none;
  color: var(--td-text-color-primary);
  cursor: pointer;
  user-select: none;
  transition: opacity 0.15s;
}
.tl__chip.is-off {
  opacity: 0.35;
  text-decoration: line-through;
}
.tl__chipdot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
}

/* ---------- 行 ---------- */
.tl__graph {
  padding: 6px 0 12px;
}
.tl__sep {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 14px 5px 10px;
  color: var(--td-text-color-secondary);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  user-select: none;
  letter-spacing: 0.3px;
}
.tl__sep:hover {
  background: var(--td-bg-color-container-hover);
}
.tl__chev {
  display: inline-block;
  width: 12px;
  text-align: center;
  transition: transform 0.15s;
  color: var(--td-text-color-placeholder);
}
.tl__sep.is-collapsed .tl__chev {
  transform: rotate(-90deg);
}
.tl__sepcount {
  margin-left: auto;
  font-weight: 400;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.tl__row {
  display: flex;
  align-items: center;
  height: 30px;
  cursor: pointer;
  animation: tl-slide 0.28s ease both;
  transition: background 0.1s, opacity 0.12s;
}
@keyframes tl-slide {
  from { opacity: 0; transform: translateX(-8px); }
  to { opacity: 1; transform: none; }
}
.tl__row:hover {
  background: var(--td-bg-color-container-hover);
}
.tl__row.is-dim {
  opacity: 0.14;
  pointer-events: none;
}
/* 悬停某行时只有它所在那条线上的行保持全亮：支线从哪儿分出来、并回哪儿，一眼能追。 */
.tl__row.is-fade {
  opacity: 0.24;
}
.tl__hint {
  margin: 6px 0 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.tl__g {
  position: relative;
  flex: 0 0 var(--tl-w, 84px);
  align-self: stretch;
}
.tl__g svg {
  display: block;
  overflow: visible;
}
.tl__hit {
  position: absolute;
  top: 4px;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  cursor: pointer;
}
.tl__main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  padding-right: 8px;
}
.tl__title {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 13px;
  font-weight: 700;
  color: var(--td-text-color-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.tl__badges {
  display: flex;
  gap: 4px;
  flex: 0 0 230px;
  justify-content: flex-end;
  align-items: center;
  min-width: 0;
  overflow: hidden;
}
.tl__badge {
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
.tl__badge--branch {
  color: var(--td-text-color-primary);
  /* 支线徽章装的是材料标题，长名字必须截断而不是把行挤没。 */
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  display: inline-flex;
}
.tl__bdot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.tl__badge.is-good {
  color: var(--td-success-color, #096d48);
  border-color: color-mix(in srgb, var(--td-success-color, #096d48) 45%, transparent);
}
.tl__badge.is-warn {
  color: var(--td-warning-color, #895503);
  border-color: color-mix(in srgb, var(--td-warning-color, #895503) 45%, transparent);
}
.tl__badge.is-bad {
  color: var(--td-error-color, #b5200d);
  border-color: color-mix(in srgb, var(--td-error-color, #b5200d) 45%, transparent);
}
.tl__kind {
  flex: 0 0 92px;
  font-size: 12px;
  color: var(--td-text-color-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.tl__time {
  flex-shrink: 0;
  width: 76px;
  text-align: right;
  color: var(--td-text-color-placeholder);
  font-size: 12px;
  padding-right: 14px;
  font-variant-numeric: tabular-nums;
}

/* ---------- 明细面板 ---------- */
.tl__detail {
  background: var(--td-bg-color-container-hover);
  border: 1px solid var(--td-component-stroke);
  border-left: 3px solid var(--td-brand-color);
  border-radius: 3px;
  margin: 2px 0 4px;
  padding: 10px 14px;
  animation: tl-slide 0.18s ease both;
}
.tl__dhead {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 8px;
}
.tl__dtime {
  background: var(--td-bg-color-secondarycontainer, var(--td-bg-color-container));
  padding: 2px 7px;
  border-radius: 3px;
  font-size: 12px;
  font-family: 'Consolas', 'SF Mono', Menlo, monospace;
  color: var(--td-text-color-primary);
}
.tl__dgo {
  background: var(--td-brand-color, #07c05f);
  border: none;
  color: var(--td-text-color-anti, #fff);
  font-size: 12px;
  padding: 3px 10px;
  border-radius: 3px;
  cursor: pointer;
}
.tl__dgo:hover {
  filter: brightness(1.08);
}
.tl__dmeta {
  color: var(--td-text-color-secondary);
  font-size: 12px;
}
.tl__files {
  list-style: none;
  margin: 0;
  padding: 0;
}
.tl__file {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 3px 0;
  font-size: 12px;
  border-bottom: 1px dashed var(--td-component-stroke);
  cursor: pointer;
}
.tl__file:last-child {
  border-bottom: none;
}
.tl__st {
  width: 18px;
  height: 18px;
  border-radius: 3px;
  font-size: 12px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  color: #161616;
  background: var(--td-text-color-placeholder);
}
.tl__st.is-good {
  background: var(--wr-st-good, #5aa86c);
}
.tl__st.is-warn {
  background: var(--wr-st-warn, #d7a94f);
}
.tl__st.is-bad {
  background: var(--wr-st-bad, #d9635f);
}
.tl__fpath {
  color: var(--td-text-color-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
}
.tl__fsub {
  flex: none;
  color: var(--td-text-color-secondary);
}
.tl__ftime {
  flex: none;
  color: var(--td-text-color-placeholder);
  font-variant-numeric: tabular-nums;
}
.tl__dstate,
.tl__dhint {
  margin: 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}

/* ---------- tooltip 内容 ---------- */
.tl__tip {
  line-height: 1.55;
}
.tl__tipmsg {
  font-weight: 700;
  margin-bottom: 3px;
}
.tl__tipdim {
  color: var(--td-text-color-placeholder);
  font-size: 12px;
}
.tl__tipline {
  display: flex;
  gap: 8px;
  font-size: 12px;
}

/* ---------- 页脚 ---------- */
.tl__foot {
  border-top: 1px solid var(--td-component-stroke);
  background: var(--td-bg-color-container-hover);
  padding: 10px 14px 14px;
}
.tl__hint {
  margin: 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.tl__more {
  display: flex;
  justify-content: center;
}

@media (prefers-reduced-motion: reduce) {
  .tl__row,
  .tl__detail {
    animation: none;
  }
}
</style>
