<template>
  <nav
    v-if="visible"
    ref="rootRef"
    class="question-minimap"
    :style="rootStyle"
    :aria-label="t('chat.questionMinimapAriaLabel')"
    @pointerleave="handlePointerLeave"
    @focusout="handleRootFocusOut"
    @wheel.prevent="browse"
  >
    <div
      class="question-minimap__rail"
      role="toolbar"
      aria-orientation="vertical"
      :aria-label="t('chat.questionMinimapAriaLabel')"
      :style="{ height: `${railHeightPx}px` }"
      @pointermove="handleRailPointerMove"
      @pointerleave="handlePointerLeave"
      @keydown="handleRailKeydown"
    >
      <div v-if="expanded && previewIndex !== null" class="question-minimap__controls">
        <div class="question-minimap__controls-top">
          <button
            v-if="open"
            type="button"
            class="question-minimap__search-btn"
            tabindex="-1"
            :aria-label="t('chat.questionMinimapSearch')"
            :title="t('chat.questionMinimapSearch')"
            @mousedown.prevent
            @click="searchFromButton"
          >
            <t-icon name="search" size="14px" />
          </button>
          <span class="question-minimap__count" aria-hidden="true">{{ Math.max(0, previewIndex) }}</span>
        </div>
        <span class="question-minimap__count question-minimap__count--below" aria-hidden="true">
          {{ Math.max(0, results.length - previewIndex - 1) }}
        </span>
      </div>

      <button
        v-for="(tick, slot) in ticks"
        :key="tick.id"
        type="button"
        class="question-minimap__tick"
        :style="tickStyle(slot)"
        :data-question-tick="tick.id"
        :tabindex="tick.id === tabId ? 0 : -1"
        :aria-label="tickLabel(tick)"
        :aria-current="tick.id === activeId ? 'true' : undefined"
        @mousedown.prevent
        @pointermove="handleTickPointerMove(tick, $event)"
        @focus="handleTickFocus(tick, $event)"
        @click="pick(tick)"
      >
        <span
          class="question-minimap__tick-mark"
          :class="{ 'is-lit': tick.id === litId, 'is-expanded': expanded }"
          aria-hidden="true"
        />
      </button>

      <div class="question-minimap__wheel" aria-hidden="true">
        <span
          v-for="mark in wheelMarks"
          :key="mark.key"
          class="question-minimap__wheel-mark"
          :class="{ 'is-expanded': expanded }"
          :style="mark.style"
        />
      </div>
    </div>

    <section
      v-if="panelVisible"
      ref="panelRef"
      class="question-minimap__panel"
      :class="{ 'is-search': !!search }"
      role="dialog"
      :aria-label="t('chat.questionMinimapTitle')"
      :style="{ top: `${panelTopPx}px` }"
      @pointerleave="handlePointerLeave"
      @focusout="handlePanelFocusOut"
    >
      <template v-if="search">
        <div class="question-minimap__search-row">
          <t-icon name="search" size="14px" class="question-minimap__search-icon" />
          <input
            ref="searchInputRef"
            class="question-minimap__search-input"
            type="text"
            autocomplete="off"
            :value="search.query"
            :placeholder="t('chat.questionMinimapSearch')"
            :aria-label="t('chat.questionMinimapSearch')"
            role="combobox"
            aria-autocomplete="list"
            aria-expanded="true"
            :aria-controls="listId"
            :aria-activedescendant="resultId ? `${listId}-option-${resultId}` : undefined"
            @input="handleSearchInput"
            @keydown="handleSearchKeydown"
          />
          <span v-if="search.query.trim()" class="question-minimap__search-count" role="status">
            <span aria-hidden="true">{{ results.length }}</span>
            <span class="question-minimap__sr-only">
              {{ t('chat.questionMinimapMatchCount', { count: results.length, total: items.length }) }}
            </span>
          </span>
          <button
            type="button"
            class="question-minimap__search-nav"
            tabindex="-1"
            :aria-label="t('chat.questionMinimapPrevMatch')"
            :title="t('chat.questionMinimapPrevMatch')"
            :disabled="resultIndex <= 0"
            @mousedown.prevent
            @click="stepResult(-1)"
          >
            <t-icon name="chevron-up" size="14px" />
          </button>
          <button
            type="button"
            class="question-minimap__search-nav"
            tabindex="-1"
            :aria-label="t('chat.questionMinimapNextMatch')"
            :title="t('chat.questionMinimapNextMatch')"
            :disabled="resultIndex >= results.length - 1"
            @mousedown.prevent
            @click="stepResult(1)"
          >
            <t-icon name="chevron-down" size="14px" />
          </button>
          <button
            type="button"
            class="question-minimap__search-nav"
            tabindex="-1"
            :aria-label="t('chat.questionMinimapCloseSearch')"
            :title="t('chat.questionMinimapCloseSearch')"
            @mousedown.prevent
            @click="returnToRail"
          >
            <t-icon name="close" size="14px" />
          </button>
        </div>
        <div :id="listId" class="question-minimap__results" role="listbox" :aria-label="t('chat.questionMinimapAriaLabel')">
          <p v-if="!results.length" class="question-minimap__empty">{{ t('chat.questionMinimapNoMatches') }}</p>
          <button
            v-for="row in searchRows"
            :id="`${listId}-option-${row.id}`"
            :key="row.id"
            type="button"
            role="option"
            tabindex="-1"
            class="question-minimap__result"
            :class="{ 'is-selected': row.id === resultId }"
            :aria-selected="row.id === resultId"
            @mousedown.prevent
            @click="pick(row)"
          >
            <span class="question-minimap__result-text">
              <template v-for="(part, index) in rowParts(row)" :key="index">
                <mark v-if="part.mark">{{ part.text }}</mark><template v-else>{{ part.text }}</template>
              </template>
            </span>
            <span v-if="row.id === resultId && row.reply" class="question-minimap__result-reply">{{ row.reply }}</span>
            <span class="question-minimap__result-pos">{{ positionLabel(row) }}</span>
          </button>
        </div>
      </template>
      <template v-else-if="previewItem">
        <div v-if="aboveNeighbors.length" class="question-minimap__neighbors question-minimap__neighbors--above">
          <button
            v-for="row in aboveNeighbors"
            :key="row.id"
            type="button"
            class="question-minimap__neighbor"
            tabindex="-1"
            @mousedown.prevent
            @click="pick(row)"
          >
            {{ rowLabel(row) }}
          </button>
        </div>
        <button
          ref="cardRef"
          type="button"
          class="question-minimap__card"
          :title="previewLabel"
          @mousedown.prevent
          @click="pick(previewItem)"
        >
          <span class="question-minimap__question">{{ previewLabel }}</span>
          <span v-if="previewItem.reply || previewAge" class="question-minimap__answer-row">
            <span class="question-minimap__answer">{{ previewItem.reply }}</span>
            <span v-if="previewAge" class="question-minimap__age">{{ previewAge }}</span>
          </span>
        </button>
        <div v-if="belowNeighbors.length" class="question-minimap__neighbors question-minimap__neighbors--below">
          <button
            v-for="row in belowNeighbors"
            :key="row.id"
            type="button"
            class="question-minimap__neighbor"
            tabindex="-1"
            @mousedown.prevent
            @click="pick(row)"
          >
            {{ rowLabel(row) }}
          </button>
        </div>
      </template>
    </section>
  </nav>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, toRef, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useChatQuestionMinimap } from '@/composables/useChatQuestionMinimap'
