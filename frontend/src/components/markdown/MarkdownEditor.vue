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
        <button v-if="allowImages && knowledgeBaseId && !readonly" type="button" :disabled="uploading" @click="pickImage">
          {{ $t('markdownEditor.insertImage') }}
        </button>
        <slot name="actions" />
      </div>
    </header>

    <div v-if="searchOpen" class="md-editor__search">
      <input ref="searchInput" v-model="searchQuery" type="text" :placeholder="$t('markdownEditor.searchPlaceholder')" @input="refreshMatches" />
      <span class="md-editor__search-count">{{ matchLabel }}</span>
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
          <div ref="cmHost" class="md-editor__cm" />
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

        <section v-show="mode !== 'edit'" ref="previewEl" class="md-editor__preview markdown-body" @scroll="onPreviewScroll" @click="onPreviewClick">
          <div v-if="!modelValue.trim()" class="md-editor__empty">{{ $t('markdownEditor.emptyPreview') }}</div>
          <div v-else class="md-editor__preview-body" v-html="previewHtml" />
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
      <button type="button" :title="$t('manualEditor.toolbar.heading2')" @click="applyHeading">H</button>
      <button type="button" :title="$t('manualEditor.toolbar.bulletList')" @click="applyBulletList">≡</button>
      <button type="button" :title="$t('manualEditor.toolbar.blockquote')" @click="applyBlockquote">❝</button>
      <button type="button" :title="$t('manualEditor.toolbar.codeBlock')" @click="insertCodeBlock">&lt;/&gt;</button>
      <button type="button" :title="$t('markdownEditor.wikiLink')" @click="applyWikiLink">[[ ]]</button>
      <button
        v-if="allowImages && knowledgeBaseId && !readonly"
        type="button"
        :title="$t('markdownEditor.insertImage')"
        :disabled="uploading"
        @click="pickImage"
      >▧</button>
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
    <input
      ref="assetInput"
      type="file"
      accept="image/png,image/jpeg,image/gif,image/webp"
      multiple
      hidden
      @change="onAssetInputChange"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { renderDocumentPreviewMarkdown } from '@/utils/documentPreviewMarkdown'
import { hydrateProtectedFileImages } from '@/utils/security'
import { uploadKnowledgeAsset } from '@/api/knowledge-base'
import { MessagePlugin } from 'tdesign-vue-next'
import { renderMermaidInContainer } from '@/utils/mermaidShared'
import {
  scanHeadings,
  toggleCodeBlock,
  toggleInline,
  toggleLinePrefix,
} from './editor/markdownEditorCommands'
import { useCodeMirror, type EditorSelectionInfo } from './editor/useCodeMirror'

type EditorMode = 'edit' | 'split' | 'preview'
type SaveState = 'saved' | 'saving' | 'error'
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
    knowledgeBaseId?: string
    allowImages?: boolean
  }>(),
  {
    defaultMode: 'edit',
    saveState: 'saved',
    readonly: false,
    showOutline: false,
    showAskGaze: false,
    minHeight: '320px',
    allowImages: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'update:mode': [mode: EditorMode]
  'ask-gaze': [payload: { text: string; start: number; end: number }]
  'preview-click': [event: MouseEvent]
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
const matchIndex = ref(-1)
const searchInput = ref<HTMLInputElement | null>(null)
const cmHost = ref<HTMLElement | null>(null)
const previewEl = ref<HTMLElement | null>(null)
const dirty = ref(false)
const floating = reactive({ visible: false, x: 0, y: 0 })
const splitRatio = ref(0.5)
let suppressFloating = false
let internalScroll = false
let splitDragStartX = 0
let splitDragStartRatio = 0.5
let splitDragWidth = 0
let sourceScroller: HTMLElement | null = null
let editorDom: HTMLElement | null = null
const MAX_IMAGE_UPLOAD = 20

const editor = useCodeMirror({
  host: cmHost,
  getValue: () => props.modelValue,
  isReadonly: () => props.readonly,
  onDocChange: (text) => {
    dirty.value = true
    emit('update:modelValue', text)
  },
  onSelectionChange: handleSelectionChange,
  onCommand: (kind) => {
    if (props.readonly) return
    if (kind === 'bold') applyBold()
    else applyItalic()
  },
  onSearchToggle: () => toggleSearch(),
})
const docText = editor.docText
const cursorLine = editor.cursorLine

watch(
  () => props.saveState,
  (value) => {
    if (value === 'saved') dirty.value = false
  },
)
watch(
  () => props.modelValue,
  (value) => {
    editor.setExternalValue(value)
  },
)
watch(
  () => props.readonly,
  (value) => {
    editor.setReadonly(value)
  },
)
watch(mode, () => {
  floating.visible = false
  nextTick(() => editor.requestMeasure())
  nextTick(() => recomputeHeadingIndex())
  void renderPreviewMermaid()
})

const headings = computed(() => scanHeadings(docText.value))
const wordCount = computed(() => (docText.value.match(/[一-龥A-Za-z0-9]+/g) || []).length)
const wikiCount = computed(() => (docText.value.match(/\[\[[^\]]+\]\]/g) || []).length)

