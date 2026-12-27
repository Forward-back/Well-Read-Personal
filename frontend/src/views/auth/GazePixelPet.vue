<template>
  <svg
    class="gaze-pet"
    viewBox="0 0 9 3"
    preserveAspectRatio="none"
    shape-rendering="crispEdges"
    role="img"
    :aria-label="label"
    focusable="false"
  >
    <!-- Claude Code 三行半块字符： ▐▛███▜▌ / ▝▜█████▛▘ / ▘▘ ▝▝ -->
    <g class="gaze-pet__body">
      <rect x="1.5" y="0" width="0.5" height="1" />
      <rect x="2" y="0" width="1" height="0.5" /><rect x="2" y="0.5" width="0.5" height="0.5" />
      <rect x="3" y="0" width="1" height="1" /><rect x="4" y="0" width="1" height="1" /><rect x="5" y="0" width="1" height="1" />
      <rect x="6" y="0" width="1" height="0.5" /><rect x="6.5" y="0.5" width="0.5" height="0.5" />
      <rect x="7" y="0" width="0.5" height="1" />
      <rect x="2.5" y="0.5" width="0.5" height="0.5" /><rect x="6" y="0.5" width="0.5" height="0.5" />
      <rect x="0.5" y="1" width="0.5" height="0.5" />
      <rect x="1" y="1" width="1" height="0.5" /><rect x="1.5" y="1.5" width="0.5" height="0.5" />
      <rect x="2" y="1" width="1" height="1" /><rect x="3" y="1" width="1" height="1" /><rect x="4" y="1" width="1" height="1" /><rect x="5" y="1" width="1" height="1" /><rect x="6" y="1" width="1" height="1" />
      <rect x="7" y="1" width="1" height="0.5" /><rect x="7" y="1.5" width="0.5" height="0.5" />
      <rect x="8" y="1" width="0.5" height="0.5" />
      <rect x="2" y="2" width="0.5" height="0.5" /><rect x="3" y="2" width="0.5" height="0.5" />
      <rect x="5.5" y="2" width="0.5" height="0.5" /><rect x="6.5" y="2" width="0.5" height="0.5" />
    </g>
    <g class="gaze-pet__eyes">
      <rect x="2.5" y="0.5" width="0.5" height="0.5" />
      <rect x="6" y="0.5" width="0.5" height="0.5" />
    </g>
  </svg>
</template>

<script setup lang="ts">
withDefaults(defineProps<{ label?: string }>(), { label: 'Gaze' })
</script>

<style lang="less" scoped>
.gaze-pet {
  display: block;
  overflow: visible;

  &__body rect {
    fill: var(--lg-green, #07c05f);
  }

  &__eyes rect {
    fill: var(--lg-paper, #f7f5f0);
  }
}
</style>