import {
  PROMPT_PREVIEW_MAX_CHARS,
  RAIL_NEIGHBORS,
  RAIL_SEARCH_NEIGHBORS,
  filterPromptOutline,
  highlightSegments,
  promptAgeText,
  promptDisplayText,
  railPointerScale,
  railTickCapacity,
  railWheelDepth,
  railWheelHeight,
  railWheelSteps,
  railWheelY,
  searchRowDisplay,
  selectRailTicks,
  truncatePreview,
  type ChatMessageLike,
  type HighlightPart,
  type PromptOutlineItem,
  type PromptSearchResult,
} from '@/utils/chatQuestionMinimap'

const WHEEL_RESET_MS = 140
const PANEL_MARGIN_PX = 8
/** 刻度轨宽 24px：指针放大时最宽铺满轨道，不再外溢。 */
const RAIL_HIT_WIDTH_PX = 24

type SearchState = {
  openerId: string
  query: string
  selectedId: string
}

const props = withDefaults(defineProps<{
  scrollContainer: HTMLElement | null
  messages: ChatMessageLike[]
  /** gutter：放在页面右侧留白里（聊天页）；inside：放在滚动容器右缘内（智能体窄栏）。 */
  placement?: 'gutter' | 'inside'
}>(), {
  placement: 'gutter',
})

