import type {
  GraphEdgeType,
  GraphNodeType,
  KnowledgeGraphEdge,
  KnowledgeGraphNode,
  KnowledgeGraphQueryParams,
} from '@/api/knowledge-base/graph'

export const GRAPH_NODE_TYPES: GraphNodeType[] = ['code_file', 'doc', 'doc_section']
export const GRAPH_NODE_SIZE_MODES = ['degree', 'uniform'] as const
export const GRAPH_MIN_SCALE = 0.08
export const GRAPH_MAX_SCALE = 4
export type GraphNodeSizeMode = (typeof GRAPH_NODE_SIZE_MODES)[number]

export interface GraphCamera {
  tx: number
  ty: number
  scale: number
}

export interface GraphBounds {
  minX: number
  minY: number
  maxX: number
  maxY: number
}

export function fitGraphCamera(bounds: GraphBounds, width: number, height: number): GraphCamera {
  const w = Math.max(1, bounds.maxX - bounds.minX)
  const h = Math.max(1, bounds.maxY - bounds.minY)
  const rawScale = Math.min(width / w, height / h) * 0.9
  const scale = Math.max(GRAPH_MIN_SCALE, Math.min(GRAPH_MAX_SCALE, rawScale))
  return {
    tx: width / 2 - ((bounds.minX + bounds.maxX) / 2) * scale,
    ty: height / 2 - ((bounds.minY + bounds.maxY) / 2) * scale,
    scale,
  }
}

export const GRAPH_NODE_TYPE_ORDER: Record<string, number> = {
  doc: 0,
  code_file: 1,
  doc_section: 2,
}

export const GRAPH_EDGE_TYPE_ORDER: Record<GraphEdgeType, number> = {
  contains: 0,
  imports: 1,
  references: 2,
}

export interface GraphFilters {
  nodeTypes: GraphNodeType[]
  folderPath: string
  showOrphans: boolean
}

export interface GraphSubset {
  nodes: KnowledgeGraphNode[]
  edges: KnowledgeGraphEdge[]
}

export interface GraphRelationItem {
  edge: KnowledgeGraphEdge
  direction: 'out' | 'in'
  other: KnowledgeGraphNode
}

export function normalizeFolderFilter(path: string): string {
  return (path || '').trim().replace(/^\/+|\/+$/g, '')
}

/** Folder filter is a knowledge-base relative prefix match; root means no filter. */
export function folderMatches(folderPath: string, filter: string): boolean {
  const normalizedFilter = normalizeFolderFilter(filter)
  if (!normalizedFilter) return true
  const normalizedPath = normalizeFolderFilter(folderPath)
  return normalizedPath === normalizedFilter || normalizedPath.startsWith(`${normalizedFilter}/`)
}

export function edgeKey(edge: Pick<KnowledgeGraphEdge, 'from_node_id' | 'to_node_id' | 'edge_type'>): string {
  return `${edge.from_node_id}\u0000${edge.to_node_id}\u0000${edge.edge_type}`
}

export function normalizeNodeTypes(types: Iterable<string>): GraphNodeType[] {
  const wanted = new Set(types)
  return GRAPH_NODE_TYPES.filter((type) => wanted.has(type))
}

export function filterGraph(
  nodes: KnowledgeGraphNode[],
  edges: KnowledgeGraphEdge[],
  filters: GraphFilters,
): GraphSubset {
  const typeSet = new Set(filters.nodeTypes)
  const kept = new Map<string, KnowledgeGraphNode>()
  if (typeSet.size === 0) return { nodes: [], edges: [] }
  for (const node of nodes) {
    if (!typeSet.has(node.node_type)) continue
    if (!folderMatches(node.folder_path, filters.folderPath)) continue
    if (!filters.showOrphans && node.degree === 0) continue
    kept.set(node.id, node)
  }
  const visibleEdges = edges.filter((edge) => kept.has(edge.from_node_id) && kept.has(edge.to_node_id))
  return { nodes: [...kept.values()], edges: visibleEdges }
}

export function buildAdjacency(edges: KnowledgeGraphEdge[]): Map<string, Set<string>> {
  const adjacency = new Map<string, Set<string>>()
  const add = (from: string, to: string) => {
    if (from === to) return
    let set = adjacency.get(from)
    if (!set) {
      set = new Set()
      adjacency.set(from, set)
    }
    set.add(to)
  }
  for (const edge of edges) {
    add(edge.from_node_id, edge.to_node_id)
    add(edge.to_node_id, edge.from_node_id)
  }
  return adjacency
}

