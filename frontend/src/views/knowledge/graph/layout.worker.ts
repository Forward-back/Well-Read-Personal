/// <reference lib="webworker" />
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
import { mulberry32, type LayoutWorkerEvent, type LayoutWorkerMessage } from './layoutMessages'

// Spike-validated parameters: 5000 nodes / 10000 edges settle in ~0.7s.
const ALPHA_MIN = 0.03
const ALPHA_DECAY = 0.08
const EMIT_EVERY_TICKS = 2
const INSTANT_MAX_TICKS = 400
const DRAG_ALPHA_TARGET = 0.3

interface SimNode extends SimulationNodeDatum {
  index?: number
  id: string
  degree: number
  rad?: number
}

type SimEdge = SimulationLinkDatum<SimNode>

let simulation: Simulation<SimNode, undefined> | null = null
let centerForce: ForceCenter<SimNode> | null = null
let simNodes: SimNode[] = []
let simEdges: SimEdge[] = []
let nodeIndexById = new Map<string, number>()
let running = false
let instantMode = false
let warmPaced = false
let heldDragId: string | null = null
let startedAt = 0
let tickCount = 0
let width = 1200
let height = 800

const buffers: Array<Float32Array | null> = [null, null]
let nextSlot = 0
let allocationCount = 0
let pumpTimer: ReturnType<typeof setTimeout> | null = null

function post(event: LayoutWorkerEvent, transfer?: Transferable[]) {
  if (transfer && transfer.length) self.postMessage(event, transfer)
  else self.postMessage(event)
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
      buffer[i * 2] = simNodes[i]!.x ?? 0
      buffer[i * 2 + 1] = simNodes[i]!.y ?? 0
    }
    const alpha = simulation?.alpha() ?? 0
    post(
      {
        type: 'tick',
        slot,
        positions: buffer,
        alpha,
        tick,
        settled,
        settleMs: settled ? performance.now() - startedAt : 0,
      },
      [buffer.buffer],
    )
    return true
  }
  return false
}

function clearHeldPin() {
  if (!heldDragId) return
  const index = nodeIndexById.get(heldDragId)
  const node = index != null ? simNodes[index] : null
  if (node) {
    node.fx = null
    node.fy = null
  }
  heldDragId = null
}

function emitSettled(tick: number) {
  clearHeldPin()
  if (emit(tick, true)) return
  setTimeout(() => emitSettled(tick), 10)
}

function pump() {
  pumpTimer = null
  if (!simulation || !running) return
  if (warmPaced) {
    simulation.tick()
    tickCount++
    if (simulation.alpha() < ALPHA_MIN) {
      running = false
      warmPaced = false
      emitSettled(tickCount)
      return
    }
    emit(tickCount, false)
    pumpTimer = setTimeout(pump, 10)
    return
  }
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
  if (tickCount % EMIT_EVERY_TICKS === 0) emit(tickCount, false)
  pumpTimer = setTimeout(pump, 0)
}

function seedPositions(seed: number) {
  const rand = mulberry32(seed)
  const radius = Math.min(width, height) * 0.35
  simNodes.forEach((node) => {
    const angle = rand() * Math.PI * 2
    const r = Math.sqrt(rand()) * radius
    node.x = width / 2 + Math.cos(angle) * r
    node.y = height / 2 + Math.sin(angle) * r
    node.vx = 0
    node.vy = 0
  })
}

function start(seed: number) {
  if (!simulation) return
  if (pumpTimer) {
    clearTimeout(pumpTimer)
    pumpTimer = null
  }
  simNodes.forEach((node) => {
    node.fx = null
    node.fy = null
  })
  seedPositions(seed)
  simulation.alphaTarget(0).alpha(1).restart()
  simulation.stop()
  tickCount = 0
  startedAt = performance.now()
  warmPaced = false
  heldDragId = null
  if (instantMode) {
    let guard = 0
    while (simulation.alpha() >= ALPHA_MIN && guard < INSTANT_MAX_TICKS) {
      simulation.tick()
      tickCount++
      guard++
    }
    running = false
    emitSettled(tickCount)
    return
  }
  running = true
  pumpTimer = setTimeout(pump, 0)
}