const emit = defineEmits<{
  (event: 'jump', messageId: string): void
}>()

const { t, locale } = useI18n()
const uid = useId()
const listId = `question-minimap-results-${uid}`

const rootRef = ref<HTMLElement | null>(null)
const panelRef = ref<HTMLElement | null>(null)
const cardRef = ref<HTMLElement | null>(null)
const searchInputRef = ref<HTMLInputElement | null>(null)

const {
  visible,
  prompts,
  anchoredIds,
  activeId,
  scrollbarGutterPx,
  viewportHeight,
} = useChatQuestionMinimap({
  scrollContainer: toRef(props, 'scrollContainer'),
  messages: toRef(props, 'messages'),
})

const previewId = ref<string | null>(null)
const focusId = ref<string | null>(null)
const search = ref<SearchState | null>(null)
const railFraction = ref(0)
const pointerY = ref<number | null>(null)
const rootHeight = ref(0)
const panelHeight = ref(0)
const cardCenterOffset = ref(0)

const items = computed(() => prompts.value.filter((item) => anchoredIds.value.has(item.id)))
const maxTicks = computed(() => railTickCapacity(viewportHeight.value))

const query = computed(() => search.value?.query.trim() ?? '')
const matches = computed<PromptSearchResult[] | null>(() => (
  query.value ? filterPromptOutline(items.value, query.value) : null
))
const results = computed<PromptOutlineItem[]>(() => (
  matches.value ? matches.value.map((result) => result.item) : items.value
))

const itemIndexOf = (id: string | null | undefined) => (
  id == null ? -1 : items.value.findIndex((item) => item.id === id)
)

const resultIndex = computed(() => {
  if (!search.value || results.value.length === 0) return -1
  const selected = search.value.selectedId
  const direct = results.value.findIndex((item) => item.id === selected)
  if (direct >= 0) return direct
  if (!matches.value) return 0
  // 过滤收窄时停在离打开搜索的那条最近的结果上。
  const from = itemIndexOf(selected)
  const next = results.value.findIndex((item) => itemIndexOf(item.id) >= from)
  return next === -1 ? results.value.length - 1 : next
})
const resultId = computed(() => results.value[resultIndex.value]?.id ?? null)

const previewIndex = computed<number | null>(() => {
  if (search.value) return resultIndex.value
  if (previewId.value == null) return null
  const index = itemIndexOf(previewId.value)
  return index >= 0 ? index : null
})

const open = computed(() => previewId.value !== null && !search.value)
const expanded = computed(() => search.value !== null || previewId.value !== null)

const keepIds = computed(() => (
  search.value
    ? [resultId.value, search.value.openerId]
    : [activeId.value, previewId.value]
))
const ticks = computed(() => selectRailTicks(results.value, keepIds.value, maxTicks.value))
const railHeightPx = computed(() => railWheelHeight(ticks.value.length))

const previewItem = computed<PromptOutlineItem | null>(() => (
  previewId.value == null
    ? null
    : items.value.find((item) => item.id === previewId.value) ?? null
))
const panelVisible = computed(() => (
  search.value !== null || previewItem.value !== null
))

const previewSlot = computed(() => (
  previewId.value == null
    ? -1
    : ticks.value.findIndex((tick) => tick.id === previewId.value)
))

