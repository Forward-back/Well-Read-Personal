import { Application, Container, Graphics, Particle, ParticleContainer, Texture } from 'pixi.js'
import { quadtree, type Quadtree } from 'd3-quadtree'
import type { SpikeEdge, SpikeGraph, SpikeNode } from './synthetic'

export interface HoverResult {
  node: SpikeNode
  index: number
  x: number
  y: number
}

export interface RendererMetrics {
  applyMs: number
  edgeMs: number
  labelMs: number
  quadtreeMs: number
  renderMs: number
  labelsVisible: number
  spritesVisible: number
}

interface QuadPoint {
  index: number
  x: number
  y: number
}

const NODE_COLORS = [0x0f4a85, 0x07c05f, 0x8f9a94]
const EDGE_COLORS = [0xc4c0b8, 0x9fb8ad, 0xb8b2a8]
const MAX_RADIUS = 14

function nodeRadius(degree: number): number {
  return Math.min(MAX_RADIUS, 3 + Math.log2(degree + 1) * 1.6)
}

export class GraphSpikeRenderer {
  private app: Application | null = null
  private viewport: Container | null = null
  private nodeLayer: ParticleContainer | null = null
  private edgeLayers: Graphics[] = []
  private circleTexture: Texture | null = null
  private particles: Particle[] = []
  private nodes: SpikeNode[] = []
  private edges: SpikeEdge[] = []
  private positions = new Float32Array(0)
  private quad: Quadtree<QuadPoint> | null = null
  private quadPoints: QuadPoint[] = []
  private labelsHost: HTMLElement | null = null
  private labelEls: HTMLDivElement[] = []
  private labelIndices: number[] = []
  private labelNodes: SpikeNode[] = []
  private labelSizes: Array<{ w: number; h: number }> = []
  private edgeKindCounts = [0, 0, 0]
  private labelRaf = 0
  private resizeObserver: ResizeObserver | null = null

  scale = 1
  tx = 0
  ty = 0
  width = 0
  height = 0
  labelsEnabled = true
  edgesEnabled = true
  maxLabels = 300
  metrics: RendererMetrics = this.emptyMetrics()
  hovered: number | null = null

  private emptyMetrics(): RendererMetrics {
    return { applyMs: 0, edgeMs: 0, labelMs: 0, quadtreeMs: 0, renderMs: 0, labelsVisible: 0, spritesVisible: 0 }
  }

  async init(host: HTMLElement, labelsHost: HTMLElement): Promise<void> {
    this.labelsHost = labelsHost
    const app = new Application()
    await app.init({
      background: 0xfbf9f5,
      antialias: false,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
      autoDensity: true,
      resizeTo: host,
      preference: 'webgl',
    })
    this.app = app
    app.ticker.stop()
    host.appendChild(app.canvas)
    this.viewport = new Container()
    app.stage.addChild(this.viewport)
    for (let i = 0; i < 3; i++) {
      const layer = new Graphics()
      this.edgeLayers.push(layer)
      this.viewport.addChild(layer)
    }
    this.nodeLayer = new ParticleContainer({
      dynamicProperties: { position: true, color: true },
    })
    this.viewport.addChild(this.nodeLayer)

    const circle = new Graphics().circle(0, 0, 10).fill(0xffffff)
    this.circleTexture = app.renderer.generateTexture(circle)
    circle.destroy()

    this.width = host.clientWidth
    this.height = host.clientHeight
    this.resizeObserver = new ResizeObserver(() => {
      if (!this.app) return
      this.width = host.clientWidth
      this.height = host.clientHeight
      this.render()
    })
    this.resizeObserver.observe(host)
    this.setCamera(this.tx, this.ty, this.scale)
  }

  setGraph(graph: SpikeGraph): void {
    if (!this.nodeLayer || !this.app || !this.circleTexture) return
    this.destroyGraphObjects()
    this.nodes = graph.nodes
    this.edges = graph.edges
    this.edgeKindCounts = [0, 0, 0]
    for (const edge of graph.edges) this.edgeKindCounts[edge.kind]++
    this.edgeLayers.forEach((layer) => layer.clear())
    this.positions = new Float32Array(this.nodes.length * 2)
    this.quadPoints = this.nodes.map((_, index) => ({ index, x: 0, y: 0 }))

    for (let i = 0; i < this.nodes.length; i++) {
      const node = this.nodes[i]
      const radius = nodeRadius(node.degree)
      const particle = new Particle({
        texture: this.circleTexture,
        x: 0,
        y: 0,
        anchorX: 0.5,
        anchorY: 0.5,
        scaleX: radius / 10,
        scaleY: radius / 10,
        tint: NODE_COLORS[node.kind] ?? 0x666666,
      })
      this.nodeLayer.addParticle(particle)
      this.particles.push(particle)
    }
    this.buildLabels()
    this.render()
  }

