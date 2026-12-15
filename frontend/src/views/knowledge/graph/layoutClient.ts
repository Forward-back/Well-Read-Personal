import {
  forceCenter,
  forceCollide,
  forceLink,
  forceManyBody,
  forceSimulation,
  type ForceCenter,
  type Simulation,
  type SimulationLinkDatum,
  type SimulationNodeDatum,
} from 'd3-force'
import {
  mulberry32,
  type LayoutEdgeInput,
  type LayoutNodeInput,
  type LayoutTick,
  type LayoutWorkerEvent,
  type LayoutWorkerMessage,
} from './layoutMessages'

const ALPHA_MIN = 0.03
const ALPHA_DECAY = 0.08
const EMIT_EVERY_TICKS = 2
const INSTANT_MAX_TICKS = 400
const DRAG_ALPHA_TARGET = 0.3

export interface GraphLayoutClientOptions {
  onTick: (tick: LayoutTick) => void
  onReady?: (info: { allocationCount: number; fallback: boolean }) => void
  onError?: (message: string) => void
}

interface FallbackNode extends SimulationNodeDatum {
  id: string
  degree: number
  rad?: number
}

type FallbackEdge = SimulationLinkDatum<FallbackNode>

class MainThreadLayout {
  private simulation: Simulation<FallbackNode, undefined> | null = null
  private centerForce: ForceCenter<FallbackNode> | null = null
  private nodes: FallbackNode[] = []
  private indexById = new Map<string, number>()
  private running = false
  private warmPaced = false
  private heldDragId: string | null = null
  private tickCount = 0
  private startedAt = 0
  private timer: ReturnType<typeof setTimeout> | null = null
  private width = 1200
  private height = 800

  constructor(
    private onTick: (tick: LayoutTick) => void,
    private onError: (message: string) => void,
  ) {}

  init(
    nodes: LayoutNodeInput[],
    edges: LayoutEdgeInput[],
    width: number,
    height: number,
    seed: number,
    instant: boolean,
    collide: boolean,
  ) {
    this.width = Math.max(1, width)
    this.height = Math.max(1, height)
    this.nodes = nodes.map((node) => ({
      id: node.id,
      degree: node.degree,
      rad: Math.min(13, 4 + Math.log2(node.degree + 1) * 1.4) + 3,
    }))
    this.indexById = new Map(this.nodes.map((node, index) => [node.id, index]))
    const simEdges = edges.map((edge) => ({
      source: edge.source,
      target: edge.target,
      weight: edge.weight,
    })) as FallbackEdge[]
    this.centerForce = forceCenter<FallbackNode>(this.width / 2, this.height / 2)
    this.simulation = forceSimulation<FallbackNode>(this.nodes)
      .force('link', forceLink<FallbackNode, FallbackEdge>(simEdges).distance(40).strength(0.4))
      .force('charge', forceManyBody<FallbackNode>().strength(-30).distanceMax(250).theta(1.3))
      .force('center', this.centerForce)
      .alphaMin(ALPHA_MIN)
      .alphaDecay(ALPHA_DECAY)
      .stop()
    if (collide) {
      this.simulation.force(
        'collide',
        forceCollide<FallbackNode>((d) => d.rad ?? 8)
          .strength(0.9)
          .iterations(1),
      )
    }
    this.start(seed, instant)
  }

  start(seed: number, instant: boolean) {
    if (!this.simulation) return
    if (this.timer) {
      clearTimeout(this.timer)
      this.timer = null
    }
    const rand = mulberry32(seed)
    const radius = Math.min(this.width, this.height) * 0.35
    this.nodes.forEach((node) => {
      node.fx = null
      node.fy = null
      const angle = rand() * Math.PI * 2
      const r = Math.sqrt(rand()) * radius
      node.x = this.width / 2 + Math.cos(angle) * r
      node.y = this.height / 2 + Math.sin(angle) * r
      node.vx = 0
      node.vy = 0
    })
    this.simulation.alphaTarget(0).alpha(1).restart()
    this.simulation.stop()
    this.tickCount = 0
    this.startedAt = performance.now()
    this.warmPaced = false
    this.heldDragId = null
    if (instant) {
      let guard = 0
      while (this.simulation.alpha() >= ALPHA_MIN && guard < INSTANT_MAX_TICKS) {
        this.simulation.tick()
        this.tickCount++
        guard++
      }
      this.running = false
      this.emit(true)
      return
    }
    this.running = true
    this.timer = setTimeout(this.pump, 0)
  }

