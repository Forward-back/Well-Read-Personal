<template>
  <SettingDrawer
    :visible="visible"
    :title="panelTitle"
    :icon="panelIcon"
    width="420px"
    :min-width="360"
    :max-width="760"
    resizable
    storage-key="setting-drawer:width:knowledge-graph-node"
    :destroy-on-close="false"
    :show-overlay="false"
    :close-on-overlay-click="false"
    :z-index="2100"
    @update:visible="(v) => emit('update:visible', v)"
    @cancel="emit('update:visible', false)"
  >
    <template #header-actions>
      <span v-if="displayNode" class="graph-side-type-badge" :class="`graph-side-type-badge--${displayNode.node_type}`">
        {{ $t(`graphView.type.${displayNode.node_type}`) }}
      </span>
    </template>

    <div class="graph-side-panel" data-testid="graph-side-panel">
      <template v-if="loading && !detail">
        <t-skeleton animation="gradient" :row-col="[{ width: '70%', height: '18px' }, { width: '100%', height: '14px' }, { width: '90%', height: '14px' }, { width: '100%', height: '60px' }]" />
      </template>
      <div v-else-if="error" class="graph-side-error">
        <span>{{ error }}</span>
        <t-button size="small" variant="outline" data-testid="graph-side-retry" @click="emit('retry')">
          {{ $t('graphView.sidePanel.retry') }}
        </t-button>
      </div>
      <template v-else-if="displayNode">
        <dl class="graph-side-meta">
          <div v-if="displayNode.knowledge_id" class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.document') }}</dt>
            <dd>
              <button
                type="button"
                class="graph-side-doc-link"
                data-testid="graph-side-document-link"
                @click="onOpenDocument"
              >
                {{ displayNode.file_name || $t('graphView.sidePanel.openDocument') }}
              </button>
            </dd>
          </div>
          <div v-if="pathLine" class="graph-side-meta__row">
            <dt>{{ pathLabel }}</dt>
            <dd :class="{ 'graph-side-meta__mono': isFilePath }">{{ pathLine }}</dd>
          </div>
          <div v-if="showFolderRow" class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.folder') }}</dt>
            <dd class="graph-side-meta__mono">{{ displayNode.folder_path }}</dd>
          </div>
          <div class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.degree') }}</dt>
            <dd>
              {{ displayNode.degree }}
              <span class="graph-side-meta__hint">
                ({{ $t('graphView.sidePanel.degreeIn', { count: displayNode.in_degree }) }} /
                {{ $t('graphView.sidePanel.degreeOut', { count: displayNode.out_degree }) }})
              </span>
            </dd>
          </div>
          <div v-if="displayNode.node_type === 'code_file'" class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.size') }}</dt>
            <dd>{{ formatSize(displayNode.size_bytes) }} · {{ $t('graphView.sidePanel.lines', { count: displayNode.line_count }) }}</dd>
          </div>
        </dl>

        <section class="graph-side-section">
          <h4 class="graph-side-section__title">
            {{ $t('graphView.sidePanel.cardSummary') }}
            <span v-if="summarySourceLabel" class="graph-side-source-badge" data-testid="graph-side-summary-source">
              {{ summarySourceLabel }}
            </span>
          </h4>
          <template v-if="summaryText">
            <div
              class="graph-side-summary graph-side-summary--md"
              :class="{ 'is-collapsed': summaryLong && !summaryExpanded }"
              data-testid="graph-side-summary"
              v-html="summaryHtml"
            />
            <button
              v-if="summaryLong"
              type="button"
              class="graph-side-summary-toggle"
              data-testid="graph-side-summary-toggle"
              @click="summaryExpanded = !summaryExpanded"
            >
              {{ summaryExpanded ? $t('graphView.sidePanel.collapse') : $t('graphView.sidePanel.expand') }}
            </button>
          </template>
          <p v-else class="graph-side-summary graph-side-summary--pending">
            {{ $t('graphView.sidePanel.cardPending') }}
          </p>
          <div v-if="metaChips.length" class="graph-side-chips">
            <span v-for="chip in metaChips" :key="chip.key" class="graph-side-chip">{{ chip.text }}</span>
          </div>
        </section>

        <section class="graph-side-section">
          <h4 class="graph-side-section__title">
            {{ $t('graphView.sidePanel.relations') }}
            <span class="graph-side-count" data-testid="graph-side-relation-count">{{ relationTotal }}</span>
          </h4>
          <p v-if="!relations.length" class="graph-side-empty">{{ $t('graphView.sidePanel.noRelations') }}</p>
          <template v-else>
            <ul class="graph-side-relations">
              <li v-for="item in relations" :key="relationKey(item)" class="graph-side-relation">
                <button type="button" class="graph-side-relation__btn" @click="emit('select-neighbor', item.other.id)">
                  <span
                    class="graph-relation-dot"
                    :class="`graph-relation-dot--${item.other.node_type}`"
                    :style="nodeDotStyle(item.other.node_type)"
                  />
                  <span
                    class="graph-relation-edge"
                    :class="`graph-relation-edge--${item.edge.edge_type}`"
                    :style="edgeChipStyle(item.edge.edge_type)"
                  >
                    {{ directionLabel(item) }}
                  </span>
                  <span class="graph-relation-title">{{ item.other.title || item.other.file_name || item.other.id }}</span>
                </button>
              </li>
            </ul>
            <p v-if="relationsCapped" class="graph-side-capped" data-testid="graph-side-relations-capped">
              {{ $t('graphView.sidePanel.relationsCapped', { shown: relations.length, total: relationTotal }) }}
            </p>
          </template>
        </section>
      </template>
    </div>

    <template #footer-left>
      <t-button
        size="small"
        variant="outline"
        :disabled="!displayNode || !canCenter"
        data-testid="graph-center-here"
        @click="onCenter"
      >
        {{ $t('graphView.sidePanel.centerHere') }}
      </t-button>
    </template>
    <template #footer-right>
      <t-button
        size="small"
        theme="primary"
        :disabled="!openKnowledgeId"
        data-testid="graph-open-document"
        @click="onOpenDocument"
      >
        {{ $t('graphView.sidePanel.openDocument') }}
      </t-button>
    </template>
  </SettingDrawer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { KnowledgeGraphNode, KnowledgeGraphNodeDetail } from '@/api/knowledge-base/graph'
