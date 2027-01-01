<template>
  <div ref="pageEl" class="landing">
    <div ref="scrollEl" class="landing__scroll">
      <div class="landing__inner">
        <!-- 页头：今天 / 数据时间 / 提问入口 / 窗口切换 / 刷新 -->
        <header class="board-head">
          <div class="board-head__id">
            <h1 class="board-head__title">{{ $t('welcomeHome.head.today') }}</h1>
            <p class="board-head__meta">
              <span>{{ dateLabel }}</span>
              <span class="board-head__sep" aria-hidden="true">·</span>
              <span>{{ $t('welcomeHome.head.dataAt', { time: dataTimeLabel }) }}</span>
            </p>
          </div>
          <form class="ask" :class="{ 'is-beam': askFocused }" @submit.prevent="submitAsk">
            <span class="magic-beam-target ask__field">
              <SearchIcon class="ask__icon" size="15px" aria-hidden="true" />
              <input
                ref="inputEl"
                v-model="askQuery"
                class="ask__input"
                type="text"
                :placeholder="$t('welcomeHome.head.askPlaceholder')"
                :aria-label="$t('welcomeHome.head.askAria')"
                @focus="askFocused = true"
                @blur="askFocused = false"
              />
              <MagicBorderBeam
                v-if="askFocused"
                :size="26"
                :duration="6"
                :border-width="1"
                color-from="var(--td-brand-color)"
                color-to="var(--landing-accent-ink)"
              />
            </span>
            <button class="ask__send" type="submit" :aria-label="$t('welcomeHome.head.sendAria')" :disabled="!askQuery.trim()">
              <SendIcon size="15px" />
            </button>
          </form>
          <div class="board-head__tools">
            <div class="range" role="group" :aria-label="$t('welcomeHome.head.rangeAria')">
              <button
                v-for="option in rangeOptions"
                :key="option"
                class="range__item"
                :class="{ 'is-on': option === rangeDays }"
                :aria-pressed="option === rangeDays"
                type="button"
                @click="setRange(option)"
              >
                {{ $t(`welcomeHome.head.range${option}`) }}
              </button>
            </div>
            <button class="tool" type="button" @click="openPalette">
              <span class="tool__kbd">{{ modifierLabel }} K</span>
              <span>{{ $t('welcomeHome.head.palette') }}</span>
            </button>
            <button class="tool" type="button" :disabled="refreshing" @click="doRefresh">
              <RefreshIcon class="tool__icon" :class="{ 'is-spin': refreshing }" size="14px" aria-hidden="true" />
              <span>{{ $t('welcomeHome.head.refresh') }}</span>
            </button>
          </div>
        </header>

        <!-- 今日四个决策位 -->
        <section class="kpis" data-radius-exception :aria-busy="reviewState === 'loading'">
          <button
            v-for="kpi in kpis"
            :key="kpi.key"
            class="kpi"
            :class="`is-${kpi.tone}`"
            type="button"
            @click="go(kpi.path)"
          >
            <span class="kpi__ico" aria-hidden="true">
              <component :is="kpi.icon" size="15px" />
            </span>
            <span class="kpi__label">{{ kpi.label }}</span>
            <span class="kpi__go">
              {{ kpi.enter }}
              <ChevronRightIcon size="13px" aria-hidden="true" />
            </span>
            <span class="kpi__value">
              <template v-if="kpi.value !== null">
                <MagicNumberTicker :value="kpi.value" :color="kpiColor(kpi.tone)" />
              </template>
              <span v-else class="sk sk--value" aria-hidden="true"></span>
            </span>
            <span class="kpi__hint" :title="kpi.hintTitle || undefined">
              <template v-if="kpi.hint">{{ kpi.hint }}</template>
              <span v-else class="sk sk--line" aria-hidden="true"></span>
            </span>
          </button>
        </section>

        <!-- 决策条：遗忘风险 / 待复习队列预览。两张同族卡，只答「现在做什么」。列宽与
             KPI 条同为 14px 间距的两等分，所以两卡中缝与 KPI 的中缝严格对齐。 -->
        <section class="band" data-radius-exception :aria-label="$t('welcomeHome.band.aria')">
          <section class="panel panel--risk" :aria-label="$t('welcomeHome.risk.aria')">
            <header class="panel__head">
              <h2 class="panel__title">{{ $t('welcomeHome.risk.title') }}</h2>
              <button class="panel__more" type="button" @click="go('/platform/review')">
                {{ $t('welcomeHome.risk.more', { n: riskTotal }) }}
                <ChevronRightIcon size="13px" aria-hidden="true" />
              </button>
            </header>
            <div v-if="cardsState === 'loading'" class="panel__body band__sk" aria-hidden="true">
              <span v-for="n in 4" :key="n" class="sk sk--bandrow"></span>
              <span class="sk sk--bandfoot"></span>
            </div>
            <div v-else-if="cardsState === 'error'" class="panel__body">
              <p class="state state--error">{{ $t('welcomeHome.risk.error') }}</p>
              <button class="link-btn" type="button" @click="doRefresh">{{ $t('welcomeHome.resume.retry') }}</button>
            </div>
            <div v-else-if="!riskRows.length" class="panel__body">
              <p class="state">{{ $t('welcomeHome.risk.empty') }}</p>
            </div>
            <ul v-else class="rows">
              <li v-for="row in riskRows" :key="row.key" class="row" :class="row.severe ? 'is-severe' : 'is-warn'">
                <span class="row__lead">{{ row.severe ? $t('welcomeHome.risk.severe') : $t('welcomeHome.risk.warning') }}</span>
                <button class="row__main" type="button" @click="go(row.path)">
                  <span class="row__title" :title="row.title">{{ row.title }}</span>
                  <span class="row__sub" :title="row.reason">{{ row.reason }}</span>
                </button>
                <span class="row__meta">{{ row.dueAt ? shortDate(row.dueAt) : '—' }}</span>
              </li>
            </ul>
            <footer v-if="riskRows.length" class="panel__foot">
              {{ queueRest > 0
                ? $t('welcomeHome.risk.footRest', { n: queueRest })
                : $t('welcomeHome.risk.footAll') }}
            </footer>
          </section>

          <section class="panel panel--queue" :aria-label="$t('welcomeHome.queue.aria')">
            <header class="panel__head">
              <h2 class="panel__title">{{ $t('welcomeHome.queue.title') }}</h2>
              <button class="panel__more" type="button" @click="go('/platform/review')">
                {{ $t('welcomeHome.queue.more') }}
                <ChevronRightIcon size="13px" aria-hidden="true" />
              </button>
            </header>
            <div v-if="cardsState === 'loading'" class="panel__body band__sk" aria-hidden="true">
              <span v-for="n in 4" :key="n" class="sk sk--bandrow"></span>
              <span class="sk sk--bandfoot"></span>
            </div>
            <div v-else-if="!queueRows.length" class="panel__body">
              <p class="state">{{ $t('welcomeHome.queue.empty') }}</p>
            </div>
            <ol v-else class="rows">
              <li v-for="(row, index) in queueRows" :key="row.key" class="row">
                <span class="row__lead">{{ index + 1 }}</span>
                <button class="row__main" type="button" @click="go(`/platform/review?card=${encodeURIComponent(row.key)}`)">
                  <span class="row__title" :title="row.title">{{ row.title }}</span>
                  <span class="row__sub">{{ $t('welcomeHome.queue.level', { n: row.level }) }}</span>
                </button>
                <span class="row__meta">{{ row.dueAt ? shortDate(row.dueAt) : '—' }}</span>
              </li>
            </ol>
            <footer v-if="review && queueRows.length" class="panel__foot">
              {{ $t('welcomeHome.queue.foot', { done: review.completedToday, total: review.due }) }}
            </footer>
          </section>
        </section>

        <!-- 首页看板按 ADR 0020 的页面级例外取 C 案圆角块（格子 8px、卡面 12px）：
             审计脚本靠 data-radius-exception 跳过这段，其余元素仍受 ≤4px 约束。 -->
        <div class="board-grid" data-radius-exception>
          <!-- 主视觉：近 N 天投入日历板 -->
          <section class="panel panel--cal">
            <header class="panel__head">
              <h2 class="panel__title">
                <MagicBlurFade :text="calTitle" direction="up" :duration="0.25" :offset="6" />
              </h2>
              <button class="panel__more" type="button" @click="go('/platform/activity')">
                {{ $t('welcomeHome.cal.activity') }}
                <ChevronRightIcon size="13px" aria-hidden="true" />
              </button>
            </header>

            <template v-if="calState === 'loading'">
              <div class="cal__legend" aria-hidden="true">
                <span v-for="n in 5" :key="n" class="sk sk--legend"></span>
              </div>
              <div class="cal__week" aria-hidden="true">
                <span v-for="n in 7" :key="n" class="sk sk--weekcell"></span>
              </div>
              <div class="cal__grid" :class="`is-${rangeDays}`" aria-hidden="true">
                <span v-for="(pad, i) in calSkeleton" :key="i" class="cal__cell" :class="pad ? 'is-pad' : 'sk sk--calcell'"></span>
              </div>
              <footer class="panel__foot cal__foot" aria-hidden="true">
                <span class="sk sk--footline"></span>
              </footer>
            </template>
            <div v-else-if="calState === 'error'" class="panel__body">
              <p class="state state--error">{{ $t('welcomeHome.cal.error') }}</p>
              <button class="link-btn" type="button" @click="loadBoard">{{ $t('welcomeHome.resume.retry') }}</button>
            </div>
            <div v-else-if="!cells.length" class="panel__body">
              <p class="state">{{ $t('welcomeHome.cal.empty') }}</p>
            </div>
            <template v-else>
              <div class="cal__legend">
                <span v-for="mark in legend" :key="mark.key" class="cal__legend-item">
                  <span class="cal__legend-dot" :style="{ background: mark.color }" aria-hidden="true"></span>
                  {{ mark.label }}
                </span>
              </div>
              <div class="cal__week" aria-hidden="true">
                <span v-for="label in weekLabels" :key="label">{{ label }}</span>
              </div>
              <div
                class="cal__grid"
                :class="`is-${rangeDays}`"
                role="grid"
                :aria-label="calTitle"
                @keydown="onGridKeydown"
              >
                <template v-for="cell in cells" :key="cell.date">
                  <span
                    v-if="cell.date.startsWith('pad')"
                    class="cal__cell is-pad"
                    :style="cellStyle(cell)"
                    aria-hidden="true"
                  ></span>
                  <span
                    v-else
                    class="cal__cell"
                    :class="{
                      'is-gap': cell.isGap && !cell.isFuture && !cell.isToday,
                      'is-today': cell.isToday,
                      'is-future': cell.isFuture,
                      'is-sel': cell.date === selectedDate,
                    }"
                    :style="cellStyle(cell)"
                    :data-date="cell.date"
                    role="gridcell"
                    :aria-selected="cell.date === selectedDate"
                    :tabindex="cell.date === rovingDate ? 0 : -1"
                    :aria-label="cellAria(cell)"
                    @click="pickCell(cell)"
                    @focus="selectedDate = cell.date"
                  >
                    <span class="cal__date">{{ cell.day }}</span>
                    <span class="cal__total">{{ cell.total || '' }}</span>
                    <span class="cal__dots" aria-hidden="true">
                      <span
                        v-for="mark in cell.marks"
                        :key="mark.key"
                        class="cal__dot"
                        :style="{ background: mark.color }"
                      ></span>
                    </span>
                  </span>
                </template>
              </div>
              <footer class="panel__foot cal__foot">
                <span>{{ $t('welcomeHome.cal.stat', {
                  active: calStats.active, total: calStats.total, streak: calStats.streak,
                }) }}</span>
              </footer>
            </template>
          </section>

          <aside class="board-side">
            <!-- 未来 7 天到期 -->
            <section class="panel panel--forecast">
              <header class="panel__head">
                <h2 class="panel__title">{{ $t('welcomeHome.forecast.title') }}</h2>
              </header>
              <div v-if="reviewState === 'loading'" class="panel__body sk-bars" aria-hidden="true">
                <span v-for="n in 7" :key="n" class="sk sk--barrow"></span>
                <span class="sk sk--barfoot"></span>
              </div>
              <div v-else-if="reviewState === 'error'" class="panel__body">
                <p class="state state--error">{{ $t('welcomeHome.forecast.error') }}</p>
                <button class="link-btn" type="button" @click="doRefresh">{{ $t('welcomeHome.resume.retry') }}</button>
              </div>
              <div v-else-if="!forecast.length" class="panel__body">
                <p class="state">{{ $t('welcomeHome.forecast.empty') }}</p>
              </div>
              <ul v-else class="bars">
                <li v-for="bar in forecast" :key="bar.date" class="bars__row" :class="{ 'is-today': bar.today }">
                  <span class="bars__day">{{ bar.dayLabel }}</span>
                  <span class="bars__track">
                    <span class="bars__fill" :style="{ transform: `scaleX(${bar.pct / 100})` }"></span>
                  </span>
                  <span class="bars__num">{{ bar.count }}</span>
                </li>
              </ul>
              <footer v-if="review" class="panel__foot">
                {{ $t('welcomeHome.forecast.today', { count: review.due }) }}
              </footer>
            </section>

            <!-- 最近对象：日历之外的直达入口 -->
            <section class="panel panel--resume">
              <header class="panel__head">
                <h2 class="panel__title">{{ $t('welcomeHome.resume.title') }}</h2>
              </header>
              <ul v-if="resumeState === 'loading'" class="resume" aria-hidden="true">
                <li v-for="n in 5" :key="n" class="resume__row">
                  <span class="sk sk--resumerow"></span>
                </li>
              </ul>
              <div v-else-if="resumeState === 'error'" class="panel__body">
                <p class="state state--error">{{ $t('welcomeHome.resume.error') }}</p>
                <button class="link-btn" type="button" @click="doRefresh">{{ $t('welcomeHome.resume.retry') }}</button>
              </div>
              <div v-else-if="!resumeRows.length" class="panel__body">
                <p class="state">{{ $t('welcomeHome.resume.empty') }}</p>
                <div class="state__actions">
                  <button class="btn btn--primary" type="button" @click="go('/platform/creatChat')">
                    {{ $t('welcomeHome.resume.emptyChat') }}
                  </button>
                  <button class="btn" type="button" @click="go('/platform/knowledge-bases/new')">
                    {{ $t('welcomeHome.resume.emptyIngest') }}
                  </button>
                </div>
              </div>
              <ul v-else class="resume">
                <li v-for="row in resumeRows.slice(0, 5)" :key="row.key" class="resume__row">
                  <span class="resume__dot" :style="{ background: rowColor(row.kind) }" aria-hidden="true"></span>
                  <span class="resume__kind">{{ kindLabel(row.kind) }}</span>
                  <button class="resume__main" type="button" @click="go(row.path)">
                    <span class="resume__title" :title="row.title">{{ row.title }}</span>
                    <span class="resume__meta" :title="row.meta">{{ row.meta }}</span>
                  </button>
                  <span class="resume__time">{{ relativeTime(row.at) }}</span>
                </li>
              </ul>
            </section>

          </aside>
        </div>

        <!-- 总跳转台：一行常驻，不与数据抢高度 -->
        <nav class="jumpbar" :aria-label="$t('welcomeHome.jumps.title')">
          <button
            v-for="jump in jumps"
            :key="jump.path"
            class="jumpbar__item"
            type="button"
            @click="go(jump.path)"
          >
            <component :is="jump.icon" class="jumpbar__icon" size="14px" aria-hidden="true" />
            <span>{{ jump.label }}</span>
          </button>
        </nav>

      </div>
    </div>

    <LandingDayDrawer
      :visible="drawerOpen"
      :date="selectedDate"
      :cell="selectedCell"
      :detail="dayDetail"
      :state="dayState"
      :trend="trend"
      @close="drawerOpen = false"
      @pick="pickDate"
      @open="openFromDrawer"
      @retry="loadDay(selectedDate)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type Component } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  BookOpenIcon,
  ChartIcon,
  ChatIcon,
  ChevronRightIcon,
  ErrorTriangleIcon,
  FileAddIcon,
  FlagIcon,
  FolderIcon,
  RefreshIcon,
  SearchIcon,
  StarIcon,
  TimeIcon,
} from 'tdesign-icons-vue-next'
import { useMenuStore } from '@/stores/menu'
import { useCommandPaletteStore } from '@/stores/commandPalette'
import MagicBlurFade from '@/components/magicui/MagicBlurFade.vue'
import MagicBorderBeam from '@/components/magicui/MagicBorderBeam.vue'
import MagicNumberTicker from '@/components/magicui/MagicNumberTicker.vue'
import {
  getDashboardDaily,
  getDashboardDay,
  type DayDetail,
  type DashboardSnapshot,
} from '@/api/dashboard'
import LandingDayDrawer from './LandingDayDrawer.vue'
import {
  buildCells,
  dayTotal,
  moduleColor,
  type BoardCell,
  type ModuleKey,
} from '@/composables/landingBoard'
import {
  formatRelative,
  toneForDue,
  toneForFailed,
  toneForStreak,
  useLandingSnapshot,
  type ResumeKind,
} from '@/composables/useLandingSnapshot'