  private destroyGraphObjects(): void {
    if (this.nodeLayer && this.particles.length) {
      this.nodeLayer.removeParticles(0, this.particles.length)
    }
    this.particles = []
    this.labelEls.forEach((el) => el.remove())
    this.labelEls = []
    this.labelNodes = []
    this.labelIndices = []
    this.positions = new Float32Array(0)
    this.quad = null
  }

  private buildLabels(): void {
    if (!this.labelsHost) return
    this.labelEls.forEach((el) => el.remove())
    const priority = (node: SpikeNode) => node.degree * (node.kind === 2 ? 0.55 : 1.2)
    const ranked = this.nodes
      .map((node, index) => ({ node, index, score: priority(node) }))
      .sort((a, b) => b.score - a.score)
      .slice(0, this.maxLabels)
    this.labelNodes = ranked.map((entry) => entry.node)
    this.labelIndices = ranked.map((entry) => entry.index)
    this.labelEls = ranked.map(({ node }) => {
      const el = document.createElement('div')
      el.className = 'graph-spike-label'
      el.textContent = node.label
      this.labelsHost!.appendChild(el)
      return el
    })
    const context = document.createElement('canvas').getContext('2d')
    const measured: Array<{ w: number; h: number }> = []
    if (context) context.font = '12px ui-sans-serif, system-ui, sans-serif'
    this.labelNodes.forEach((node) => {
      const width = context ? context.measureText(node.label).width : node.label.length * 7
      measured.push({ w: Math.min(180, Math.ceil(width) + 10), h: 18 })
    })
    this.labelSizes = measured
  }

  applyPositions(buffer: Float32Array): void {
    const start = performance.now()
    this.positions.set(buffer)
    const inv = 1 / this.scale
    const left = -this.tx * inv
    const top = -this.ty * inv
    const right = left + this.width * inv
    const bottom = top + this.height * inv
    let visible = 0
    for (let i = 0; i < this.particles.length; i++) {
      const x = this.positions[i * 2]
      const y = this.positions[i * 2 + 1]
      const particle = this.particles[i]
      particle.x = x
      particle.y = y
      if (x > left - 24 && x < right + 24 && y > top - 24 && y < bottom + 24) visible++
      this.quadPoints[i].x = x
      this.quadPoints[i].y = y
    }
    this.metrics.spritesVisible = visible
    this.metrics.applyMs = performance.now() - start

    const edgeStart = performance.now()
    if (this.edgesEnabled) this.drawEdges()
    this.metrics.edgeMs = performance.now() - edgeStart

    const quadStart = performance.now()
    this.quad = quadtree<QuadPoint>()
      .x((d) => d.x)
      .y((d) => d.y)
      .addAll(this.quadPoints)
    this.metrics.quadtreeMs = performance.now() - quadStart

    this.scheduleLabelUpdate()
    this.render()
  }

  private drawEdges(): void {
    const layers = this.edgeLayers
    layers.forEach((layer) => layer.clear())
    const positions = this.positions
    for (const edge of this.edges) {
      const layer = layers[edge.kind] || layers[2]
      const sx = positions[edge.source * 2]
      const sy = positions[edge.source * 2 + 1]
      const tx = positions[edge.target * 2]
      const ty = positions[edge.target * 2 + 1]
      layer.moveTo(sx, sy).lineTo(tx, ty)
    }
    layers.forEach((layer, kind) => {
      if (!this.edgeKindCounts[kind]) return
      layer.stroke({ width: kind === 1 ? 1.25 : 1, color: EDGE_COLORS[kind] || EDGE_COLORS[2], alpha: 0.5 })
    })
  }

  private scheduleLabelUpdate(): void {
    if (this.labelRaf) return
    this.labelRaf = requestAnimationFrame(() => {
      this.labelRaf = 0
      this.updateLabels()
    })
  }