// The outline highlight follows the scroll position in every mode (edit and
// split via the CodeMirror scroller, preview via the rendered pane); it no
// longer follows the cursor.
const activeHeadingIndex = ref(-1)
const currentHeadingIndex = computed(() => activeHeadingIndex.value)

function computePreviewHeadingIndex() {
  const preview = previewEl.value
  if (!preview) return
  const elements = preview.querySelectorAll<HTMLElement>('h1, h2, h3, h4, h5, h6')
  if (!elements.length) {
    activeHeadingIndex.value = -1
    return
  }
  const previewTop = preview.getBoundingClientRect().top
  let active = -1
  elements.forEach((element, ordinal) => {
    const offset = element.getBoundingClientRect().top - previewTop
    if (offset <= 28 && headings.value[ordinal]) active = headings.value[ordinal].index
  })
  activeHeadingIndex.value = active
}

function computeSourceHeadingIndex() {
  let active = -1
  headings.value.forEach((heading) => {
    const top = editor.lineViewportTop(heading.index)
    if (top !== null && top <= 28) active = heading.index
  })
  activeHeadingIndex.value = active
}

function recomputeHeadingIndex() {
  if (mode.value === 'preview') computePreviewHeadingIndex()
  else computeSourceHeadingIndex()
}

const saveLabelKey = computed(() => {
  if (props.saveState === 'saving') return 'saving'
  if (props.saveState === 'error') return 'saveFailed'
  if (dirty.value) return 'unsaved'
  return 'saved'
})

const previewHtml = computed(() => renderDocumentPreviewMarkdown(props.modelValue))
watch(previewHtml, () => {
  nextTick(() => {
    recomputeHeadingIndex()
    if (props.knowledgeBaseId) {
      void hydrateProtectedFileImages(
        previewEl.value,
        props.knowledgeBaseId ? { mode: 'knowledgeBase', kbId: props.knowledgeBaseId } : undefined,
      )
    }
  })
}, { immediate: true })

let mermaidSeq = 0
async function renderPreviewMermaid() {
  if (mode.value === 'edit') return
  const seq = ++mermaidSeq
  await nextTick()
  if (seq !== mermaidSeq) return
  await renderMermaidInContainer(previewEl.value)
}
watch(previewHtml, () => {
  void renderPreviewMermaid()
})

const paneStyle = computed(() => ({
  '--md-ed-split': `${Math.round(splitRatio.value * 100)}%`,
}))

const matches = computed<MatchRange[]>(() => {
  const query = searchQuery.value
  if (!query) return []
  const needle = query.toLowerCase()
  const haystack = docText.value.toLowerCase()
  const list: MatchRange[] = []
  let index = haystack.indexOf(needle)
  while (index >= 0 && list.length < 1000) {
    list.push({ start: index, end: index + query.length })
    index = haystack.indexOf(needle, index + Math.max(1, needle.length))
  }
  return list
})

