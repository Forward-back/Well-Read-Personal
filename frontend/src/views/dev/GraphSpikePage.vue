<template>
  <div class="spike-page">
    <header class="spike-bar">
      <strong>Graph Spike</strong>
      <span class="spike-sub">Pixi + d3-force worker + HTML labels</span>
      <div class="spike-actions">
        <button data-testid="load-2000" @click="loadGraph(2000, 4000)">2000 / 4000</button>
        <button data-testid="load-5000" @click="loadGraph(5000, 10000)">5000 / 10000</button>
        <button data-testid="fit" @click="renderer?.fitView()">Fit</button>
        <button data-testid="refresh-layout" @click="refreshLayout">Refresh layout</button>
        <label><input v-model="labelsEnabled" type="checkbox" @change="onLabelsToggle" /> 标签</label>
        <label><input v-model="edgesEnabled" type="checkbox" @change="onEdgesToggle" /> 边</label>
      </div>
    </header>
    <main class="spike-stage">
      <div
        ref="hostRef"
        class="spike-canvas"
        @pointerdown="handlePointerDown"
        @pointermove="handlePointerMovePan"
        @pointerup="handlePointerUp"
        @pointercancel="handlePointerUp"
        @pointerleave="handlePointerLeave"
        @wheel.prevent="handleWheel"
      />
      <div ref="labelsRef" class="spike-labels" />
      <div v-if="tooltip" class="spike-tooltip" :style="{ left: tooltip.x + 'px', top: tooltip.y + 'px' }">
        {{ tooltip.label }}
      </div>
    </main>
    <footer class="spike-stats" data-testid="stats">{{ statsLine }}</footer>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { GraphSpikeRenderer, readWebGLInfo, type HoverResult } from './graph-spike/renderer'
import { generateGraph, type SpikeGraph } from './graph-spike/synthetic'

interface WorkerTick {
  type: 'tick'
  slot: number
  positions: Float32Array
  alpha: number
  tick: number
  settled: boolean
  settleMs: number
}

interface WorkerReady {
  type: 'ready'
  allocationCount: number
  lastSeed: number
}

interface SpikeStats {
  nodeCount: number
  edgeCount: number
  seed: number
  settleMs: number
  wallMs: number
  allocations: number
  ticks: number
  applyCount: number
  simFps: number
  gpu: { renderer: string; vendor: string }
  metrics: Record<string, number>
  pan: { fps: number; frames: number; durationMs: number } | null
  zoom: { fps: number; frames: number; durationMs: number } | null
  hit: { avgMs: number; maxMs: number; p95Ms: number; samples: number } | null
  labels: { visible: number; maxLabels: number; updateMs: number }
  lastError: string
}

const hostRef = ref<HTMLElement | null>(null)
const labelsRef = ref<HTMLElement | null>(null)
const renderer = ref<GraphSpikeRenderer | null>(null)
const labelsEnabled = ref(true)
const edgesEnabled = ref(true)
const tooltip = ref<{ x: number; y: number; label: string } | null>(null)

const state = reactive({
  nodeCount: 0,
  edgeCount: 0,
  seed: 0,
  settleMs: 0,
  wallMs: 0,
  allocations: 0,
  ticks: 0,
  applyCount: 0,
  firstApplyAt: 0,
  lastApplyAt: 0,
  simFps: 0,
  pan: null as SpikeStats['pan'],
  zoom: null as SpikeStats['zoom'],
  hit: null as SpikeStats['hit'],
  metrics: {} as Record<string, number>,
  lastError: '',
})

const statsLine = computed(() => {
  const m = state.metrics
  return [
    `nodes ${state.nodeCount}`,
    `edges ${state.edgeCount}`,
    `settle ${state.settleMs.toFixed(0)}ms`,
    `wall ${state.wallMs.toFixed(0)}ms`,
    `ticks ${state.ticks}`,
    `alloc ${state.allocations}`,
    `apply ${(m.applyMs ?? 0).toFixed(2)}ms`,
    `edge ${(m.edgeMs ?? 0).toFixed(2)}ms`,
    `label ${(m.labelMs ?? 0).toFixed(2)}ms`,
    `quad ${(m.quadtreeMs ?? 0).toFixed(3)}ms`,
    `render ${(m.renderMs ?? 0).toFixed(2)}ms`,
    `visible ${(m.spritesVisible ?? 0)}`,
    state.pan ? `pan ${state.pan.fps.toFixed(0)}fps` : 'pan -',
    state.zoom ? `zoom ${state.zoom.fps.toFixed(0)}fps` : 'zoom -',
  ].join(' · ')
})

