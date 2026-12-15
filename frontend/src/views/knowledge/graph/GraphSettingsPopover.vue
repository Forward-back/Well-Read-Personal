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
        <div class="graph-settings-row graph-settings-row--stack">
          <div class="graph-settings-colors-head">
            <span>{{ $t('graphView.settings.nodeColors') }}</span>
            <button v-if="hasColorOverrides" type="button" class="graph-settings-reset" @click="resetColors">
              {{ $t('graphView.settings.resetColors') }}
            </button>
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-color-dot" :style="dotStyle(display.nodeColors.code_file)" />
              {{ $t('graphView.type.code_file') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="display.nodeColors.code_file"
              @change="onCodeColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-color-dot graph-settings-color-dot--doc" :style="dotStyle(display.nodeColors.doc)" />
              {{ $t('graphView.type.doc') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="display.nodeColors.doc"
              @change="onDocColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-color-dot graph-settings-color-dot--section" :style="dotStyle(display.nodeColors.doc_section)" />
              {{ $t('graphView.type.doc_section') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="display.nodeColors.doc_section"
              @change="onSectionColor"
            />
          </div>
        </div>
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
import { computed } from 'vue'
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
function onNodeSizeMode(v: unknown) {
  update({ nodeSizeMode: v as GraphNodeSizeMode })
}

const swatchColors = [
  '#0f4a85', '#5f8792', '#74b9ff',
  '#07c05f', '#5edb95', '#8fa88b',
  '#8f9a94', '#6b655b', '#a48fa8',
  '#b08966', '#c9a876', '#b5200d',
]

function normalizeHex(value: unknown): string {
  if (typeof value !== 'string') return ''
  const trimmed = value.trim()
  return /^#[0-9a-fA-F]{6}$/.test(trimmed) ? trimmed : ''
}

function onCodeColor(v: unknown) {
  update({ nodeColors: { ...props.display.nodeColors, code_file: normalizeHex(v) } })
}
function onDocColor(v: unknown) {
  update({ nodeColors: { ...props.display.nodeColors, doc: normalizeHex(v) } })
}
function onSectionColor(v: unknown) {
  update({ nodeColors: { ...props.display.nodeColors, doc_section: normalizeHex(v) } })
}

const hasColorOverrides = computed(() => {
  const colors = props.display.nodeColors
  return !!(colors.code_file || colors.doc || colors.doc_section)
})

function dotStyle(override: string): Record<string, string> | undefined {
  return override ? { backgroundColor: override } : undefined
}

function resetColors() {
  update({ nodeColors: { code_file: '', doc: '', doc_section: '' } })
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

.graph-settings-colors-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
}

.graph-settings-reset {
  padding: 0;
  border: none;
  background: none;
  font-size: 12px;
  color: var(--td-text-color-secondary);
  cursor: pointer;
}

.graph-settings-reset:hover {
  color: var(--w-page-accent, #07c05f);
}

.graph-settings-color-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
}

.graph-settings-color-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.graph-settings-color-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex: none;
  background: var(--graph-node-code, #0f4a85);
}

.graph-settings-color-dot--doc {
  background: var(--graph-node-doc, #07c05f);
}

.graph-settings-color-dot--section {
  background: var(--graph-node-section, #8f9a94);
}
</style>