const matchLabel = computed(() => {
  if (!searchQuery.value || !matches.value.length) return '0 / 0'
  return `${matchIndex.value + 1} / ${matches.value.length}`
})

function setMode(next: EditorMode) {
  mode.value = next
  emit('update:mode', next)
}

function handleSelectionChange(info: EditorSelectionInfo) {
  if (suppressFloating || props.readonly || info.to <= info.from || !info.coords) {
    floating.visible = false
    return
  }
  floating.visible = true
  floating.x = Math.min(window.innerWidth - 330, Math.max(8, info.coords.left))
  floating.y = Math.max(8, Math.min(window.innerHeight - 56, info.coords.top - 48))
}

function currentSelection(): { from: number; to: number; text: string } {
  const from = editor.selection.from
  const to = editor.selection.to
  return { from, to, text: docText.value.slice(from, to) }
}

function runInline(before: string, after: string, placeholder: string) {
  if (props.readonly) return
  const { from, to } = currentSelection()
  editor.applyEdit(toggleInline(docText.value, from, to, before, after, placeholder))
  floating.visible = false
}

function applyBold() {
  runInline('**', '**', t('manualEditor.placeholders.bold'))
}

function applyItalic() {
  runInline('*', '*', t('manualEditor.placeholders.italic'))
}

function applyHeading() {
  if (props.readonly) return
  const { from, to } = currentSelection()
  editor.applyEdit(toggleLinePrefix(docText.value, from, to, 'h2'))
  floating.visible = false
}

function applyBulletList() {
  if (props.readonly) return
  const { from, to } = currentSelection()
  editor.applyEdit(toggleLinePrefix(docText.value, from, to, 'bullet'))
  floating.visible = false
}

function applyBlockquote() {
  if (props.readonly) return
  const { from, to } = currentSelection()
  editor.applyEdit(toggleLinePrefix(docText.value, from, to, 'quote'))
  floating.visible = false
}

function insertCodeBlock() {
  if (props.readonly) return
  const { from, to } = currentSelection()
  editor.applyEdit(toggleCodeBlock(docText.value, from, to, t('manualEditor.placeholders.codeBlock')))
  floating.visible = false
}

const assetInput = ref<HTMLInputElement | null>(null)
const uploading = ref(false)

function pickImage() {
  if (props.readonly || uploading.value || !props.allowImages || !props.knowledgeBaseId) return
  assetInput.value?.click()
}

function onAssetInputChange(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  void uploadImageFiles(files, editor.selection.from)
}

function imageFiles(files: File[]): File[] {
  const allowed = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp'])
  return files.filter((file) => allowed.has(file.type))
}

async function uploadImageFiles(files: File[], position?: number) {
  if (!props.allowImages || !props.knowledgeBaseId || props.readonly) return
  let images = imageFiles(files)
  if (!images.length) return
  if (images.length > MAX_IMAGE_UPLOAD) {
    MessagePlugin.warning(t('markdownEditor.imageTooMany', { limit: MAX_IMAGE_UPLOAD }))
    images = images.slice(0, MAX_IMAGE_UPLOAD)
  }
  uploading.value = true
  let pos = Math.max(0, Math.min(position ?? editor.selection.from, docText.value.length))
  try {
    for (const file of images) {
      try {
        const result = await uploadKnowledgeAsset(props.knowledgeBaseId, file)
        const rawAlt = file.name.replace(/\.[^.]+$/, '') || result.original_name || 'image'
        const alt = rawAlt.replace(/[\[\]()\r\n]/g, ' ').trim() || 'image'
        const snippet = `![${alt}](${result.reference})\n`
        pos = Math.min(pos, docText.value.length)
        editor.applyEdit({
          changes: [{ from: pos, to: pos, insert: snippet }],
          selection: { anchor: pos + snippet.length, head: pos + snippet.length },
        })
        pos += snippet.length
      } catch (error) {
        const message = (error as { message?: string } | null)?.message || t('markdownEditor.imageUploadGeneric')
        MessagePlugin.error(t('markdownEditor.imageUploadFailed', { name: file.name, message }))
      }
    }
  } finally {
    uploading.value = false
  }
}