const litId = computed(() => (
  search.value
    ? (resultId.value ?? search.value.openerId)
    : (previewId.value ?? activeId.value)
))

const tabId = computed<string | null>(() => {
  if (search.value) return resultId.value ?? search.value.openerId
  const has = (id: string | null) => id != null && ticks.value.some((tick) => tick.id === id)
  if (has(focusId.value)) return focusId.value
  if (has(activeId.value)) return activeId.value
  if (has(previewId.value)) return previewId.value
  return ticks.value[0]?.id ?? null
})

const rootStyle = computed(() => (
  props.placement === 'inside'
    ? { right: `${scrollbarGutterPx.value + 4}px` }
    : undefined
))

const tickStyle = (slot: number) => {
  const count = ticks.value.length
  const top = railWheelY(slot, count)
  const bottom = railWheelY(slot + 1, count)
  return { top: `${top}px`, height: `${Math.max(1, bottom - top)}px` }
}

const wheelMarks = computed(() => {
  const list = ticks.value
  const count = list.length
  if (count === 0) return []
  const isExpanded = expanded.value
  const widthPx = isExpanded ? 12 : 8
  const maxScale = RAIL_HIT_WIDTH_PX / widthPx
  return list.map((tick, slot) => {
    const depth = railWheelDepth(slot, count)
    const pitch = railWheelY(slot + 1, count) - railWheelY(slot, count)
    const center = Math.round(railWheelY(slot, count) + pitch / 2)
    const fraction = isExpanded ? railFraction.value : 0
    const bump = railPointerScale(center, pointerY.value)
    const scale = Math.min((isExpanded ? depth : 1) * bump, maxScale)
    return {
      key: tick.id,
      style: {
        transform: `translateY(${center - 1 - fraction * pitch}px) scaleX(${scale})`,
        opacity: String(
          isExpanded ? depth * depth * 0.65 : (tick.id === litId.value ? 0 : 0.18),
        ),
      },
    }
  })
})

const rowLabel = (item: PromptOutlineItem) => truncatePreview(
  promptDisplayText(item, t('chat.questionMinimapAttachmentPlaceholder')),
  PROMPT_PREVIEW_MAX_CHARS,
)

const tickLabel = (tick: PromptOutlineItem) => t('chat.questionMinimapTickLabel', {
  index: itemIndexOf(tick.id) + 1,
  count: items.value.length,
  text: rowLabel(tick),
})

const previewLabel = computed(() => (previewItem.value ? rowLabel(previewItem.value) : ''))
const previewAge = computed(() => (
  previewItem.value ? promptAgeText(previewItem.value.createdAt, Date.now(), locale.value) : ''
))

const aboveNeighbors = computed(() => {
  if (search.value || previewIndex.value == null) return []
  const index = previewIndex.value
  return items.value.slice(Math.max(0, index - RAIL_NEIGHBORS), index)
})
const belowNeighbors = computed(() => {
  if (search.value || previewIndex.value == null) return []
  const index = previewIndex.value
  return items.value.slice(index + 1, index + 1 + RAIL_NEIGHBORS)
})

const searchRows = computed<PromptOutlineItem[]>(() => {
  if (!search.value) return []
  const total = results.value.length
  const index = resultIndex.value
  if (total === 0 || index < 0) return []
  const available = Math.max(0, total - 1)
  const before = Math.max(0, index)
  const after = available - before
  const count = Math.min(available, RAIL_SEARCH_NEIGHBORS)
  const above = Math.min(before, Math.max(RAIL_SEARCH_NEIGHBORS / 2, count - after))
  const below = count - above
  const start = Math.max(0, index - above)
  return results.value.slice(start, Math.min(total, index + below + 1))
})

const rowParts = (row: PromptOutlineItem): HighlightPart[] => {
  const label = rowLabel(row)
  const hit = matches.value?.find((result) => result.item.id === row.id)
  if (!hit) return [{ text: label, mark: false }]
  const display = searchRowDisplay(label, hit.matches, row.id === resultId.value ? 42 : 24)
  return highlightSegments(display.text, display.marks)
}

