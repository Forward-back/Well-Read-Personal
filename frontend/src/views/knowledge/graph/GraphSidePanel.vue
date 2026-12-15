<template>
  <SettingDrawer
    :visible="visible"
    :title="panelTitle"
    :icon="panelIcon"
    width="380px"
    :min-width="320"
    :max-width="560"
    :resizable="false"
    storage-key=""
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
      <div v-else-if="error" class="graph-side-error">{{ error }}</div>
      <template v-else-if="displayNode">
        <dl class="graph-side-meta">
          <div class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.type') }}</dt>
            <dd>{{ $t(`graphView.type.${displayNode.node_type}`) }}</dd>
          </div>
          <div v-if="pathLine" class="graph-side-meta__row">
            <dt>{{ pathLabel }}</dt>
            <dd class="graph-side-meta__mono">{{ pathLine }}</dd>
          </div>
          <div v-if="displayNode.file_name" class="graph-side-meta__row">
            <dt>{{ $t('graphView.sidePanel.fileName') }}</dt>
            <dd class="graph-side-meta__mono">{{ displayNode.file_name }}</dd>
          </div>
          <div v-if="displayNode.folder_path" class="graph-side-meta__row">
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
          <h4 class="graph-side-section__title">{{ $t('graphView.sidePanel.cardSummary') }}</h4>
          <p class="graph-side-summary" :class="{ 'graph-side-summary--pending': !summaryText }">
            {{ summaryText || $t('graphView.sidePanel.cardPending') }}
          </p>
          <div v-if="metaChips.length" class="graph-side-chips">
            <span v-for="chip in metaChips" :key="chip" class="graph-side-chip">{{ chip }}</span>
          </div>
        </section>

        <section class="graph-side-section">
          <h4 class="graph-side-section__title">
            {{ $t('graphView.sidePanel.relations') }}
            <span class="graph-side-count">{{ relations.length }}</span>
          </h4>
          <p v-if="!relations.length" class="graph-side-empty">{{ $t('graphView.sidePanel.noRelations') }}</p>
          <ul v-else class="graph-side-relations">
            <li v-for="item in relations" :key="relationKey(item)" class="graph-side-relation">
              <button type="button" class="graph-side-relation__btn" @click="emit('select-neighbor', item.other.id)">
                <span class="graph-relation-edge" :class="`graph-relation-edge--${item.edge.edge_type}`">
                  {{ $t(`graphView.edgeType.${item.edge.edge_type}`) }}
                </span>
                <span class="graph-relation-dir">{{ item.direction === 'out' ? '→' : '←' }}</span>
                <span class="graph-relation-title">{{ item.other.title || item.other.file_name || item.other.id }}</span>
              </button>
            </li>
          </ul>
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import type { KnowledgeGraphNode, KnowledgeGraphNodeDetail } from '@/api/knowledge-base/graph'
import type { GraphRelationItem } from './model'

defineOptions({ name: 'GraphSidePanel' })

const props = defineProps<{
  visible: boolean
  node: KnowledgeGraphNode | null
  detail: KnowledgeGraphNodeDetail | null
  loading: boolean
  error: string
  relations: GraphRelationItem[]
  canCenter: boolean
}>()

const emit = defineEmits<{
  (e: 'update:visible', value: boolean): void
  (e: 'open-document', knowledgeId: string): void
  (e: 'center', nodeId: string): void
  (e: 'select-neighbor', nodeId: string): void
}>()

const { t } = useI18n()


const displayNode = computed<KnowledgeGraphNode | null>(() => {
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

const pathLabel = computed(() => {
  const kind = displayNode.value?.path_kind
  if (kind === 'heading') return t('graphView.sidePanel.headingPath')
  if (kind === 'file') return t('graphView.sidePanel.filePath')
  return t('graphView.sidePanel.folder')
})

const pathLine = computed(() => {
  const node = displayNode.value
  if (!node) return ''
  if (node.path_kind === 'file') return node.path || node.file_name
  if (node.path_kind === 'heading') return node.path
  return node.folder_path || node.path
})

const summaryText = computed(() => (props.detail?.card_summary || '').trim())

const metaChips = computed(() => {
  const meta = props.detail?.metadata ?? {}
  const chips: string[] = []
  for (const key of Object.keys(meta)) {
    const value = meta[key]
    if (value === null || value === undefined || value === '') continue
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
      chips.push(`${key}: ${value}`)
    }
    if (chips.length >= 6) break
  }
  return chips
})

const openKnowledgeId = computed(() => displayNode.value?.knowledge_id || '')

function formatSize(bytes: number): string {
  if (!bytes || bytes < 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function relationKey(item: GraphRelationItem): string {
  return `${item.edge.from_node_id}|${item.edge.to_node_id}|${item.edge.edge_type}`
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
  display: flex;
  flex-direction: column;
  gap: 16px;
  font-size: 13px;
  color: var(--td-text-color-primary);
}

.graph-side-error {
  color: var(--td-error-color);
}

.graph-side-meta {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.graph-side-meta__row {
  display: flex;
  gap: 10px;
  align-items: baseline;
}

.graph-side-meta__row dt {
  flex: none;
  width: 74px;
  color: var(--td-text-color-placeholder);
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

.graph-side-type-badge {
  padding: 1px 8px;
  font-size: 12px;
  border-radius: 999px;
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
  border-radius: 999px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}

.graph-side-summary {
  margin: 0;
  padding: 10px 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
  background: var(--td-bg-color-secondarycontainer);
  border: 1px solid var(--td-component-stroke);
  border-radius: 8px;
}

.graph-side-summary--pending {
  color: var(--td-text-color-placeholder);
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
  border-radius: 6px;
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
  max-height: 260px;
  overflow-y: auto;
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
  border-radius: 6px;
  background: transparent;
  color: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}

.graph-side-relation__btn:hover {
  background: var(--td-bg-color-container-hover);
}

.graph-relation-edge {
  flex: none;
  padding: 0 6px;
  font-size: 11px;
  line-height: 18px;
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-secondary);
}

.graph-relation-dir {
  flex: none;
  color: var(--td-text-color-placeholder);
}

.graph-relation-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
