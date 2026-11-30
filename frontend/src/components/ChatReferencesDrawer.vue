<template>
  <SettingDrawer
    v-model:visible="drawerVisible"
    :title="panelTitle"
    :description="totalCount ? headerCountText : ''"
    icon="file"
    width="420px"
    :min-width="360"
    :max-width="720"
    storage-key="setting-drawer:width:chat-references"
    :z-index="2200"
    :hide-footer="!docItems.length"
    destroy-on-close
    class="chat-references-drawer"
  >
    <template v-if="docItems.length" #footer-left>
      <p class="chat-references-panel__footer-hint">
        {{ selectionHint }}
      </p>
    </template>
    <template v-if="docItems.length" #footer-right>
      <t-button
        size="small"
        theme="primary"
        :disabled="!canStartReading"
        @click="startReadingFromReferences"
      >
        {{ t('reading.startFromReferences', { count: selectedDocIds.length }) }}
      </t-button>
    </template>

    <div ref="listElement" class="chat-references-panel__body">
      <div v-if="sections.length === 0" class="chat-references-panel__empty">
        {{ t('chat.referencesDrawerEmpty') }}
      </div>

      <section
        v-for="section in sections"
        :key="section.id"
        class="chat-references-panel__section"
      >
        <h4 v-if="sections.length > 1" class="chat-references-panel__section-title">
          {{ sectionTitle(section.id) }}
        </h4>

        <article
          v-for="item in section.items"
          :key="item.key"
          :ref="(el) => setItemRef(item.key, el as HTMLElement | null)"
          class="reference-item"
          :class="{
            'reference-item--web': item.kind === 'web',
            'reference-item--document': item.kind === 'document',
            'reference-item--tool': item.kind === 'tool',
            'is-highlighted': item.key === activeHighlightKey,
          }"
        >
          <component
            :is="item.kind === 'web' ? 'a' : 'div'"
            class="reference-item__body"
            :href="item.kind === 'web' ? item.url : undefined"
            :target="item.kind === 'web' ? '_blank' : undefined"
            :rel="item.kind === 'web' ? 'noopener noreferrer' : undefined"
          >
            <template v-if="item.kind === 'document'">
              <div class="reference-item__document">
                <div class="reference-item__select" @click.stop>
                  <t-checkbox
                    :checked="isDocSelected(item)"
                    :disabled="!item.knowledgeId || !item.knowledgeBaseId"
                    @change="toggleReferenceDoc(item)"
                  />
                </div>
                <t-icon name="file" class="reference-item__doc-icon" />
                <div class="reference-item__document-main">
                  <div class="reference-item__title-row">
                    <h5 class="reference-item__title">
                      <span v-if="item.number" class="reference-item__number">[{{ item.number }}]</span>{{ item.title }}
                    </h5>
                    <a
                      v-if="item.knowledgeBaseId"
                      class="reference-item__open"
                      :href="getDocumentHref(item)"
                      target="_blank"
                      rel="noopener noreferrer"
                      :aria-label="t('chat.navigateToDocument')"
                      @click.stop
                    >
                      <t-icon name="jump" size="14px" />
                    </a>
                  </div>
                  <div v-if="item.metaChips?.length" class="reference-item__chips">
                    <span
                      v-for="(chip, chipIdx) in item.metaChips"
                      :key="chipIdx"
                      class="reference-item__chip"
                      :class="{ 'reference-item__chip--danger': chip.danger }"
                    >{{ chip.text }}</span>
                  </div>
                </div>
              </div>
            </template>
            <template v-else>
              <div v-if="item.kind === 'web' && item.domain" class="reference-item__source">
                <img
                  v-if="item.faviconUrl"
                  class="reference-item__source-mark"
                  :src="item.faviconUrl"
                  alt=""
                  loading="lazy"
                  @error="onFaviconError"
                />
                <span class="reference-item__domain">{{ item.domain }}</span>
              </div>
              <div v-else-if="item.kind === 'tool' && item.domain" class="reference-item__source">
                <t-icon name="tools" class="reference-item__source-mark" />
                <span class="reference-item__domain">{{ item.domain }}</span>
              </div>

              <h5 v-if="shouldShowItemTitle(item)" class="reference-item__title">{{ item.title }}</h5>

              <p v-if="item.kind !== 'tool' && item.snippet" class="reference-item__snippet">
                {{ formatReferenceSnippet(item.snippet) }}
              </p>
              <div v-if="item.kind === 'tool' && item.content" class="reference-item__content">
                {{ formatReferenceSnippet(item.content) }}
              </div>
            </template>
          </component>
        </article>
      </section>
    </div>
  </SettingDrawer>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { useChatReferencesDrawer } from '@/composables/useChatReferencesDrawer'