const positionLabel = (row: PromptOutlineItem) => `${itemIndexOf(row.id) + 1}/${items.value.length}`

const panelTopPx = computed(() => {
  const height = rootHeight.value
  const panelH = panelHeight.value
  if (height <= 0) return 0
  const limit = Math.max(PANEL_MARGIN_PX, height - panelH - PANEL_MARGIN_PX)
  const centered = Math.round((height - panelH) / 2)
  if (search.value || panelH <= 0) {
    return Math.max(PANEL_MARGIN_PX, Math.min(centered, limit))
  }
  const count = ticks.value.length
  const slot = previewSlot.value
  if (count === 0 || slot < 0) return Math.max(PANEL_MARGIN_PX, Math.min(centered, limit))
  const tickCenter = height / 2 - railWheelHeight(count) / 2
    + (railWheelY(slot, count) + railWheelY(slot + 1, count)) / 2
  const top = Math.round(tickCenter - cardCenterOffset.value)
  return Math.max(PANEL_MARGIN_PX, Math.min(top, limit))
})

let wheelPosition = 0
let wheelDirection = 0
let wheelTimer: number | null = null

const resetWheel = () => {
  if (wheelTimer !== null) {
    window.clearTimeout(wheelTimer)
    wheelTimer = null
  }
  wheelDirection = 0
  railFraction.value = 0
}

const closePreview = () => {
  if (!open.value) return
  resetWheel()
  previewId.value = null
}

const focusTick = (id: string) => {
  nextTick(() => {
    const el = rootRef.value?.querySelector<HTMLElement>(`[data-question-tick="${CSS.escape(id)}"]`)
    el?.focus({ preventScroll: true })
  })
}

const endSearch = () => {
  resetWheel()
  search.value = null
  previewId.value = null
}

const returnToRail = () => {
  const target = search.value?.openerId ?? tabId.value
  endSearch()
  if (!target) return
  focusTick(target)
  void nextTick(() => { previewId.value = null })
}

const move = (next: number) => {
  const list = search.value ? results.value : items.value
  const item = list[next]
  if (!item) return
  if (search.value) {
    search.value = { ...search.value, selectedId: item.id }
  } else {
    previewId.value = item.id
  }
}

const stepResult = (direction: 1 | -1) => {
  if (!search.value || !results.value.length) return
  const next = Math.max(0, Math.min(results.value.length - 1, resultIndex.value + direction))
  move(next)
}

const stepPreview = (direction: 1 | -1) => {
  if (previewIndex.value == null) return
  const next = Math.max(0, Math.min(items.value.length - 1, previewIndex.value + direction))
  move(next)
}

const pick = (item: PromptOutlineItem) => {
  if (search.value) returnToRail()
  else closePreview()
  if (anchoredIds.value.has(item.id)) emit('jump', item.id)
}

const startSearch = (openerId: string) => {
  resetWheel()
  search.value = { openerId, query: '', selectedId: openerId }
  nextTick(() => searchInputRef.value?.focus({ preventScroll: true }))
}

const searchFromButton = () => {
  const opener = activeId.value
    ?? items.value[items.value.length - 1]?.id
    ?? previewId.value
  if (opener) startSearch(opener)
}

const handleSearchInput = (event: Event) => {
  if (!search.value) return
  const value = (event.target as HTMLInputElement).value
  search.value = { ...search.value, query: value, selectedId: search.value.openerId }
}

const handleSearchKeydown = (event: KeyboardEvent) => {
  if (event.isComposing || !search.value) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    if (search.value.query) {
      search.value = { ...search.value, query: '', selectedId: search.value.openerId }
    } else {
      returnToRail()
    }
    return
  }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    stepResult(event.key === 'ArrowDown' ? 1 : -1)
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    event.stopPropagation()
    const row = results.value[resultIndex.value]
    if (row) pick(row)
  }
}

