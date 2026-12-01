<template>
  <div class="line-diff">
    <div v-if="showStats" class="line-diff__stats">
      <span class="line-diff__stat is-add">+{{ stats.add }}</span>
      <span class="line-diff__stat is-del">-{{ stats.del }}</span>
      <span v-if="stats.skip" class="line-diff__stat is-skip">{{ stats.skip }} 段已截断</span>
    </div>
    <div class="line-diff__body" :style="maxHeight ? { maxHeight } : undefined">
      <div
        v-for="(row, index) in lines"
        :key="index"
        class="line-diff__row"
        :class="`is-${row.type}`"
      >
        <span class="line-diff__sign" aria-hidden="true">{{ signOf(row.type) }}</span>
        <span class="line-diff__text">{{ row.text || ' ' }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

export interface LineDiffRow {
  type: 'same' | 'add' | 'del' | 'skip' | string
  text: string
}

const props = withDefaults(
  defineProps<{
    lines: LineDiffRow[]
    maxHeight?: string
    showStats?: boolean
  }>(),
  { maxHeight: '', showStats: true },
)

const stats = computed(() => {
  let add = 0
  let del = 0
  let skip = 0
  for (const row of props.lines) {
    if (row.type === 'add') add += 1
    else if (row.type === 'del') del += 1
    else if (row.type === 'skip') skip += 1
  }
  return { add, del, skip }
})

function signOf(type: string): string {
  if (type === 'add') return '+'
  if (type === 'del') return '-'
  if (type === 'skip') return '…'
  return ' '
}
</script>

<style lang="less" scoped>
.line-diff {
  display: flex;
  flex-direction: column;
  min-width: 0;
  border: 1px solid var(--td-component-stroke, #e7e7e7);
  border-radius: 4px;
  overflow: hidden;
}

.line-diff__stats {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--td-component-stroke, #e7e7e7);
  background: var(--td-bg-color-secondarycontainer, #f5f5f5);
  font-size: 12px;
}

.line-diff__stat.is-add {
  color: var(--td-success-color, #2e7d4f);
}

.line-diff__stat.is-del {
  color: var(--td-error-color, #b23b3b);
}

.line-diff__stat.is-skip {
  color: var(--td-text-color-placeholder, #8a8f99);
}

.line-diff__body {
  overflow: auto;
  font: 12px/1.6 var(--app-font-family-mono, ui-monospace, 'Cascadia Code', Consolas, monospace);
}

.line-diff__row {
  display: flex;
  min-width: 0;
}

.line-diff__row.is-add {
  background: color-mix(in srgb, #2e7d4f 10%, transparent);
}

.line-diff__row.is-del {
  background: color-mix(in srgb, #b23b3b 10%, transparent);
}

.line-diff__row.is-skip {
  color: var(--td-text-color-placeholder, #8a8f99);
  font-style: italic;
}

.line-diff__sign {
  flex: none;
  width: 20px;
  padding: 0 4px;
  text-align: center;
  color: var(--td-text-color-placeholder, #8a8f99);
  user-select: none;
}

.line-diff__row.is-add .line-diff__sign {
  color: var(--td-success-color, #2e7d4f);
}

.line-diff__row.is-del .line-diff__sign {
  color: var(--td-error-color, #b23b3b);
}

.line-diff__text {
  flex: 1;
  min-width: 0;
  padding-right: 10px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