import { renderDocumentPreviewMarkdown } from '@/utils/documentPreviewMarkdown'
import type { GraphRelationItem } from './model'
import type { GraphEdgeColors, GraphNodeColors } from './settings'

defineOptions({ name: 'GraphSidePanel' })

const props = defineProps<{
  visible: boolean
  node: KnowledgeGraphNode | null
  detail: KnowledgeGraphNodeDetail | null
  loading: boolean
  error: string
  relations: GraphRelationItem[]
  relationTotal: number
  canCenter: boolean
  nodeColors?: GraphNodeColors
  edgeColors?: GraphEdgeColors
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'open-document', knowledgeId: string): void
  (e: 'center', nodeId: string): void
  (e: 'select-neighbor', nodeId: string): void
  (e: 'retry'): void
}>()

const { t } = useI18n()

const summaryExpanded = ref(false)

const displayNode = computed<KnowledgeGraphNode | KnowledgeGraphNodeDetail | null>(() => {
  if (props.detail) return props.detail
  return props.node
})

const panelTitle = computed(() => {
  const node = displayNode.value
  return node ? node.title || node.file_name || node.id : t('graphView.sidePanel.title')
})

const panelIcon = computed(() => {
  const type = displayNode.value?.node_type
  if (type === 'code_file') return 'code'
  if (type === 'doc_section') return 'view-list'
  return 'file'
})

watch(
  () => displayNode.value?.id,
  () => {
    summaryExpanded.value = false
  },
)

watch(
  () => props.visible,
  (visible) => {
    if (!visible) summaryExpanded.value = false
  },
)

function splitPath(value: string): string[] {
  return value
    .split(/\s*(?:>|›)\s*|\s+\/\s+/)
    .map((part) => part.trim())
    .filter(Boolean)
}

