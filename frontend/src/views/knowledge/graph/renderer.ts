import { Application, Container, Graphics, Particle, ParticleContainer, Texture } from 'pixi.js'
import { quadtree, type Quadtree } from 'd3-quadtree'
import type { KnowledgeGraphEdge, KnowledgeGraphNode } from '@/api/knowledge-base/graph'
import { mulberry32 } from './layoutMessages'
import {
  buildAdjacency,
  edgeStrokeWidth,
  nodeRadius,
} from './model'
import { DEFAULT_GRAPH_DISPLAY_SETTINGS, type GraphDisplaySettings } from './settings'

const BASE_RADIUS = 16
const MAX_LABEL_CANDIDATES = 500
const ARROW_VISIBLE_EDGE_LIMIT = 2000
const REDRAW_THROTTLE_MS = 90
const LABEL_MAX_WIDTH = 180
const LABEL_HEIGHT = 18

export interface GraphTheme {
  nodeCode: number
  nodeDoc: number
  nodeSection: number
  edgeContains: number
  edgeImports: number
  edgeReferences: number
  accent: number
}

export interface GraphHit {
  node: KnowledgeGraphNode
  index: number
  x: number
  y: number
}

interface RenderNode {
  node: KnowledgeGraphNode
  radius: number
}

interface RenderEdge {
  source: number
  target: number
  edgeType: string
  weight: number
}

interface QuadPoint {
  index: number
  x: number
  y: number
}

function parseCssColor(value: string, fallback: number): number {
  const text = (value || '').trim()
  if (!text) return fallback
  if (text.startsWith('#')) {
    const hex = text.slice(1)
    if (hex.length === 3) {
      const r = parseInt(hex[0]! + hex[0]!, 16)
      const g = parseInt(hex[1]! + hex[1]!, 16)
      const b = parseInt(hex[2]! + hex[2]!, 16)
      if ([r, g, b].every((v) => Number.isFinite(v))) return (r << 16) | (g << 8) | b
    }
    if (hex.length === 6 || hex.length === 8) {
      const parsed = parseInt(hex.slice(0, 6), 16)
      if (Number.isFinite(parsed)) return parsed
    }
    return fallback
  }
  const rgb = text.match(/rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)/i)
  if (rgb) {
    const r = Math.round(Number(rgb[1]))
    const g = Math.round(Number(rgb[2]))
    const b = Math.round(Number(rgb[3]))
    if ([r, g, b].every((v) => Number.isFinite(v))) {
      return ((r & 0xff) << 16) | ((g & 0xff) << 8) | (b & 0xff)
    }
  }
  return fallback
}

function isDarkMode(): boolean {
  return typeof document !== 'undefined' && document.documentElement.getAttribute('theme-mode') === 'dark'
}

export function normalizeLabelTitle(title: string): string {
  return title.trim().replace(/\.md$/i, '').trim().toLowerCase()
}

export function resolveGraphTheme(host: HTMLElement): GraphTheme {
  const style = getComputedStyle(host)
  const dark = isDarkMode()
  const accentRaw =
    typeof document !== 'undefined'
      ? getComputedStyle(document.documentElement).getPropertyValue('--w-accent-knowledge')
      : ''
  return {
    nodeCode: parseCssColor(style.getPropertyValue('--graph-node-code'), dark ? 0x74b9ff : 0x0f4a85),
    nodeDoc: parseCssColor(style.getPropertyValue('--graph-node-doc'), dark ? 0x5edb95 : 0x07c05f),
    nodeSection: parseCssColor(style.getPropertyValue('--graph-node-section'), dark ? 0x9aa39c : 0x8f9a94),
    edgeContains: parseCssColor(style.getPropertyValue('--graph-edge-contains'), dark ? 0x7a7266 : 0xa9a397),
    edgeImports: parseCssColor(style.getPropertyValue('--graph-edge-imports'), dark ? 0x8fb3bd : 0x5f8792),
    edgeReferences: parseCssColor(
      style.getPropertyValue('--graph-edge-references'),
      dark ? 0xc2a184 : 0xb08966,
    ),
    accent: parseCssColor(accentRaw, dark ? 0x5edb95 : 0x07c05f),
  }
}

export class GraphRenderer {
  private app: Application | null = null
  private viewport: Container | null = null
  private edgeRoot: Container | null = null
  private edgeGroups = new Map<string, Graphics>()
  private nodeLayer: ParticleContainer | null = null
  private overlayLayer: Graphics | null = null
  private circleTexture: Texture | null = null

  private nodes: RenderNode[] = []
  private indexById = new Map<string, number>()
  private edges: RenderEdge[] = []
  private adjacency: Map<number, Set<number>> = new Map()
  private positions = new Float32Array(0)
  private nodeParticles: Particle[] = []
  private quad: Quadtree<QuadPoint> | null = null
  private quadPoints: QuadPoint[] = []
  private quadPool: QuadPoint[] = []

  private labelsHost: HTMLElement | null = null
  private labelEls: HTMLDivElement[] = []
  private labelIndices: number[] = []
  private labelIndexSet = new Set<number>()
  private labelSizes: Array<{ w: number; h: number }> = []
  private labelRaf = 0

  private visibleFlags: Uint8Array = new Uint8Array(0)
  private effectiveVisible: Uint8Array = new Uint8Array(0)
  private focusIndex: number | null = null
  private focusSet: Set<number> | null = null
  private searchSet: Set<number> | null = null

  private visibleNodeIds: Set<string> | null = null
  private hoverId: string | null = null
  private selectedId: string | null = null
  private centerId: string | null = null
  private searchActive = false
  private searchMatchIds = new Set<string>()
  private hideUnmatched = false
  private highlightEdgeTypes = new Set<string>()
  private edgeHighlightSet: Set<number> | null = null

  private draggingIndex: number | null = null
  private lastFullRedrawAt = 0
  private resizeObserver: ResizeObserver | null = null
  private userAdjustedCamera = false
  private edgeRedrawTimer: ReturnType<typeof setTimeout> | null = null

