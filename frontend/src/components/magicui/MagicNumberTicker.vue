<script setup lang="ts">
import { computed, ref } from 'vue'
import { useReactIsland } from './useReactIsland'
import { formatNumber } from './utils'

const props = withDefaults(defineProps<{
  value: number
  startValue?: number
  direction?: 'up' | 'down'
  delay?: number
  decimalPlaces?: number
  color?: string
  textClass?: string
}>(), {
  startValue: 0,
  direction: 'up',
  delay: 0,
  decimalPlaces: 0,
  color: 'var(--td-brand-color)',
  textClass: '',
})

const reduceMotion = ref(
  typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches,
)

const fallbackText = computed(() => {
  const finalValue = props.direction === 'down' ? props.startValue : props.value
  const initialValue = props.direction === 'down' ? props.value : props.startValue
  return formatNumber(reduceMotion.value ? finalValue : initialValue, props.decimalPlaces)
})

const fallbackStyle = computed<Record<string, string>>(() => ({ color: props.color }))

const { host, mounted } = useReactIsland(
  () => import('./NumberTicker'),
  (react, mod, root) => {
    root.render(
      react.createElement(mod.NumberTicker, {
        value: props.value,
        startValue: props.startValue,
        direction: props.direction,
        delay: props.delay,
        decimalPlaces: props.decimalPlaces,
        color: props.color,
        className: props.textClass,
      }),
    )
  },
  () => [props.value, props.startValue, props.direction, props.delay, props.decimalPlaces, props.color, props.textClass],
)
</script>

<template>
  <span class="magic-number-host">
    <span v-if="!mounted" :class="props.textClass" :style="fallbackStyle">{{ fallbackText }}</span>
    <span ref="host" />
  </span>
</template>
