<template>
  <div class="md-editor" :class="{ 'is-readonly': readonly }" :style="{ minHeight }">
    <header class="md-editor__head">
      <div class="md-editor__seg" role="tablist" :aria-label="$t('markdownEditor.modes')">
        <button
          v-for="item in modes"
          :key="item.key"
          type="button"
          role="tab"
          :aria-selected="mode === item.key"
          :class="{ 'is-on': mode === item.key }"
          @click="setMode(item.key)"
        >
          {{ $t(item.label) }}
        </button>
      </div>
      <div class="md-editor__actions">
        <button type="button" :class="{ 'is-on': outlineOpen }" @click="outlineOpen = !outlineOpen">
          {{ $t('markdownEditor.outline') }}
        </button>
        <button type="button" :class="{ 'is-on': searchOpen }" @click="toggleSearch">
          {{ $t('markdownEditor.search') }}
        </button>
        <slot name="actions" />
      </div>
    </header>

    <div v-if="searchOpen" class="md-editor__search">
      <input ref="searchInput" v-model="searchQuery" type="text" :placeholder="$t('markdownEditor.searchPlaceholder')" @input="refreshMatches" />
      <span class="md-editor__search-count">{{ matchLabel() }}</span>
      <button type="button" :disabled="!matches.length" :aria-label="$t('markdownEditor.prev')" @click="gotoMatch(-1)">↑</button>
      <button type="button" :disabled="!matches.length" :aria-label="$t('markdownEditor.next')" @click="gotoMatch(1)">↓</button>
      <input v-model="replaceText" type="text" :placeholder="$t('markdownEditor.replacePlaceholder')" />
      <button type="button" :disabled="!matches.length" @click="replaceCurrent">{{ $t('markdownEditor.replace') }}</button>
      <button type="button" :disabled="!matches.length" @click="replaceAll">{{ $t('markdownEditor.replaceAll') }}</button>
      <button type="button" class="md-editor__search-close" :aria-label="$t('common.close')" @click="closeSearch">✕</button>
    </div>

    <div class="md-editor__work" :style="{ '--md-ed-outline-width': outlineOpen ? '220px' : '0px' }">
      <div class="md-editor__panes" :class="`is-${mode}`" :style="paneStyle">
        <section v-show="mode !== 'preview'" class="md-editor__source">
          <div ref="gutterRef" class="md-editor__gutter" aria-hidden="true">
            <div class="md-editor__gutter-inner" :style="{ transform: `translateY(-${scrollTop}px)` }">
              <div
                v-for="line in visibleLines"
                :key="`g-${line.index}`"
                class="md-editor__gutter-line"
                :class="{ 'is-cur': line.index + 1 === cursorLine }"
              >
                <button
                  v-if="line.headingLevel"
                  type="button"
                  class="md-editor__fold"
                  :class="{ 'is-open': !line.folded }"
                  :aria-label="line.folded ? $t('markdownEditor.unfold') : $t('markdownEditor.fold')"
                  @click.stop="toggleFold(line.index)"
                >
                  ▸
                </button>
                <span>{{ line.index + 1 }}</span>
              </div>
            </div>
          </div>
          <div class="md-editor__code">
            <div
              class="md-editor__lines"
              :style="{ transform: `translateY(-${scrollTop}px)` }"
              v-html="highlightedHtml"
            />
            <textarea
              ref="textareaRef"
              class="md-editor__input"
              :value="modelValue"
              :readonly="readonly"
              spellcheck="false"
              autocapitalize="off"
              autocomplete="off"
                      :aria-label="$t('markdownEditor.source')"
              @input="onInput"
              @scroll="onScroll"
              @select="syncSelection"
              @keyup="syncCursor"
              @click="syncCursor"
              @mouseup="onSelectionMouseUp"
              @keydown="onKeydown"
              @blur="floating.visible = false"
            />
          </div>
        </section>

        <div
          v-if="mode === 'split'"
          class="md-editor__divider"
          role="separator"
          aria-orientation="vertical"
          :aria-label="$t('markdownEditor.resizeSplit')"
          tabindex="0"
          @pointerdown="startSplitDrag"
        />

        <section v-show="mode !== 'edit'" ref="previewEl" class="md-editor__preview markdown-body" @scroll="onPreviewScroll">
          <div v-if="!modelValue.trim()" class="md-editor__empty">{{ $t('markdownEditor.emptyPreview') }}</div>
          <div v-else v-html="previewHtml" />
        </section>
      </div>

      <aside v-if="outlineOpen" class="md-editor__outline" :aria-label="$t('markdownEditor.outline')">
        <div class="md-editor__outline-head">{{ $t('markdownEditor.outline') }}</div>
        <button
          v-for="heading in headings"
          :key="`o-${heading.index}`"
          type="button"
          class="md-editor__outline-item"
          :class="{ 'is-current': heading.index === currentHeadingIndex }"
          :style="{ paddingLeft: `${10 + (heading.level - 1) * 12}px` }"
          @click="scrollToLine(heading.index)"
        >
          {{ heading.text }}
        </button>
        <p v-if="!headings.length" class="md-editor__outline-empty">{{ $t('markdownEditor.noHeadings') }}</p>
      </aside>
    </div>

    <div
      v-if="floating.visible"
      class="md-editor__floating"
      @mousedown.prevent
      :style="{ left: `${floating.x}px`, top: `${floating.y}px` }"
    >
      <button type="button" :title="$t('manualEditor.toolbar.bold')" @click="applyBold">B</button>
      <button type="button" :title="$t('manualEditor.toolbar.italic')" @click="applyItalic">I</button>
      <button type="button" :title="$t('manualEditor.toolbar.heading2')" @click="applyHeading(2)">H</button>
      <button type="button" :title="$t('manualEditor.toolbar.bulletList')" @click="applyBulletList">≡</button>
      <button type="button" :title="$t('manualEditor.toolbar.blockquote')" @click="applyBlockquote">❝</button>
      <button type="button" :title="$t('manualEditor.toolbar.codeBlock')" @click="insertCodeBlock">&lt;/&gt;</button>
      <button type="button" :title="$t('markdownEditor.wikiLink')" @click="applyWikiLink">[[ ]]</button>
      <button v-if="showAskGaze" type="button" class="is-accent" @click="askGaze">{{ $t('markdownEditor.askGaze') }}</button>
    </div>

    <footer class="md-editor__status">
      <span>{{ $t('markdownEditor.line') }} {{ cursorLine }}</span>
      <span>{{ $t('markdownEditor.words') }} {{ wordCount }}</span>
      <span>{{ $t('markdownEditor.wikiLinks') }} {{ wikiCount }}</span>
      <span class="md-editor__status-space" />
      <span>Markdown · UTF-8</span>
      <span class="md-editor__save" :class="`is-${saveLabelKey}`">{{ $t(`markdownEditor.${saveLabelKey}`) }}</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { renderDocumentPreviewMarkdown } from '@/utils/documentPreviewMarkdown'