  private updateLabels(): void {
    if (!this.labelsHost) return
    const start = performance.now()
    this.labelsHost.style.display = this.labelsEnabled ? '' : 'none'
    if (!this.labelsEnabled) {
      this.metrics.labelsVisible = 0
      return
    }
    // Priority: hovered first, then degree/type ranking from buildLabels.
    // Labels are placed greedily with screen-space AABB checks; sections only
    // appear once zoomed in, and the count is bounded by zoom and viewport.
    const zoomCap = this.scale < 0.5 ? 30 : this.scale < 0.9 ? 80 : this.scale < 1.5 ? 140 : 200
    const densityCap = Math.max(10, Math.floor((this.width * this.height) / 7000))
    const cap = Math.min(zoomCap, densityCap)
    const hoveredLabel = this.hovered != null ? this.labelIndices.indexOf(this.hovered) : -1
    const order: number[] = []
    if (hoveredLabel >= 0) order.push(hoveredLabel)
    for (let i = 0; i < this.labelEls.length; i++) {
      if (i !== hoveredLabel) order.push(i)
    }
    const grid = new Map<string, Array<{ x1: number; y1: number; x2: number; y2: number }>>()
    const cellW = 120
    const cellH = 28
    const collides = (rect: { x1: number; y1: number; x2: number; y2: number }) => {
      const cx1 = Math.floor(rect.x1 / cellW)
      const cx2 = Math.floor(rect.x2 / cellW)
      const cy1 = Math.floor(rect.y1 / cellH)
      const cy2 = Math.floor(rect.y2 / cellH)
      for (let cy = cy1; cy <= cy2; cy++) {
        for (let cx = cx1; cx <= cx2; cx++) {
          const cell = grid.get(`${cx}:${cy}`)
          if (!cell) continue
          for (const other of cell) {
            if (rect.x1 < other.x2 + 2 && rect.x2 > other.x1 - 2 && rect.y1 < other.y2 + 2 && rect.y2 > other.y1 - 2) {
              return true
            }
          }
        }
      }
      return false
    }
    const addRect = (rect: { x1: number; y1: number; x2: number; y2: number }) => {
      const cx1 = Math.floor(rect.x1 / cellW)
      const cx2 = Math.floor(rect.x2 / cellW)
      const cy1 = Math.floor(rect.y1 / cellH)
      const cy2 = Math.floor(rect.y2 / cellH)
      for (let cy = cy1; cy <= cy2; cy++) {
        for (let cx = cx1; cx <= cx2; cx++) {
          const key = `${cx}:${cy}`
          const cell = grid.get(key)
          if (cell) cell.push(rect)
          else grid.set(key, [rect])
        }
      }
    }
    let placed = 0
    for (const i of order) {
      const el = this.labelEls[i]
      const node = this.labelNodes[i]
      if (!el || !node) continue
      const isHovered = i === hoveredLabel
      if (!isHovered && placed >= cap) {
        el.style.display = 'none'
        continue
      }
      if (!isHovered && node.kind === 2 && this.scale < 0.8) {
        el.style.display = 'none'
        continue
      }
      const index = this.labelIndices[i]
      const wx = this.positions[index * 2]
      const wy = this.positions[index * 2 + 1]
      const sx = wx * this.scale + this.tx
      const sy = wy * this.scale + this.ty
      const size = this.labelSizes[i] ?? { w: 120, h: 18 }
      const radius = nodeRadius(node.degree) * this.scale
      const x1 = sx - size.w / 2
      const x2 = sx + size.w / 2
      const y2 = sy - Math.max(2, radius) - 4
      const y1 = y2 - size.h
      const onScreen = x1 >= 0 && x2 <= this.width && y1 >= 0 && y2 <= this.height
      if (!onScreen || collides({ x1, y1, x2, y2 })) {
        el.style.display = 'none'
        continue
      }
      addRect({ x1, y1, x2, y2 })
      placed++
      el.style.display = ''
      el.style.transform = `translate3d(${(x1).toFixed(1)}px, ${(y1).toFixed(1)}px, 0)`
    }
    this.metrics.labelsVisible = placed
    this.metrics.labelMs = performance.now() - start
  }

  setLabelsEnabled(enabled: boolean): void {
    this.labelsEnabled = enabled
    this.updateLabels()
  }

  setEdgesEnabled(enabled: boolean): void {
    this.edgesEnabled = enabled
    this.edgeLayers.forEach((layer) => layer.clear())
    if (enabled) this.drawEdges()
    this.render()
  }

  setMaxLabels(max: number): void {
    this.maxLabels = max
    this.buildLabels()
    this.updateLabels()
  }

