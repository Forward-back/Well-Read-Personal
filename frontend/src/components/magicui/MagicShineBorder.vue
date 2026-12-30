<script setup lang="ts">
import { useReactIsland } from './useReactIsland'

const props = withDefaults(defineProps<{
  borderWidth?: number
  duration?: number
  shineColor?: string | string[]
}>(), {
  borderWidth: 1,
  duration: 8,
  shineColor: 'var(--td-brand-color)',
})

const { host } = useReactIsland(
  () => import('./ShineBorder'),
  (react, mod, root) => {
    root.render(
      react.createElement(mod.ShineBorder, {
        borderWidth: props.borderWidth,
        duration: props.duration,
        shineColor: props.shineColor,
      }),
    )
  },
  () => [props.borderWidth, props.duration, props.shineColor],
)
</script>

<template>
  <span ref="host" class="magic-shine-host" aria-hidden="true" />
</template>