const handlePanelFocusOut = (event: FocusEvent) => {
  if (!search.value) return
  const next = event.relatedTarget as Node | null
  if (next && panelRef.value?.contains(next)) return
  if (next === null && !document.hasFocus()) return
  endSearch()
}

const handleRailPointerMove = (event: PointerEvent) => {
  if (event.pointerType === 'touch') return
  const rail = event.currentTarget as HTMLElement | null
  if (!rail) return
  pointerY.value = event.clientY - rail.getBoundingClientRect().top
}

const handleTickPointerMove = (tick: PromptOutlineItem, event: PointerEvent) => {
  if (search.value || event.pointerType === 'touch') return
  if (tick.id === previewId.value) return
  if (event.buttons !== 0) return
  if (previewId.value !== null) resetWheel()
  previewId.value = tick.id
}

const handleTickFocus = (tick: PromptOutlineItem, event: FocusEvent) => {
  focusId.value = tick.id
  const el = event.currentTarget as HTMLElement | null
  if (!el?.matches(':focus-visible')) return
  if (search.value || tick.id === previewId.value) return
  previewId.value = tick.id
}

const handleRootFocusOut = (event: FocusEvent) => {
  const next = event.relatedTarget as Node | null
  if (next && rootRef.value?.contains(next)) return
  focusId.value = null
  if (!search.value) closePreview()
}

const handlePointerLeave = (event: PointerEvent) => {
  const next = event.relatedTarget as Node | null
  if (next && rootRef.value?.contains(next)) return
  pointerY.value = null
  if (!search.value) closePreview()
}

const railKeyStep = (key: string, index: number, count: number): number | null => {
  if (key === 'ArrowDown') return index + 1
  if (key === 'ArrowUp') return index - 1
  if (key === 'Home') return 0
  return key === 'End' ? count - 1 : null
}

const handleRailKeydown = (event: KeyboardEvent) => {
  if (event.defaultPrevented || !tabId.value) return
  if (event.key === 'Escape') {
      if (open.value) {
      event.preventDefault()
      event.stopPropagation()
      closePreview()
    }
    return
  }
  if (event.altKey && event.key === 'ArrowDown' && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
    event.preventDefault()
    startSearch(tabId.value)
    return
  }
  if (open.value && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
    event.preventDefault()
    event.stopPropagation()
    stepPreview(event.key === 'ArrowDown' ? 1 : -1)
    return
  }
  const current = ticks.value.findIndex((tick) => tick.id === tabId.value)
  const next = railKeyStep(event.key, current < 0 ? 0 : current, ticks.value.length)
  if (next === null) return
  const item = ticks.value[Math.max(0, Math.min(ticks.value.length - 1, next))]
  if (!item) return
  event.preventDefault()
  focusId.value = item.id
  previewId.value = item.id
  focusTick(item.id)
}

const browse = (event: WheelEvent) => {
  if (event.ctrlKey || !event.deltaY) return
  const listCount = search.value ? results.value.length : (open.value ? items.value.length : 0)
  const current = search.value ? resultIndex.value : (previewIndex.value ?? -1)
  if (!listCount || current < 0) return
  if (wheelTimer !== null) window.clearTimeout(wheelTimer)

  const steps = railWheelSteps(event, ticks.value.length)
  const direction = Math.sign(steps)
  const start = wheelDirection !== direction
  const distance = start && Math.abs(steps) < 1 ? direction : steps
  const previous = start ? current : wheelPosition
  wheelDirection = direction
  wheelPosition = Math.max(0, Math.min(listCount - 1, previous + distance))
  const next = Math.round(wheelPosition)
  if (expanded.value) railFraction.value = wheelPosition - next
  wheelTimer = window.setTimeout(resetWheel, WHEEL_RESET_MS)
  if (next !== Math.round(previous)) move(next)
}

let rootObserver: ResizeObserver | null = null
let panelObserver: ResizeObserver | null = null

const measurePanel = () => {
  const panel = panelRef.value
  if (!panel) {
    panelHeight.value = 0
    cardCenterOffset.value = 0
    return
  }
  panelHeight.value = panel.offsetHeight
  const card = cardRef.value
  cardCenterOffset.value = card
    ? card.offsetTop + card.offsetHeight / 2
    : panel.offsetHeight / 2
}