function normalizePart(value: string): string {
  return value
    .trim()
    .replace(/^#+\s*/, '')
    .replace(/\.md$/i, '')
    .replace(/\s+/g, ' ')
    .toLowerCase()
}

function summaryKeys(node: KnowledgeGraphNode | null): Set<string> {
  const keys = new Set<string>()
  if (!node) return keys
  const add = (value: string | undefined) => {
    if (!value) return
    const norm = normalizePart(value)
    if (norm) keys.add(norm)
  }
  add(node.title)
  add(node.file_name)
  add(node.path)
  add(node.folder_path)
  for (const part of splitPath(node.path || '')) add(part)
  for (const part of splitPath(node.title || '')) add(part)
  return keys
}

function looksLikeTableLine(line: string): boolean {
  return line.trim().startsWith('|')
}

function isTableSeparatorLine(line: string): boolean {
  const trimmed = line.trim()
  if (!trimmed.startsWith('|') || !trimmed.includes('-')) return false
  return /^[\s|:-]+$/.test(trimmed)
}

function cleanSummary(raw: string, node: KnowledgeGraphNode | null): string {
  if (!raw) return ''
  const keys = summaryKeys(node)
  const lines = raw.replace(/\r\n?/g, '\n').split('\n').map((line) => line.replace(/\s+$/, ''))
  let start = 0
  while (start < lines.length) {
    const line = lines[start]!.trim()
    if (!line) {
      start++
      continue
    }
    if (keys.has(normalizePart(line))) {
      start++
      continue
    }
    break
  }
  const out: string[] = []
  for (let i = start; i < lines.length; i++) {
    const line = lines[i]!
    if (!line.trim()) {
      if (out.length === 0 || out[out.length - 1] === '') continue
      out.push('')
      continue
    }
    out.push(line)
  }
  while (out.length > 0 && out[out.length - 1] === '') out.pop()
  while (out.length > 0 && looksLikeTableLine(out[out.length - 1]!)) {
    let blockStart = out.length - 1
    while (blockStart > 0 && looksLikeTableLine(out[blockStart - 1]!)) blockStart--
    const block = out.slice(blockStart)
    if (block.length >= 3 && isTableSeparatorLine(block[1]!)) break
    out.splice(blockStart)
    while (out.length > 0 && out[out.length - 1] === '') out.pop()
  }
  return out.join('\n')
}

const summaryText = computed(() => cleanSummary(props.detail?.card_summary || '', displayNode.value))

const summaryHtml = computed(() =>
  summaryText.value ? renderDocumentPreviewMarkdown(summaryText.value) : '',
)

const summaryLong = computed(
  () => summaryText.value.length > 240 || summaryText.value.split('\n').length > 8,
)

const summarySourceLabel = computed(() => {
  if (!summaryText.value) return ''
  const source = props.detail?.card_summary_source || ''
  if (source === 'llm') return t('graphView.sidePanel.summarySourceLlm')
  if (source === 'heuristic') return t('graphView.sidePanel.summarySourceHeuristic')
  return ''
})

const META_CHIP_KEYS: Array<{ key: string; labelKey: string; format?: (value: string) => string }> = [
  { key: 'language', labelKey: 'graphView.sidePanel.metaLanguage' },
  { key: 'commit', labelKey: 'graphView.sidePanel.metaCommit', format: (value) => value.slice(0, 8) },
  { key: 'imported_by_count', labelKey: 'graphView.sidePanel.metaImportedByCount' },
]

const metaChips = computed(() => {
  const meta = props.detail?.metadata ?? {}
  const chips: Array<{ key: string; text: string }> = []
  for (const spec of META_CHIP_KEYS) {
    const raw = meta[spec.key]
    if (raw === null || raw === undefined || raw === '') continue
    if (typeof raw !== 'string' && typeof raw !== 'number' && typeof raw !== 'boolean') continue
    const value = spec.format ? spec.format(String(raw)) : String(raw)
    if (!value) continue
    chips.push({ key: spec.key, text: `${t(spec.labelKey)}: ${value}` })
  }
  return chips
})

const pathLabel = computed(() => {
  const kind = displayNode.value?.path_kind
  if (kind === 'heading') return t('graphView.sidePanel.headingPath')
  if (kind === 'file') return t('graphView.sidePanel.filePath')
  return t('graphView.sidePanel.folder')
})

const isFilePath = computed(() => displayNode.value?.path_kind === 'file')

const pathLine = computed(() => {
  const node = displayNode.value
  if (!node) return ''
  if (node.path_kind === 'file') return node.path || node.file_name || ''
  if (node.path_kind === 'heading') {
    const raw = (node.path || '').trim()
    if (!raw) return node.title || ''
    const parts = splitPath(raw)
    return parts.length > 1 ? parts.slice(1).join(' › ') : raw
  }
  return node.folder_path || node.path || ''
})

const showFolderRow = computed(() => {
  const node = displayNode.value
  return !!node?.folder_path && node.path_kind !== 'folder'
})

const openKnowledgeId = computed(() => displayNode.value?.knowledge_id || '')

const relationsCapped = computed(() => props.relationTotal > props.relations.length)

function formatSize(bytes: number): string {
  if (!bytes || bytes < 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function relationKey(item: GraphRelationItem): string {
  return `${item.edge.from_node_id}|${item.edge.to_node_id}|${item.edge.edge_type}`
}

function directionLabel(item: GraphRelationItem): string {
  const suffix = item.direction === 'out' ? 'Out' : 'In'
  const keys: Record<string, string> = {
    contains: `graphView.sidePanel.relationContains${suffix}`,
    imports: `graphView.sidePanel.relationImports${suffix}`,
    references: `graphView.sidePanel.relationReferences${suffix}`,
  }
  const key = keys[item.edge.edge_type]
  return key ? t(key) : t(`graphView.edgeType.${item.edge.edge_type}`)
}

function nodeDotStyle(type: string): Record<string, string> | undefined {
  const color = props.nodeColors?.[type as keyof GraphNodeColors]
  return color ? { backgroundColor: color } : undefined
}

function edgeChipStyle(type: string): Record<string, string> | undefined {
  const color = props.edgeColors?.[type as keyof GraphEdgeColors]
  return color ? { color, borderColor: color } : undefined
}

function onOpenDocument() {
  if (openKnowledgeId.value) emit('open-document', openKnowledgeId.value)
}

function onCenter() {
  const node = displayNode.value
  if (node && props.canCenter) emit('center', node.id)
}
</script>

<style scoped>
.graph-side-panel {
  --side-node-code: #0f4a85;
  --side-node-doc: #5e6ad2;
  --side-node-section: #8f9a94;
  --side-edge-contains: #a9a397;
  --side-edge-imports: #5f8792;
  --side-edge-references: #b08966;
  display: flex;
  flex-direction: column;
  gap: 16px;
  font-size: 13px;
  color: var(--td-text-color-primary);
}

:global(html[theme-mode='dark'] .graph-side-panel) {
  --side-node-code: #74b9ff;
  --side-node-doc: #828fff;
  --side-node-section: #9aa39c;
  --side-edge-contains: #7a7266;
  --side-edge-imports: #8fb3bd;
  --side-edge-references: #c2a184;
}

.graph-side-error {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--td-error-color);
}

.graph-side-meta {
  margin: 0;
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  column-gap: 12px;
  row-gap: 6px;
  align-items: baseline;
}

.graph-side-meta__row {
  display: contents;
}

.graph-side-meta__row dt {
  color: var(--td-text-color-placeholder);
  white-space: nowrap;
}

.graph-side-meta__row dd {
  margin: 0;
  min-width: 0;
  word-break: break-word;
}

.graph-side-meta__mono {
  font-family: var(--app-font-family-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 12px;
}

.graph-side-meta__hint {
  color: var(--td-text-color-placeholder);
}

.graph-side-doc-link {
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  font-weight: 500;
  color: var(--w-page-accent, #07c05f);
  text-align: left;
  word-break: break-all;
  cursor: pointer;
}

.graph-side-doc-link:hover {
  text-decoration: underline;
}

.graph-side-doc-link:focus-visible {
  outline: 2px solid var(--w-page-accent, var(--td-brand-color));
  outline-offset: 2px;
  border-radius: 3px;
}

.graph-side-type-badge {
  padding: 1px 8px;
  font-size: 12px;
  border-radius: 4px;
  border: 1px solid var(--w-hairline, #e6e1d7);
  color: var(--td-text-color-secondary);
}

.graph-side-section__title {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--td-text-color-secondary);
}

.graph-side-count {
  padding: 0 6px;
  font-size: 12px;
  font-weight: 400;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}

.graph-side-source-badge {
  padding: 0 6px;
  font-size: 11px;
  font-weight: 400;
  line-height: 16px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-placeholder);
}

.graph-side-summary {
  margin: 0;
  padding: 10px 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
  background: var(--td-bg-color-secondarycontainer);
  border: 1px solid var(--td-component-stroke);
  border-radius: 4px;
}

.graph-side-summary--pending {
  color: var(--td-text-color-placeholder);
}

.graph-side-summary--md {
  white-space: normal;
  overflow-wrap: anywhere;
}

.graph-side-summary--md.is-collapsed {
  max-height: 168px;
  overflow: hidden;
  mask-image: linear-gradient(to bottom, #000 calc(100% - 36px), transparent);
}

.graph-side-summary--md :deep(p) {
  margin: 0 0 6px;
}

.graph-side-summary--md :deep(p:last-child) {
  margin-bottom: 0;
}

.graph-side-summary--md :deep(h1),
.graph-side-summary--md :deep(h2),
.graph-side-summary--md :deep(h3),
.graph-side-summary--md :deep(h4),
.graph-side-summary--md :deep(h5),
.graph-side-summary--md :deep(h6) {
  margin: 0 0 6px;
  font-size: 13px;
  font-weight: 600;
}

.graph-side-summary--md :deep(ul),
.graph-side-summary--md :deep(ol) {
  margin: 0 0 6px;
  padding-left: 18px;
}

.graph-side-summary--md :deep(li) {
  margin: 2px 0;
}

.graph-side-summary--md :deep(code) {
  padding: 1px 4px;
  font-family: var(--app-font-family-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
  font-size: 12px;
  border-radius: 4px;
  background: var(--td-bg-color-container);
}

.graph-side-summary--md :deep(pre) {
  margin: 0 0 6px;
  padding: 8px 10px;
  overflow-x: auto;
  border-radius: 4px;
  background: var(--td-bg-color-container);
}

.graph-side-summary--md :deep(pre code) {
  padding: 0;
  background: none;
}

.graph-side-summary--md :deep(blockquote) {
  margin: 0 0 6px;
  padding-left: 10px;
  border-left: 3px solid var(--td-component-stroke);
  color: var(--td-text-color-secondary);
}

.graph-side-summary--md :deep(table) {
  display: block;
  width: 100%;
  margin: 0 0 6px;
  overflow-x: auto;
  border-collapse: collapse;
}

.graph-side-summary--md :deep(th),
.graph-side-summary--md :deep(td) {
  padding: 4px 8px;
  font-size: 12px;
  text-align: left;
  border: 1px solid var(--td-component-stroke);
}

.graph-side-summary--md :deep(a) {
  color: var(--w-page-accent, #07c05f);
}

.graph-side-summary-toggle {
  align-self: flex-start;
  margin-top: 4px;
  padding: 0;
  border: none;
  background: none;
  font-size: 12px;
  color: var(--w-page-accent, #07c05f);
  cursor: pointer;
}

.graph-side-summary-toggle:focus-visible {
  outline: 2px solid var(--w-page-accent, var(--td-brand-color));
  outline-offset: 2px;
  border-radius: 3px;
}

.graph-side-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.graph-side-chip {
  padding: 1px 8px;
  font-size: 12px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}

.graph-side-empty {
  margin: 0;
  color: var(--td-text-color-placeholder);
}

.graph-side-relations {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.graph-side-relation__btn {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 5px 6px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}

.graph-side-relation__btn:hover {
  background: var(--td-bg-color-container-hover);
}

.graph-side-relation__btn:active {
  background: var(--td-bg-color-container-active, var(--td-bg-color-container-hover));
}

.graph-side-relation__btn:focus-visible {
  outline: 2px solid var(--w-page-accent, var(--td-brand-color));
  outline-offset: -2px;
}

.graph-side-capped {
  margin: 6px 0 0;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}

.graph-relation-dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.graph-relation-dot--code_file {
  background: var(--side-node-code);
}

.graph-relation-dot--doc {
  background: var(--side-node-doc);
}

.graph-relation-dot--doc_section {
  background: var(--side-node-section);
}

.graph-relation-edge {
  flex: none;
  padding: 0 6px;
  font-size: 11px;
  line-height: 18px;
  border-radius: 4px;
  border: 1px solid transparent;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}

.graph-relation-edge--contains {
  border-color: color-mix(in srgb, var(--side-edge-contains) 55%, transparent);
}

.graph-relation-edge--imports {
  border-color: color-mix(in srgb, var(--side-edge-imports) 55%, transparent);
}

.graph-relation-edge--references {
  border-color: color-mix(in srgb, var(--side-edge-references) 55%, transparent);
}

.graph-relation-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