  setCamera(tx: number, ty: number, scale: number): void {
    this.tx = tx
    this.ty = ty
    this.scale = Math.max(0.08, Math.min(4, scale))
    if (this.viewport) {
      this.viewport.position.set(tx, ty)
      this.viewport.scale.set(this.scale)
    }
    this.updateNodeCulling()
    this.scheduleLabelUpdate()
    this.render()
  }

  panBy(dx: number, dy: number): void {
    this.setCamera(this.tx + dx, this.ty + dy, this.scale)
  }

  zoomAt(screenX: number, screenY: number, factor: number): void {
    const next = Math.max(0.08, Math.min(4, this.scale * factor))
    const wx = (screenX - this.tx) / this.scale
    const wy = (screenY - this.ty) / this.scale
    this.setCamera(screenX - wx * next, screenY - wy * next, next)
  }

  fitView(): void {
    if (!this.positions.length) return
    let minX = Infinity
    let minY = Infinity
    let maxX = -Infinity
    let maxY = -Infinity
    for (let i = 0; i < this.positions.length; i += 2) {
      minX = Math.min(minX, this.positions[i])
      maxX = Math.max(maxX, this.positions[i])
      minY = Math.min(minY, this.positions[i + 1])
      maxY = Math.max(maxY, this.positions[i + 1])
    }
    const w = Math.max(1, maxX - minX)
    const h = Math.max(1, maxY - minY)
    const scale = Math.min(this.width / w, this.height / h) * 0.9
    this.setCamera(this.width / 2 - ((minX + maxX) / 2) * scale, this.height / 2 - ((minY + maxY) / 2) * scale, scale)
  }

  private updateNodeCulling(): void {
    const inv = 1 / this.scale
    const left = -this.tx * inv
    const top = -this.ty * inv
    const right = left + this.width * inv
    const bottom = top + this.height * inv
    let visible = 0
    for (let i = 0; i < this.particles.length; i++) {
      const x = this.positions.length ? this.positions[i * 2] : 0
      const y = this.positions.length ? this.positions[i * 2 + 1] : 0
      if (x > left - 24 && x < right + 24 && y > top - 24 && y < bottom + 24) visible++
    }
    this.metrics.spritesVisible = visible
  }

  hitTest(screenX: number, screenY: number): HoverResult | null {
    if (!this.quad) return null
    const wx = (screenX - this.tx) / this.scale
    const wy = (screenY - this.ty) / this.scale
    const point = this.quad.find(wx, wy, 14 / this.scale)
    if (!point) return null
    return { node: this.nodes[point.index], index: point.index, x: point.x, y: point.y }
  }

  measureLabels(): number {
    this.updateLabels()
    return this.metrics.labelMs
  }

  setHovered(index: number | null): void {
    const previous = this.hovered
    this.hovered = index
    if (previous != null && this.particles[previous]) {
      this.particles[previous].tint = NODE_COLORS[this.nodes[previous]?.kind ?? 2] ?? 0x666666
    }
    if (index != null && this.particles[index]) {
      this.particles[index].tint = 0xff7a00
    }
    this.render()
  }

  render(): void {
    if (!this.app) return
    const start = performance.now()
    this.app.renderer.render(this.app.stage)
    this.metrics.renderMs = performance.now() - start
    this.metrics.labelsVisible = this.labelEls.filter((el) => el.style.display !== 'none').length
  }

  destroy(): void {
    cancelAnimationFrame(this.labelRaf)
    this.resizeObserver?.disconnect()
    this.destroyGraphObjects()
    this.edgeLayers.forEach((layer) => layer.destroy())
    this.edgeLayers = []
    this.circleTexture?.destroy()
    this.app?.destroy(true, { children: true })
    this.app = null
  }
}

export function readWebGLInfo(): { renderer: string; vendor: string } {
  try {
    const canvas = document.createElement('canvas')
    const gl = canvas.getContext('webgl2') || canvas.getContext('webgl')
    if (!gl) return { renderer: 'none', vendor: 'none' }
    const ext = gl.getExtension('WEBGL_debug_renderer_info')
    return {
      renderer: ext ? String(gl.getParameter(ext.UNMASKED_RENDERER_WEBGL)) : 'unknown',
      vendor: ext ? String(gl.getParameter(ext.UNMASKED_VENDOR_WEBGL)) : 'unknown',
    }
  } catch {
    return { renderer: 'error', vendor: 'error' }
  }
}