  theme: GraphTheme = {
    nodeCode: 0x0f4a85,
    nodeDoc: 0x07c05f,
    nodeSection: 0x8f9a94,
    edgeContains: 0xa9a397,
    edgeImports: 0x5f8792,
    edgeReferences: 0xb08966,
    accent: 0x07c05f,
  }
  display: GraphDisplaySettings = { ...DEFAULT_GRAPH_DISPLAY_SETTINGS }

  scale = 1
  tx = 0
  ty = 0
  width = 0
  height = 0
  debugMetrics = {
    setDataMs: 0,
    particleMs: 0,
    drawEdgesMs: 0,
    quadMs: 0,
    overlayMs: 0,
    renderMs: 0,
  }

  get canvas(): HTMLCanvasElement | null {
    return this.app?.canvas ?? null
  }

  get nodeCount(): number {
    return this.nodes.length
  }

  get edgeCount(): number {
    return this.edges.length
  }

  get settled(): boolean {
    return this.lastFullRedrawAt > 0
  }

  async init(host: HTMLElement, labelsHost: HTMLElement): Promise<void> {
    this.labelsHost = labelsHost
    this.theme = resolveGraphTheme(host)
    const app = new Application()
    await app.init({
      backgroundAlpha: 0,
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
    this.edgeRoot = new Container()
    this.viewport.addChild(this.edgeRoot)
    this.nodeLayer = new ParticleContainer({
      dynamicProperties: { position: true, color: true },
    })
    this.viewport.addChild(this.nodeLayer)
    this.overlayLayer = new Graphics()
    this.viewport.addChild(this.overlayLayer)

    // High-resolution antialiased disc: particles scale it down to the
    // on-screen radius, so a low-res 20px texture looked stair-stepped.
    const circle = new Graphics().circle(0, 0, BASE_RADIUS).fill(0xffffff)
    this.circleTexture = app.renderer.generateTexture({
      target: circle,
      resolution: 4,
      antialias: true,
      textureSourceOptions: { scaleMode: 'linear' },
    })
    circle.destroy()

    this.width = host.clientWidth
    this.height = host.clientHeight
    this.resizeObserver = new ResizeObserver(() => {
      if (!this.app) return
      const nextW = host.clientWidth
      const nextH = host.clientHeight
      if (!nextW || !nextH) return
      const prevW = this.width || nextW
      const prevH = this.height || nextH
      const sizeChanged = nextW !== this.width || nextH !== this.height
      this.width = nextW
      this.height = nextH
      if (sizeChanged) {
        // Pixi's resizeTo only listens to window resize; host-driven layout
        // changes (route width, shell rails) must resize the WebGL canvas too.
        this.app.renderer.resize(nextW, nextH)
      }
      if (sizeChanged && this.nodes.length) {
        if (this.userAdjustedCamera) {
          const wcx = (prevW / 2 - this.tx) / this.scale
          const wcy = (prevH / 2 - this.ty) / this.scale
          this.setCamera(nextW / 2 - wcx * this.scale, nextH / 2 - wcy * this.scale, this.scale)
        } else {
          this.fitView()
        }
      } else {
        this.scheduleLabelUpdate()
        this.render()
      }
    })
    this.resizeObserver.observe(host)
    this.setCamera(this.tx, this.ty, this.scale)
  }

  setData(nodes: KnowledgeGraphNode[], edges: KnowledgeGraphEdge[], seed: number): void {
    if (!this.nodeLayer || !this.circleTexture) return
    const setDataStarted = performance.now()
    this.clearGraphObjects()
    this.nodes = nodes.map((node) => ({
      node,
      radius: nodeRadius(node.degree, {
        mode: this.display.nodeSizeMode,
        isolated: node.degree === 0,
        nodeType: node.node_type,
      }),
    }))
    this.indexById = new Map(this.nodes.map((entry, index) => [entry.node.id, index]))
    const indexById = this.indexById
    this.edges = edges
      .map((edge) => ({
        source: indexById.get(edge.from_node_id) ?? -1,
        target: indexById.get(edge.to_node_id) ?? -1,
        edgeType: edge.edge_type,
        weight: edge.weight,
      }))
      .filter((edge) => edge.source >= 0 && edge.target >= 0)
    this.adjacency = new Map()
    for (const [id, set] of buildAdjacency(edges)) {
      const index = indexById.get(id)
      if (index == null) continue
      const mapped = new Set<number>()
      for (const otherId of set) {
        const other = indexById.get(otherId)
        if (other != null) mapped.add(other)
      }
      this.adjacency.set(index, mapped)
    }

    const total = this.nodes.length
    this.positions = new Float32Array(total * 2)
    this.seedInitialPositions(seed)
    this.visibleFlags = new Uint8Array(total)
    this.visibleFlags.fill(this.visibleNodeIds ? 0 : 1)
    if (this.visibleNodeIds) {
      for (let i = 0; i < total; i++) {
        if (this.visibleNodeIds.has(this.nodes[i]!.node.id)) this.visibleFlags[i] = 1
      }
    }
    this.effectiveVisible = new Uint8Array(total)
    this.quadPool = this.nodes.map((_, index) => ({ index, x: 0, y: 0 }))
    this.quadPoints = []

    for (let i = 0; i < total; i++) {
      const entry = this.nodes[i]!
      const nodeParticle = new Particle({
        texture: this.circleTexture,
        x: this.positions[i * 2]!,
        y: this.positions[i * 2 + 1]!,
        anchorX: 0.5,
        anchorY: 0.5,
        scaleX: entry.radius / BASE_RADIUS,
        scaleY: entry.radius / BASE_RADIUS,
        tint: this.nodeColor(entry.node.node_type),
        alpha: 0,
      })
      this.nodeLayer.addParticle(nodeParticle)
      this.nodeParticles.push(nodeParticle)
    }
    this.refreshVisibilityState({ rebuildLabels: true })
    this.debugMetrics.setDataMs = performance.now() - setDataStarted
  }

  private nodeColor(nodeType: string): number {
    const colors = this.display.nodeColors
    const override =
      nodeType === 'code_file'
        ? colors?.code_file
        : nodeType === 'doc'
          ? colors?.doc
          : nodeType === 'doc_section'
            ? colors?.doc_section
            : ''
    if (override) {
      const parsed = parseCssColor(override, -1)
      if (parsed >= 0) return parsed
    }
    if (nodeType === 'code_file') return this.theme.nodeCode
    if (nodeType === 'doc') return this.theme.nodeDoc
    if (nodeType === 'doc_section') return this.theme.nodeSection
    return 0x8a8a8a
  }

  private seedInitialPositions(seed: number): void {
    const rand = mulberry32(seed)
    const cx = Math.max(1, this.width) / 2
    const cy = Math.max(1, this.height) / 2
    const radius = Math.min(Math.max(1, this.width), Math.max(1, this.height)) * 0.35
    for (let i = 0; i < this.nodes.length; i++) {
      const angle = rand() * Math.PI * 2
      const r = Math.sqrt(rand()) * radius
      this.positions[i * 2] = cx + Math.cos(angle) * r
      this.positions[i * 2 + 1] = cy + Math.sin(angle) * r
    }
  }

  private clearGraphObjects(): void {
    if (this.nodeLayer && this.nodeParticles.length) this.nodeLayer.removeParticles(0, this.nodeParticles.length)
    this.nodeParticles = []
    for (const graphics of this.edgeGroups.values()) graphics.destroy()
    this.edgeGroups.clear()
    this.clearLabels()
    this.nodes = []
    this.indexById.clear()
    this.edges = []
    this.adjacency = new Map()
    this.positions = new Float32Array(0)
    this.quad = null
    this.quadPoints = []
    this.quadPool = []
    this.focusSet = null
    this.searchSet = null
    this.focusIndex = null
    this.draggingIndex = null
    this.lastFullRedrawAt = 0
  }

  private clearLabels(): void {
    this.labelEls.forEach((el) => el.remove())
    this.labelEls = []
    this.labelIndices = []
    this.labelIndexSet = new Set()
    this.labelSizes = []
  }

  setVisibility(visibleNodeIds: Set<string>): void {
    this.visibleNodeIds = new Set(visibleNodeIds)
    if (!this.nodes.length) return
    for (let i = 0; i < this.nodes.length; i++) {
      this.visibleFlags[i] = visibleNodeIds.has(this.nodes[i]!.node.id) ? 1 : 0
    }
    this.refreshVisibilityState({ rebuildLabels: true })
  }

  setState(patch: {
    hoverId?: string | null
    selectedId?: string | null
    centerId?: string | null
    searchActive?: boolean
    searchMatchIds?: Set<string>
    hideUnmatched?: boolean
    edgeTypes?: string[]
  }): void {
    let labelsDirty = false
    if (patch.hoverId !== undefined) this.hoverId = patch.hoverId
    if (patch.selectedId !== undefined) this.selectedId = patch.selectedId
    if (patch.centerId !== undefined) this.centerId = patch.centerId
    if (patch.searchActive !== undefined) {
      if (this.searchActive !== patch.searchActive) labelsDirty = true
      this.searchActive = patch.searchActive
    }
    if (patch.searchMatchIds !== undefined) {
      this.searchMatchIds = patch.searchMatchIds
      labelsDirty = true
    }
    if (patch.hideUnmatched !== undefined && this.hideUnmatched !== patch.hideUnmatched) {
      this.hideUnmatched = patch.hideUnmatched
      labelsDirty = true
    }
    if (patch.edgeTypes !== undefined) {
      const next = new Set(patch.edgeTypes)
      if (next.size !== this.highlightEdgeTypes.size || [...next].some((type) => !this.highlightEdgeTypes.has(type))) {
        this.highlightEdgeTypes = next
        labelsDirty = true
      }
    }
    if (!this.nodes.length) return
    for (const id of [this.hoverId, this.selectedId, this.centerId]) {
      if (id != null) {
        const index = this.indexById.get(id)
        if (index != null) this.ensureLabel(index)
      }
    }
    this.refreshVisibilityState({ rebuildLabels: labelsDirty })
  }

  setDisplay(display: GraphDisplaySettings): void {
    const previous = this.display
    this.display = { ...display }
    if (!this.nodes.length) return
    const sizeChanged = previous.nodeSizeMode !== display.nodeSizeMode
    if (sizeChanged) this.applyNodeSizes()
    const hideChanged = previous.hideUnmatched !== display.hideUnmatched
    if (hideChanged) {
      this.refreshVisibilityState({ rebuildLabels: true })
      return
    }
    this.applyNodeAppearance()
    this.drawEdges()
    this.drawOverlay()
    this.updateLabels()
    this.render()
  }

  setTheme(theme: GraphTheme): void {
    this.theme = theme
    if (!this.nodes.length) return
    this.applyNodeAppearance()
    this.drawEdges()
    this.drawOverlay()
    this.render()
  }

  private applyNodeSizes(): void {
    if (!this.nodeLayer || !this.circleTexture) return
    // Particle scale is baked into vertex data (not a dynamic property), so a
    // size-mode change rebuilds the particles instead of mutating scale.
    const nodeCount = this.nodeParticles.length
    if (nodeCount) this.nodeLayer.removeParticles(0, nodeCount)
    this.nodeParticles = []
    for (let i = 0; i < this.nodes.length; i++) {
      const entry = this.nodes[i]!
      entry.radius = nodeRadius(entry.node.degree, {
        mode: this.display.nodeSizeMode,
        isolated: entry.node.degree === 0,
        nodeType: entry.node.node_type,
      })
      const x = this.positions[i * 2] ?? 0
      const y = this.positions[i * 2 + 1] ?? 0
      const nodeParticle = new Particle({
        texture: this.circleTexture,
        x,
        y,
        anchorX: 0.5,
        anchorY: 0.5,
        scaleX: entry.radius / BASE_RADIUS,
        scaleY: entry.radius / BASE_RADIUS,
        tint: this.nodeColor(entry.node.node_type),
        alpha: 0,
      })
      this.nodeLayer.addParticle(nodeParticle)
      this.nodeParticles.push(nodeParticle)
    }
  }

  private refreshVisibilityState(options: { rebuildLabels: boolean }): void {
    const total = this.nodes.length
    const searchHideActive = this.searchActive && this.hideUnmatched
    for (let i = 0; i < total; i++) {
      const id = this.nodes[i]!.node.id
      const hiddenBySearch = searchHideActive && !this.searchMatchIds.has(id)
      this.effectiveVisible[i] = this.visibleFlags[i] && !hiddenBySearch ? 1 : 0
    }
    const focusId = this.selectedId
    const focusIdx = focusId != null ? this.indexById.get(focusId) : undefined
    if (focusIdx != null && this.effectiveVisible[focusIdx]) {
      const set = new Set<number>([focusIdx])
      const neighbors = this.adjacency.get(focusIdx)
      if (neighbors) {
        for (const neighbor of neighbors) {
          if (this.effectiveVisible[neighbor]) set.add(neighbor)
        }
      }
      this.focusIndex = focusIdx
      this.focusSet = set
    } else {
      this.focusIndex = null
      this.focusSet = null
    }
    if (!this.focusSet && this.highlightEdgeTypes.size) {
      const set = new Set<number>()
      for (const edge of this.edges) {
        if (!this.highlightEdgeTypes.has(edge.edgeType)) continue
        if (!this.effectiveVisible[edge.source] || !this.effectiveVisible[edge.target]) continue
        set.add(edge.source)
        set.add(edge.target)
      }
      this.edgeHighlightSet = set.size ? set : null
    } else {
      this.edgeHighlightSet = null
    }
    if (this.searchActive && !this.focusSet && !this.edgeHighlightSet && this.searchMatchIds.size) {
      const set = new Set<number>()
      for (let i = 0; i < total; i++) {
        if (this.effectiveVisible[i] && this.searchMatchIds.has(this.nodes[i]!.node.id)) set.add(i)
      }
      this.searchSet = set.size ? set : null
    } else {
      this.searchSet = null
    }
    this.applyNodeAppearance()
    this.drawEdges()
    this.rebuildQuadtree()
    this.drawOverlay()
    if (options.rebuildLabels) this.rebuildLabels()
    this.scheduleLabelUpdate()
    this.render()
  }

  private nodeDimState(index: number): 'hidden' | 'dim' | 'normal' {
    if (!this.effectiveVisible[index]) return 'hidden'
    if (this.focusSet) return this.focusSet.has(index) ? 'normal' : 'dim'
    if (this.edgeHighlightSet) return this.edgeHighlightSet.has(index) ? 'normal' : 'dim'
    if (this.searchSet) return this.searchSet.has(index) ? 'normal' : 'dim'
    return 'normal'
  }

  private applyNodeAppearance(): void {
    for (let i = 0; i < this.nodes.length; i++) {
      const entry = this.nodes[i]!
      const state = this.nodeDimState(i)
      const particle = this.nodeParticles[i]
      if (particle) {
        particle.alpha = state === 'hidden' ? 0 : state === 'dim' ? 0.2 : 1
        particle.tint = this.nodeColor(entry.node.node_type)
      }
    }
  }

  private updateParticlePositions(): void {
    for (let i = 0; i < this.nodeParticles.length; i++) {
      const x = this.positions[i * 2] ?? 0
      const y = this.positions[i * 2 + 1] ?? 0
      const particle = this.nodeParticles[i]!
      particle.x = x
      particle.y = y
    }
  }

  applyPositions(buffer: Float32Array, settled: boolean): void {
    if (!this.nodes.length || buffer.length !== this.positions.length) return
    this.positions.set(buffer)
    if (this.draggingIndex != null) {
      // Worker ticks must not fight the pointer while a node is being dragged.
      const idx = this.draggingIndex
      this.positions[idx * 2] = this.dragPosition.x
      this.positions[idx * 2 + 1] = this.dragPosition.y
    }
    const particleStart = performance.now()
    this.updateParticlePositions()
    this.debugMetrics.particleMs = performance.now() - particleStart
    const now = performance.now()
    const full = settled || now - this.lastFullRedrawAt >= REDRAW_THROTTLE_MS
    if (full) {
      this.lastFullRedrawAt = now
      const edgeStart = performance.now()
      this.drawEdges()
      this.debugMetrics.drawEdgesMs = performance.now() - edgeStart
      const quadStart = performance.now()
      this.rebuildQuadtree()
      this.debugMetrics.quadMs = performance.now() - quadStart
      const overlayStart = performance.now()
      this.drawOverlay()
      this.debugMetrics.overlayMs = performance.now() - overlayStart
      this.scheduleLabelUpdate()
    }
    this.render()
  }

  private rebuildQuadtree(): void {
    this.quadPoints = []
    for (let i = 0; i < this.nodes.length; i++) {
      if (!this.effectiveVisible[i]) continue
      const point = this.quadPool[i]!
      point.x = this.positions[i * 2] ?? 0
      point.y = this.positions[i * 2 + 1] ?? 0
      this.quadPoints.push(point)
    }
    this.quad = quadtree<QuadPoint>()
      .x((d) => d.x)
      .y((d) => d.y)
      .addAll(this.quadPoints)
  }

  private edgeColor(edgeType: string): number {
    const colors = this.display.edgeColors
    const override =
      edgeType === 'contains'
        ? colors?.contains
        : edgeType === 'imports'
          ? colors?.imports
          : colors?.references
    if (override) {
      const parsed = parseCssColor(override, -1)
      if (parsed >= 0) return parsed
    }
    if (edgeType === 'contains') return this.theme.edgeContains
    if (edgeType === 'imports') return this.theme.edgeImports
    return this.theme.edgeReferences
  }

  private drawEdges(): void {
    if (!this.edgeRoot) return
    for (const graphics of this.edgeGroups.values()) graphics.clear()
    const used = new Set<string>()
    const visibleEdges = this.visibleEdgeCount()
    const arrows = this.display.arrows && visibleEdges <= ARROW_VISIBLE_EDGE_LIMIT
    const focusIdx = this.focusSet ? this.focusIndex : null
    const searchSet = this.searchSet
    const edgeTypeActive = this.edgeHighlightSet != null
    const hasHighlight = !!focusIdx || !!searchSet || edgeTypeActive
    const rawAlpha = edgeTypeActive && focusIdx == null
    const normalAlpha = rawAlpha ? 0.95 : 0.85
    const dimAlpha = rawAlpha ? 0.08 : 0.12
    const screenConstant = this.nodes.length <= 1500
    const pxToWorld = screenConstant ? 1 / this.scale : 1

    for (const edge of this.edges) {
      if (!this.effectiveVisible[edge.source] || !this.effectiveVisible[edge.target]) continue
      let normal = true
      if (focusIdx != null) {
        normal = edge.source === focusIdx || edge.target === focusIdx
      } else if (edgeTypeActive) {
        normal = this.highlightEdgeTypes.has(edge.edgeType)
      } else if (searchSet) {
        normal = searchSet.has(edge.source) && searchSet.has(edge.target)
      }
      const desiredWidth = edgeStrokeWidth(edge.weight, this.display.edgeThicknessByWeight)
      const widthKey = screenConstant
        ? desiredWidth.toFixed(2)
        : String(this.widthBucket(desiredWidth))
      const alphaMode = normal ? 'n' : 'd'
      const key = `${edge.edgeType}|${alphaMode}|${widthKey}`
      let graphics = this.edgeGroups.get(key)
      if (!graphics) {
        graphics = new Graphics()
        this.edgeRoot.addChild(graphics)
        this.edgeGroups.set(key, graphics)
      }
      used.add(key)
      const sx = this.positions[edge.source * 2] ?? 0
      const sy = this.positions[edge.source * 2 + 1] ?? 0
      const tx = this.positions[edge.target * 2] ?? 0
      const ty = this.positions[edge.target * 2 + 1] ?? 0
      graphics.moveTo(sx, sy).lineTo(tx, ty)
      if (arrows) {
        const arrowKey = `arrow|${key}`
        let arrowGraphics = this.edgeGroups.get(arrowKey)
        if (!arrowGraphics) {
          arrowGraphics = new Graphics()
          this.edgeRoot.addChild(arrowGraphics)
          this.edgeGroups.set(arrowKey, arrowGraphics)
        }
        used.add(arrowKey)
        const dx = tx - sx
        const dy = ty - sy
        const length = Math.hypot(dx, dy)
        if (length > 4) {
          const ux = dx / length
          const uy = dy / length
          const targetRadius = this.nodes[edge.target]?.radius ?? 4
          const tipX = tx - ux * (targetRadius + 2 * pxToWorld)
          const tipY = ty - uy * (targetRadius + 2 * pxToWorld)
          const headLength = (6 + desiredWidth * 1.6) * pxToWorld
          const headHalf = (2.8 + desiredWidth * 0.7) * pxToWorld
          const baseX = tipX - ux * headLength
          const baseY = tipY - uy * headLength
          arrowGraphics
            .moveTo(tipX, tipY)
            .lineTo(baseX - uy * headHalf, baseY + ux * headHalf)
            .lineTo(baseX + uy * headHalf, baseY - ux * headHalf)
        }
      }
    }
    for (const [key, graphics] of this.edgeGroups) {
      if (!used.has(key)) {
        graphics.destroy()
        this.edgeGroups.delete(key)
      }
    }
    for (const key of used) {
      const graphics = this.edgeGroups.get(key)!
      const parts = key.split('|')
      const isArrow = parts[0] === 'arrow'
      if (!isArrow) {
        const edgeType = parts[0]!
        const alphaMode = parts[1]!
        const rawWidth = Number(parts[2] ?? 1)
        const width = screenConstant ? rawWidth / this.scale : rawWidth
        const alpha = hasHighlight ? (alphaMode === 'n' ? normalAlpha : dimAlpha) : 0.72
        graphics.stroke({
          width: Number.isFinite(width) && width > 0 ? width : 1,
          color: this.edgeColor(edgeType),
          alpha,
          cap: 'round',
        })
      } else {
        const edgeType = parts[1]!
        const alphaMode = parts[2]!
        const alpha = hasHighlight ? (alphaMode === 'n' ? normalAlpha : dimAlpha) : 0.72
        graphics.fill({ color: this.edgeColor(edgeType), alpha })
      }
    }
  }

  private visibleEdgeCount(): number {
    let count = 0
    for (const edge of this.edges) {
      if (this.effectiveVisible[edge.source] && this.effectiveVisible[edge.target]) count++
    }
    return count
  }

  private widthBucket(width: number): number {
    return Math.round(width * 2) / 2
  }

  private drawOverlay(): void {
    const overlay = this.overlayLayer
    if (!overlay) return
    overlay.clear()
    if (!this.nodes.length) return
    const inv = 1 / Math.max(0.0001, this.scale)
    const ring = (index: number, extra: number) => {
      const x = this.positions[index * 2] ?? 0
      const y = this.positions[index * 2 + 1] ?? 0
      const entry = this.nodes[index]
      if (!entry) return
      overlay.circle(x, y, entry.radius + extra)
    }
    const selectedIdx = this.selectedId != null ? this.indexById.get(this.selectedId) : undefined
    const hoverIdx = this.hoverId != null ? this.indexById.get(this.hoverId) : undefined
    const centerIdx = this.centerId != null ? this.indexById.get(this.centerId) : undefined
    if (centerIdx != null && this.effectiveVisible[centerIdx]) {
      ring(centerIdx, 4 + 1 * inv)
      overlay.stroke({ width: 2.4 * inv, color: this.theme.accent, alpha: 0.9 })
    }
    if (selectedIdx != null && this.effectiveVisible[selectedIdx]) {
      ring(selectedIdx, 4 + 1 * inv)
      overlay.stroke({ width: 2.2 * inv, color: this.theme.accent, alpha: 0.95 })
    }
    if (this.searchSet && this.searchSet.size) {
      let drawn = 0
      for (const index of this.searchSet) {
        if (index === selectedIdx) continue
        if (drawn >= 200) break
        ring(index, 3.5 + 0.5 * inv)
        drawn++
      }
      if (drawn) overlay.stroke({ width: 1.4 * inv, color: this.theme.accent, alpha: 0.65 })
    }
    if (hoverIdx != null && this.effectiveVisible[hoverIdx] && hoverIdx !== selectedIdx) {
      ring(hoverIdx, 4 + 1 * inv)
      overlay.stroke({ width: 1.8 * inv, color: this.theme.accent, alpha: 0.75 })
    }
  }

  private rebuildLabels(): void {
    if (!this.labelsHost) return
    this.clearLabels()
    if (!this.nodes.length) return
    const ranked: Array<{ index: number; score: number }> = []
    for (let i = 0; i < this.nodes.length; i++) {
      if (!this.effectiveVisible[i]) continue
      const node = this.nodes[i]!.node
      const score = node.degree * (node.node_type === 'doc_section' ? 0.55 : 1.2)
      ranked.push({ index: i, score })
    }
    ranked.sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score
      const ta = this.nodes[a.index]!.node.title
      const tb = this.nodes[b.index]!.node.title
      if (ta !== tb) return ta < tb ? -1 : 1
      const ia = this.nodes[a.index]!.node.id
      const ib = this.nodes[b.index]!.node.id
      return ia < ib ? -1 : ia > ib ? 1 : 0
    })
    const chosen: number[] = []
    const seen = new Set<number>()
    const usedTitles = new Set<string>()
    const add = (index: number, force = false) => {
      if (index < 0 || seen.has(index) || !this.effectiveVisible[index]) return
      const node = this.nodes[index]!.node
      const titleKey = normalizeLabelTitle(node.title || node.id)
      if (!force && usedTitles.has(titleKey)) return
      usedTitles.add(titleKey)
      seen.add(index)
      chosen.push(index)
    }
    for (const id of [this.hoverId, this.selectedId, this.centerId]) {
      if (id != null) add(this.indexById.get(id) ?? -1, true)
    }
    if (this.searchActive) {
      for (const id of this.searchMatchIds) {
        const index = this.indexById.get(id)
        if (index != null) add(index, true)
      }
    }
    for (const entry of ranked) {
      if (chosen.length >= MAX_LABEL_CANDIDATES) break
      add(entry.index)
    }
    const context = document.createElement('canvas').getContext('2d')
    if (context) context.font = '12px ui-sans-serif, system-ui, sans-serif'
    for (const index of chosen) {
      this.appendLabel(index, context)
    }
  }

