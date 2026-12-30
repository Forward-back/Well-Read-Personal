<script setup lang="ts">
import { useReactIsland } from './useReactIsland'

const props = withDefaults(defineProps<{
  size?: number
  duration?: number
  delay?: number
  colorFrom?: string
  colorTo?: string
  borderWidth?: number
  reverse?: boolean
  initialOffset?: number
}>(), {
  size: 50,
  duration: 6,
  delay: 0,
  colorFrom: 'var(--td-brand-color)',
  colorTo: 'var(--td-brand-color)',
  borderWidth: 1,
  reverse: false,
  initialOffset: 0,
})

const { host } = useReactIsland(
  () => import('./BorderBeam'),
  (react, mod, root) => {
    root.render(
      react.createElement(mod.BorderBeam, {
        size: props.size,
        duration: props.duration,
        delay: props.delay,
        colorFrom: props.colorFrom,
        colorTo: props.colorTo,
        borderWidth: props.borderWidth,
        reverse: props.reverse,
        initialOffset: props.initialOffset,
      }),
    )
  },
  () => [props.size, props.duration, props.delay, props.colorFrom, props.colorTo, props.borderWidth, props.reverse, props.initialOffset],
)
</script>

<template>
  <span ref="host" class="magic-beam-host" aria-hidden="true" />
</template>