import {
  buildReferenceSections,
  formatReferenceSnippet,
  resolveReferenceHighlightKey,
  type ReferenceListItem,
} from '@/utils/referenceSources'

const { t } = useI18n()
const router = useRouter()
const drawer = useChatReferencesDrawer()

const listElement = ref<HTMLElement | null>(null)
const itemElements = new Map<string, HTMLElement>()
const panelEntered = ref(false)
let enterTimer: number | undefined

const visible = computed(() => drawer?.visible.value ?? false)
const references = computed(() => drawer?.references.value ?? [])
const highlight = computed(() => drawer?.highlight.value ?? null)

const drawerVisible = computed({
  get: () => visible.value,
  set: (value: boolean) => {
    if (!value) close()
  },
})

const sections = computed(() => buildReferenceSections(references.value))
const totalCount = computed(() => sections.value.reduce((sum, section) => sum + section.items.length, 0))
const docItems = computed(() => sections.value.find((section) => section.id === 'documents')?.items || [])
const selectedDocIds = ref<string[]>([])
const selectionWarning = ref('')

const selectedKbId = computed(() => {
  const first = selectedDocIds.value[0]
  if (!first) return ''
  return docItems.value.find((item) => item.knowledgeId === first)?.knowledgeBaseId || ''
})

const canStartReading = computed(() =>
  selectedDocIds.value.length > 0 && selectedDocIds.value.length <= 5,
)

const selectionHint = computed(() => {
  if (selectionWarning.value) return selectionWarning.value
  if (!selectedDocIds.value.length) return t('reading.selectRefsHint')
  return t('reading.selectedRefs', { count: selectedDocIds.value.length })
})

function isDocSelected(item: ReferenceListItem) {
  return Boolean(item.knowledgeId && selectedDocIds.value.includes(item.knowledgeId))
}

function toggleReferenceDoc(item: ReferenceListItem) {
  if (!item.knowledgeId || !item.knowledgeBaseId) return
  if (isDocSelected(item)) {
    selectedDocIds.value = selectedDocIds.value.filter((id) => id !== item.knowledgeId)
    selectionWarning.value = ''
    return
  }
  if (selectedKbId.value && selectedKbId.value !== item.knowledgeBaseId) {
    selectionWarning.value = t('reading.sameKbOnly')
    return
  }
  if (selectedDocIds.value.length >= 5) {
    selectionWarning.value = t('reading.maxRefsHint')
    return
  }
  selectedDocIds.value = [...selectedDocIds.value, item.knowledgeId]
  selectionWarning.value = ''
}

function startReadingFromReferences() {
  if (!canStartReading.value || !selectedKbId.value) return
  const docs = selectedDocIds.value.join(',')
  close()
  void router.push({
    path: '/platform/reading',
    query: { kb: selectedKbId.value, docs },
  })
}

const activeHighlightKey = computed(() =>
  resolveReferenceHighlightKey(references.value, highlight.value),
)

