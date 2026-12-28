<template>
  <div class="graph-canvas-shell">
    <div
      ref="hostRef"
      class="graph-canvas-host"
      data-testid="graph-canvas"
      tabindex="0"
      :aria-label="$t('graphView.canvas.ariaLabel')"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
      @pointerleave="onPointerLeave"
      @wheel.prevent="onWheel"
      @dblclick="onDoubleClick"
      @keydown="onKeydown"
    />
    <div ref="labelsRef" class="graph-labels-layer" />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import type { KnowledgeGraphEdge, KnowledgeGraphNode } from '@/api/knowledge-base/graph'
import { GraphRenderer, resolveGraphTheme, type GraphHit } from './renderer'
import type { GraphDisplaySettings } from './settings'
import { GRAPH_MAX_SCALE, GRAPH_MIN_SCALE } from './model'

defineOptions({ name: 'GraphCanvas' })

const { t } = useI18n()

const emit = defineEmits<{
  (e: 'ready'): void
  (e: 'hover', id: string | null): void
  (e: 'select', id: string): void
  (e: 'open', id: string): void
  (e: 'clear'): void
  (e: 'dragStart', payload: { id: string; x: number; y: number }): void
  (e: 'dragMove', payload: { id: string; x: number; y: number }): void
  (e: 'dragEnd', payload: { id: string }): void
  (e: 'contextLost'): void
  (e: 'contextRestored'): void
}>()

const hostRef = ref<HTMLElement | null>(null)
const labelsRef = ref<HTMLElement | null>(null)
const renderer = shallowRef<GraphRenderer | null>(null)

let pointers = new Map<number, { x: number; y: number }>()
let mode: 'idle' | 'pan' | 'pendingNode' | 'dragNode' | 'pinch' = 'idle'
let panLast = { x: 0, y: 0 }
let panStart = { x: 0, y: 0 }
let panMoved = false
let pendingNode: { id: string; index: number; x: number; y: number } | null = null
let dragNodeId: string | null = null
let hoveredId: string | null = null
let pinchStart: { dist: number; midX: number; midY: number; tx: number; ty: number; scale: number } | null = null

function localPoint(e: PointerEvent | WheelEvent | MouseEvent): { x: number; y: number } {
  const rect = hostRef.value!.getBoundingClientRect()
  return { x: e.clientX - rect.left, y: e.clientY - rect.top }
}

function onContextLost(event: Event) {
  event.preventDefault()
  emit('contextLost')
}

function onContextRestored() {
  renderer.value?.render()
  emit('contextRestored')
}

function onPointerDown(e: PointerEvent) {
  if (e.pointerType === 'mouse' && e.button !== 0) return
  const r = renderer.value
  if (!r) return
  hostRef.value?.focus({ preventScroll: true })
  const point = localPoint(e)
  pointers.set(e.pointerId, point)
  try {
    hostRef.value?.setPointerCapture(e.pointerId)
  } catch {
    // capture is best effort (e.g. synthetic events)
  }
  if (pointers.size === 2) {
    const points = [...pointers.values()]
    const [a, b] = points as [{ x: number; y: number }, { x: number; y: number }]
    pinchStart = {
      dist: Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)),
      midX: (a.x + b.x) / 2,
      midY: (a.y + b.y) / 2,
      tx: r.tx,
      ty: r.ty,
      scale: r.scale,
    }
    if (mode === 'dragNode' && dragNodeId) {
      const id = dragNodeId
      dragNodeId = null
      r.endNodeDrag()
      emit('dragEnd', { id })
    }
    mode = 'pinch'
    pendingNode = null
    return
  }
  if (pointers.size > 2) return
  const hit: GraphHit | null = r.hitTest(point.x, point.y)
  if (hit) {
    mode = 'pendingNode'
    pendingNode = { id: hit.node.id, index: hit.index, x: point.x, y: point.y }
  } else {
    mode = 'pan'
    panLast = point
    panStart = point
    panMoved = false
  }
}