  private appendLabel(index: number, context: CanvasRenderingContext2D | null): void {
    if (!this.labelsHost || this.labelIndexSet.has(index)) return
    const node = this.nodes[index]?.node
    if (!node) return
    const el = document.createElement('div')
    el.className = `graph-label graph-label--${node.node_type}`
    el.textContent = node.title || node.file_name || node.id
    el.style.display = 'none'
    this.labelsHost.appendChild(el)
    this.labelEls.push(el)
    this.labelIndices.push(index)
    this.labelIndexSet.add(index)
    const width = context
      ? context.measureText(el.textContent ?? '').width
      : (el.textContent ?? '').length * 7
    this.labelSizes.push({ w: Math.min(LABEL_MAX_WIDTH, Math.ceil(width) + 10), h: LABEL_HEIGHT })
  }

  private ensureLabel(index: number): void {
    if (this.labelIndexSet.has(index)) return
    const context = document.createElement('canvas').getContext('2d')
    if (context) context.font = '12px ui-sans-serif, system-ui, sans-serif'
    this.appendLabel(index, context)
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
    if (!this.labelEls.length) return
    const zoomCap = this.scale < 0.5 ? 20 : this.scale < 0.9 ? 60 : this.scale < 1.5 ? 110 : 170
    const densityCap = Math.max(10, Math.floor((this.width * this.height) / 9000))
    const cap = Math.min(zoomCap, densityCap)
    const fade = this.display.labelFade
    const minDegree = fade ? (this.scale < 0.5 ? 8 : this.scale < 0.9 ? 3 : 0) : 0
    const isSpecial = new Map<number, boolean>()
    const specialIds = [this.hoverId, this.selectedId, this.centerId].filter(
      (id): id is string => !!id,
    )
    for (const id of specialIds) {
      const index = this.indexById.get(id)
      if (index != null) isSpecial.set(index, true)
    }
    if (this.searchActive) {
      for (const id of this.searchMatchIds) {
        const index = this.indexById.get(id)
        if (index != null) isSpecial.set(index, true)
      }
    }
    const order: number[] = []
    const normal: number[] = []
    for (let i = 0; i < this.labelEls.length; i++) {
      const index = this.labelIndices[i]!
      if (isSpecial.get(index)) order.push(i)
      else normal.push(i)
    }
    order.push(...normal)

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
            if (
              rect.x1 < other.x2 + 2 &&
              rect.x2 > other.x1 - 2 &&
              rect.y1 < other.y2 + 2 &&
              rect.y2 > other.y1 - 2
            ) {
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

    // Screen-space node circles act as obstacles for labels. Skipped for very
    // large graphs where the grid would cost more than it saves.
    const nodeGrid = new Map<string, Array<{ x1: number; y1: number; x2: number; y2: number }>>()
    if (this.nodes.length <= 1000) {
      for (let i = 0; i < this.nodes.length; i++) {
        if (!this.effectiveVisible[i]) continue
        const entry = this.nodes[i]!
        const sx = (this.positions[i * 2] ?? 0) * this.scale + this.tx
        const sy = (this.positions[i * 2 + 1] ?? 0) * this.scale + this.ty
        const r = entry.radius * this.scale + 1
        if (sx + r < 0 || sx - r > this.width || sy + r < 0 || sy - r > this.height) continue
        const rect = { x1: sx - r, y1: sy - r, x2: sx + r, y2: sy + r }
        const cx1 = Math.floor(rect.x1 / cellW)
        const cx2 = Math.floor(rect.x2 / cellW)
        const cy1 = Math.floor(rect.y1 / cellH)
        const cy2 = Math.floor(rect.y2 / cellH)
        for (let cy = cy1; cy <= cy2; cy++) {
          for (let cx = cx1; cx <= cx2; cx++) {
            const key = `${cx}:${cy}`
            const cell = nodeGrid.get(key)
            if (cell) cell.push(rect)
            else nodeGrid.set(key, [rect])
          }
        }
      }
    }
    const nodeCollides = (rect: { x1: number; y1: number; x2: number; y2: number }) => {
      if (!nodeGrid.size) return false
      const cx1 = Math.floor(rect.x1 / cellW)
      const cx2 = Math.floor(rect.x2 / cellW)
      const cy1 = Math.floor(rect.y1 / cellH)
      const cy2 = Math.floor(rect.y2 / cellH)
      for (let cy = cy1; cy <= cy2; cy++) {
        for (let cx = cx1; cx <= cx2; cx++) {
          const cell = nodeGrid.get(`${cx}:${cy}`)
          if (!cell) continue
          for (const other of cell) {
            if (rect.x1 < other.x2 && rect.x2 > other.x1 && rect.y1 < other.y2 && rect.y2 > other.y1) {
              return true
            }
          }
        }
      }
      return false
    }

    // Reserve the legend area (bottom-left) so labels don't sit under it.
    if (this.nodes.length <= 1000) {
      addRect({ x1: 0, y1: this.height - 54, x2: Math.min(this.width, 560), y2: this.height })
    }

    let placed = 0
    for (const i of order) {
      const el = this.labelEls[i]
      const index = this.labelIndices[i]
      const entry = index != null ? this.nodes[index] : undefined
      if (!el || !entry) continue
      const special = !!isSpecial.get(index!)
      if (!special) {
        if (placed >= cap) {
          el.style.display = 'none'
          continue
        }
        if (this.focusSet && !this.focusSet.has(index!)) {
          el.style.display = 'none'
          continue
        }
        if (this.edgeHighlightSet && !this.edgeHighlightSet.has(index!)) {
          el.style.display = 'none'
          continue
        }
        if (this.searchSet && !this.searchSet.has(index!)) {
          el.style.display = 'none'
          continue
        }
        if (entry.node.node_type === 'doc_section' && this.scale < 1.0) {
          el.style.display = 'none'
          continue
        }
        if (entry.node.degree < minDegree) {
          el.style.display = 'none'
          continue
        }
      }
      const wx = this.positions[index! * 2] ?? 0
      const wy = this.positions[index! * 2 + 1] ?? 0
      const sx = wx * this.scale + this.tx
      const sy = wy * this.scale + this.ty
      const size = this.labelSizes[i] ?? { w: 120, h: LABEL_HEIGHT }
      const radius = Math.max(2, entry.radius * this.scale)
      const candidates = [
        { x: sx - size.w / 2, y: sy - radius - 6 - size.h },
        { x: sx - size.w / 2, y: sy + radius + 6 },
        { x: sx + radius + 6, y: sy - size.h / 2 },
        { x: sx - radius - 6 - size.w, y: sy - size.h / 2 },
        { x: sx - size.w / 2, y: sy - radius - 20 - size.h },
        { x: sx - size.w / 2, y: sy + radius + 20 },
      ]
      const isContainer = entry.node.node_type === 'doc' || entry.node.node_type === 'code_file'
      let placedRect: { x1: number; y1: number; x2: number; y2: number } | null = null
      for (const candidate of candidates) {
        const rect = {
          x1: candidate.x,
          y1: candidate.y,
          x2: candidate.x + size.w,
          y2: candidate.y + size.h,
        }
        if (!Number.isFinite(rect.x1) || !Number.isFinite(rect.y1) || !Number.isFinite(rect.x2) || !Number.isFinite(rect.y2)) continue
        if (rect.x1 < 0 || rect.x2 > this.width || rect.y1 < 0 || rect.y2 > this.height) continue
        if (collides(rect)) continue
        if (!special && nodeCollides(rect)) continue
        placedRect = rect
        break
      }
      if (!placedRect && isContainer && !special) {
        // Container labels (documents / code files) are the primary anchors of
        // the graph; keep them visible even if every free slot is taken.
        for (const candidate of candidates.slice(0, 4)) {
          const rect = {
            x1: candidate.x,
            y1: candidate.y,
            x2: candidate.x + size.w,
            y2: candidate.y + size.h,
          }
          if (rect.x1 < 0 || rect.x2 > this.width || rect.y1 < 0 || rect.y2 > this.height) continue
          if (collides(rect)) continue
          placedRect = rect
          break
        }
      }
      if (!placedRect) {
        el.style.display = 'none'
        continue
      }
      addRect(placedRect)
      placed++
      el.style.display = ''
      el.style.transform = `translate3d(${placedRect.x1.toFixed(1)}px, ${placedRect.y1.toFixed(1)}px, 0)`
    }
  }

  setCamera(tx: number, ty: number, scale: number): void {
    this.tx = tx
    this.ty = ty
    this.scale = Math.max(0.08, Math.min(4, scale))
    if (this.viewport) {
      this.viewport.position.set(tx, ty)
      this.viewport.scale.set(this.scale)
    }
    this.drawOverlay()
    this.scheduleLabelUpdate()
    this.scheduleEdgeRedraw()
    this.render()
  }

  private scheduleEdgeRedraw(): void {
    if (this.nodes.length > 1500 || this.edgeRedrawTimer) return
    this.edgeRedrawTimer = setTimeout(() => {
      this.edgeRedrawTimer = null
      if (!this.app) return
      this.drawEdges()
      this.render()
    }, 60)
  }

  panBy(dx: number, dy: number): void {
    this.userAdjustedCamera = true
    this.setCamera(this.tx + dx, this.ty + dy, this.scale)
  }

  zoomAt(screenX: number, screenY: number, factor: number): void {
    this.userAdjustedCamera = true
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
    for (let i = 0; i < this.nodes.length; i++) {
      if (!this.effectiveVisible[i]) continue
      const x = this.positions[i * 2] ?? 0
      const y = this.positions[i * 2 + 1] ?? 0
      minX = Math.min(minX, x)
      maxX = Math.max(maxX, x)
      minY = Math.min(minY, y)
      maxY = Math.max(maxY, y)
    }
    if (!Number.isFinite(minX)) return
    const w = Math.max(1, maxX - minX)
    const h = Math.max(1, maxY - minY)
    const scale = Math.min(this.width / w, this.height / h) * 0.9
    this.userAdjustedCamera = false
    this.setCamera(
      this.width / 2 - ((minX + maxX) / 2) * scale,
      this.height / 2 - ((minY + maxY) / 2) * scale,
      scale,
    )
  }

  centerOnNode(id: string, minScale = 0.9): void {
    const index = this.indexById.get(id)
    if (index == null) return
    const x = this.positions[index * 2] ?? 0
    const y = this.positions[index * 2 + 1] ?? 0
    const scale = Math.max(this.scale, minScale)
    this.userAdjustedCamera = true
    this.setCamera(this.width / 2 - x * scale, this.height / 2 - y * scale, scale)
  }

  screenToWorld(screenX: number, screenY: number): { x: number; y: number } {
    return { x: (screenX - this.tx) / this.scale, y: (screenY - this.ty) / this.scale }
  }

  screenPosition(id: string): { x: number; y: number } | null {
    const index = this.indexById.get(id)
    if (index == null) return null
    const x = this.positions[index * 2] ?? 0
    const y = this.positions[index * 2 + 1] ?? 0
    return { x: x * this.scale + this.tx, y: y * this.scale + this.ty }
  }

  hitTest(screenX: number, screenY: number): GraphHit | null {
    if (!this.quad) return null
    const wx = (screenX - this.tx) / this.scale
    const wy = (screenY - this.ty) / this.scale
    const point = this.quad.find(wx, wy, 16 / this.scale)
    if (!point) return null
    const index = point.index
    if (!this.effectiveVisible[index]) return null
    const entry = this.nodes[index]
    if (!entry) return null
    const tolerance = entry.radius + Math.max(4, 6 / this.scale)
    const dx = wx - point.x
    const dy = wy - point.y
    if (dx * dx + dy * dy > tolerance * tolerance) return null
    return { node: entry.node, index, x: point.x, y: point.y }
  }

  /** Visible nodes sorted by degree then id, for keyboard Tab traversal. */
  focusOrder(): string[] {
    const list: Array<{ id: string; degree: number }> = []
    for (let i = 0; i < this.nodes.length; i++) {
      if (!this.effectiveVisible[i]) continue
      const node = this.nodes[i]!.node
      list.push({ id: node.id, degree: node.degree })
    }
    list.sort((a, b) => {
      if (a.degree !== b.degree) return b.degree - a.degree
      return a.id < b.id ? -1 : a.id > b.id ? 1 : 0
    })
    return list.map((item) => item.id)
  }

  private dragPosition = { x: 0, y: 0 }

  beginNodeDrag(index: number): void {
    this.draggingIndex = index
    this.dragPosition = {
      x: this.positions[index * 2] ?? 0,
      y: this.positions[index * 2 + 1] ?? 0,
    }
  }

  moveDraggedNode(worldX: number, worldY: number): void {
    const index = this.draggingIndex
    if (index == null) return
    this.dragPosition = { x: worldX, y: worldY }
    this.positions[index * 2] = worldX
    this.positions[index * 2 + 1] = worldY
    const particle = this.nodeParticles[index]
    if (particle) {
      particle.x = worldX
      particle.y = worldY
    }
    this.drawEdges()
    this.rebuildQuadtree()
    this.drawOverlay()
    this.scheduleLabelUpdate()
    this.render()
  }

  endNodeDrag(): string | null {
    const index = this.draggingIndex
    this.draggingIndex = null
    if (index == null) return null
    return this.nodes[index]?.node.id ?? null
  }

  render(): void {
    if (!this.app) return
    const started = performance.now()
    this.app.renderer.render(this.app.stage)
    this.debugMetrics.renderMs = performance.now() - started
  }

  destroy(): void {
    cancelAnimationFrame(this.labelRaf)
    if (this.edgeRedrawTimer) {
      clearTimeout(this.edgeRedrawTimer)
      this.edgeRedrawTimer = null
    }
    this.resizeObserver?.disconnect()
    this.resizeObserver = null
    this.clearLabels()
    this.clearGraphObjects()
    for (const graphics of this.edgeGroups.values()) graphics.destroy()
    this.edgeGroups.clear()
    this.circleTexture?.destroy()
    this.circleTexture = null
    this.app?.destroy(true, { children: true })
    this.app = null
    this.viewport = null
    this.edgeRoot = null
    this.nodeLayer = null
    this.overlayLayer = null
  }
}
