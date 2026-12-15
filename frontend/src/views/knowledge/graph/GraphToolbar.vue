<template>
  <div class="graph-toolbar" data-testid="graph-toolbar">
    <div class="graph-toolbar__search" @keydown="onSearchKeydown">
      <t-input
        :model-value="searchQuery"
        size="small"
        clearable
        :placeholder="$t('graphView.search.placeholder')"
        data-testid="graph-search-input"
        @update:model-value="onSearchInput"
        @enter="emit('search-next')"
        @clear="emit('update:searchQuery', '')"
      >
        <template #prefix-icon>
          <t-icon name="search" />
        </template>
      </t-input>
      <span v-if="searchQuery.trim()" class="graph-toolbar__match" data-testid="graph-search-count">
        {{ matchCount ? `${currentMatchIndex + 1}/${matchCount}` : $t('graphView.search.noMatch') }}
      </span>
    </div>

    <div class="graph-toolbar__types" role="group" :aria-label="$t('graphView.filters.nodeTypes')">
      <label
        v-for="type in GRAPH_NODE_TYPES"
        :key="type"
        class="graph-type-toggle"
        :class="{ 'graph-type-toggle--off': !nodeTypes.includes(type) }"
      >
        <t-checkbox
          :checked="nodeTypes.includes(type)"
          :disabled="nodeTypes.length === 1 && nodeTypes.includes(type)"
          size="small"
          @change="() => toggleType(type)"
        />
        <span class="graph-type-dot" :class="`graph-type-dot--${type}`" :style="typeDotStyle(type)" />
        <span class="graph-type-label">{{ $t(`graphView.type.${type}`) }}</span>
      </label>
    </div>

    <t-select
      class="graph-toolbar__folder"
      size="small"
      :model-value="folderPath"
      :options="folderOptions"
      :placeholder="$t('graphView.filters.folder')"
      data-testid="graph-folder-select"
      @change="onFolderChange"
    />

    <t-checkbox
      size="small"
      :checked="showOrphans"
      data-testid="graph-orphans-toggle"
      @change="onOrphansChange"
    >
      {{ $t('graphView.filters.showOrphans') }}
    </t-checkbox>

    <div class="graph-toolbar__actions">
      <t-button
        size="small"
        variant="outline"
        :disabled="!selectedNodeId"
        data-testid="graph-open-local"
        @click="emit('open-local')"
      >
        <template #icon><t-icon name="relation" /></template>
        {{ $t('graphView.toolbar.openLocal') }}
      </t-button>
      <t-button size="small" variant="outline" data-testid="graph-fit" @click="emit('fit')">
        {{ $t('graphView.toolbar.fit') }}
      </t-button>
      <t-button size="small" variant="outline" data-testid="graph-refresh-layout" @click="emit('refresh-layout')">
        <template #icon><t-icon name="refresh" /></template>
        {{ $t('graphView.toolbar.refreshLayout') }}
      </t-button>
      <graph-settings-popover :display="display" @update:display="(d) => emit('update:display', d)" />
      <t-tooltip :content="$t(isFullscreen ? 'graphView.toolbar.exitFullscreen' : 'graphView.toolbar.fullscreen')" placement="bottom">
        <t-button size="small" variant="outline" shape="square" data-testid="graph-fullscreen" @click="emit('fullscreen')">
          <template #icon><t-icon name="fullscreen" /></template>
        </t-button>
      </t-tooltip>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { GraphNodeType } from '@/api/knowledge-base/graph'
import { GRAPH_NODE_TYPES } from './model'
import type { GraphDisplaySettings } from './settings'
import GraphSettingsPopover from './GraphSettingsPopover.vue'

defineOptions({ name: 'GraphToolbar' })

const props = defineProps<{
  searchQuery: string
  matchCount: number
  currentMatchIndex: number
  nodeTypes: GraphNodeType[]
  folderOptions: Array<{ label: string; value: string }>
  folderPath: string
  showOrphans: boolean
  selectedNodeId: string | null
  display: GraphDisplaySettings
  isFullscreen?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:searchQuery', value: string): void
  (e: 'search-next'): void
  (e: 'update:nodeTypes', value: GraphNodeType[]): void
  (e: 'update:folderPath', value: string): void
  (e: 'update:showOrphans', value: boolean): void
  (e: 'update:display', value: GraphDisplaySettings): void
  (e: 'refresh-layout'): void
  (e: 'fit'): void
  (e: 'open-local'): void
  (e: 'fullscreen'): void
}>()

const { t } = useI18n()


function typeDotStyle(type: GraphNodeType): Record<string, string> | undefined {
  const override = props.display.nodeColors?.[type]
  return override ? { backgroundColor: override } : undefined
}

function toggleType(type: GraphNodeType) {
  const next = new Set(props.nodeTypes)
  if (next.has(type)) {
    if (next.size <= 1) return
    next.delete(type)
  } else {
    next.add(type)
  }
  emit(
    'update:nodeTypes',
    GRAPH_NODE_TYPES.filter((item) => next.has(item)),
  )
}

function onSearchKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    emit('update:searchQuery', '')
  }
}

function onSearchInput(value: unknown) {
  emit('update:searchQuery', String(value ?? ''))
}

function onFolderChange(value: unknown) {
  emit('update:folderPath', String(value ?? ''))
}

function onOrphansChange(value: unknown) {
  emit('update:showOrphans', Boolean(value))
}
</script>

<style scoped>
.graph-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 14px;
  padding: 10px 0 12px;
}

.graph-toolbar__search {
  display: flex;
  align-items: center;
  gap: 8px;
}

.graph-toolbar__search :deep(.t-input__wrap) {
  width: 220px;
}

.graph-toolbar__match {
  font-size: 12px;
  color: var(--td-text-color-secondary);
  font-variant-numeric: tabular-nums;
}

.graph-toolbar__types {
  display: flex;
  align-items: center;
  gap: 10px;
}

.graph-type-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  color: var(--td-text-color-primary);
  cursor: pointer;
  user-select: none;
}

.graph-type-toggle--off {
  color: var(--td-text-color-placeholder);
}

.graph-type-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
}

.graph-type-dot--code_file {
  background: var(--graph-node-code, #0f4a85);
}

.graph-type-dot--doc {
  background: var(--graph-node-doc, #07c05f);
}

.graph-type-dot--doc_section {
  background: var(--graph-node-section, #8f9a94);
}

.graph-toolbar__folder {
  width: 132px;
}

.graph-toolbar__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}
</style>