watch(rootRef, (el) => {
  rootObserver?.disconnect()
  rootObserver = null
  if (!el) return
  rootHeight.value = el.clientHeight
  if (typeof ResizeObserver === 'undefined') return
  rootObserver = new ResizeObserver(() => { rootHeight.value = el.clientHeight })
  rootObserver.observe(el)
}, { flush: 'post' })

watch(panelRef, (el) => {
  panelObserver?.disconnect()
  panelObserver = null
  measurePanel()
  if (!el || typeof ResizeObserver === 'undefined') return
  panelObserver = new ResizeObserver(measurePanel)
  panelObserver.observe(el)
}, { flush: 'post' })

watch([previewId, search], () => { void nextTick(measurePanel) }, { flush: 'post' })

watch(visible, (value) => {
  if (value) return
  resetWheel()
  previewId.value = null
  focusId.value = null
  search.value = null
})

watch(items, (list) => {
  if (previewId.value && !list.some((item) => item.id === previewId.value)) previewId.value = null
  if (focusId.value && !list.some((item) => item.id === focusId.value)) focusId.value = null
  if (search.value && !list.some((item) => item.id === search.value?.openerId)) endSearch()
  measurePanel()
})

onBeforeUnmount(() => {
  resetWheel()
  rootObserver?.disconnect()
  rootObserver = null
  panelObserver?.disconnect()
  panelObserver = null
})
</script>

<style scoped lang="less">
.question-minimap {
  position: absolute;
  top: 0;
  bottom: 0;
  right: -30px;
  z-index: 11;
  width: 24px;
  pointer-events: none;
  font-size: 13px;
  line-height: 1.45;
}

.question-minimap__rail {
  position: absolute;
  top: 50%;
  left: 0;
  width: 24px;
  transform: translateY(-50%);
  pointer-events: auto;
}