function onEditorPaste(event: ClipboardEvent) {
  if (!props.allowImages || !props.knowledgeBaseId || props.readonly) return
  const files = Array.from(event.clipboardData?.files || [])
  if (!imageFiles(files).length) return
  event.preventDefault()
  void uploadImageFiles(files, editor.selection.from)
}

function onEditorDrop(event: DragEvent) {
  if (!props.allowImages || !props.knowledgeBaseId || props.readonly) return
  const files = Array.from(event.dataTransfer?.files || [])
  if (!imageFiles(files).length) return
  event.preventDefault()
  const dropPosition = editor.view.value?.posAtCoords({ x: event.clientX, y: event.clientY })
  void uploadImageFiles(files, dropPosition ?? editor.selection.from)
}

function onPreviewClick(event: MouseEvent) {
  emit('preview-click', event)
}

function applyWikiLink() {
  runInline('[[', ']]', t('markdownEditor.wikiPlaceholder'))
}

function askGaze() {
  const { from, to, text } = currentSelection()
  const trimmed = text.trim()
  if (!trimmed) return
  emit('ask-gaze', { text: trimmed, start: from, end: to })
  floating.visible = false
}

function toggleSearch() {
  searchOpen.value = !searchOpen.value
  if (searchOpen.value) {
    nextTick(() => {
      searchInput.value?.focus()
      searchInput.value?.select()
      if (searchQuery.value) refreshMatches()
    })
  } else {
    resetSearch()
  }
}

function resetSearch() {
  searchQuery.value = ''
  matchIndex.value = -1
  editor.setSearchQuery('')
}

function closeSearch() {
  searchOpen.value = false
  resetSearch()
  editor.focus()
}

function refreshMatches() {
  editor.setSearchQuery(searchQuery.value)
  matchIndex.value = matches.value.length ? 0 : -1
  if (matchIndex.value >= 0) selectMatch(0)
}

function selectMatch(index: number) {
  const match = matches.value[index]
  if (!match) return
  matchIndex.value = index
  suppressFloating = true
  editor.selectRange(match.start, match.end)
  suppressFloating = false
  floating.visible = false
}

function gotoMatch(step: number) {
  if (!matches.value.length) return
  const total = matches.value.length
  const next = matchIndex.value < 0 ? 0 : (matchIndex.value + step + total) % total
  selectMatch(next)
}

function replaceCurrent() {
  const match = matches.value[matchIndex.value]
  if (!match) return
  suppressFloating = true
  editor.applyChanges([{ from: match.start, to: match.end, insert: replaceText.value }])
  suppressFloating = false
  if (matches.value.length) selectMatch(Math.min(matchIndex.value, matches.value.length - 1))
  else matchIndex.value = -1
}

function replaceAll() {
  if (!searchQuery.value || !matches.value.length) return
  suppressFloating = true
  editor.applyChanges(matches.value.map((match) => ({ from: match.start, to: match.end, insert: replaceText.value })))
  suppressFloating = false
  matchIndex.value = -1
}

function scrollToLine(lineIndex: number) {
  if (mode.value === 'preview') {
    scrollPreviewToHeading(lineIndex)
    return
  }
  editor.jumpToLine(lineIndex)
  nextTick(() => computeSourceHeadingIndex())
}

/** Outline jump in preview mode: scroll the rendered pane to the Nth heading. */
let headingJumpTimer: ReturnType<typeof setTimeout> | null = null
function scrollPreviewToHeading(lineIndex: number) {
  const preview = previewEl.value
  if (!preview) return
  const ordinal = headings.value.findIndex((heading) => heading.index === lineIndex)
  if (ordinal < 0) return
  const elements = preview.querySelectorAll<HTMLElement>('h1, h2, h3, h4, h5, h6')
  const target = elements[ordinal]
  if (!target) return
  const offset = target.getBoundingClientRect().top - preview.getBoundingClientRect().top
  preview.scrollTop = Math.max(0, preview.scrollTop + offset - 12)
  computePreviewHeadingIndex()
  // Flash the landed heading so the jump destination is obvious, then clear.
  preview.querySelectorAll('.is-jump-target').forEach((el) => el.classList.remove('is-jump-target'))
  target.classList.add('is-jump-target')
  if (headingJumpTimer) clearTimeout(headingJumpTimer)
  headingJumpTimer = setTimeout(() => {
    target.classList.remove('is-jump-target')
    headingJumpTimer = null
  }, 1000)
}