function onPointerMove(e: PointerEvent) {
  const r = renderer.value
  if (!r) return
  const point = localPoint(e)
  if (pointers.has(e.pointerId)) pointers.set(e.pointerId, point)

  if (mode === 'pinch' && pinchStart && pointers.size >= 2) {
    const points = [...pointers.values()]
    const [a, b] = points as [{ x: number; y: number }, { x: number; y: number }]
    const dist = Math.max(1, Math.hypot(a.x - b.x, a.y - b.y))
    const midX = (a.x + b.x) / 2
    const midY = (a.y + b.y) / 2
    const nextScale = Math.max(GRAPH_MIN_SCALE, Math.min(GRAPH_MAX_SCALE, pinchStart.scale * (dist / pinchStart.dist)))
    const wx = (pinchStart.midX - pinchStart.tx) / pinchStart.scale
    const wy = (pinchStart.midY - pinchStart.ty) / pinchStart.scale
    r.setCamera(midX - wx * nextScale, midY - wy * nextScale, nextScale)
    return
  }

  if (mode === 'pendingNode' && pendingNode) {
    if (Math.hypot(point.x - pendingNode.x, point.y - pendingNode.y) > 4) {
      mode = 'dragNode'
      dragNodeId = pendingNode.id
      r.beginNodeDrag(pendingNode.index)
      const world = r.screenToWorld(point.x, point.y)
      emit('dragStart', { id: dragNodeId, x: world.x, y: world.y })
      pendingNode = null
    }
    return
  }

  if (mode === 'dragNode' && dragNodeId) {
    const world = r.screenToWorld(point.x, point.y)
    r.moveDraggedNode(world.x, world.y)
    emit('dragMove', { id: dragNodeId, x: world.x, y: world.y })
    return
  }

  if (mode === 'pan') {
    const dx = point.x - panLast.x
    const dy = point.y - panLast.y
    if (!panMoved && Math.hypot(point.x - panStart.x, point.y - panStart.y) > 4) {
      panMoved = true
    }
    panLast = point
    r.panBy(dx, dy)
    return
  }

  if (mode === 'idle' && e.pointerType !== 'touch') {
    const hit = r.hitTest(point.x, point.y)
    const nextId = hit?.node.id ?? null
    if (nextId !== hoveredId) {
      hoveredId = nextId
      emit('hover', nextId)
    }
  }
}

function onPointerUp(e: PointerEvent) {
  const r = renderer.value
  pointers.delete(e.pointerId)
  try {
    hostRef.value?.releasePointerCapture(e.pointerId)
  } catch {
    // pointer was not captured; nothing to release
  }
  if (mode === 'pinch') {
    if (pointers.size < 2) {
      mode = 'idle'
      pinchStart = null
    }
    return
  }
  if (mode === 'pendingNode' && pendingNode) {
    const id = pendingNode.id
    pendingNode = null
    mode = 'idle'
    emit('select', id)
    return
  }
  if (mode === 'dragNode' && dragNodeId) {
    const id = dragNodeId
    if (r) {
      const point = localPoint(e)
      const world = r.screenToWorld(point.x, point.y)
      r.moveDraggedNode(world.x, world.y)
      emit('dragMove', { id, x: world.x, y: world.y })
    }
    dragNodeId = null
    r?.endNodeDrag()
    mode = 'idle'
    emit('dragEnd', { id })
    return
  }
  if (mode === 'pan') {
    mode = 'idle'
    if (!panMoved) emit('clear')
  }
}

function onPointerLeave() {
  if (mode !== 'idle') return
  if (hoveredId != null) {
    hoveredId = null
    emit('hover', null)
  }
}

function onWheel(e: WheelEvent) {
  const r = renderer.value
  if (!r) return
  const point = localPoint(e)
  const factor = Math.exp(-e.deltaY * 0.0015)
  r.zoomAt(point.x, point.y, factor)
}

function onDoubleClick(e: MouseEvent) {
  const r = renderer.value
  if (!r) return
  const point = localPoint(e)
  const hit = r.hitTest(point.x, point.y)
  if (hit) emit('open', hit.node.id)
}

function onKeydown(e: KeyboardEvent) {
  const r = renderer.value
  if (!r) return
  if (e.key === 'Tab') {
    const order = r.focusOrder()
    if (!order.length) return
    e.preventDefault()
    const current = hoveredId ? order.indexOf(hoveredId) : -1
    const delta = e.shiftKey ? -1 : 1
    const nextIndex = current < 0 ? 0 : (current + delta + order.length) % order.length
    const nextId = order[nextIndex]!
    hoveredId = nextId
    emit('hover', nextId)
    r.centerOnNode(nextId, Math.min(1, Math.max(r.scale, 0.6)))
    return
  }
  if (e.key === 'Enter') {
    if (hoveredId) {
      e.preventDefault()
      emit('open', hoveredId)
    }
    return
  }
  if (e.key === 'Escape') {
    if (hoveredId) {
      hoveredId = null
      emit('hover', null)
    }
    emit('clear')
  }
}