const panelTitle = computed(() => {
  const webCount = sections.value.find((section) => section.id === 'web')?.items.length ?? 0
  const docCount = sections.value.find((section) => section.id === 'documents')?.items.length ?? 0
  const toolCount = sections.value.find((section) => section.id === 'tools')?.items.length ?? 0
  if (toolCount > 0 && webCount === 0 && docCount === 0) {
    return t('chat.referencesDrawerTitleTools')
  }
  if ([webCount, docCount, toolCount].filter((count) => count > 0).length > 1) {
    return t('chat.referencesDrawerTitleMixed')
  }
  if (webCount > 0) {
    return t('chat.referencesDrawerTitleWeb')
  }
  if (docCount > 0) {
    return t('chat.referencesDrawerTitleDocs')
  }
  return t('chat.referencesDrawerTitle')
})

const kbCount = computed(() => {
  const ids = new Set<string>()
  for (const item of sections.value.find((section) => section.id === 'documents')?.items || []) {
    if (item.knowledgeBaseId) ids.add(item.knowledgeBaseId)
  }
  return ids.size
})

const headerCountText = computed(() => {
  const docCount = sections.value.find((section) => section.id === 'documents')?.items.length ?? 0
  if (!docCount) return String(totalCount.value)
  const base = t('chat.referencesDrawerDocCount', { count: docCount })
  return kbCount.value > 1
    ? `${base} · ${t('chat.referencesDrawerKbCount', { count: kbCount.value })}`
    : base
})

function sectionTitle(id: 'web' | 'documents' | 'tools') {
  if (id === 'web') return t('chat.referencesDrawerWebSection')
  if (id === 'tools') return t('chat.referencesDrawerToolsSection')
  return t('chat.referencesDrawerDocsSection')
}

function close() {
  drawer?.close()
}

function setItemRef(key: string, el: HTMLElement | null) {
  if (!el) {
    itemElements.delete(key)
    return
  }
  itemElements.set(key, el)
}

function onFaviconError(event: Event) {
  const img = event.target as HTMLImageElement | null
  if (img) img.style.display = 'none'
}

function getDocumentHref(item: ReferenceListItem) {
  if (!item.knowledgeBaseId) return ''
  const query: Record<string, string> = {}
  if (item.knowledgeId) query.knowledge_id = item.knowledgeId
  return router.resolve({
    path: `/platform/knowledge-bases/${item.knowledgeBaseId}`,
    query,
  }).href
}

function shouldShowItemTitle(item: ReferenceListItem) {
  if (item.kind !== 'web') return true
  const title = item.title?.trim()
  const domain = item.domain?.trim()
  return Boolean(title && title !== domain)
}

async function scrollToHighlight() {
  if (!panelEntered.value) return
  const key = activeHighlightKey.value
  if (!key) return
  await nextTick()
  const el = itemElements.get(key)
  const container = listElement.value
  if (!el || !container) return

  // Keep citation positioning inside the drawer. Native element scrolling may
  // also adjust the outer chat viewport while the fixed panel is still
  // entering, which makes the conversation column visibly jump sideways.
  const itemRect = el.getBoundingClientRect()
  const containerRect = container.getBoundingClientRect()
  let nextTop: number | null = null
  if (itemRect.top < containerRect.top) {
    nextTop = container.scrollTop + itemRect.top - containerRect.top - 8
  } else if (itemRect.bottom > containerRect.bottom) {
    nextTop = container.scrollTop + itemRect.bottom - containerRect.bottom + 8
  }
  if (nextTop !== null) {
    container.scrollTo({ top: Math.max(0, nextTop), behavior: 'smooth' })
  }
}

function handlePanelAfterEnter() {
  panelEntered.value = true
  void scrollToHighlight()
}

watch(activeHighlightKey, () => {
  void scrollToHighlight()
})

// A user may click the same citation again after manually scrolling the drawer
// away from its card. The resolved key does not change in that case, but the
// highlight target object does, so replay the scroll for every activation.
watch(highlight, () => {
  void scrollToHighlight()
})

watch(visible, (open) => {
  if (enterTimer) {
    window.clearTimeout(enterTimer)
    enterTimer = undefined
  }
  if (!open) {
    panelEntered.value = false
    selectedDocIds.value = []
    selectionWarning.value = ''
    return
  }
  panelEntered.value = false
  enterTimer = window.setTimeout(() => {
    enterTimer = undefined
    handlePanelAfterEnter()
  }, 280)
})