type EditorMode = 'edit' | 'split' | 'preview'
type SaveState = 'saved' | 'saving' | 'error'
type Heading = { index: number; level: number; text: string }
type MatchRange = { start: number; end: number }

const props = withDefaults(
  defineProps<{
    modelValue: string
    defaultMode?: EditorMode
    saveState?: SaveState
    readonly?: boolean
    showOutline?: boolean
    showAskGaze?: boolean
    minHeight?: string
  }>(),
  {
    defaultMode: 'edit',
    saveState: 'saved',
    readonly: false,
    showOutline: false,
    showAskGaze: false,
    minHeight: '320px',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'update:mode': [mode: EditorMode]
  'ask-gaze': [payload: { text: string; start: number; end: number }]
}>()

const { t } = useI18n()
const modes: Array<{ key: EditorMode; label: string }> = [
  { key: 'edit', label: 'markdownEditor.edit' },
  { key: 'split', label: 'markdownEditor.split' },
  { key: 'preview', label: 'markdownEditor.preview' },
]

const mode = ref<EditorMode>(props.defaultMode)
watch(
  () => props.defaultMode,
  (value) => {
    mode.value = value
  },
)
const outlineOpen = ref(props.showOutline)
const searchOpen = ref(false)
const searchQuery = ref('')
const replaceText = ref('')
const matches = ref<MatchRange[]>([])
const matchIndex = ref(-1)
const textareaRef = ref<HTMLTextAreaElement | null>(null)
const gutterRef = ref<HTMLElement | null>(null)
const scrollTop = ref(0)
const cursorLine = ref(1)
const selection = reactive({ start: 0, end: 0 })
const dirty = ref(false)
const folded = ref<Set<number>>(new Set())
const floating = reactive({ visible: false, x: 0, y: 0 })
const splitRatio = ref(0.5)
const previewEl = ref<HTMLElement | null>(null)
let internalScroll = false
let splitDragStartX = 0
let splitDragStartRatio = 0.5
let splitDragWidth = 0

watch(
  () => props.saveState,
  (value) => {
    if (value === 'saved') dirty.value = false
  },
)
watch(
  () => props.modelValue,
  () => {
    refreshMatches()
  },
)

const lineStarts = computed(() => {
  const starts = [0]
  const text = props.modelValue
  for (let index = 0; index < text.length; index += 1) {
    if (text[index] === '\n') starts.push(index + 1)
  }
  return starts
})
const lineCount = computed(() => lineStarts.value.length)
const allLines = computed(() => props.modelValue.replace(/\r\n/g, '\n').split('\n'))

const headings = computed<Heading[]>(() => {
  const list: Heading[] = []
  allLines.value.forEach((line, index) => {
    const match = /^(#{1,6})\s+(.*)$/.exec(line)
    if (match) list.push({ index, level: match[1].length, text: match[2].trim() })
  })
  return list
})

const hiddenLines = computed(() => {
  const hidden = new Set<number>()
  const list = headings.value
  list.forEach((heading, position) => {
    if (!folded.value.has(heading.index)) return
    let end = allLines.value.length - 1
    for (let index = position + 1; index < list.length; index += 1) {
      if (list[index].level <= heading.level) {
        end = list[index].index - 1
        break
      }
    }
    for (let line = heading.index + 1; line <= end; line += 1) hidden.add(line)
  })
  return hidden
})

function lineFolded(index: number): boolean {
  return folded.value.has(index)
}

const visibleLines = computed(() =>
  allLines.value
    .map((text, index) => {
      const heading = /^(#{1,6})\s+/.exec(text)
      return {
        index,
        text,
        headingLevel: heading ? heading[1].length : 0,
        folded: lineFolded(index),
        hidden: hiddenLines.value.has(index),
      }
    })
    .filter((line) => !line.hidden),
)

const wordCount = computed(() => (props.modelValue.match(/[一-龥A-Za-z0-9]+/g) || []).length)
const wikiCount = computed(() => (props.modelValue.match(/\[\[[^\]]+\]\]/g) || []).length)
const cursors = computed(() => {
  const start = selection.start
  let line = 0
  for (let index = 0; index < lineStarts.value.length; index += 1) {
    if (lineStarts.value[index] <= start) line = index
    else break
  }
  return line + 1
})
watch(cursors, (value) => {
  cursorLine.value = value
})

const currentHeadingIndex = computed(() => {
  let current = -1
  headings.value.forEach((heading) => {
    if (heading.index <= cursorLine.value - 1) current = heading.index
  })
  return current
})

const saveLabelKey = computed(() => {
  if (props.saveState === 'saving') return 'saving'
  if (props.saveState === 'error') return 'saveFailed'
  if (dirty.value) return 'unsaved'
  return 'saved'
})

const previewHtml = computed(() => renderDocumentPreviewMarkdown(props.modelValue))

const paneStyle = computed(() => ({
  '--md-ed-split': `${Math.round(splitRatio.value * 100)}%`,
}))

function setMode(next: EditorMode) {
  mode.value = next
  emit('update:mode', next)
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

function inlineHtml(text: string): string {
  if (!text) return ''
  const regex = /(\*\*[^*]+\*\*|~~[^~]+~~|\*[^*]+\*|`[^`]+`|\[\[[^\]]+\]\]|\[[^\]]+\]\([^)]+\))/g
  let html = ''
  let last = 0
  for (const match of text.matchAll(regex)) {
    const start = match.index || 0
    if (start > last) html += escapeHtml(text.slice(last, start))
    const token = match[0]
    const inner = token.slice(2, -2)
    if (token.startsWith('**')) html += `<span class="md-tk-strong">**${escapeHtml(inner)}**</span>`
    else if (token.startsWith('~~')) html += `<span class="md-tk-strike">~~${escapeHtml(inner)}~~</span>`
    else if (token.startsWith('*')) html += `<span class="md-tk-em">*${escapeHtml(inner)}*</span>`
    else if (token.startsWith('`')) html += `<span class="md-tk-code">${escapeHtml(token)}</span>`
    else if (token.startsWith('[[')) html += `<span class="md-tk-wiki">${escapeHtml(token)}</span>`
    else {
      const link = /^\[([^\]]+)\]\(([^)]+)\)$/.exec(token)
      if (link) html += `<span class="md-tk-link">${escapeHtml(link[1])}</span><span class="md-tk-muted">(${escapeHtml(link[2])})</span>`
      else html += escapeHtml(token)
    }
    last = start + token.length
  }
  if (last < text.length) html += escapeHtml(text.slice(last))
  if (searchQuery.value) {
    const escapedQuery = escapeHtml(searchQuery.value).replace(/[.*+?^${}()|[\]]/g, '\\$&')
    if (escapedQuery) {
      html = html.replace(new RegExp(`(${escapedQuery})`, 'gi'), '<mark class="md-editor__match">$1</mark>')
    }
  }
  return html
}