self.onmessage = (event: MessageEvent<LayoutWorkerMessage>) => {
  try {
    const msg = event.data
    switch (msg.type) {
      case 'recycle':
        if (msg.slot === 0 || msg.slot === 1) {
          buffers[msg.slot] = new Float32Array(msg.buffer)
        }
        break
      case 'stop':
        running = false
        if (pumpTimer) {
          clearTimeout(pumpTimer)
          pumpTimer = null
        }
        simulation?.stop()
        break
      case 'restart':
        instantMode = msg.instant
        start(msg.seed)
        break
      case 'pin': {
        const index = nodeIndexById.get(msg.id)
        const node = index != null ? simNodes[index] : null
        if (!node || !simulation) break
        if (heldDragId && heldDragId !== msg.id) {
          const prevIndex = nodeIndexById.get(heldDragId)
          const prev = prevIndex != null ? simNodes[prevIndex] : null
          if (prev) {
            if (typeof prev.fx === 'number' && typeof prev.fy === 'number') {
              prev.x = prev.fx
              prev.y = prev.fy
            }
            prev.fx = null
            prev.fy = null
          }
        }
        heldDragId = msg.id
        node.fx = msg.x
        node.fy = msg.y
        // Obsidian-style drag: hold the grabbed node pinned and keep the
        // simulation warm (alphaTarget) so linked neighbours trail after it.
        if (!running) {
          if (pumpTimer) {
            clearTimeout(pumpTimer)
            pumpTimer = null
          }
          simulation.alphaTarget(DRAG_ALPHA_TARGET).alpha(Math.max(simulation.alpha(), DRAG_ALPHA_TARGET)).restart()
          simulation.stop()
          tickCount = 0
          startedAt = performance.now()
          running = true
          warmPaced = true
          pumpTimer = setTimeout(pump, 0)
        }
        break
      }
      case 'release': {
        const index = nodeIndexById.get(msg.id)
        const node = index != null ? simNodes[index] : null
        if (node) {
          if (typeof node.fx === 'number' && typeof node.fy === 'number') {
            node.x = node.fx
            node.y = node.fy
          }
          node.vx = 0
          node.vy = 0
          // Keep the dropped node pinned while neighbours cool down so it
          // stays exactly under the pointer; the pin is cleared on settle.
          heldDragId = msg.id
        }
        if (simulation) {
          simulation.alphaTarget(0)
          startedAt = performance.now()
          if (!running && simulation.alpha() >= ALPHA_MIN) {
            tickCount = 0
            running = true
            warmPaced = true
            pumpTimer = setTimeout(pump, 0)
          }
        }
        break
      }
      case 'resize':
        width = Math.max(1, msg.width)
        height = Math.max(1, msg.height)
        if (centerForce) {
          centerForce.x(width / 2).y(height / 2)
        }
        break
      case 'init': {
        width = Math.max(1, msg.width)
        height = Math.max(1, msg.height)
        instantMode = msg.instant
        simNodes = msg.nodes.map((node, index) => ({
          index,
          id: node.id,
          degree: node.degree,
          rad: Math.min(13, 4 + Math.log2(node.degree + 1) * 1.4) + 3,
        }))
        nodeIndexById = new Map(simNodes.map((node, index) => [node.id, index]))
        simEdges = msg.edges.map((edge) => ({
          source: edge.source,
          target: edge.target,
          weight: edge.weight,
        })) as SimEdge[]
        resetBuffers(simNodes.length * 2)
        centerForce = forceCenter<SimNode>(width / 2, height / 2)
        simulation = forceSimulation<SimNode>(simNodes)
          .force('link', forceLink<SimNode, SimEdge>(simEdges).distance(40).strength(0.4))
          .force('charge', forceManyBody<SimNode>().strength(-30).distanceMax(250).theta(1.3))
          .force('center', centerForce)
          .alphaMin(ALPHA_MIN)
          .alphaDecay(ALPHA_DECAY)
          .stop()
        if (msg.collide) {
          simulation.force(
            'collide',
            forceCollide<SimNode>((d) => d.rad ?? 8)
              .strength(0.9)
              .iterations(1),
          )
        }
        post({ type: 'ready', allocationCount })
        start(msg.seed)
        break
      }
    }
  } catch (err) {
    post({ type: 'error', message: err instanceof Error ? err.message : String(err) })
  }
}