onUnmounted(() => {
  if (enterTimer) window.clearTimeout(enterTimer)
})
</script>

<style scoped lang="less">
.chat-references-drawer :deep(.t-drawer__body) {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.chat-references-drawer :deep(.setting-drawer__body) {
  flex: 1;
  min-height: 0;
  gap: 0;
  animation: none;
}

.chat-references-panel__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 4px 12px 24px;
}

.chat-references-panel__footer-hint {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 12px;
  line-height: 1.4;
  color: var(--td-text-color-secondary);
}

.reference-item__select {
  flex-shrink: 0;
  padding-top: 2px;
}

.chat-references-panel__empty {
  padding: 24px 8px;
  text-align: center;
  color: var(--td-text-color-placeholder);
  font-size: 13px;
}

.chat-references-panel__section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.chat-references-panel__section + .chat-references-panel__section {
  margin-top: 16px;
}

.chat-references-panel__section-title {
  margin: 0 0 8px;
  padding: 0 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--td-text-color-placeholder);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.reference-item {
  border-radius: 12px;
  transition: background-color 0.15s ease;

  &:hover:not(.is-highlighted) {
    background: color-mix(in srgb, var(--td-text-color-primary) 4%, transparent);
  }

  &.is-highlighted {
    background: var(--td-bg-color-secondarycontainer);
  }
}

.reference-item__body {
  display: block;
  padding: 10px 12px;
  color: inherit;
  text-decoration: none;
}

.reference-item__document {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.reference-item__doc-icon {
  flex-shrink: 0;
  width: 18px;
  margin-top: 3px;
  font-size: 16px;
  color: var(--td-text-color-primary);
}

.reference-item__document-main {
  flex: 1;
  min-width: 0;
}

.reference-item__source {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-bottom: 6px;
}

.reference-item__source-mark {
  flex-shrink: 0;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  object-fit: cover;
  font-size: 14px;
  color: var(--td-text-color-placeholder);
}

.reference-item__domain {
  font-size: 13px;
  line-height: 1.35;
  color: var(--td-text-color-placeholder);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.reference-item__title-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.reference-item__title {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--td-text-color-primary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-word;
}

.reference-item__open {
  flex-shrink: 0;
  margin-top: 3px;
  color: var(--td-text-color-placeholder);
  line-height: 1;
  opacity: 0;
  transition: opacity 0.15s ease, color 0.15s ease;
}

.reference-item:hover .reference-item__open,
.reference-item.is-highlighted .reference-item__open {
  opacity: 1;
}

.reference-item__open:hover {
  color: var(--td-text-color-primary);
}

.reference-item__actions {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 6px;
  opacity: 0;
  transition: opacity 0.15s ease;
}

.reference-item:hover .reference-item__actions,
.reference-item.is-highlighted .reference-item__actions,
.reference-item__actions:focus-within {
  opacity: 1;
}

.reference-item__action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--td-text-color-placeholder);
  cursor: pointer;
  text-decoration: none;
  transition: color 0.15s ease, background-color 0.15s ease;
}

.reference-item__action:hover {
  color: var(--td-success-color);
  background: var(--td-bg-color-container-hover);
}

.reference-item__number {
  margin-right: 4px;
  color: var(--td-brand-color);
  font-size: 12px;
  font-weight: 600;
}

.reference-item__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 6px;
}

.reference-item__chip {
  display: inline-flex;
  align-items: center;
  padding: 0 6px;
  border-radius: 6px;
  background: var(--td-brand-color-light);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.7;
  color: var(--td-brand-color);

  &--danger {
    background: var(--td-error-color-1);
    color: var(--td-error-color);
  }
}

.reference-item__snippet {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--td-text-color-secondary);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.reference-item__content {
  margin: 4px 0 0;
  font-size: 13px;
  line-height: 1.55;
  color: var(--td-text-color-secondary);
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 360px;
  overflow-y: auto;
}
</style>
