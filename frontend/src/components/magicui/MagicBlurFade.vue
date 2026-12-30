<script setup lang="ts">
import { useReactIsland } from './useReactIsland'

const props = withDefaults(defineProps<{
  text: string
  textClass?: string
  duration?: number
  delay?: number
  offset?: number
  direction?: 'up' | 'down' | 'left' | 'right'
  blur?: string
  color?: string
}>(), {
  textClass: '',
  duration: 0.4,
  delay: 0,
  offset: 6,
  direction: 'down',
  blur: '6px',
  color: 'inherit',
})

const { host, mounted } = useReactIsland(
  () => import('./BlurFade'),
  (react, mod, root) => {
    root.render(
      react.createElement(
        mod.BlurFade,
        {
          className: props.textClass,
          duration: props.duration,
          delay: props.delay,
          offset: props.offset,
          direction: props.direction,
          blur: props.blur,
          color: props.color,
        },
        props.text,
      ),
    )
  },
  () => [props.text, props.textClass, props.duration, props.delay, props.offset, props.direction, props.blur, props.color],
)
</script>

<template>
  <span class="magic-blur-host">
    <span v-if="!mounted" :class="props.textClass" :style="{ color: props.color }">{{ text }}</span>
    <span ref="host" />
  </span>
</template>