export function matchesSearch(node: KnowledgeGraphNode, query: string): boolean {
  const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (!tokens.length) return false
  const haystack = `${node.title}\n${node.path}\n${node.file_name}\n${node.folder_path}`.toLowerCase()
  return tokens.every((token) => haystack.includes(token))
}

export function searchMatchIds(nodes: KnowledgeGraphNode[], query: string): string[] {
  if (!query.trim()) return []
  return nodes
    .filter((node) => matchesSearch(node, query))
    .sort((a, b) => {
      if (a.degree !== b.degree) return b.degree - a.degree
      if (a.title !== b.title) return a.title < b.title ? -1 : 1
      return a.id < b.id ? -1 : a.id > b.id ? 1 : 0
    })
    .map((node) => node.id)
}

export function nextSearchMatch(ids: string[], currentId: string | null): string | null {
  if (!ids.length) return null
  const index = currentId ? ids.indexOf(currentId) : -1
  if (index < 0) return ids[0]!
  return ids[(index + 1) % ids.length]!
}

const NODE_RADIUS_BY_TYPE: Record<string, { base: number; max: number; growth: number }> = {
  doc: { base: 5, max: 16, growth: 1.3 },
  code_file: { base: 4, max: 12, growth: 1.15 },
  doc_section: { base: 3, max: 10, growth: 1.0 },
}

export function nodeRadius(
  degree: number,
  options: { mode: GraphNodeSizeMode; isolated?: boolean; nodeType?: string },
): number {
  if (options.mode === 'uniform') return options.isolated ? 4.2 : 6
  const spec = NODE_RADIUS_BY_TYPE[options.nodeType ?? 'doc_section'] ?? NODE_RADIUS_BY_TYPE.doc_section!
  const base = Math.min(spec.max, spec.base + Math.log2(Math.max(0, degree) + 1) * spec.growth)
  return options.isolated ? base * 0.7 : base
}

export function edgeStrokeWidth(weight: number, byWeight: boolean): number {
  if (!byWeight) return 1
  return 1.25 + Math.min(2.4, Math.log2(Math.max(1, weight)) * 0.6)
}

export function deriveGraphSeed(kbId: string): number {
  let hash = 2166136261
  for (let i = 0; i < kbId.length; i++) {
    hash ^= kbId.charCodeAt(i)
    hash = Math.imul(hash, 16777619)
  }
  return (hash >>> 0) || 1
}

export function isDefaultServerFilters(filters: GraphFilters): boolean {
  return filters.nodeTypes.length === GRAPH_NODE_TYPES.length && !normalizeFolderFilter(filters.folderPath)
}

export function graphQueryParams(filters: GraphFilters): KnowledgeGraphQueryParams {
  const params: KnowledgeGraphQueryParams = {}
  if (filters.nodeTypes.length !== GRAPH_NODE_TYPES.length) {
    params.node_types = filters.nodeTypes.join(',')
  }
  const folder = normalizeFolderFilter(filters.folderPath)
  if (folder) params.folder_path = folder
  return params
}

/** Side panel direct relations, capped at 20, ordered by edge type then weight. */
export function sidePanelRelations(
  centerId: string,
  nodesById: Map<string, KnowledgeGraphNode>,
  edges: KnowledgeGraphEdge[],
  limit = 20,
): GraphRelationItem[] {
  const items: GraphRelationItem[] = []
  for (const edge of edges) {
    let otherId = ''
    let direction: 'out' | 'in' = 'out'
    if (edge.from_node_id === centerId && edge.to_node_id !== centerId) {
      otherId = edge.to_node_id
    } else if (edge.to_node_id === centerId && edge.from_node_id !== centerId) {
      otherId = edge.from_node_id
      direction = 'in'
    } else {
      continue
    }
    const other = nodesById.get(otherId)
    if (!other) continue
    items.push({ edge, direction, other })
  }
  items.sort((a, b) => {
    const typeA = GRAPH_EDGE_TYPE_ORDER[a.edge.edge_type] ?? 9
    const typeB = GRAPH_EDGE_TYPE_ORDER[b.edge.edge_type] ?? 9
    if (typeA !== typeB) return typeA - typeB
    if (a.edge.weight !== b.edge.weight) return b.edge.weight - a.edge.weight
    if (a.other.title !== b.other.title) return a.other.title < b.other.title ? -1 : 1
    return a.other.id < b.other.id ? -1 : a.other.id > b.other.id ? 1 : 0
  })
  return items.slice(0, limit)
}

export function nodeDocumentNodeId(node: Pick<KnowledgeGraphNode, 'knowledge_id' | 'node_type'>): string {
  if (!node.knowledge_id) return ''
  return node.node_type === 'code_file' ? `k:${node.knowledge_id}` : `d:${node.knowledge_id}`
}
