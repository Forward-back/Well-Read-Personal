<template>
  <t-popup trigger="click" placement="bottom-right" :overlay-inner-style="{ padding: 0 }">
    <t-button size="small" variant="outline" data-testid="graph-settings-trigger">
      <template #icon><t-icon name="setting" /></template>
      {{ $t('graphView.settings.title') }}
    </t-button>
    <template #content>
      <div class="graph-settings-panel" data-testid="graph-settings-panel">
        <label class="graph-settings-row">
          <span>{{ $t('graphView.settings.arrows') }}</span>
          <t-switch size="small" :model-value="display.arrows" @change="onArrows" />
        </label>
        <label class="graph-settings-row">
          <span>{{ $t('graphView.settings.labelFade') }}</span>
          <t-switch size="small" :model-value="display.labelFade" @change="onLabelFade" />
        </label>
        <label class="graph-settings-row">
          <span>{{ $t('graphView.settings.edgeThickness') }}</span>
          <t-switch size="small" :model-value="display.edgeThicknessByWeight" @change="onEdgeThickness" />
        </label>
        <label class="graph-settings-row">
          <span>{{ $t('graphView.settings.hideUnmatched') }}</span>
          <t-switch size="small" :model-value="display.hideUnmatched" @change="onHideUnmatched" />
        </label>
        <label class="graph-settings-row">
          <span>{{ $t('graphView.settings.folderBands') }}</span>
          <t-switch size="small" :model-value="display.folderBands" @change="onFolderBands" />
        </label>
        <div class="graph-settings-row graph-settings-row--stack">
          <span>{{ $t('graphView.settings.nodeSize') }}</span>
          <t-radio-group
            size="small"
            variant="default-filled"
            :model-value="display.nodeSizeMode"
            @change="onNodeSizeMode"
          >
            <t-radio-button value="degree">{{ $t('graphView.settings.nodeSizeDegree') }}</t-radio-button>
            <t-radio-button value="uniform">{{ $t('graphView.settings.nodeSizeUniform') }}</t-radio-button>
          </t-radio-group>
        </div>
      </div>
    </template>
  </t-popup>
</template>

<script setup lang="ts">
import type { GraphNodeSizeMode } from './model'
import type { GraphDisplaySettings } from './settings'

defineOptions({ name: 'GraphSettingsPopover' })

const props = defineProps<{ display: GraphDisplaySettings }>()
const emit = defineEmits<{ (e: 'update:display', value: GraphDisplaySettings): void }>()

function update(patch: Partial<GraphDisplaySettings>) {
  emit('update:display', { ...props.display, ...patch })
}

function onArrows(v: unknown) {
  update({ arrows: Boolean(v) })
}
function onLabelFade(v: unknown) {
  update({ labelFade: Boolean(v) })
}
function onEdgeThickness(v: unknown) {
  update({ edgeThicknessByWeight: Boolean(v) })
}
function onHideUnmatched(v: unknown) {
  update({ hideUnmatched: Boolean(v) })
}
function onFolderBands(v: unknown) {
  update({ folderBands: Boolean(v) })
}
function onNodeSizeMode(v: unknown) {
  update({ nodeSizeMode: v as GraphNodeSizeMode })
}
</script>

<style scoped>
.graph-settings-panel {
  width: 248px;
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  font-size: 13px;
  color: var(--td-text-color-primary);
}

.graph-settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  cursor: pointer;
}

.graph-settings-row--stack {
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  cursor: default;
}
</style>
