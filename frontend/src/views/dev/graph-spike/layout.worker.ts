/// <reference lib="webworker" />
import {
  forceCenter,
  forceLink,
  forceManyBody,
  forceSimulation,
  type Simulation,
  type SimulationLinkDatum,
  type SimulationNodeDatum,
} from 'd3-force'

interface InNode {
  id: string
  degree: number
}

interface InEdge {
  source: number
  target: number
  weight: number
}

interface InitMessage {
  type: 'init'
  nodes: InNode[]
  edges: InEdge[]
  width: number
  height: number
  seed: number
}

interface RestartMessage { type: 'restart'; seed: number }
interface RecycleMessage { type: 'recycle'; slot: number; buffer: ArrayBuffer }
interface StopMessage { type: 'stop' }

type WorkerMessage = InitMessage | RestartMessage | RecycleMessage | StopMessage

interface SimNode extends SimulationNodeDatum {
  index?: number
  degree: number
}

type SimEdge = SimulationLinkDatum<SimNode>

const ALPHA_MIN = 0.03
const EMIT_EVERY_TICKS = 2

let simulation: Simulation<SimNode, undefined> | null = null
let simNodes: SimNode[] = []
let simEdges: SimEdge[] = []
let running = false
let startedAt = 0
let tickCount = 0
let width = 1200
let height = 800
let lastSeed = 20261213

// Two buffers ping-pong between worker and main thread; a slot only becomes
// reusable after the main thread transfers it back. No per-tick allocation.
const buffers: Array<Float32Array | null> = [null, null]
let nextSlot = 0
let allocationCount = 0

function mulberry32(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

function resetBuffers(size: number) {
  buffers[0] = new Float32Array(size)
  buffers[1] = new Float32Array(size)
  allocationCount = 2
  nextSlot = 0
}

function emit(tick: number, settled: boolean): boolean {
  for (let attempt = 0; attempt < buffers.length; attempt++) {
    const slot = nextSlot
    nextSlot = (nextSlot + 1) % buffers.length
    const buffer = buffers[slot]
    if (!buffer) continue
    buffers[slot] = null
    for (let i = 0; i < simNodes.length; i++) {
      buffer[i * 2] = simNodes[i].x ?? 0
      buffer[i * 2 + 1] = simNodes[i].y ?? 0
    }
    const alpha = simulation?.alpha() ?? 0
    const payload = { type: 'tick', slot, positions: buffer, alpha, tick, settled, settleMs: settled ? performance.now() - startedAt : 0 }
    self.postMessage(payload, [buffer.buffer])
    return true
  }
  return false
}

function emitSettled(tick: number) {
  if (emit(tick, true)) return
  setTimeout(() => emitSettled(tick), 10)
}

function pump() {
  if (!simulation || !running) return
  const deadline = performance.now() + 6
  do {
    simulation.tick()
    tickCount++
    if (simulation.alpha() < ALPHA_MIN) {
      running = false
      emitSettled(tickCount)
      return
    }
  } while (performance.now() < deadline)

  if (tickCount % EMIT_EVERY_TICKS === 0) {
    // If both buffers are still held by the main thread, skip this emit and
    // let the next pump pick them up.
    emit(tickCount, false)
  }
  setTimeout(pump, 0)
}

function start(seed: number) {
  if (!simulation) return
  const rand = mulberry32(seed)
  const radius = Math.min(width, height) * 0.35
  simNodes.forEach((n, i) => {
    const angle = rand() * Math.PI * 2
    const r = Math.sqrt(rand()) * radius
    n.x = width / 2 + Math.cos(angle) * r
    n.y = height / 2 + Math.sin(angle) * r
    n.vx = 0
    n.vy = 0
  })
  simulation.alpha(1).restart()
  simulation.stop()
  tickCount = 0
  startedAt = performance.now()
  running = true
  setTimeout(pump, 0)
}

self.onmessage = (event: MessageEvent<WorkerMessage>) => {
  const msg = event.data
  if (msg.type === 'recycle') {
    buffers[msg.slot] = new Float32Array(msg.buffer)
    return
  }
  if (msg.type === 'stop') {
    running = false
    simulation?.stop()
    return
  }
  if (msg.type === 'restart') {
    lastSeed = msg.seed
    start(msg.seed)
    return
  }
  if (msg.type === 'init') {
    lastSeed = msg.seed
    width = msg.width
    height = msg.height
    simNodes = msg.nodes.map((n, index) => ({ index, degree: n.degree }))
    simEdges = msg.edges.map((e) => ({
      source: e.source,
      target: e.target,
      weight: e.weight,
    })) as SimEdge[]
    resetBuffers(simNodes.length * 2)
    simulation = forceSimulation<SimNode>(simNodes)
      .force('link', forceLink<SimNode, SimEdge>(simEdges).distance(40).strength(0.4))
      .force('charge', forceManyBody<SimNode>().strength(-30).distanceMax(250).theta(1.3))
      .force('center', forceCenter(width / 2, height / 2))
      .alphaMin(ALPHA_MIN)
      .alphaDecay(0.08)
      .stop()
    start(msg.seed)
    self.postMessage({ type: 'ready', allocationCount, lastSeed })
    return
  }
}

self.postMessage({ type: 'boot' })