let worker: Worker | null = null
let graph: SpikeGraph | null = null
let hoverRaf = 0
let pendingHover: { x: number; y: number } | null = null
let settleResolvers: Array<(stats: SpikeStats) => void> = []

const gpu = readWebGLInfo()

function currentStats(): SpikeStats {
  const r = renderer.value
  return {
    nodeCount: state.nodeCount,
    edgeCount: state.edgeCount,
    seed: state.seed,
    settleMs: state.settleMs,
    wallMs: state.wallMs,
    allocations: state.allocations,
    ticks: state.ticks,
    applyCount: state.applyCount,
    simFps: state.simFps,
    gpu,
    metrics: { ...(r?.metrics ?? {}) },
    pan: state.pan ? { ...state.pan } : null,
    zoom: state.zoom ? { ...state.zoom } : null,
    hit: state.hit ? { ...state.hit } : null,
    labels: {
      visible: r?.metrics.labelsVisible ?? 0,
      maxLabels: r?.maxLabels ?? 0,
      updateMs: r?.metrics.labelMs ?? 0,
    },
    lastError: state.lastError,
  }
}

function snapshotMetrics() {
  const r = renderer.value
  if (!r) return
  state.metrics = {
    applyMs: r.metrics.applyMs,
    edgeMs: r.metrics.edgeMs,
    labelMs: r.metrics.labelMs,
    quadtreeMs: r.metrics.quadtreeMs,
    renderMs: r.metrics.renderMs,
    labelsVisible: r.metrics.labelsVisible,
    spritesVisible: r.metrics.spritesVisible,
  }
}

function createWorker(): Worker {
  const w = new Worker(new URL('./graph-spike/layout.worker.ts', import.meta.url), { type: 'module' })
  w.onmessage = (event: MessageEvent<WorkerReady | WorkerTick>) => {
    const msg = event.data
    if (msg.type === 'ready') {
      state.allocations = msg.allocationCount
      return
    }
    if (msg.type !== 'tick') return
    state.applyCount++
    const now = performance.now()
    if (!state.firstApplyAt) state.firstApplyAt = now
    state.lastApplyAt = now
    const elapsed = (state.lastApplyAt - state.firstApplyAt) / 1000
    if (elapsed > 0) state.simFps = state.applyCount / elapsed
    renderer.value?.applyPositions(msg.positions)
    snapshotMetrics()
    // return the buffer after the renderer has copied positions
    w.postMessage(
      { type: 'recycle', slot: msg.slot, buffer: msg.positions.buffer },
      [msg.positions.buffer],
    )
    if (msg.settled) {
      state.settleMs = msg.settleMs
      state.wallMs = now - loadStartedAt
      state.ticks = msg.tick
      renderer.value?.fitView()
      snapshotMetrics()
      const stats = currentStats()
      const resolvers = settleResolvers
      settleResolvers = []
      resolvers.forEach((resolve) => resolve(stats))
    }
  }
  w.onerror = (event) => {
    state.lastError = String(event.message || event)
  }
  return w
}

let loadStartedAt = 0

async function loadGraph(nodeCount: number, edgeCount: number): Promise<SpikeStats> {
  const r = renderer.value
  if (!r) throw new Error('renderer not ready')
  worker?.terminate()
  worker = createWorker()
  graph = generateGraph(nodeCount, edgeCount)
  state.nodeCount = graph.nodes.length
  state.edgeCount = graph.edges.length
  state.seed = 20261213
  state.settleMs = 0
  state.wallMs = 0
  state.ticks = 0
  state.applyCount = 0
  state.firstApplyAt = 0
  state.lastApplyAt = 0
  state.simFps = 0
  state.metrics = {}
  state.lastError = ''
  r.setGraph(graph)
  loadStartedAt = performance.now()
  const settled = new Promise<SpikeStats>((resolve) => settleResolvers.push(resolve))
  worker.postMessage({
    type: 'init',
    nodes: graph.nodes.map((node) => ({ id: node.id, degree: node.degree })),
    edges: graph.edges.map((edge) => ({ source: edge.source, target: edge.target, weight: edge.weight })),
    width: r.width,
    height: r.height,
    seed: state.seed,
  })
  return settled
}