.question-minimap__tick {
  position: absolute;
  left: 0;
  top: 0;
  width: 100%;
  padding: 0;
  border: 0;
  border-radius: 0;
  background: transparent;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.question-minimap__tick:focus-visible {
  outline: 2px solid var(--td-brand-color);
  outline-offset: -2px;
  border-radius: 999px;
}

.question-minimap__tick-mark {
  display: block;
  width: 8px;
  height: 2px;
  border-radius: 999px;
  background: var(--w-page-accent, var(--td-brand-color));
  opacity: 0;
  transition: width 0.15s ease-out, opacity 0.15s ease-out;
}

.question-minimap__tick-mark.is-lit {
  width: 10px;
  opacity: 0.3;
}

.question-minimap__tick-mark.is-lit.is-expanded {
  width: 20px;
  opacity: 1;
}

.question-minimap__wheel {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

.question-minimap__wheel-mark {
  position: absolute;
  top: 0;
  left: 50%;
  width: 8px;
  height: 2px;
  margin-left: -4px;
  border-radius: 999px;
  background: var(--w-page-accent, var(--td-brand-color));
  transform-origin: center;
  transition: transform 0.12s ease-out, opacity 0.2s ease-out;
}

.question-minimap__wheel-mark.is-expanded {
  width: 12px;
  margin-left: -6px;
}

.question-minimap__controls {
  position: absolute;
  inset: 0;
  pointer-events: none;
  color: var(--w-page-accent-text, var(--td-text-color-secondary));
  font-size: 12px;
  line-height: 1.4;
}

/* 搜索按钮和数字在轨道上方：接收指针，鼠标从刻度移上来时不会因离开轨道而关掉预览。 */
.question-minimap__controls-top {
  position: absolute;
  bottom: 100%;
  left: 0;
  right: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding-bottom: 4px;
  pointer-events: auto;
}

.question-minimap__count {
  display: block;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.question-minimap__count--below {
  position: absolute;
  top: 100%;
  left: 0;
  right: 0;
  padding-top: 4px;
  pointer-events: auto;
}

.question-minimap__search-btn {
  pointer-events: auto;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-page-accent-text, var(--td-text-color-secondary));
  cursor: pointer;
}

.question-minimap__panel {
  position: absolute;
  right: 100%;
  z-index: 1;
  width: 320px;
  max-height: calc(100% - 16px);
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  pointer-events: auto;
  border: 1px solid var(--td-component-stroke);
  border-radius: 6px;
  background: var(--td-bg-color-container);
  color: var(--td-text-color-primary);
  font-size: 13px;
  line-height: 1.45;
  transition: top 0.12s ease-out;
}

.question-minimap__neighbors {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 4px 0;
}

.question-minimap__neighbors--above {
  mask-image: linear-gradient(to bottom, transparent 0%, #000 70%);
}

.question-minimap__neighbors--below {
  mask-image: linear-gradient(to top, transparent 0%, #000 70%);
}

.question-minimap__neighbor {
  flex: none;
  width: 100%;
  height: 24px;
  padding: 0 12px;
  border: 0;
  background: transparent;
  color: var(--td-text-color-secondary);
  font-size: 12px;
  text-align: left;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  cursor: pointer;
}

.question-minimap__card {
  flex: none;
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 100%;
  padding: 10px 12px;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.question-minimap__question {
  display: -webkit-box;
  overflow: hidden;
  font-size: 14px;
  font-weight: 500;
  line-height: 1.4;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.question-minimap__answer-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  color: var(--td-text-color-secondary);
  font-size: 12px;
}

.question-minimap__answer {
  display: -webkit-box;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.question-minimap__age {
  flex: none;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.question-minimap__search-row {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 40px;
  padding: 0 8px 0 12px;
  border-bottom: 1px solid var(--td-component-stroke);
}

.question-minimap__search-icon {
  flex: none;
  color: var(--td-text-color-secondary);
}

.question-minimap__search-input {
  flex: 1;
  min-width: 0;
  height: 28px;
  padding: 0;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--td-text-color-primary);
  font-size: 13px;
  line-height: 1.4;
}

.question-minimap__search-input::placeholder {
  color: var(--td-text-color-placeholder);
}

.question-minimap__search-count {
  flex: none;
  padding-right: 2px;
  color: var(--td-text-color-secondary);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.question-minimap__search-nav {
  flex: none;
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
}

.question-minimap__search-nav:disabled {
  opacity: 0.4;
  cursor: default;
}

.question-minimap__results {
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 4px 0;
}

.question-minimap__empty {
  margin: 0;
  padding: 20px 12px;
  color: var(--td-text-color-secondary);
  font-size: 12px;
  text-align: center;
}

.question-minimap__result {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 0 8px;
  width: 100%;
  padding: 5px 12px;
  border: 0;
  background: transparent;
  color: inherit;
  font-size: 12px;
  text-align: left;
  cursor: pointer;
}

.question-minimap__result.is-selected {
  background: var(--td-bg-color-container-hover);
}

.question-minimap__result-text {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.question-minimap__result-text mark {
  padding: 0;
  background: transparent;
  color: var(--td-brand-color);
  font-weight: 600;
}

.question-minimap__result-reply {
  grid-column: 1 / -1;
  display: -webkit-box;
  overflow: hidden;
  color: var(--td-text-color-secondary);
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.question-minimap__result-pos {
  grid-row: 1;
  grid-column: 2;
  color: var(--td-text-color-secondary);
  font-variant-numeric: tabular-nums;
}

.question-minimap__sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

@media (hover: hover) and (pointer: fine) {
  .question-minimap__search-btn:hover,
  .question-minimap__search-nav:enabled:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  .question-minimap__neighbor:hover,
  .question-minimap__result:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }

  .question-minimap__card:hover {
    background: var(--td-bg-color-container-hover);
  }
}

@media (prefers-reduced-motion: reduce) {
  .question-minimap__tick-mark,
  .question-minimap__wheel-mark,
  .question-minimap__panel {
    transition: none;
  }
}
</style>