const router = useRouter()
const menuStore = useMenuStore()
const paletteStore = useCommandPaletteStore()
const { t, locale } = useI18n()
const translate = (key: string, options?: Record<string, unknown>) =>
  t(key, options as Record<string, never>)

const pageEl = ref<HTMLElement | null>(null)
const scrollEl = ref<HTMLElement | null>(null)
const inputEl = ref<HTMLInputElement | null>(null)
const askQuery = ref('')
const askFocused = ref(false)

const {
  review,
  ingest,
  resumeRows,
  reviewState,
  ingestState,
  resumeState,
  loadedAt,
  refreshing,
  refresh,
  riskRows,
  riskTotal,
  queueRows,
  cardsState,
} = useLandingSnapshot(translate)

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)
const modifierLabel = isMac ? '⌘' : 'Ctrl'

const dateLabel = computed(() => {
  const now = new Date()
  return new Intl.DateTimeFormat(undefined, { month: 'long', day: 'numeric', weekday: 'long' }).format(now)
})

const dataTimeLabel = computed(() => {
  if (!loadedAt.value) return '—'
  return new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(loadedAt.value))
})

interface KpiCard {
  key: string
  label: string
  value: number | null
  hint: string
  hintTitle?: string
  tone: 'neutral' | 'warn' | 'danger'
  enter: string
  path: string
  icon: Component
}