  private clearHeldPin() {
    if (!this.heldDragId) return
    const index = this.indexById.get(this.heldDragId)
    const node = index != null ? this.nodes[index] : null
    if (node) {
      node.fx = null
      node.fy = null
    }
    this.heldDragId = null
  }

  private emit(settled: boolean) {
    if (settled) this.clearHeldPin()
    const positions = new Float32Array(this.nodes.length * 2)
    for (let i = 0; i < this.nodes.length; i++) {
      positions[i * 2] = this.nodes[i]!.x ?? 0
      positions[i * 2 + 1] = this.nodes[i]!.y ?? 0
    }
    this.onTick({
      positions,
      alpha: this.simulation?.alpha() ?? 0,
      tick: this.tickCount,
      settled,
      settleMs: settled ? performance.now() - this.startedAt : 0,
    })
  }

  private pump = () => {
    this.timer = null
    if (!this.simulation || !this.running) return
    try {
      if (this.warmPaced) {
        this.simulation.tick()
        this.tickCount++
        if (this.simulation.alpha() < ALPHA_MIN) {
          this.running = false
          this.warmPaced = false
          this.emit(true)
          return
        }
        this.emit(false)
        this.timer = setTimeout(this.pump, 10)
        return
      }
      const deadline = performance.now() + 6
      do {
        this.simulation.tick()
        this.tickCount++
        if (this.simulation.alpha() < ALPHA_MIN) {
          this.running = false
          this.emit(true)
          return
        }
      } while (performance.now() < deadline)
      if (this.tickCount % EMIT_EVERY_TICKS === 0) this.emit(false)
      this.timer = setTimeout(this.pump, 0)
    } catch (err) {
      this.running = false
      this.onError(err instanceof Error ? err.message : String(err))
    }
  }

  pin(id: string, x: number, y: number) {
    const index = this.indexById.get(id)
    const node = index != null ? this.nodes[index] : null
    if (!node || !this.simulation) return
    if (this.heldDragId && this.heldDragId !== id) {
      const prevIndex = this.indexById.get(this.heldDragId)
      const prev = prevIndex != null ? this.nodes[prevIndex] : null
      if (prev) {
        if (typeof prev.fx === 'number' && typeof prev.fy === 'number') {
          prev.x = prev.fx
          prev.y = prev.fy
        }
        prev.fx = null
        prev.fy = null
      }
    }
    this.heldDragId = id
    node.fx = x
    node.fy = y
    if (!this.running) {
      if (this.timer) {
        clearTimeout(this.timer)
        this.timer = null
      }
      this.simulation
        .alphaTarget(DRAG_ALPHA_TARGET)
        .alpha(Math.max(this.simulation.alpha(), DRAG_ALPHA_TARGET))
        .restart()
      this.simulation.stop()
      this.tickCount = 0
      this.startedAt = performance.now()
      this.running = true
      this.warmPaced = true
      this.timer = setTimeout(this.pump, 0)
    }
  }

  release(id: string) {
    const index = this.indexById.get(id)
    const node = index != null ? this.nodes[index] : null
    if (node) {
      if (typeof node.fx === 'number' && typeof node.fy === 'number') {
        node.x = node.fx
        node.y = node.fy
      }
      node.vx = 0
      node.vy = 0
      this.heldDragId = id
    }
    if (this.simulation) {
      this.simulation.alphaTarget(0)
      this.startedAt = performance.now()
      if (!this.running && this.simulation.alpha() >= ALPHA_MIN) {
        this.tickCount = 0
        this.running = true
        this.warmPaced = true
        this.timer = setTimeout(this.pump, 0)
      }
    }
  }

  resize(width: number, height: number) {
    this.width = Math.max(1, width)
    this.height = Math.max(1, height)
    this.centerForce?.x(this.width / 2).y(this.height / 2)
  }

  stop() {
    this.running = false
    if (this.timer) {
      clearTimeout(this.timer)
      this.timer = null
    }
    this.simulation?.stop()
  }

  destroy() {
    this.stop()
    this.simulation = null
    this.nodes = []
  }
}

/**
 * Drives the d3-force layout in a Web Worker with double-buffered position
 * transfers. Falls back to main-thread simulation if the Worker cannot start
 * or reports an error.
 */
export class GraphLayoutClient {
  private worker: Worker | null = null
  private fallback: MainThreadLayout | null = null
  private lastInit: {
    nodes: LayoutNodeInput[]
    edges: LayoutEdgeInput[]
    width: number
    height: number
    seed: number
    instant: boolean
    collide: boolean
  } | null = null

  constructor(private options: GraphLayoutClientOptions) {}

  /** Create the worker ahead of the first dataset so module boot overlaps the API fetch. */
  prewarm(): void {
    if (this.worker || this.fallback || typeof Worker === 'undefined') return
    this.ensureWorker()
  }

