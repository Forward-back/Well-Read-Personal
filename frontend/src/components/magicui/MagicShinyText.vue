<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  text: string
  shimmerWidth?: number
  color?: string
  baseColor?: string
  textClass?: string
}>(), {
  shimmerWidth: 100,
  color: 'var(--td-brand-color)',
  baseColor: 'var(--td-text-color-placeholder)',
  textClass: '',
})

const shinyStyle = computed<Record<string, string>>(() => ({
  '--shiny-width': `${props.shimmerWidth}px`,
  '--wr-shiny-base': props.baseColor,
  '--wr-shiny-color': props.color,
}))
</script>

<template>
  <span :class="['wr-shiny-text', props.textClass]" :style="shinyStyle">{{ text }}</span>
</template>