function startSplitDrag(event: PointerEvent) {
  if (event.button !== 0) return
  event.preventDefault()
  splitDragStartX = event.clientX
  splitDragStartRatio = splitRatio.value
  const root = (event.currentTarget as HTMLElement | null)?.closest('.md-editor') as HTMLElement | null
  splitDragWidth = root?.clientWidth || window.innerWidth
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

function onSourceScroll() {
  if (mode.value === 'edit' || mode.value === 'split') computeSourceHeadingIndex()
  if (mode.value !== 'split' || internalScroll || !sourceScroller) return
  const preview = previewEl.value
  if (!preview) return
  const maxSource = Math.max(1, sourceScroller.scrollHeight - sourceScroller.clientHeight)
  const ratio = sourceScroller.scrollTop / maxSource
  internalScroll = true
  preview.scrollTop = ratio * Math.max(1, preview.scrollHeight - preview.clientHeight)
  nextTick(() => {
    internalScroll = false
  })
}

function onPreviewScroll(event: Event) {
  if (mode.value === 'preview' || mode.value === 'split') computePreviewHeadingIndex()
  if (mode.value !== 'split' || internalScroll || !sourceScroller) return
  const target = event.target as HTMLElement
  const ratio = target.scrollTop / Math.max(1, target.scrollHeight - target.clientHeight)
  internalScroll = true
  sourceScroller.scrollTop = ratio * Math.max(1, sourceScroller.scrollHeight - sourceScroller.clientHeight)
  nextTick(() => {
    internalScroll = false
  })
}

onMounted(() => {
  nextTick(() => {
    sourceScroller = editor.scrollDOM()
    sourceScroller?.addEventListener('scroll', onSourceScroll, { passive: true })
    editorDom = editor.view.value?.contentDOM ?? null
    editorDom?.addEventListener('paste', onEditorPaste, { capture: true })
    editorDom?.addEventListener('drop', onEditorDrop, { capture: true })
    recomputeHeadingIndex()
    void renderPreviewMermaid()
  })
})

onBeforeUnmount(() => {
  window.removeEventListener('pointermove', onSplitDrag)
  sourceScroller?.removeEventListener('scroll', onSourceScroll)
  editorDom?.removeEventListener('paste', onEditorPaste, { capture: true })
  editorDom?.removeEventListener('drop', onEditorDrop, { capture: true })
  editorDom = null
  if (headingJumpTimer) clearTimeout(headingJumpTimer)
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
  --md-ed-line: var(--w-page-accent-line, var(--td-component-stroke, #e7e7e7));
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

.md-editor__cm {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
}

.md-editor__cm :deep(.cm-editor) {
  flex: 1;
  min-width: 0;
}

.md-editor__cm :deep(.cm-md-wiki) {
  color: var(--md-ed-accent);
  background: var(--md-ed-accent-soft);
  border-bottom: 1px dashed var(--md-ed-accent);
}

.md-editor__cm :deep(.cm-md-mark) {
  border-radius: 2px;
  background: var(--md-ed-accent-soft);
}

.md-editor__cm :deep(.cm-md-search-match) {
  background: color-mix(in srgb, var(--md-ed-accent) 32%, transparent);
  border-radius: 2px;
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
  color: var(--md-ed-ink);
  // Typography and reading-view styles live in markdown-preview.less.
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
</style>

<style lang="less">
// Obsidian-style reading view for the v-html preview (scoped selectors cannot
// reach rendered markdown, so this lives in a global, namespaced stylesheet).
@import './markdown-preview.less';
</style>
