<template>
  <t-popup
    trigger="click"
    placement="bottom-right"
    :overlay-inner-style="{ padding: 0 }"
    :visible="popupVisible"
    @visible-change="onPopupVisibleChange"
  >
    <t-button
      size="small"
      variant="outline"
      data-testid="graph-settings-trigger"
      @keydown.escape="onEscapeKey"
    >
      <template #icon><t-icon name="setting" /></template>
      {{ $t('graphView.settings.title') }}
    </t-button>
    <template #content>
      <div class="graph-settings-panel" data-testid="graph-settings-panel" @keydown.escape="onEscapeKey">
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
              <i class="graph-settings-color-dot" :style="dotStyle(effective.node.code_file)" />
              {{ $t('graphView.type.code_file') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.node.code_file"
              @change="onCodeColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-color-dot graph-settings-color-dot--doc" :style="dotStyle(effective.node.doc)" />
              {{ $t('graphView.type.doc') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.node.doc"
              @change="onDocColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-color-dot graph-settings-color-dot--section" :style="dotStyle(effective.node.doc_section)" />
              {{ $t('graphView.type.doc_section') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.node.doc_section"
              @change="onSectionColor"
            />
          </div>
        </div>
        <div class="graph-settings-row graph-settings-row--stack">
          <div class="graph-settings-colors-head">
            <span>{{ $t('graphView.settings.edgeColors') }}</span>
            <button v-if="hasEdgeColorOverrides" type="button" class="graph-settings-reset" @click="resetEdgeColors">
              {{ $t('graphView.settings.resetColors') }}
            </button>
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-line" :style="{ borderTopColor: effective.edge.contains }" />
              {{ $t('graphView.edgeType.contains') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.edge.contains"
              @change="onContainsColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-line" :style="{ borderTopColor: effective.edge.imports }" />
              {{ $t('graphView.edgeType.imports') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.edge.imports"
              @change="onImportsColor"
            />
          </div>
          <div class="graph-settings-color-row">
            <span class="graph-settings-color-label">
              <i class="graph-settings-line" :style="{ borderTopColor: effective.edge.references }" />
              {{ $t('graphView.edgeType.references') }}
            </span>
            <t-color-picker
              size="small"
              format="HEX"
              :enable-alpha="false"
              :swatch-colors="swatchColors"
              :model-value="effective.edge.references"
              @change="onReferencesColor"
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
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useTheme } from '@/composables/useTheme'
import type { GraphNodeSizeMode } from './model'
import { graphDefaultColors, type GraphDisplaySettings } from './settings'

defineOptions({ name: 'GraphSettingsPopover' })

const props = defineProps<{ display: GraphDisplaySettings }>()

const emit = defineEmits<{ (e: 'update:display', value: GraphDisplaySettings): void }>()

const popupVisible = ref(false)

function onPopupVisibleChange(next: boolean) {
  popupVisible.value = next
}

function closePopup() {
  popupVisible.value = false
}

function hasOpenColorPicker(): boolean {
  return [...document.querySelectorAll('.t-popup.t-color-picker')].some((el) => {
    const rect = el.getBoundingClientRect()
    return rect.width > 0 && rect.height > 0
  })
}

function closeOpenColorPicker() {
  const active = document.activeElement
  const trigger = active instanceof Element ? active.closest('.t-color-picker__trigger') : null
  if (trigger instanceof HTMLElement) {
    trigger.click()
    return
  }
  const anchor = document.querySelector('[data-testid="graph-settings-panel"] .graph-settings-row')
  anchor?.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
}

function onEscapeKey(event: KeyboardEvent) {
  if (hasOpenColorPicker()) {
    event.preventDefault()
    event.stopPropagation()
    closeOpenColorPicker()
    return
  }
  event.stopPropagation()
  closePopup()
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !popupVisible.value || !hasOpenColorPicker()) return
  const target = event.target
  if (target instanceof Element && target.closest('.t-popup.t-color-picker')) {
    event.preventDefault()
    event.stopPropagation()
    closeOpenColorPicker()
  }
}

onMounted(() => document.addEventListener('keydown', onDocumentKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onDocumentKeydown))

const { effectiveTheme } = useTheme()
const isDark = computed(() => effectiveTheme.value === 'dark')
const defaults = computed(() => graphDefaultColors(isDark.value))
const effective = computed(() => ({
  node: {
    code_file: props.display.nodeColors.code_file || defaults.value.node.code_file,
    doc: props.display.nodeColors.doc || defaults.value.node.doc,
    doc_section: props.display.nodeColors.doc_section || defaults.value.node.doc_section,
  },
  edge: {
    contains: props.display.edgeColors.contains || defaults.value.edge.contains,
    imports: props.display.edgeColors.imports || defaults.value.edge.imports,
    references: props.display.edgeColors.references || defaults.value.edge.references,
  },
}))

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
  ...Object.values(graphDefaultColors(false).node),
  ...Object.values(graphDefaultColors(false).edge),
  ...Object.values(graphDefaultColors(true).node),
  ...Object.values(graphDefaultColors(true).edge),
  '#8fa88b', '#6b655b', '#a48fa8', '#c9a876', '#b5200d',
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

function onContainsColor(v: unknown) {
  update({ edgeColors: { ...props.display.edgeColors, contains: normalizeHex(v) } })
}
function onImportsColor(v: unknown) {
  update({ edgeColors: { ...props.display.edgeColors, imports: normalizeHex(v) } })
}
function onReferencesColor(v: unknown) {
  update({ edgeColors: { ...props.display.edgeColors, references: normalizeHex(v) } })
}

const hasEdgeColorOverrides = computed(() => {
  const colors = props.display.edgeColors
  return !!(colors.contains || colors.imports || colors.references)
})

function resetEdgeColors() {
  update({ edgeColors: { contains: '', imports: '', references: '' } })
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

.graph-settings-line {
  width: 16px;
  height: 0;
  flex: none;
  border-top: 2px solid var(--graph-edge-contains, #a9a397);
}
</style>