function getSize(): { width: number; height: number } {
  return {
    width: hostRef.value?.clientWidth ?? 0,
    height: hostRef.value?.clientHeight ?? 0,
  }
}

function setData(nodes: KnowledgeGraphNode[], edges: KnowledgeGraphEdge[], seed: number): void {
  renderer.value?.setData(nodes, edges, seed)
}

function applyPositions(buffer: Float32Array, settled: boolean): void {
  renderer.value?.applyPositions(buffer, settled)
}

function setVisibility(visibleNodeIds: Set<string>): void {
  renderer.value?.setVisibility(visibleNodeIds)
}

function setState(patch: Parameters<GraphRenderer['setState']>[0]): void {
  renderer.value?.setState(patch)
}

function setDisplay(display: GraphDisplaySettings): void {
  renderer.value?.setDisplay(display)
}

function applyTheme(): void {
  if (!renderer.value || !hostRef.value) return
  renderer.value.setTheme(resolveGraphTheme(hostRef.value))
}

function fitView(): void {
  renderer.value?.fitView()
}

function centerOnNode(id: string, minScale?: number): void {
  renderer.value?.centerOnNode(id, minScale)
}

function focusCanvas(): void {
  hostRef.value?.focus({ preventScroll: true })
}

function nodePosition(id: string): { x: number; y: number } | null {
  return renderer.value?.screenPosition(id) ?? null
}

function viewportCenter(): { x: number; y: number } | null {
  const r = renderer.value
  return r ? { x: r.width / 2, y: r.height / 2 } : null
}

function getMetrics(): Record<string, number> | null {
  return renderer.value ? { ...renderer.value.debugMetrics } : null
}

function getCamera(): Record<string, number> | null {
  const r = renderer.value
  return r ? { tx: r.tx, ty: r.ty, scale: r.scale, width: r.width, height: r.height } : null
}

function resetInteraction(): void {
  hoveredId = null
  pendingNode = null
  mode = 'idle'
  pointers = new Map()
}

defineExpose({
  getSize,
  setData,
  applyPositions,
  setVisibility,
  setState,
  setDisplay,
  applyTheme,
  fitView,
  centerOnNode,
  focusCanvas,
  nodePosition,
  viewportCenter,
  getMetrics,
  getCamera,
  resetInteraction,
})

onMounted(async () => {
  const host = hostRef.value
  const labels = labelsRef.value
  if (!host || !labels) return
  const r = new GraphRenderer()
  await r.init(host, labels)
  renderer.value = r
  r.canvas?.addEventListener('webglcontextlost', onContextLost, false)
  r.canvas?.addEventListener('webglcontextrestored', onContextRestored, false)
  emit('ready')
})

onBeforeUnmount(() => {
  const r = renderer.value
  if (r?.canvas) {
    r.canvas.removeEventListener('webglcontextlost', onContextLost, false)
    r.canvas.removeEventListener('webglcontextrestored', onContextRestored, false)
  }
  renderer.value?.destroy()
  renderer.value = null
})
</script>

<style scoped>
.graph-canvas-shell {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: transparent;
  border: none;
}

.graph-canvas-host {
  position: absolute;
  inset: 0;
  outline: none;
  cursor: grab;
  touch-action: none;
}

.graph-canvas-host:active {
  cursor: grabbing;
}

.graph-canvas-host:focus-visible {
  box-shadow: inset 0 0 0 2px var(--w-page-accent, #07c05f);
}

.graph-labels-layer {
  position: absolute;
  inset: 0;
  overflow: hidden;
  pointer-events: none;
}

.graph-labels-layer :deep(.graph-label) {
  position: absolute;
  top: 0;
  left: 0;
  max-width: 180px;
  overflow: hidden;
  padding: 1px 4px;
  font-size: 12px;
  line-height: 16px;
  color: var(--graph-label-fg, #3a352d);
  white-space: nowrap;
  text-overflow: ellipsis;
  will-change: transform;
}

.graph-labels-layer :deep(.graph-label--doc_section) {
  font-size: 11px;
  color: var(--graph-label-muted, #6b655b);
}

.graph-labels-layer :deep(.graph-label--code_file) {
  font-family: var(--app-font-family-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
}
</style>