  private ensureWorker(): Worker | null {
    if (this.worker) return this.worker
    try {
      const worker = new Worker(new URL('./layout.worker.ts', import.meta.url), { type: 'module' })
      worker.onmessage = (event: MessageEvent<LayoutWorkerEvent>) => {
        const msg = event.data
        if (msg.type === 'ready') {
          this.options.onReady?.({ allocationCount: msg.allocationCount, fallback: false })
          return
        }
        if (msg.type === 'error') {
          this.switchToFallback(msg.message)
          return
        }
        if (msg.type !== 'tick') return
        try {
          this.options.onTick({
            positions: msg.positions,
            alpha: msg.alpha,
            tick: msg.tick,
            settled: msg.settled,
            settleMs: msg.settleMs,
          })
        } finally {
          const buffer = msg.positions.buffer as ArrayBuffer
          const recycle: LayoutWorkerMessage = {
            type: 'recycle',
            slot: msg.slot,
            buffer,
          }
          worker.postMessage(recycle, [buffer])
        }
      }
      worker.onerror = (event) => {
        this.switchToFallback(event.message || 'layout worker failed')
      }
      this.worker = worker
    } catch (err) {
      this.switchToFallback(err instanceof Error ? err.message : String(err))
      return null
    }
    return this.worker
  }

  init(
    nodes: LayoutNodeInput[],
    edges: LayoutEdgeInput[],
    width: number,
    height: number,
    seed: number,
    instant: boolean,
    collide = false,
  ): void {
    this.lastInit = { nodes, edges, width, height, seed, instant, collide }
    this.fallback?.destroy()
    this.fallback = null
    if (typeof Worker === 'undefined') {
      this.startFallback()
      return
    }
    const worker = this.ensureWorker()
    if (!worker) return
    const initMessage: LayoutWorkerMessage = {
      type: 'init',
      nodes,
      edges,
      width: Math.max(1, width),
      height: Math.max(1, height),
      seed,
      instant,
      collide,
    }
    worker.postMessage(initMessage)
  }

  private destroyWorker() {
    this.worker?.terminate()
    this.worker = null
  }

  private startFallback() {
    const fallback = new MainThreadLayout(
      (tick) => this.options.onTick(tick),
      (message) => {
        console.warn('[graph] main-thread layout failed:', message)
        this.options.onError?.(message)
      },
    )
    const init = this.lastInit
    if (!init) return
    this.fallback = fallback
    fallback.init(init.nodes, init.edges, init.width, init.height, init.seed, init.instant, init.collide)
    this.options.onReady?.({ allocationCount: 0, fallback: true })
  }

  private switchToFallback(reason: string) {
    console.warn('[graph] layout worker unavailable, using main-thread simulation:', reason)
    this.destroyWorker()
    this.fallback?.destroy()
    this.startFallback()
  }

  get usingFallback(): boolean {
    return !!this.fallback
  }

  restart(seed: number, instant: boolean): void {
    if (this.lastInit) this.lastInit.seed = seed
    if (this.fallback) {
      this.fallback.start(seed, instant)
      return
    }
    if (this.worker) {
      const msg: LayoutWorkerMessage = { type: 'restart', seed, instant }
      this.worker.postMessage(msg)
    }
  }

  pin(id: string, x: number, y: number): void {
    if (this.fallback) {
      this.fallback.pin(id, x, y)
      return
    }
    if (this.worker) {
      const msg: LayoutWorkerMessage = { type: 'pin', id, x, y }
      this.worker.postMessage(msg)
    }
  }

  release(id: string): void {
    if (this.fallback) {
      this.fallback.release(id)
      return
    }
    if (this.worker) {
      const msg: LayoutWorkerMessage = { type: 'release', id }
      this.worker.postMessage(msg)
    }
  }

  resize(width: number, height: number): void {
    if (this.lastInit) {
      this.lastInit.width = width
      this.lastInit.height = height
    }
    if (this.fallback) {
      this.fallback.resize(width, height)
      return
    }
    if (this.worker) {
      const msg: LayoutWorkerMessage = { type: 'resize', width, height }
      this.worker.postMessage(msg)
    }
  }

  stop(): void {
    if (this.fallback) {
      this.fallback.stop()
      return
    }
    if (this.worker) {
      const msg: LayoutWorkerMessage = { type: 'stop' }
      this.worker.postMessage(msg)
    }
  }

  destroy(): void {
    this.destroyWorker()
    this.fallback?.destroy()
    this.fallback = null
    this.lastInit = null
  }
}
