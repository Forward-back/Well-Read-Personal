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
        <section class="kpis" :aria-busy="reviewState === 'loading'">
          <button
            v-for="kpi in kpis"
            :key="kpi.key"
            class="kpi"
            :class="`is-${kpi.tone}`"
            type="button"
            @click="go(kpi.path)"
          >
            <span class="kpi__label">{{ kpi.label }}</span>
            <span class="kpi__value">
              <template v-if="kpi.value !== null">
                <MagicNumberTicker :value="kpi.value" :duration="0.9" :color="kpiColor(kpi.tone)" />
              </template>
              <span v-else class="sk sk--value" aria-hidden="true"></span>
            </span>
            <span class="kpi__hint">
              <template v-if="kpi.hint">{{ kpi.hint }}</template>
              <span v-else class="sk sk--line" aria-hidden="true"></span>
            </span>
            <span class="kpi__go">
              {{ kpi.enter }}
              <ChevronRightIcon size="13px" aria-hidden="true" />
            </span>
          </button>
        </section>

        <div class="board-grid">
          <!-- 主视觉：近 N 天投入日历板 -->
          <section class="panel panel--cal">
            <header class="panel__head">
              <h2 class="panel__title">
                <MagicBlurFade :text="calTitle" direction="up" :duration="0.4" :offset="6" />
              </h2>
              <span class="panel__note">{{ $t('welcomeHome.cal.note') }}</span>
            </header>

            <div v-if="calState === 'loading'" class="panel__body">
              <div v-for="n in 4" :key="n" class="sk sk--cal" aria-hidden="true"></div>
            </div>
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
                  <span v-if="cell.date.startsWith('pad')" class="cal__cell is-pad" aria-hidden="true"></span>
                  <span
                    v-else
                    class="cal__cell"
                    :class="{
                      'is-gap': !cell.isGap && cell.total === 0,
                      'is-today': cell.isToday,
                      'is-sel': cell.date === selectedDate,
                    }"
                    :style="cellStyle(cell)"
                    :data-date="cell.date"
                    role="gridcell"
                    :tabindex="cell.date === selectedDate ? 0 : -1"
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
                <span v-if="snapshot?.truncated" class="cal__warn">{{ $t('welcomeHome.cal.truncated') }}</span>
                <span v-else-if="snapshot && !snapshot.items.length" class="cal__hint">{{ $t('welcomeHome.cal.hint') }}</span>
              </footer>
            </template>
          </section>

          <aside class="board-side">
            <!-- 未来 7 天到期 -->
            <section class="panel panel--forecast">
              <header class="panel__head">
                <h2 class="panel__title">{{ $t('welcomeHome.forecast.title') }}</h2>
                <span class="panel__note">{{ $t('welcomeHome.forecast.note') }}</span>
              </header>
              <div v-if="reviewState === 'loading'" class="panel__body">
                <div v-for="n in 3" :key="n" class="sk sk--bar" aria-hidden="true"></div>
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
                    <span class="bars__fill" :style="{ width: `${bar.pct}%` }"></span>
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
                <span class="panel__note">{{ $t('welcomeHome.resume.note') }}</span>
              </header>
              <div v-if="resumeState === 'loading'" class="panel__body">
                <div v-for="n in 3" :key="n" class="sk sk--row" aria-hidden="true"></div>
              </div>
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
                  <span class="resume__dot" :style="{ background: moduleColor(row.kind) }" aria-hidden="true"></span>
                  <span class="resume__kind">{{ kindLabel(row.kind) }}</span>
                  <button class="resume__main" type="button" @click="go(row.path)">
                    <span class="resume__title">{{ row.title }}</span>
                    <span class="resume__meta">{{ row.meta }}</span>
                  </button>
                  <span class="resume__time">{{ relativeTime(row.at) }}</span>
                </li>
              </ul>
            </section>

            <!-- 数据与运行：默认一行状态，展开看明细 -->
            <section class="panel panel--runtime">
              <button class="runtime__summary" type="button" :aria-expanded="runtimeOpen" @click="toggleRuntime">
                <span class="runtime__led" :class="`is-${runtimeLed}`" aria-hidden="true"></span>
                <span class="runtime__text">{{ runtimeSummary }}</span>
                <ChevronDownIcon class="runtime__chev" :class="{ 'is-open': runtimeOpen }" size="14px" aria-hidden="true" />
              </button>
              <template v-if="runtimeOpen">
                <div v-if="runtimeState === 'loading'" class="panel__body">
                  <div v-for="n in 3" :key="n" class="sk sk--line" aria-hidden="true"></div>
                </div>
                <div v-else-if="runtimeState === 'error'" class="panel__body">
                  <p class="state state--error">{{ $t('welcomeHome.runtime.error') }}</p>
                  <button class="link-btn" type="button" @click="doRefresh">{{ $t('welcomeHome.resume.retry') }}</button>
                </div>
                <dl v-else class="runtime__grid">
                  <template v-for="row in runtimeRows" :key="row.label">
                    <dt class="runtime__label">{{ row.label }}</dt>
                    <dd class="runtime__value" :class="{ 'is-warn': row.warn, 'is-danger': row.danger }">{{ row.value }}</dd>
                  </template>
                </dl>
              </template>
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

        <footer class="board-foot">
          <span>{{ $t('welcomeHome.foot.local') }}</span>
          <span class="board-foot__sep" aria-hidden="true">·</span>
          <span>{{ $t('welcomeHome.foot.version', { version, db }) }}</span>
          <span class="board-foot__sep" aria-hidden="true">·</span>
          <span>{{ $t('welcomeHome.foot.keys', { modifier: modifierLabel }) }}</span>
        </footer>
      </div>
    </div>

    <LandingDayDrawer
      :visible="drawerOpen"
      :cell="selectedCell"
      :items="drawerItems"
      :trend="trend"
      @close="drawerOpen = false"
      @pick="pickDate"
      @open="openFromDrawer"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  BookOpenIcon,
  ChartIcon,
  ChatIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  FolderIcon,
  LinkIcon,
  RefreshIcon,
  SearchIcon,
  StarIcon,
} from 'tdesign-icons-vue-next'
import { useMenuStore } from '@/stores/menu'
import { useCommandPaletteStore } from '@/stores/commandPalette'
import MagicBlurFade from '@/components/magicui/MagicBlurFade.vue'
import MagicBorderBeam from '@/components/magicui/MagicBorderBeam.vue'
import MagicNumberTicker from '@/components/magicui/MagicNumberTicker.vue'
import { getDashboardDaily, type DashboardItem, type DashboardSnapshot } from '@/api/dashboard'
import LandingDayDrawer from './LandingDayDrawer.vue'
import {
  buildCells,
  dayTotal,
  MODULE_COLORS,
  type BoardCell,
  type ModuleKey,
} from '@/composables/landingBoard'
import {
  formatRelative,
  formatUptime,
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
const runtimeOpen = ref(false)

const {
  review,
  ingest,
  runtime,
  resumeRows,
  reviewState,
  ingestState,
  runtimeState,
  resumeState,
  loadedAt,
  refreshing,
  refresh,
  loadRuntimeDetail,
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

const version = computed(() => runtime.value?.version || '—')
const db = computed(() => {
  const info = runtime.value
  if (!info || info.dbVersion === null) return '—'
  return info.migrationError ? `${info.dbVersion} (${translate('welcomeHome.runtime.migrationError')})` : info.dbVersion
})

interface KpiCard {
  key: string
  label: string
  value: number | null
  hint: string
  tone: 'neutral' | 'warn' | 'danger'
  enter: string
  path: string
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
    },
    {
      key: 'new',
      label: translate('welcomeHome.kpi.newLabel'),
      value: r ? r.newCount : null,
      hint: r ? translate('welcomeHome.kpi.newHint', { limit: r.newLimit }) : '',
      tone: 'neutral',
      enter: translate('welcomeHome.kpi.newEnter'),
      path: '/platform/review',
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
    },
    {
      key: 'streak',
      label: translate('welcomeHome.kpi.streakLabel'),
      value: r ? r.streak : null,
      hint: r ? translate('welcomeHome.kpi.streakHint', { cards: r.totalCards }) : '',
      tone: toneForStreak(),
      enter: translate('welcomeHome.kpi.streakEnter'),
      path: '/platform/review',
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

const runtimeLed = computed<'neutral' | 'warn' | 'danger'>(() => {
  if (runtimeState.value === 'error') return 'danger'
  const i = ingest.value
  if (i?.failedKnown && i.failed > 0) return 'danger'
  if (runtime.value?.migrationError) return 'danger'
  if ((i && i.processing > 0) || runtime.value?.docreaderConnected === false) return 'warn'
  return 'neutral'
})

const runtimeSummary = computed(() => {
  if (runtimeState.value === 'error') return translate('welcomeHome.runtime.error')
  const i = ingest.value
  if (i?.failedKnown && i.failed > 0) return translate('welcomeHome.runtime.failed', { count: i.failed })
  if (runtime.value?.migrationError) return translate('welcomeHome.runtime.migrationError')
  if (i && i.processing > 0) return translate('welcomeHome.runtime.processing', { count: i.processing })
  if (runtime.value?.docreaderConnected === false) return translate('welcomeHome.runtime.docreaderOff')
  return translate('welcomeHome.runtime.ok', { uptime: formatUptime(runtime.value?.uptimeSeconds ?? 0) })
})

// 后端会把未启用的引擎写成 "Not Enabled"，这里统一换成本地文案，避免中英混排。
const engineLabel = (value: string | undefined) => {
  const v = (value || '').trim()
  if (!v || v === '—') return '—'
  return /^(not\s+enabled|disabled|none|off)$/i.test(v) ? translate('welcomeHome.runtime.engineOff') : v
}

const runtimeRows = computed(() => {
  const i = ingest.value
  const r = runtime.value
  const rows: Array<{ label: string; value: string; warn?: boolean; danger?: boolean }> = []
  if (i) {
    rows.push({
      label: translate('welcomeHome.runtime.corpus'),
      value: translate('welcomeHome.runtime.corpusValue', {
        bases: i.bases,
        documents: i.documents,
        chunks: i.chunks,
        trash: i.trash,
      }),
    })
    rows.push({
      label: translate('welcomeHome.runtime.processingLabel'),
      value: translate('welcomeHome.runtime.processingValue', {
        processing: i.processing,
        bases: i.processingBases,
      }),
    })
    rows.push({
      label: translate('welcomeHome.runtime.failedLabel'),
      value: i.failedKnown
        ? translate('welcomeHome.runtime.failedValue', { failed: i.failed })
        : translate('welcomeHome.runtime.unavailable'),
      danger: i.failedKnown && i.failed > 0,
    })
  }
  if (r) {
    rows.push({
      label: translate('welcomeHome.runtime.engines'),
      value: translate('welcomeHome.runtime.enginesValue', {
        keyword: engineLabel(r.keywordEngine),
        vector: engineLabel(r.vectorEngine),
        graph: engineLabel(r.graphEngine),
      }),
    })
    rows.push({
      label: translate('welcomeHome.runtime.parsers'),
      value: r.parserEngines === null
        ? translate('welcomeHome.runtime.loading')
        : translate('welcomeHome.runtime.parsersValue', {
            count: r.parserEngines,
            docreader: r.docreaderConnected ? translate('welcomeHome.runtime.docreaderOn') : translate('welcomeHome.runtime.docreaderOff'),
          }),
      warn: r.docreaderConnected === false,
    })
  }
  return rows
})

const kindLabels: Record<ResumeKind, string> = {
  reading: 'welcomeHome.resume.kindReading',
  review: 'welcomeHome.resume.kindReview',
  chat: 'welcomeHome.resume.kindChat',
  kb: 'welcomeHome.resume.kindKb',
}
const kindLabel = (kind: ResumeKind) => translate(kindLabels[kind])
const moduleColor = (kind: ResumeKind | ModuleKey) =>
  MODULE_COLORS[(kind === 'kb' ? 'knowledge' : kind) as ModuleKey] ?? MODULE_COLORS.knowledge

const kpiColor = (tone: KpiCard['tone']) =>
  tone === 'danger'
    ? 'var(--td-error-color, #b5200d)'
    : tone === 'warn'
      ? 'var(--td-warning-color, #895503)'
      : 'var(--kb-ink)'

// 相对时间以数据加载时刻为基准，刷新时一起前移。
const nowTick = ref(Date.now())
const relativeTime = (iso: string | null) => formatRelative(iso, nowTick.value, translate)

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
    if (snapshot.value && !snapshot.value.days.some((day) => day.date === selectedDate.value)) {
      selectedDate.value = todayIso()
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

const legend = computed(() => (
  (['review', 'reading', 'knowledge', 'chat', 'agent'] as ModuleKey[]).map((key) => ({
    key,
    color: MODULE_COLORS[key],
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

const drawerItems = computed<DashboardItem[]>(() =>
  (snapshot.value?.items ?? []).filter((item) => item.date === selectedDate.value),
)

/** 抽屉里的曲线：选中日往前最多 14 天。 */
const trend = computed(() => {
  const days = snapshot.value?.days ?? []
  const index = days.findIndex((day) => day.date === selectedDate.value)
  const end = index >= 0 ? index : days.length - 1
  return days.slice(Math.max(0, end - 13), end + 1).map((day) => ({ date: day.date, total: dayTotal(day) }))
})

const cellAria = (cell: BoardCell) =>
  translate('welcomeHome.cal.cellAria', { date: cell.date, total: cell.total })

/** 强度用中性墨色，颜色只留给模块点，避免和知识库主色撞车。 */
const CAL_TINT = ['transparent', '9%', '19%', '29%', '40%']
const cellStyle = (cell: BoardCell) => ({
  '--cal-tint': cell.date.startsWith('pad')
    ? 'transparent'
    : cell.level === 0
      ? CAL_TINT[0]
      : `color-mix(in srgb, var(--kb-ink) ${CAL_TINT[cell.level]}, transparent)`,
})

function pickCell(cell: BoardCell): void {
  if (cell.date.startsWith('pad')) return
  selectedDate.value = cell.date
  drawerOpen.value = true
}

function pickDate(date: string): void {
  selectedDate.value = date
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
    drawerOpen.value = true
    return
  }
  if (step === undefined) return
  event.preventDefault()
  const index = real.findIndex((cell) => cell.date === selectedDate.value)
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
  { path: '/platform/settings?section=integrations', label: translate('welcomeHome.jumps.apiAccess'), icon: LinkIcon },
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

const toggleRuntime = () => {
  runtimeOpen.value = !runtimeOpen.value
  if (runtimeOpen.value) void loadRuntimeDetail()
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
  selectedDate.value = todayIso()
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
}
.range__item:hover {
  color: var(--kb-ink);
}
.range__item.is-on {
  background: var(--kb-surface-1);
  color: var(--kb-ink);
  font-weight: 600;
  border: 1px solid var(--kb-hairline);
  padding: 3px 8px;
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
  transition: border-color 0.15s ease, color 0.15s ease;
}
.tool:hover:not(:disabled) {
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
}
.tool:disabled {
  opacity: 0.6;
  cursor: default;
}
.tool__kbd {
  font-size: 12px;
  color: var(--kb-ink-subtle);
  border: 1px solid var(--kb-hairline);
  border-radius: 3px;
  padding: 0 4px;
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
  transition: background 0.15s ease, color 0.15s ease;
}
.ask__send:hover:not(:disabled) {
  background: var(--landing-accent-ink);
  color: #fff;
}
.ask__send:disabled {
  opacity: 0.5;
  cursor: default;
}

/* ---------- 今日决策位 ---------- */
.kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  border: 1px solid var(--kb-hairline);
  border-radius: 4px;
  background: var(--kb-surface-1);
}
.kpi {
  position: relative;
  display: grid;
  grid-template-columns: 1fr auto;
  align-content: start;
  gap: 2px 8px;
  padding: 12px 16px 11px;
  text-align: left;
  border: 0;
  border-left: 1px solid var(--kb-hairline);
  background: transparent;
  color: inherit;
  font: inherit;
  cursor: pointer;
  transition: background 0.15s ease;
}
.kpi:first-child {
  border-left: 0;
}
.kpi:hover {
  background: var(--kb-surface-2);
}
.kpi:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.kpi__label {
  font-size: 12.5px;
  color: var(--kb-ink-subtle);
}
.kpi__value {
  grid-column: 1;
  font-size: 28px;
  line-height: 1.15;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--kb-ink);
}
.kpi__hint {
  grid-column: 1 / -1;
  font-size: 12px;
  color: var(--kb-ink-muted);
  min-height: 17px;
}
.kpi__go {
  grid-row: 1;
  grid-column: 2;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  font-size: 12px;
  color: var(--kb-ink-subtle);
  opacity: 0;
  transition: opacity 0.15s ease;
}
.kpi:hover .kpi__go,
.kpi:focus-visible .kpi__go {
  opacity: 1;
}
/* 只有数字本身变色（见 kpiColor），卡片边框保持中性，避免整页报警感。 */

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
.panel__note {
  font-size: 12px;
  color: var(--kb-ink-subtle);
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
}
.btn:hover {
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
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
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 6px;
  margin-bottom: 5px;
}
.cal__week span {
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.cal__grid {
  --cal-cell: 58px;
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 5px;
  flex: 1 1 auto;
  grid-auto-rows: minmax(var(--cal-cell), 1fr);
}
.cal__grid.is-7 {
  --cal-cell: 84px;
}
.cal__grid.is-90 {
  --cal-cell: 34px;
}
.cal__cell {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-height: var(--cal-cell);
  padding: 5px 6px;
  border: 1px solid transparent;
  border-radius: 3px;
  background: var(--kb-surface-3);
  background-color: var(--cal-tint, transparent);
  cursor: pointer;
  transition: border-color 0.14s ease;
}
.cal__cell:hover {
  border-color: var(--kb-hairline-strong);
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
.cal__cell.is-today {
  border-color: var(--landing-accent-ink);
}
.cal__cell.is-sel {
  outline: 1px solid var(--kb-ink);
  outline-offset: -1px;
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
.cal__hint,
.cal__warn {
  color: var(--kb-ink-subtle);
}
.cal__warn {
  color: var(--td-warning-color, #895503);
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
}
.resume__title {
  font-size: 13px;
  color: var(--kb-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.resume__main:hover .resume__title {
  color: var(--landing-accent-ink);
}
.resume__meta {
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
  height: 100%;
  border-radius: 2px;
  background: var(--landing-accent-ink);
  opacity: 0.75;
  transition: width 0.3s ease;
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

/* ---------- 运行状态 ---------- */
.panel--runtime {
  padding: 0;
}
.runtime__summary {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  padding: 13px 16px;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
  color: var(--kb-ink-muted);
  font-size: 12.5px;
}
.runtime__summary:hover {
  background: var(--kb-surface-2);
}
.runtime__led {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
  background: var(--td-brand-color);
}
.runtime__led.is-warn {
  background: var(--td-warning-color, #895503);
}
.runtime__led.is-danger {
  background: var(--td-error-color, #b5200d);
}
.runtime__text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.runtime__chev {
  flex: none;
  color: var(--kb-ink-subtle);
  transition: transform 0.18s ease;
}
.runtime__chev.is-open {
  transform: rotate(180deg);
}
.runtime__grid {
  margin: 0;
  padding: 2px 16px 14px;
  border-top: 1px solid var(--kb-hairline);
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 6px 14px;
  align-items: baseline;
}
.runtime__grid .runtime__label {
  margin: 8px 0 0;
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.runtime__grid .runtime__value {
  margin: 8px 0 0;
  font-size: 12.5px;
  color: var(--kb-ink);
  font-variant-numeric: tabular-nums;
}
.runtime__value.is-warn {
  color: var(--td-warning-color, #895503);
}
.runtime__value.is-danger {
  color: var(--td-error-color, #b5200d);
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
  transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}
.jumpbar__item:hover {
  background: var(--kb-surface-2);
  border-color: var(--kb-hairline-strong);
  color: var(--kb-ink);
}
.jumpbar__item:focus-visible {
  outline: 2px solid var(--landing-accent-ink);
  outline-offset: 1px;
}
.jumpbar__icon {
  color: var(--kb-ink-subtle);
}

/* ---------- 页脚 ---------- */
.board-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  padding-top: 4px;
  font-size: 12px;
  color: var(--kb-ink-subtle);
}
.board-foot__sep {
  color: var(--kb-hairline-strong);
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
  height: 26px;
}
.sk--line {
  width: 70%;
  height: 12px;
}
.sk--row {
  height: 18px;
  margin: 8px 0;
}
.sk--bar {
  height: 8px;
  margin: 9px 0;
}
.sk--cal {
  height: 96px;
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
}
@media (max-width: 820px) {
  .landing__inner {
    padding: 20px 16px 28px;
  }
  .kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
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

@media (prefers-reduced-motion: reduce) {
  .sk,
  .tool__icon.is-spin {
    animation: none;
  }
  .bars__fill,
  .runtime__chev,
  .cal__cell {
    transition: none;
  }
}
</style>