function refreshLayout(): Promise<SpikeStats> {
  if (!worker || !graph) return Promise.resolve(currentStats())
  state.seed = Math.floor(Math.random() * 1000000)
  state.settleMs = 0
  state.wallMs = 0
  state.applyCount = 0
  state.firstApplyAt = 0
  state.lastApplyAt = 0
  loadStartedAt = performance.now()
  const settled = new Promise<SpikeStats>((resolve) => settleResolvers.push(resolve))
  worker.postMessage({ type: 'restart', seed: state.seed })
  return settled
}

async function panBenchmark(durationMs = 3000): Promise<SpikeStats['pan']> {
  const r = renderer.value
  if (!r) return null
  const start = performance.now()
  let frames = 0
  await new Promise<void>((resolve) => {
    const step = (now: number) => {
      frames++
      r.panBy(2.5, 1.2)
      if (now - start < durationMs) {
        requestAnimationFrame(step)
      } else {
        resolve()
      }
    }
    requestAnimationFrame(step)
  })
  const actual = performance.now() - start
  state.pan = { fps: frames / (actual / 1000), frames, durationMs: actual }
  return { ...state.pan }
}

async function zoomBenchmark(durationMs = 2000): Promise<SpikeStats['zoom']> {
  const r = renderer.value
  if (!r) return null
  const start = performance.now()
  let frames = 0
  await new Promise<void>((resolve) => {
    const step = (now: number) => {
      frames++
      const phase = (now - start) / 300
      const factor = 1 + Math.sin(phase) * 0.08
      r.zoomAt(r.width / 2, r.height / 2, factor)
      if (now - start < durationMs) {
        requestAnimationFrame(step)
      } else {
        resolve()
      }
    }
    requestAnimationFrame(step)
  })
  const actual = performance.now() - start
  state.zoom = { fps: frames / (actual / 1000), frames, durationMs: actual }
  return { ...state.zoom }
}

function hitBenchmark(samples = 2000): SpikeStats['hit'] {
  const r = renderer.value
  if (!r) return null
  const times: number[] = []
  for (let i = 0; i < samples; i++) {
    const x = Math.random() * r.width
    const y = Math.random() * r.height
    const start = performance.now()
    r.hitTest(x, y)
    times.push(performance.now() - start)
  }
  times.sort((a, b) => a - b)
  const total = times.reduce((sum, value) => sum + value, 0)
  state.hit = {
    avgMs: total / times.length,
    maxMs: times[times.length - 1] ?? 0,
    p95Ms: times[Math.floor(times.length * 0.95)] ?? 0,
    samples,
  }
  return { ...state.hit }
}

function labelBenchmark(): number {
  const r = renderer.value
  if (!r) return 0
  const times: number[] = []
  for (let i = 0; i < 20; i++) times.push(r.measureLabels())
  times.sort((a, b) => a - b)
  const avg = times.reduce((sum, value) => sum + value, 0) / times.length
  snapshotMetrics()
  return avg
}

function setLabelsEnabled(enabled: boolean) {
  labelsEnabled.value = enabled
  renderer.value?.setLabelsEnabled(enabled)
  snapshotMetrics()
}

function setEdgesEnabled(enabled: boolean) {
  edgesEnabled.value = enabled
  renderer.value?.setEdgesEnabled(enabled)
  snapshotMetrics()
}

function onLabelsToggle() {
  setLabelsEnabled(labelsEnabled.value)
}

function onEdgesToggle() {
  setEdgesEnabled(edgesEnabled.value)
}

