import { get } from '@/utils/request'

export type GraphNodeType = 'code_file' | 'doc' | 'doc_section'
export type GraphEdgeType = 'contains' | 'imports' | 'references'
export type GraphPathKind = 'file' | 'folder' | 'heading' | ''
export type GraphLocalDepth = 1 | 2

export interface KnowledgeGraphNode {
  id: string
  node_type: GraphNodeType
  parent_id: string
  title: string
  path: string
  path_kind: GraphPathKind
  file_name: string
  knowledge_id: string
  folder_id: string
  folder_path: string
  size_bytes: number
  line_count: number
  degree: number
  in_degree: number
  out_degree: number
}

export interface KnowledgeGraphNodeDetail extends KnowledgeGraphNode {
  card_summary: string
  card_summary_source: string
  metadata: Record<string, unknown>
}

export interface KnowledgeGraphEdge {
  from_node_id: string
  to_node_id: string
  edge_type: GraphEdgeType
  weight: number
}

export interface KnowledgeGraphView {
  knowledge_base_id: string
  graph_enabled: boolean
  total_node_count: number
  total_edge_count: number
  returned_node_count: number
  truncated: boolean
  pending_knowledge_count: number
  failed_knowledge_count: number
  nodes: KnowledgeGraphNode[]
  edges: KnowledgeGraphEdge[]
}

export interface KnowledgeGraphLocalView extends KnowledgeGraphView {
  center_node_id: string
  center: KnowledgeGraphNodeDetail | null
}

export interface KnowledgeGraphQueryParams {
  node_types?: string
  folder_path?: string
}

export function getKnowledgeGraph(kbId: string, params?: KnowledgeGraphQueryParams) {
  const query = new URLSearchParams()
  if (params?.node_types) query.set('node_types', params.node_types)
  if (params?.folder_path) query.set('folder_path', params.folder_path)
  const qs = query.toString()
  return get(`/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/graph${qs ? `?${qs}` : ''}`)
}

export function getKnowledgeGraphLocal(kbId: string, nodeId: string, depth: GraphLocalDepth = 1) {
  const query = new URLSearchParams()
  query.set('node_id', nodeId)
  query.set('depth', String(depth))
  return get(
    `/api/v1/knowledge-bases/${encodeURIComponent(kbId)}/graph/local?${query.toString()}`,
  )
}