const kpis = computed<KpiCard[]>(() => {
  const r = review.value
  const i = ingest.value
  const loading = (state: string) => state === 'loading'
  const failedValue = i ? i.failed + i.processing : null
  const cards: KpiCard[] = [
    {
      key: 'due',
      label: translate('welcomeHome.kpi.dueLabel'),
      value: r ? r.due : null,
      hint: r
        ? translate('welcomeHome.kpi.dueHint', { done: r.completedToday, limit: r.limit })
        : '',
      tone: r ? toneForDue(r.due) : 'neutral',
      enter: translate('welcomeHome.kpi.dueEnter'),
      path: '/platform/review',
      icon: TimeIcon,
    },
    {
      key: 'ingest',
      label: translate('welcomeHome.kpi.ingestLabel'),
      value: failedValue,
      hint: i
        ? translate('welcomeHome.kpi.ingestHint', {
            processing: i.processing,
            failed: i.failedKnown ? i.failed : '?',
          })
        : '',
      tone: i ? toneForFailed(i.failed, i.failedKnown) : 'neutral',
      enter: translate('welcomeHome.kpi.ingestEnter'),
      path: '/platform/knowledge-bases',
      icon: FileAddIcon,
    },
    {
      // owner A 案：风险排在入库异常之后，前三位是「今天做多少 / 有没有卡住 / 哪些快忘」。
      key: 'risk',
      label: translate('welcomeHome.risk.kpiLabel'),
      value: cardsState.value === 'loading' ? null : riskTotal.value,
      hint: cardsState.value === 'error'
        ? translate('welcomeHome.kpi.unavailable')
        : translate('welcomeHome.risk.kpiHint', { count: riskTotal.value }),
      tone: riskTotal.value > 0 ? 'danger' : 'neutral',
      enter: translate('welcomeHome.risk.kpiEnter'),
      path: '/platform/review',
      icon: ErrorTriangleIcon,
    },
    {
      key: 'streak',
      label: translate('welcomeHome.kpi.streakLabel'),
      value: r ? r.streak : null,
      hint: r
        ? (r.reviewed > 0
            ? translate('welcomeHome.kpi.streakHintReviewed', {
                n: r.reviewed,
                rate: Math.round(r.retention * 100),
              })
            : translate('welcomeHome.kpi.streakHint', { cards: r.totalCards }))
        : '',
      hintTitle: r && r.reviewed > 0
        ? translate('welcomeHome.kpi.streakRatingBreakdown', {
            easy: r.ratingDistribution.easy,
            remembered: r.ratingDistribution.remembered,
            fuzzy: r.ratingDistribution.fuzzy,
            forgot: r.ratingDistribution.forgot,
          })
        : '',
      tone: toneForStreak(),
      enter: translate('welcomeHome.kpi.streakEnter'),
      path: '/platform/review',
      icon: FlagIcon,
    },
  ]
  if (loading(reviewState.value) || loading(ingestState.value)) {
    return cards.map((card) => ({ ...card, value: null, hint: '' }))
  }
  return cards
})