function handlePointerMove(event: PointerEvent) {
  pendingHover = { x: event.offsetX, y: event.offsetY }
  if (hoverRaf) return
  hoverRaf = requestAnimationFrame(() => {
    hoverRaf = 0
    const point = pendingHover
    const r = renderer.value
    if (!point || !r) return
    const hit: HoverResult | null = r.hitTest(point.x, point.y)
    if (hit) {
      r.setHovered(hit.index)
      tooltip.value = {
        x: point.x + 12,
        y: point.y + 12,
        label: `${hit.node.label} · degree ${hit.node.degree}`,
      }
    } else {
      r.setHovered(null)
      tooltip.value = null
    }
  })
}

let dragging = false
let dragLast = { x: 0, y: 0 }

function handlePointerDown(event: PointerEvent) {
  dragging = true
  dragLast = { x: event.clientX, y: event.clientY }
  ;(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)
}

function handlePointerMovePan(event: PointerEvent) {
  if (!dragging) {
    handlePointerMove(event)
    return
  }
  const dx = event.clientX - dragLast.x
  const dy = event.clientY - dragLast.y
  dragLast = { x: event.clientX, y: event.clientY }
  renderer.value?.panBy(dx, dy)
}

function handlePointerUp(event: PointerEvent) {
  dragging = false
  const target = event.currentTarget as HTMLElement
  try {
    target.releasePointerCapture?.(event.pointerId)
  } catch {
    // pointer was not captured (e.g. pointerleave); nothing to release
  }
}

function handlePointerLeave() {
  dragging = false
  renderer.value?.setHovered(null)
  tooltip.value = null
}

function handleWheel(event: WheelEvent) {
  event.preventDefault()
  const rect = (event.currentTarget as HTMLElement).getBoundingClientRect()
  const factor = Math.exp(-event.deltaY * 0.0015)
  renderer.value?.zoomAt(event.clientX - rect.left, event.clientY - rect.top, factor)
}

declare global {
  interface Window {
    __graphSpike?: Record<string, unknown>
  }
}

onMounted(async () => {
  const r = new GraphSpikeRenderer()
  await r.init(hostRef.value!, labelsRef.value!)
  renderer.value = r
  await loadGraph(2000, 4000)
  window.__graphSpike = {
    load: (nodes: number, edges: number) => loadGraph(nodes, edges),
    refreshLayout,
    panBenchmark,
    zoomBenchmark,
    hitBenchmark,
    labelBenchmark,
    setLabelsEnabled,
    setEdgesEnabled,
    fit: () => renderer.value?.fitView(),
    stats: currentStats,
  }
})

onBeforeUnmount(() => {
  worker?.terminate()
  cancelAnimationFrame(hoverRaf)
  renderer.value?.destroy()
  delete window.__graphSpike
})
</script>

<style scoped>
.spike-page {
  position: fixed;
  inset: 0;
  display: flex;
  flex-direction: column;
  background: #fbf9f5;
  color: #292929;
  font-family: ui-sans-serif, system-ui, sans-serif;
}
.spike-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  border-bottom: 1px solid #e6e1d7;
  font-size: 13px;
}
.spike-sub { color: #7a746a; }
.spike-actions { margin-left: auto; display: flex; gap: 10px; align-items: center; }
.spike-actions button { padding: 4px 10px; border: 1px solid #d8d2c6; background: #fff; border-radius: 6px; cursor: pointer; }
.spike-actions label { display: flex; align-items: center; gap: 4px; }
.spike-stage { position: relative; flex: 1; min-height: 0; }
.spike-canvas { position: absolute; inset: 0; cursor: grab; }
.spike-canvas:active { cursor: grabbing; }
.spike-labels { position: absolute; inset: 0; overflow: hidden; pointer-events: none; }
.spike-labels :deep(.graph-spike-label) {
  position: absolute;
  left: 0;
  top: 0;
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: 1px 4px;
  font-size: 12px;
  line-height: 16px;
  color: #3a352d;
  background: rgba(251, 249, 245, 0.86);
  border-radius: 3px;
  white-space: nowrap;
  will-change: transform;
}
.spike-tooltip {
  position: absolute;
  padding: 3px 6px;
  font-size: 12px;
  background: #292929;
  color: #fff;
  border-radius: 4px;
  pointer-events: none;
  white-space: nowrap;
}
.spike-stats {
  padding: 8px 16px;
  border-top: 1px solid #e6e1d7;
  font-size: 12px;
  color: #5f5a51;
  font-variant-numeric: tabular-nums;
}
</style>