const highlightedHtml = computed(() => {
  let inFence = false
  return visibleLines.value
    .map((line) => {
      let html = ''
      const fence = /^\s*(```|~~~)/.exec(line.text)
      if (fence) {
        inFence = !inFence
        html = `<span class="md-tk-fence">${escapeHtml(line.text)}</span>`
      } else if (inFence) {
        html = `<span class="md-tk-fence">${escapeHtml(line.text)}</span>`
      } else if (/^\s*(#{1,6})\s+/.test(line.text)) {
        const match = /^(\s*)(#{1,6}\s+)(.*)$/.exec(line.text)
        if (match) {
          html = `<span class="md-tk-muted">${escapeHtml(match[1] + match[2])}</span><span class="md-tk-heading is-${match[2].trim().length}">${inlineHtml(match[3])}</span>`
        }
      } else if (/^\s*>\s?/.test(line.text)) {
        const match = /^(\s*>\s?)(.*)$/.exec(line.text) || []
        html = `<span class="md-tk-muted">${escapeHtml(match[1] || '')}</span><span class="md-tk-quote">${inlineHtml(match[2] || '')}</span>`
      } else if (/^\s*([-*+]|\d+\.)\s+/.test(line.text)) {
        const match = /^(\s*(?:[-*+]|\d+\.)\s+)(.*)$/.exec(line.text) || []
        html = `<span class="md-tk-list">${escapeHtml(match[1] || '')}</span>${inlineHtml(match[2] || '')}`
      } else if (/^\s*(---|\*\*\*)\s*$/.test(line.text)) {
        html = `<span class="md-tk-muted">${escapeHtml(line.text)}</span>`
      } else {
        html = inlineHtml(line.text)
      }
      return `<div class="md-editor__line${line.index + 1 === cursorLine.value ? ' is-cur' : ''}" data-line="${line.index}">${html || '&#8203;'}</div>`
    })
    .join('')
})

function emitContent(next: string, start?: number, end?: number) {
  emit('update:modelValue', next)
  nextTick(() => {
    const textarea = textareaRef.value
    if (!textarea || start === undefined) return
    textarea.focus()
    textarea.setSelectionRange(start, end ?? start)
    syncSelection()
  })
}

function onInput(event: Event) {
  const target = event.target as HTMLTextAreaElement
  dirty.value = true
  emit('update:modelValue', target.value)
  selection.start = target.selectionStart
  selection.end = target.selectionEnd
  refreshMatches()
}

function syncSelection() {
  const textarea = textareaRef.value
  if (!textarea) return
  selection.start = textarea.selectionStart
  selection.end = textarea.selectionEnd
}

function syncCursor(event?: Event) {
  const target = (event?.target as HTMLTextAreaElement) || textareaRef.value
  if (!target) return
  selection.start = target.selectionStart
  selection.end = target.selectionEnd
}

function onScroll(event: Event) {
  const target = event.target as HTMLTextAreaElement
  scrollTop.value = target.scrollTop
  if (mode.value !== 'split' || internalScroll) return
  const preview = previewEl.value
  if (!preview) return
  const maxSource = Math.max(1, target.scrollHeight - target.clientHeight)
  const ratio = target.scrollTop / maxSource
  internalScroll = true
  preview.scrollTop = ratio * Math.max(1, preview.scrollHeight - preview.clientHeight)
  nextTick(() => {
    internalScroll = false
  })
}

function onPreviewScroll(event: Event) {
  if (mode.value !== 'split' || internalScroll) return
  const target = event.target as HTMLElement
  const textarea = textareaRef.value
  if (!textarea) return
  const ratio = target.scrollTop / Math.max(1, target.scrollHeight - target.clientHeight)
  internalScroll = true
  textarea.scrollTop = ratio * Math.max(1, textarea.scrollHeight - textarea.clientHeight)
  scrollTop.value = textarea.scrollTop
  nextTick(() => {
    internalScroll = false
  })
}

function startSplitDrag(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  splitDragStartX = event.clientX
  splitDragStartRatio = splitRatio.value
  const editor = (event.currentTarget as HTMLElement | null)?.closest('.md-editor') as HTMLElement | null
  splitDragWidth = editor?.clientWidth || window.innerWidth
  window.addEventListener('pointermove', onSplitDrag)
  window.addEventListener('pointerup', stopSplitDrag, { once: true })
}

function onSplitDrag(event: PointerEvent) {
  const width = splitDragWidth || window.innerWidth
  const next = splitDragStartRatio + (event.clientX - splitDragStartX) / width
  splitRatio.value = Math.min(0.8, Math.max(0.2, next))
}

function stopSplitDrag() {
  window.removeEventListener('pointermove', onSplitDrag)
}

function onKeydown(event: KeyboardEvent) {
  const textarea = textareaRef.value
  if (!textarea) return
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f') {
    event.preventDefault()
    toggleSearch()
    return
  }
  if (event.key === 'Tab') {
    event.preventDefault()
    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const next = `${props.modelValue.slice(0, start)}  ${props.modelValue.slice(end)}`
    emitContent(next, start + 2, start + 2)
  }
}

function wrapSelection(before: string, after: string, placeholder: string) {
  const textarea = textareaRef.value
  if (!textarea) return
  const start = textarea.selectionStart
  const end = textarea.selectionEnd
  const selected = props.modelValue.slice(start, end) || placeholder
  const next = props.modelValue.slice(0, start) + before + selected + after + props.modelValue.slice(end)
  emitContent(next, start + before.length, start + before.length + selected.length)
}

function prefixLines(prefix: string, toggle = true) {
  const textarea = textareaRef.value
  if (!textarea) return
  const start = textarea.selectionStart
  const end = textarea.selectionEnd
  const first = props.modelValue.lastIndexOf('\n', start - 1) + 1
  let last = props.modelValue.indexOf('\n', end)
  if (last === -1) last = props.modelValue.length
  const block = props.modelValue.slice(first, last)
  const lines = block.split('\n')
  const allPrefixed = lines.every((line) => line.startsWith(prefix))
  const nextBlock = lines
    .map((line) => (toggle && allPrefixed ? line.slice(prefix.length) : prefix + line))
    .join('\n')
  const next = props.modelValue.slice(0, first) + nextBlock + props.modelValue.slice(last)
  emitContent(next, first, first + nextBlock.length)
}

function applyBold() { wrapSelection('**', '**', t('manualEditor.placeholders.bold')) }
function applyItalic() { wrapSelection('*', '*', t('manualEditor.placeholders.italic')) }
function applyHeading(level: number) { prefixLines(`${'#'.repeat(level)} `) }
function applyBulletList() { prefixLines('- ') }
function applyBlockquote() { prefixLines('> ') }
function applyWikiLink() { wrapSelection('[[', ']]', t('markdownEditor.wikiPlaceholder')) }

function insertCodeBlock() {
  const textarea = textareaRef.value
  if (!textarea) return
  const start = textarea.selectionStart
  const end = textarea.selectionEnd
  const selected = props.modelValue.slice(start, end) || t('manualEditor.placeholders.codeBlock')
  const block = `\n\`\`\`\n${selected}\n\`\`\`\n`
  const next = props.modelValue.slice(0, start) + block + props.modelValue.slice(end)
  emitContent(next, start + 4, start + 4 + selected.length)
}

function onSelectionMouseUp(event: MouseEvent) {
  syncSelection()
  if (props.readonly) return
  if (selection.end <= selection.start) {
    floating.visible = false
    return
  }
  const editor = (event.target as HTMLElement).closest('.md-editor') as HTMLElement | null
  const rect = editor?.getBoundingClientRect()
  if (!rect) return
  floating.x = Math.min(window.innerWidth - 320, Math.max(8, event.clientX - 120))
  floating.y = Math.max(8, Math.min(window.innerHeight - 60, event.clientY - 48))
  floating.visible = true
}

function askGaze() {
  const text = props.modelValue.slice(selection.start, selection.end).trim()
  if (!text) return
  emit('ask-gaze', { text, start: selection.start, end: selection.end })
  floating.visible = false
}

function toggleSearch() {
  searchOpen.value = !searchOpen.value
  if (searchOpen.value) {
    nextTick(() => {
      const input = document.querySelector('.md-editor__search input') as HTMLInputElement | null
      input?.focus()
      input?.select()
    })
  } else {
    searchQuery.value = ''
    matches.value = []
  }
}

function closeSearch() {
  searchOpen.value = false
  searchQuery.value = ''
  matches.value = []
}

function refreshMatches() {
  const query = searchQuery.value
  matches.value = []
  matchIndex.value = -1
  if (!query) return
  const haystack = props.modelValue.toLowerCase()
  const needle = query.toLowerCase()
  let index = haystack.indexOf(needle)
  while (index >= 0) {
    matches.value.push({ start: index, end: index + query.length })
    index = haystack.indexOf(needle, index + Math.max(1, needle.length))
  }
  if (matches.value.length) {
    matchIndex.value = 0
    selectMatch(0)
  }
}

function matchLabel(): string {
  if (!searchQuery.value) return '0 / 0'
  if (!matches.value.length) return '0 / 0'
  return `${matchIndex.value + 1} / ${matches.value.length}`
}

function selectMatch(index: number) {
  const match = matches.value[index]
  const textarea = textareaRef.value
  if (!match || !textarea) return
  textarea.focus()
  textarea.setSelectionRange(match.start, match.end)
  selection.start = match.start
  selection.end = match.end
  const line = props.modelValue.slice(0, match.start).split('\n').length
  textarea.scrollTop = Math.max(0, (line - 3) * 22)
  scrollTop.value = textarea.scrollTop
}

function gotoMatch(step: number) {
  if (!matches.value.length) return
  matchIndex.value = (matchIndex.value + step + matches.value.length) % matches.value.length
  selectMatch(matchIndex.value)
}

function replaceCurrent() {
  const match = matches.value[matchIndex.value]
  if (!match) return
  const next = props.modelValue.slice(0, match.start) + replaceText.value + props.modelValue.slice(match.end)
  emitContent(next, match.start + replaceText.value.length)
  refreshMatches()
}

function replaceAll() {
  if (!searchQuery.value) return
  const escaped = searchQuery.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const next = props.modelValue.replace(new RegExp(escaped, 'gi'), replaceText.value)
  emitContent(next)
  refreshMatches()
}

function toggleFold(index: number) {
  const next = new Set(folded.value)
  if (next.has(index)) next.delete(index)
  else next.add(index)
  folded.value = next
}

function scrollToLine(lineIndex: number) {
  const textarea = textareaRef.value
  if (!textarea) return
  const start = lineStarts.value[lineIndex] || 0
  textarea.focus()
  textarea.setSelectionRange(start, start)
  selection.start = start
  selection.end = start
  textarea.scrollTop = Math.max(0, lineIndex * 22 - 40)
  scrollTop.value = textarea.scrollTop
}

onBeforeUnmount(() => {
  window.removeEventListener('pointermove', onSplitDrag)
})
</script>

<style lang="less" scoped>
.md-editor {
  --md-ed-accent: var(--w-page-accent, #07c05f);
  --md-ed-accent-soft: color-mix(in srgb, var(--md-ed-accent) 12%, transparent);
  --md-ed-ink: var(--w-detail-text-primary, var(--td-text-color-primary, #1f2329));
  --md-ed-body: var(--w-detail-text-secondary, var(--td-text-color-secondary, #4b5563));
  --md-ed-muted: var(--w-detail-text-placeholder, var(--td-text-color-placeholder, #8a8f99));
  --md-ed-paper: var(--w-agent-surface, var(--td-bg-color-container, #ffffff));
  --md-ed-line: var(--w-agent-border, var(--td-component-stroke, #e7e7e7));
  --md-ed-soft-line: color-mix(in srgb, var(--md-ed-line) 34%, var(--md-ed-paper));
  --md-ed-code-bg: color-mix(in srgb, var(--md-ed-accent) 8%, var(--md-ed-paper));
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--md-ed-paper);
  color: var(--md-ed-ink);
  border: 0;
}

.md-editor__head {
  flex: none;
  height: 40px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 10px;
  border-bottom: 1px solid var(--md-ed-line);
}

.md-editor__seg {
  display: inline-flex;
  border: 1px solid var(--md-ed-soft-line);
  border-radius: 3px;
  overflow: hidden;
}

.md-editor__seg button,
.md-editor__actions button,
.md-editor__search button,
.md-editor__floating button {
  border: 0;
  background: transparent;
  color: var(--md-ed-body);
  font-family: inherit;
  font-size: 12.5px;
  cursor: pointer;
}

.md-editor__seg button {
  padding: 5px 10px;
  border-right: 1px solid var(--md-ed-soft-line);
}

.md-editor__seg button:last-child {
  border-right: 0;
}

.md-editor__seg button.is-on {
  background: var(--md-ed-accent-soft);
  color: var(--md-ed-accent);
  font-weight: 600;
}

.md-editor__actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 2px;
}

.md-editor__actions button {
  padding: 5px 8px;
  border-radius: 3px;
}

.md-editor__actions button:hover,
.md-editor__seg button:not(.is-on):hover,
.md-editor__search button:hover,
.md-editor__floating button:hover {
  background: var(--md-ed-accent-soft);
  color: var(--md-ed-accent);
}

.md-editor__actions button.is-on {
  color: var(--md-ed-accent);
  background: var(--md-ed-accent-soft);
}

.md-editor__search {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--md-ed-soft-line);
  background: color-mix(in srgb, var(--md-ed-accent) 4%, var(--md-ed-paper));
}

.md-editor__search input {
  width: 150px;
  height: 26px;
  padding: 0 8px;
  border: 1px solid var(--md-ed-soft-line);
  border-radius: 3px;
  outline: 0;
  background: var(--md-ed-paper);
  color: var(--md-ed-ink);
  font-family: inherit;
  font-size: 12.5px;
}

.md-editor__search input:focus {
  border-color: var(--md-ed-accent);
}

.md-editor__search button {
  padding: 3px 7px;
  border-radius: 3px;
}

.md-editor__search button:disabled {
  opacity: 0.4;
  cursor: default;
}

.md-editor__search-count {
  min-width: 42px;
  color: var(--md-ed-muted);
  font-size: 12px;
  text-align: center;
}

.md-editor__search-close {
  margin-left: auto;
}

.md-editor__work {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--md-ed-outline-width, 220px);
}

.md-editor__panes {
  min-width: 0;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

.md-editor__panes.is-split {
  grid-template-columns: var(--md-ed-split, 50%) 6px minmax(0, 1fr);
}

.md-editor__source {
  min-width: 0;
  min-height: 0;
  display: flex;
  overflow: hidden;
}

.md-editor__gutter {
  flex: none;
  width: 48px;
  overflow: hidden;
  border-right: 1px solid var(--md-ed-soft-line);
  background: color-mix(in srgb, var(--md-ed-ink) 3%, var(--md-ed-paper));
  user-select: none;
}

.md-editor__gutter-inner {
  padding: 10px 0 40vh;
}

.md-editor__gutter-line {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
  height: 22px;
  padding-right: 6px;
  color: var(--md-ed-muted);
  font: 11px/22px ui-monospace, 'Cascadia Code', Consolas, monospace;
}

.md-editor__gutter-line.is-cur {
  color: var(--md-ed-accent);
}

.md-editor__fold {
  width: 14px;
  height: 14px;
  border: 0;
  background: transparent;
  color: var(--md-ed-muted);
  font-size: 9px;
  line-height: 14px;
  cursor: pointer;
  transform: rotate(0deg);
}

.md-editor__fold.is-open {
  transform: rotate(90deg);
  color: var(--md-ed-accent);
}

.md-editor__code {
  position: relative;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

.md-editor__lines {
  position: absolute;
  inset: 0;
  padding: 10px 16px 40vh 12px;
  color: var(--md-ed-ink);
  font: 13.5px/22px ui-monospace, 'Cascadia Code', Consolas, 'JetBrains Mono', Menlo, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  pointer-events: none;
}

.md-editor__line {
  min-height: 22px;
  white-space: pre-wrap;
}

.md-editor__line.is-cur {
  background: var(--md-ed-accent-soft);
  box-shadow: -12px 0 0 var(--md-ed-accent-soft), 16px 0 0 var(--md-ed-accent-soft);
}

.md-editor__input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  padding: 10px 16px 40vh 12px;
  margin: 0;
  border: 0;
  outline: 0;
  resize: none;
  overflow: auto;
  background: transparent;
  color: transparent;
  caret-color: var(--md-ed-accent);
  font: 13.5px/22px ui-monospace, 'Cascadia Code', Consolas, 'JetBrains Mono', Menlo, monospace;
  white-space: pre;
  scrollbar-width: none;
}

.md-editor__input::-webkit-scrollbar {
  display: none;
}

.md-editor__input::selection {
  background: color-mix(in srgb, var(--md-ed-accent) 28%, transparent);
  color: transparent;
}

.md-editor__divider {
  cursor: col-resize;
  background: linear-gradient(to right, transparent 2px, var(--md-ed-soft-line) 2px, var(--md-ed-soft-line) 3px, transparent 3px);
}

.md-editor__divider:hover {
  background: linear-gradient(to right, transparent 1px, var(--md-ed-accent) 1px, var(--md-ed-accent) 4px, transparent 4px);
}

.md-editor__preview {
  min-width: 0;
  min-height: 0;
  overflow: auto;
  padding: 12px 18px 40vh;
  color: var(--md-ed-ink);
  font-size: 14px;
  line-height: 1.75;
}

.md-editor__preview :deep(img) {
  max-width: 100%;
}

.md-editor__empty {
  padding: 18px;
  color: var(--md-ed-muted);
  font-size: 13px;
}

.md-editor__outline {
  min-width: 0;
  overflow: auto;
  padding: 10px 8px 24px;
  border-left: 1px solid var(--md-ed-line);
  background: color-mix(in srgb, var(--md-ed-ink) 2%, var(--md-ed-paper));
}

.md-editor__outline-head {
  padding: 0 6px 8px;
  color: var(--md-ed-muted);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.md-editor__outline-item {
  display: block;
  width: 100%;
  padding: 4px 6px;
  border: 0;
  border-radius: 3px;
  background: transparent;
  color: var(--md-ed-body);
  font-family: inherit;
  font-size: 12.5px;
  text-align: left;
  cursor: pointer;
}

.md-editor__outline-item:hover,
.md-editor__outline-item.is-current {
  background: var(--md-ed-accent-soft);
  color: var(--md-ed-accent);
}

.md-editor__outline-empty {
  padding: 4px 6px;
  color: var(--md-ed-muted);
  font-size: 12px;
}

.md-editor__floating {
  position: fixed;
  z-index: 4200;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 4px;
  border: 1px solid var(--md-ed-accent);
  border-radius: 3px;
  background: var(--md-ed-paper);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.16);
}

.md-editor__floating button {
  min-width: 26px;
  height: 24px;
  padding: 0 6px;
  border-radius: 2px;
  color: var(--md-ed-ink);
  font-size: 12.5px;
}

.md-editor__floating button.is-accent {
  color: var(--md-ed-accent);
}

.md-editor__status {
  flex: none;
  height: 26px;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 10px;
  border-top: 1px solid var(--md-ed-soft-line);
  color: var(--md-ed-muted);
  font-size: 11.5px;
}

.md-editor__status-space {
  flex: 1;
}

.md-editor__save.is-unsaved {
  color: var(--md-ed-accent);
}

.md-editor__save.is-saving {
  color: var(--md-ed-body);
}

.md-editor__save.is-saveFailed {
  color: var(--td-error-color, #d54941);
}

.md-tk-muted {
  color: var(--md-ed-muted);
  opacity: 0.66;
}

.md-tk-heading {
  color: var(--md-ed-ink);
  font-weight: 700;
}

.md-tk-heading.is-1 {
  color: var(--md-ed-accent);
}

.md-tk-strong {
  color: var(--md-ed-ink);
  font-weight: 700;
}

.md-tk-em {
  font-style: italic;
  color: var(--md-ed-body);
}

.md-tk-strike {
  text-decoration: line-through;
  color: var(--md-ed-muted);
}

.md-tk-code {
  background: var(--md-ed-code-bg);
  color: var(--md-ed-accent);
}

.md-tk-wiki {
  color: var(--md-ed-accent);
  background: var(--md-ed-accent-soft);
  border-bottom: 1px dashed var(--md-ed-accent);
}

.md-tk-link {
  color: var(--md-ed-accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.md-tk-quote {
  color: var(--md-ed-body);
}

.md-tk-list {
  color: var(--md-ed-accent);
}

.md-tk-fence {
  color: var(--md-ed-muted);
}

.md-editor__match {
  background: color-mix(in srgb, var(--md-ed-accent) 36%, transparent);
  color: inherit;
  border-radius: 2px;
}

@media (max-width: 900px) {
  .md-editor__work {
    grid-template-columns: minmax(0, 1fr);
  }

  .md-editor__outline {
    display: none;
  }

  .md-editor__panes.is-split {
    grid-template-columns: minmax(0, 1fr);
  }

  .md-editor__divider {
    display: none;
  }

  .md-editor__preview {
    display: none;
  }
}

:global(html[theme-mode='dark']) .md-editor {
  --md-ed-paper: #151b23;
  --md-ed-ink: #ffffff;
  --md-ed-body: #d1d7e0;
  --md-ed-muted: #b7bdc8;
  --md-ed-line: #b7bdc8;
  --md-ed-soft-line: color-mix(in srgb, #b7bdc8 45%, transparent);
  --md-ed-code-bg: rgba(116, 185, 255, 0.16);
}
</style>