const forecast = computed(() => {
  const points = review.value?.dueForecast ?? []
  const max = Math.max(1, ...points.map((p) => p.count))
  const today = new Date()
  const iso = today.toISOString().slice(0, 10)
  const dayFormat = new Intl.DateTimeFormat(undefined, { weekday: 'short' })
  return points.map((point) => {
    const date = new Date(`${point.date}T00:00:00`)
    return {
      date: point.date,
      dayLabel: dayFormat.format(date),
      count: point.count,
      pct: Math.round((point.count / max) * 100),
      today: point.date === iso,
    }
  })
})

const kindLabels: Record<ResumeKind, string> = {
  reading: 'welcomeHome.resume.kindReading',
  review: 'welcomeHome.resume.kindReview',
  chat: 'welcomeHome.resume.kindChat',
  kb: 'welcomeHome.resume.kindKb',
}
const kindLabel = (kind: ResumeKind) => translate(kindLabels[kind])
const rowColor = (kind: ResumeKind) => moduleColor(kind === 'kb' ? 'knowledge' : (kind as ModuleKey))

const kpiColor = (tone: KpiCard['tone']) =>
  tone === 'danger'
    ? 'var(--td-error-color, #b5200d)'
    : tone === 'warn'
      ? 'var(--td-warning-color, #895503)'
      : 'var(--kb-ink)'

/** 风险卡底部：到期但没进这几行的张数（取队列口径，不谎报全库）。 */
const queueRest = computed(() => Math.max(0, (review.value?.due ?? 0) - riskRows.value.length))

// 相对时间以数据加载时刻为基准，刷新时一起前移。
const nowTick = ref(Date.now())
const relativeTime = (iso: string | null) => formatRelative(iso, nowTick.value, translate)

/** 决策条行尾的短日期：同年用「11月30日」，跨年用紧凑的「26-11-30」（56px 列宽装得下）。 */
const shortDate = (iso: string) => {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  if (date.getFullYear() !== new Date(nowTick.value).getFullYear()) {
    const pad = (value: number) => String(value).padStart(2, '0')
    return `${pad(date.getFullYear() % 100)}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
  }
  return new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(date)
}

// ── 日历板 ────────────────────────────────────────────────────────────────
const RANGE_KEY = 'wr_landing_range'
const RANGE_OPTIONS = [7, 30, 90] as const

function initialRange(): number {
  if (typeof localStorage === 'undefined') return 30
  const stored = Number(localStorage.getItem(RANGE_KEY))
  return (RANGE_OPTIONS as readonly number[]).includes(stored) ? stored : 30
}

const rangeDays = ref<number>(initialRange())
const rangeOptions = RANGE_OPTIONS as readonly number[]
const snapshot = ref<DashboardSnapshot | null>(null)
const calState = ref<'loading' | 'ready' | 'error'>('loading')
const selectedDate = ref('')
const drawerOpen = ref(false)
const dayDetail = ref<DayDetail | null>(null)
const dayState = ref<'loading' | 'ready' | 'error'>('loading')

function todayIso(): string {
  const now = new Date()
  const offset = now.getTimezoneOffset() * 60_000
  return new Date(now.getTime() - offset).toISOString().slice(0, 10)
}

async function loadBoard(): Promise<void> {
  calState.value = 'loading'
  try {
    const res = await getDashboardDaily({
      days: rangeDays.value,
      zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    })
    snapshot.value = res?.data ?? null
    calState.value = snapshot.value ? 'ready' : 'error'
    // 换窗口后选中的日子可能落在窗外：清空比强行指回今天更诚实——不描边，抽屉也不显示旧日子。
    if (snapshot.value && selectedDate.value && !snapshot.value.days.some((day) => day.date === selectedDate.value)) {
      selectedDate.value = ''
      drawerOpen.value = false
    }
  } catch {
    snapshot.value = null
    calState.value = 'error'
  }
}

function setRange(days: number): void {
  if (days === rangeDays.value) return
  rangeDays.value = days
  if (typeof localStorage !== 'undefined') localStorage.setItem(RANGE_KEY, String(days))
  void loadBoard()
}

const calTitle = computed(() => translate('welcomeHome.cal.title', { days: rangeDays.value }))

const weekLabels = computed(() => {
  const format = new Intl.DateTimeFormat(locale.value, { weekday: 'short' })
  // 2026-12-28 是周一，用它当基准生成周一起始的七天标签。
  return Array.from({ length: 7 }, (_, index) => {
    const date = new Date(Date.UTC(2026, 11, 28 + index))
    return format.format(date)
  })
})

const cells = computed(() => buildCells(snapshot.value?.days ?? [], todayIso()))

/** 加载态的日历骨架：与 loaded grid 用同一组 pad + 格子数，只是格子换成 shimmer。 */
const calSkeleton = computed(() => {
  const start = new Date(`${todayIso()}T00:00:00`)
  start.setDate(start.getDate() - (rangeDays.value - 1))
  const lead = (start.getDay() + 6) % 7
  return [
    ...Array.from({ length: lead }, () => true),
    ...Array.from({ length: rangeDays.value }, () => false),
  ]
})

const legend = computed(() => (
  (['review', 'reading', 'knowledge', 'chat', 'agent'] as ModuleKey[]).map((key) => ({
    key,
    color: moduleColor(key),
    label: translate(`welcomeHome.cal.legend.${key}`),
  }))
))

const calStats = computed(() => {
  const days = snapshot.value?.days ?? []
  const active = days.filter((day) => dayTotal(day) > 0).length
  const total = days.reduce((sum, day) => sum + dayTotal(day), 0)
  let streak = 0
  let best = 0
  days.forEach((day) => {
    if (dayTotal(day) > 0) {
      streak += 1
      best = Math.max(best, streak)
    } else {
      streak = 0
    }
  })
  return { active, total, streak: best }
})

const selectedCell = computed<BoardCell | null>(
  () => cells.value.find((cell) => cell.date === selectedDate.value) ?? null,
)

/** 明细只在抽屉打开时按天拉，日历窗口本身只带计数。 */
async function loadDay(date: string): Promise<void> {
  if (!date) return
  dayState.value = 'loading'
  try {
    const res = await getDashboardDay(date, Intl.DateTimeFormat().resolvedOptions().timeZone)
    dayDetail.value = res?.data ?? null
    dayState.value = dayDetail.value ? 'ready' : 'error'
  } catch {
    dayDetail.value = null
    dayState.value = 'error'
  }
}

watch(drawerOpen, (open) => {
  if (open) void loadDay(selectedDate.value)
})

/** 抽屉里的曲线：选中日往前最多 14 天。 */
const trend = computed(() => {
  const days = snapshot.value?.days ?? []
  const index = days.findIndex((day) => day.date === selectedDate.value)
  const end = index >= 0 ? index : days.length - 1
  return days.slice(Math.max(0, end - 13), end + 1).map((day) => ({ date: day.date, total: dayTotal(day) }))
})

const cellAria = (cell: BoardCell) =>
  translate('welcomeHome.cal.cellAria', { date: cell.date, total: cell.total })

/** 没有选过日子时，键盘落点交给今天；不预先描边任何格子。 */
const rovingDate = computed(() => selectedDate.value || todayIso())

/** 强度用当天投入最多的那个模块色，透明度分档；0 档不填色。 */
const CAL_TINT = ['transparent', '10%', '20%', '30%', '42%']
const cellStyle = (cell: BoardCell) => ({
  '--cal-tint': cell.date.startsWith('pad')
    ? 'transparent'
    : cell.level === 0
      ? CAL_TINT[0]
      : `color-mix(in srgb, ${cell.marks[0]?.color ?? 'var(--kb-ink)'} ${CAL_TINT[cell.level]}, transparent)`,
  // 周末分隔：栅格第 6 轨是 6px 空轨，周六/周日落到第 7、8 列。
  gridColumn: cell.weekday < 5 ? cell.weekday + 1 : cell.weekday + 2,
})

function pickCell(cell: BoardCell): void {
  if (cell.date.startsWith('pad')) return
  selectedDate.value = cell.date
  drawerOpen.value = true
}

function pickDate(date: string): void {
  selectedDate.value = date
  void loadDay(date)
}

function openFromDrawer(path: string): void {
  drawerOpen.value = false
  go(path)
}

/** 日历用 roving tabindex：方向键换天，回车开抽屉。 */
function onGridKeydown(event: KeyboardEvent): void {
  const real = cells.value.filter((cell) => !cell.date.startsWith('pad'))
  if (!real.length) return
  const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[event.key]
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    if (!selectedDate.value) selectedDate.value = todayIso()
    drawerOpen.value = true
    return
  }
  if (step === undefined) return
  event.preventDefault()
  const index = real.findIndex((cell) => cell.date === rovingDate.value)
  const next = real[Math.min(real.length - 1, Math.max(0, (index < 0 ? real.length - 1 : index) + step))]
  selectedDate.value = next.date
  void nextTick(() => {
    pageEl.value?.querySelector<HTMLElement>(`.cal__cell[data-date="${next.date}"]`)?.focus()
  })
}

const doRefresh = async () => {
  await Promise.all([refresh(), loadBoard()])
  nowTick.value = Date.now()
}

const jumps = computed(() => [
  { path: '/platform/creatChat', label: translate('welcomeHome.jumps.chat'), icon: ChatIcon },
  { path: '/platform/knowledge-bases', label: translate('welcomeHome.jumps.knowledge'), icon: FolderIcon },
  { path: '/platform/reading', label: translate('welcomeHome.jumps.reading'), icon: BookOpenIcon },
  { path: '/platform/review', label: translate('welcomeHome.jumps.review'), icon: ChartIcon },
  { path: '/platform/skills', label: translate('welcomeHome.jumps.skills'), icon: StarIcon },
])

const go = (path: string) => {
  router.push(path)
}

const openPalette = () => {
  paletteStore.openPalette('')
}

const submitAsk = () => {
  const query = askQuery.value.trim()
  if (!query) return
  menuStore.setPrefillQuery(query)
  router.push('/platform/creatChat')
}

/** 首页快捷键：/ 聚焦提问，R 刷新，Esc 关抽屉。 */
function onWindowKeydown(event: KeyboardEvent): void {
  const target = event.target as HTMLElement | null
  const typing = target && /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName)
  if (event.key === 'Escape') {
    drawerOpen.value = false
    return
  }
  if (typing || event.metaKey || event.ctrlKey || event.altKey) return
  if (event.key === '/') {
    event.preventDefault()
    inputEl.value?.focus()
  } else if (event.key === 'r' || event.key === 'R') {
    event.preventDefault()
    void doRefresh()
  }
}

onMounted(() => {
  void doRefresh()
  pageEl.value?.classList.add('is-ready')
  window.addEventListener('keydown', onWindowKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydown)
})

watch(locale, () => void loadBoard())
</script>

<style scoped>
@font-face {
  font-family: 'DM Sans';
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url('../../assets/fonts/dm-sans-latin.woff2') format('woff2');
  unicode-range: U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+0304, U+0308,
    U+0329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD;
}
@font-face {
  font-family: 'DM Sans';
  font-style: normal;
  font-weight: 700;
  font-display: swap;
  src: url('../../assets/fonts/dm-sans-latin-ext.woff2') format('woff2');
  unicode-range: U+0100-02BA, U+02BD-02B5, U+02B7-02FF, U+0304, U+0308, U+0329, U+1E00-1E0F, U+1E12-1E3F,
    U+1E40-1E49, U+2000-206F, U+2074, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215;
}

.landing {
  --landing-accent-ink: var(--td-brand-color);
  position: relative;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  background: var(--kb-canvas, var(--w-bg, #f7f7f5));
  color: var(--kb-ink, #0d0e11);
  font-family: 'DM Sans', 'Inter', -apple-system, BlinkMacSystemFont, 'Segoe UI', 'PingFang SC',
    'Hiragino Sans GB', 'Microsoft YaHei', sans-serif;
  font-feature-settings: 'cv01' 1, 'ss03' 1;
}

.landing__scroll {
  height: 100%;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: thin;
  scrollbar-color: var(--kb-hairline-strong) transparent;
}

.landing__inner {
  max-width: 1180px;
  margin: 0 auto;
  padding: 26px 24px 34px;
  display: flex;
  flex-direction: column;
  gap: 18px;
  min-height: 100%;
  box-sizing: border-box;
}

/* ---------- 页头 ---------- */
.board-head {
  display: flex;
  align-items: flex-end;
  gap: 18px;
  flex-wrap: wrap;
}
.board-head__id {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-right: auto;
}
.board-head__title {
  margin: 0;
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.01em;
  color: var(--kb-ink);
}
.board-head__meta {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--kb-ink-subtle);
}
.board-head__sep {
  color: var(--kb-hairline-strong);
}
.board-head__tools {
  display: flex;
  align-items: center;
  gap: 8px;
}
.range {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-2);
  padding: 2px;
}
.range__item {
  border: none;
  background: none;
  font: inherit;
  font-size: 12px;
  color: var(--kb-ink-subtle);
  padding: 4px 9px;
  border-radius: 3px;
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.range__item:hover {
  color: var(--kb-ink);
}
}

.range__item.is-on {
  background: var(--kb-surface-1);
  color: var(--kb-ink);
  font-weight: 600;
}
.tool {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-1);
  color: var(--kb-ink-muted);
  font-size: 12.5px;
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease, transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.tool:hover:not(:disabled) {
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
}
}

.tool:disabled {
  opacity: 0.6;
  cursor: default;
}
.tool__kbd {
  font-size: 12px;
  color: var(--kb-ink-muted);
  font-weight: 600;
  line-height: 18px;
}
.tool__icon.is-spin {
  animation: board-spin 1s linear infinite;
}
@keyframes board-spin {
  to {
    transform: rotate(360deg);
  }
}

.ask {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  width: min(340px, 46vw);
  padding: 0 4px 0 10px;
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-1);
}
.ask__field {
  position: relative;
  display: flex;
  align-items: center;
  gap: 7px;
  flex: 1;
  min-width: 0;
}
.ask__icon {
  color: var(--kb-ink-subtle);
  flex: none;
}
.ask__input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: var(--kb-ink);
  font: inherit;
  font-size: 13px;
}
.ask__input::placeholder {
  color: var(--kb-ink-subtle);
}
.ask__send {
  flex: none;
  width: 26px;
  height: 26px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 3px;
  background: var(--kb-surface-2);
  color: var(--kb-ink-muted);
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease, transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.ask__send:hover:not(:disabled) {
  background: var(--landing-accent-ink);
  color: #fff;
}
}

.ask__send:disabled {
  opacity: 0.5;
  cursor: default;
}

/* ---------- 今日决策位（C 案：四张独立卡 + 图标 chip + 常驻去向箭头） ---------- */
.kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}
.kpi {
  position: relative;
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  column-gap: 8px;
  row-gap: 3px;
  padding: 14px 16px 13px;
  text-align: left;
  border: 1px solid var(--kb-hairline);
  border-radius: 12px;
  background: var(--kb-surface-1);
  color: inherit;
  font: inherit;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.kpi:hover {
  background: var(--kb-surface-2);
  border-color: var(--kb-hairline-strong);
}
}

.kpi:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.kpi__ico {
  grid-row: 1;
  grid-column: 1;
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  background: var(--kb-surface-3);
  color: var(--kb-ink-muted);
}
.kpi__label {
  grid-row: 1;
  grid-column: 2;
  font-size: 13px;
  color: var(--kb-ink-muted);
}
.kpi__value {
  grid-row: 2;
  grid-column: 1 / -1;
  font-size: 30px;
  line-height: 1.15;
  font-weight: 700;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
  color: var(--kb-ink);
}
.kpi__hint {
  grid-row: 3;
  grid-column: 1 / -1;
  font-size: 12px;
  color: var(--kb-ink-muted);
  min-height: 17px;
}
.kpi__go {
  grid-row: 1;
  grid-column: 3;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
/* 只有数字本身变色（见 kpiColor），卡片边框保持中性，避免整页报警感。 */
/* 图标 chip 中性态用墨灰，只有 warn/danger 跟随语义色。 */
.kpi.is-warn .kpi__ico {
  color: var(--td-warning-color, #895503);
  background: color-mix(in srgb, var(--td-warning-color, #895503) 12%, var(--kb-surface-3));
}
.kpi.is-danger .kpi__ico {
  color: var(--td-error-color, #b5200d);
  background: color-mix(in srgb, var(--td-error-color, #b5200d) 12%, var(--kb-surface-3));
}

/* ---------- 决策条：风险 / 队列 / 本周精读 ---------- */
.band {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 14px;
}
.band .panel {
  display: flex;
  flex-direction: column;
  border-radius: 12px;
  padding: 12px 14px;
}
.panel__more {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  border: 0;
  padding: 0;
  background: none;
  font-size: 12px;
  color: var(--kb-ink-subtle);
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.panel__more:hover {
  color: var(--landing-accent-ink);
}
}

/* 决策条三张卡共用一套行解剖：定高 44px、两行文字、右栏等宽，
   卡高与底部说明线由 flex + margin-top:auto 对齐，不靠内容碰巧等高。 */
.band {
  --band-row: 44px;
  --band-lead: 40px;
  --band-meta: 56px;
}
.band .panel__head {
  min-height: 26px;
}
.band .rows {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
}
.band .row {
  display: grid;
  grid-template-columns: var(--band-lead) minmax(0, 1fr) var(--band-meta);
  align-items: center;
  gap: 10px;
  height: var(--band-row);
  border-top: 1px solid var(--kb-hairline);
}
.band .row:first-child {
  border-top: 0;
}
.band .row__lead {
  font-size: 12px;
  color: var(--kb-ink-subtle);
  text-align: right;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.band .row.is-severe .row__lead {
  color: var(--td-error-color, #b5200d);
}
.band .row.is-warn .row__lead {
  color: var(--td-warning-color, #895503);
}
.band .row__main {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 1px;
  min-width: 0;
  height: 100%;
  border: 0;
  padding: 0;
  background: none;
  text-align: left;
  cursor: pointer;
  color: inherit;
  transition: transform 0.12s ease;
}
.band .row__title {
  font-size: 14px;
  color: var(--kb-ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.band .row__sub {
  font-size: 12px;
  color: var(--kb-ink-subtle);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}@media (hover: hover) and (pointer: fine) {
.band .row__main:hover .row__title {
  color: var(--landing-accent-ink);
  text-decoration: underline;
  text-underline-offset: 2px;
}
}

.band .row__meta {
  min-width: 0;
  font-size: 12px;
  color: var(--kb-ink-subtle);
  text-align: right;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  font-variant-numeric: tabular-nums;
}
.band .panel__foot {
  margin-top: auto;
  padding-top: 8px;
  border-top: 1px solid var(--kb-hairline);
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.band .panel__body {
  flex: 1 1 auto;
}

/* ---------- 主体网格 ---------- */
.board-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(300px, 1fr);
  gap: 14px;
  align-items: stretch;
  flex: 1 1 auto;
  min-height: 0;
}
.board-side {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.panel--forecast {
  display: flex;
  flex-direction: column;
}
.panel--forecast .panel__foot {
  margin-top: auto;
}
.panel--resume {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
.panel--resume .resume {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}
.panel {
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-1);
  padding: 14px 16px;
}
.panel__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}
.panel__title {
  margin: 0;
  font-size: 13.5px;
  font-weight: 600;
  color: var(--kb-ink);
}
.panel__body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.panel__foot {
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--kb-hairline);
  font-size: 12px;
  color: var(--kb-ink-muted);
}
.state {
  margin: 0;
  font-size: 12.5px;
  color: var(--kb-ink-subtle);
}
.state--error {
  color: var(--td-error-color, #b5200d);
}
.state__actions {
  display: flex;
  gap: 8px;
  margin-top: 4px;
}
.link-btn {
  align-self: flex-start;
  border: none;
  background: none;
  padding: 0;
  font: inherit;
  font-size: 12.5px;
  color: var(--landing-accent-ink);
  cursor: pointer;
}
.btn {
  height: 30px;
  padding: 0 12px;
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-1);
  color: var(--kb-ink-muted);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.btn:hover {
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
}
}

.btn--primary {
  background: var(--landing-accent-ink);
  border-color: var(--landing-accent-ink);
  color: #fff;
}

/* ---------- 日历板 ---------- */
.panel--cal {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.cal__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  margin-bottom: 8px;
}
.cal__legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.cal__legend-dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
}
.cal__week {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr)) var(--cal-sep, 6px) repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-bottom: 5px;
}
.cal__week span {
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.cal__week span:nth-child(6) {
  grid-column: 7;
}
.cal__week span:nth-child(7) {
  grid-column: 8;
}
.cal__grid {
  --cal-cell: 56px;
  --cal-sep: 6px;
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr)) var(--cal-sep) repeat(2, minmax(0, 1fr));
  gap: 6px;
  flex: 1 1 auto;
  grid-auto-rows: minmax(var(--cal-cell), 1fr);
}
.cal__grid.is-7 {
  --cal-cell: 84px;
}
.cal__grid.is-90 {
  --cal-cell: 38px;
}
.cal__cell {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-height: var(--cal-cell);
  padding: 6px 8px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: var(--kb-surface-3);
  background-color: var(--cal-tint, transparent);
  cursor: pointer;
  transition: border-color 0.14s ease, transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.cal__cell:hover {
  border-color: var(--kb-hairline-strong);
}
}

.cal__cell:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.cal__cell.is-pad {
  border: none;
  background: none;
  cursor: default;
}
/* 今天只用角标与日期色提示，不给整格描边——窗口末日永远是今天，
   描边会让最后一格看起来一直选中着。 */
.cal__cell.is-sel {
  outline: 1px solid var(--kb-ink);
  outline-offset: -1px;
}
.cal__cell.is-today::after {
  content: '';
  position: absolute;
  top: 4px;
  right: 4px;
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--landing-accent-ink);
}
/* 断档与未来格统一用虚线空位（C 案做法）：斜纹在 90 天档里噪声太大，
   且和「今天还没过完」的淡显难以区分。 */
.cal__cell.is-gap {
  background-color: var(--kb-surface-2);
  border: 1px dashed var(--kb-hairline);
}
.cal__cell.is-future {
  background-color: transparent;
  border: 1px dashed var(--kb-hairline);
}
.cal__cell.is-future .cal__date {
  opacity: 0.55;
}
.cal__date {
  font-size: 12px;
  color: var(--kb-ink-subtle);
  font-variant-numeric: tabular-nums;
}
.cal__cell.is-today .cal__date {
  color: var(--landing-accent-ink);
  font-weight: 600;
}
.cal__total {
  font-size: 16px;
  font-weight: 600;
  line-height: 1;
  color: var(--kb-ink);
  font-variant-numeric: tabular-nums;
}
.cal__grid.is-90 .cal__total {
  font-size: 13px;
}
.cal__grid.is-90 .cal__dots {
  display: none;
}
.cal__dots {
  display: flex;
  gap: 3px;
  min-height: 7px;
}
.cal__dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
}
.cal__foot {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
/* ---------- 最近对象 ---------- */
.resume {
  list-style: none;
  margin: 0;
  padding: 0;
}
.resume__row {
  display: grid;
  grid-template-columns: 8px 44px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 7px 0;
  border-bottom: 1px solid var(--kb-hairline);
}
.resume__row:last-child {
  border-bottom: none;
  padding-bottom: 0;
}
.resume__dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
}
.resume__kind {
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.resume__main {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
  border: none;
  background: none;
  padding: 0;
  font: inherit;
  text-align: left;
  cursor: pointer;
  transition: transform 0.12s ease;
}
.resume__title {
  font-size: 13px;
  color: var(--kb-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}@media (hover: hover) and (pointer: fine) {
.resume__main:hover .resume__title {
  color: var(--landing-accent-ink);
}
}

.resume__meta {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--kb-ink-subtle);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.resume__time {
  font-size: 12px;
  color: var(--kb-ink-subtle);
  font-variant-numeric: tabular-nums;
}

/* ---------- 到期柱 ---------- */
.bars {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.bars__row {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr) 28px;
  align-items: center;
  gap: 8px;
}
.bars__day {
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.bars__row.is-today .bars__day,
.bars__row.is-today .bars__num {
  color: var(--kb-ink);
  font-weight: 600;
}
.bars__track {
  height: 8px;
  border-radius: 2px;
  background: var(--kb-surface-3);
  overflow: hidden;
}
.bars__fill {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: 2px;
  background: var(--wr-mod-review, #b76e00);
  opacity: 0.8;
  transform-origin: left center;
  transition: transform 0.3s ease;
}
.bars__row.is-today .bars__fill {
  opacity: 1;
}
.bars__num {
  font-size: 12px;
  text-align: right;
  color: var(--kb-ink-muted);
  font-variant-numeric: tabular-nums;
}

/* ---------- 总跳转台 ---------- */
.jumpbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.jumpbar__item {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 0 10px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: var(--kb-ink-muted);
  font: inherit;
  font-size: 12.5px;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease, transform 0.12s ease;
}@media (hover: hover) and (pointer: fine) {
.jumpbar__item:hover {
  background: var(--kb-surface-2);
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
}
}

.jumpbar__item:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.jumpbar__icon {
  color: var(--kb-ink-subtle);
}

/* ---------- 骨架 ---------- */
.sk {
  display: block;
  border-radius: 3px;
  background: linear-gradient(90deg, var(--kb-surface-2) 0%, var(--kb-surface-3) 40%, var(--kb-surface-2) 80%);
  background-size: 200% 100%;
  animation: sk-shimmer 1.4s ease-in-out infinite;
}
.sk--value {
  width: 44px;
  height: 34px;
}
.sk--line {
  width: 70%;
  height: 17px;
}
.sk--bandrow {
  height: 44px;
  margin: 0;
  border-radius: 0;
}
.band__sk {
  gap: 0;
}
.sk--bandfoot {
  height: 17px;
  width: 40%;
  margin-top: 19px;
}
.sk--legend {
  width: 42px;
  height: 14px;
}
.sk--weekcell {
  height: 14px;
}
.cal__cell.sk--calcell {
  border: 0;
  border-radius: 8px;
  cursor: default;
}
.sk--footline {
  display: block;
  width: 60%;
  height: 14px;
}
.sk-bars {
  gap: 6px;
}
.sk--barrow {
  height: 14px;
}
.sk--barfoot {
  height: 17px;
  width: 50%;
  margin-top: 16px;
}
.sk--resumerow {
  grid-column: 1 / -1;
  height: 17px;
}
@keyframes sk-shimmer {
  from {
    background-position: 120% 0;
  }
  to {
    background-position: -20% 0;
  }
}

@media (max-width: 1080px) {
  .board-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .band {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}
@media (max-width: 820px) {
  .landing__inner {
    padding: 20px 16px 28px;
  }
  .kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .band {
    grid-template-columns: minmax(0, 1fr);
  }
  .ask {
    width: 100%;
    order: 3;
  }
  .board-head__id {
    margin-right: 0;
  }
  .cal__total {
    font-size: 14px;
  }
}
@media (max-width: 520px) {
  .resume__row {
    grid-template-columns: 8px minmax(0, 1fr) auto;
  }
  .resume__kind {
    display: none;
  }
  .kpis {
    grid-template-columns: minmax(0, 1fr);
  }
  .cal__dots {
    display: none;
  }
}

.range__item:focus-visible,
.tool:focus-visible,
.ask__send:focus-visible,
.ask__input:focus-visible,
.panel__more:focus-visible,
.band .row__main:focus-visible,
.btn:focus-visible,
.link-btn:focus-visible,
.resume__main:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.range__item:active,
.tool:active:not(:disabled),
.ask__send:active:not(:disabled),
.kpi:active,
.panel__more:active,
.band .row__main:active,
.btn:active,
.cal__cell:active:not(.is-pad),
.resume__main:active,
.jumpbar__item:active {
  transform: scale(0.98);
}
@media (prefers-reduced-motion: reduce) {
  .sk,
  .tool__icon.is-spin {
    animation: none;
  }
  .bars__fill,
  .cal__cell {
    transition: none;
  }
  .range__item,
  .tool,
  .ask__send,
  .kpi,
  .panel__more,
  .band .row__main,
  .btn,
  .cal__cell,
  .resume__main,
  .jumpbar__item {
    transition: none;
  }
  .range__item:active,
  .tool:active:not(:disabled),
  .ask__send:active:not(:disabled),
  .kpi:active,
  .panel__more:active,
  .band .row__main:active,
  .btn:active,
  .cal__cell:active:not(.is-pad),
  .resume__main:active,
  .jumpbar__item:active {
    transform: none;
  }
}
</style>
