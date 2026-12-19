import { get, post, put, del, postUpload, getDown } from "../../utils/request";
import type { KnowledgeProcessOverrides } from '@/types/knowledgeProcess';

export interface KnowledgeAssetUpload {
  reference: string
  handle: string
  mime_type: string
  size: number
  original_name: string
  deduped: boolean
  asset_group?: string
}

// Upload one image into the knowledge-base asset store. The server writes a
// stable resource:// reference; the editor inserts it into the Markdown body.
const ASSET_MAX_BYTES = 10 * 1024 * 1024
const ASSET_MIME_TYPES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp'])

export function uploadKnowledgeAsset(kbId: string, file: File): Promise<KnowledgeAssetUpload> {
  if (!ASSET_MIME_TYPES.has(file.type)) {
    return Promise.reject(new Error('unsupported image type (png/jpeg/gif/webp only)'))
  }
  if (file.size > ASSET_MAX_BYTES) {
    return Promise.reject(new Error('image exceeds 10MB'))
  }
  const form = new FormData()
  form.append('file', file)
  return postUpload(`/api/v1/knowledge-bases/${kbId}/assets`, form) as Promise<KnowledgeAssetUpload>
}

function buildQuery(params?: Record<string, unknown>): string {
  if (!params) return ''
  const query = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    query.set(key, String(value))
  }
  const encoded = query.toString()
  return encoded ? `?${encoded}` : ''
}

// 知识库管理 API（列表、创建、获取、更新、删除、复制）
export function listKnowledgeBases(params?: {
  agent_id?: string;
  agent_source_tenant_id?: string;
  /**
   * Optional creator filter. Server-side semantics:
   *   - "mine"   → only KBs whose creator_id matches the caller
   *   - "others" → only KBs created by someone else in this tenant
   *   - omitted/"all" → no filter
   */
  creator?: 'all' | 'mine' | 'others';
}) {
  const query = new URLSearchParams();
  if (params?.agent_id) query.set('agent_id', params.agent_id);
  if (params?.agent_source_tenant_id) query.set('agent_source_tenant_id', params.agent_source_tenant_id);
  if (params?.creator && params.creator !== 'all') query.set('creator', params.creator);
  const qs = query.toString();
  return get(qs ? `/api/v1/knowledge-bases?${qs}` : '/api/v1/knowledge-bases');
}

// Read-only vector-store binding metadata enriched onto every KB
// response (list, create, get, update, pin). Source carries where the
// binding points; status reports whether that target is currently
// reachable by the server.
//
//   - source 'env'    → KB uses the tenant's env-configured store
//                       (RETRIEVE_DRIVER). vector_store_id is null and
//                       vector_store_name is the localized "System
//                       default" label; vector_store_engine_type still
//                       reports the underlying engine (e.g. "postgres").
//   - source 'user'   → KB is bound to a tenant-owned VectorStore.
//                       vector_store_id / name / engine_type are real.
//   - status 'unavailable' → the binding cannot be reached right now
//                       (deleted row, registry miss, transient infra
//                       failure). Operators recover via the global
//                       Vector Stores settings page.
export type VectorStoreSource = 'env' | 'user' | 'unavailable';
export type VectorStoreStatus = 'available' | 'unavailable';

export interface KnowledgeBaseStoreView {
  vector_store_id?: string | null;
  vector_store_name?: string;
  vector_store_engine_type?: string;
  vector_store_source?: VectorStoreSource;
  vector_store_status?: VectorStoreStatus;
}

export function createKnowledgeBase(data: {
  name: string;
  description?: string;
  type?: 'document' | 'faq';
  chunking_config?: any;
  embedding_model_id?: string;
  summary_model_id?: string;
  auto_tag_config?: { enabled: boolean; model_id?: string; max_tags?: number; skip_if_tagged?: boolean };
  // Opt-in binding to a specific tenant-owned VectorStore. Omit (or
  // send undefined / empty string) to fall back to the env-configured
  // store. Immutable after creation — UpdateKnowledgeBase intentionally
  // does not accept this field.
  vector_store_id?: string;
  // Concrete tenant-owned storage instance. When omitted, the tenant default
  // backend is bound by the server at creation time.
  storage_backend_id?: string;
  vlm_config?: {
    enabled: boolean;
    model_id?: string;
    description_language?: string;
    custom_instructions?: string;
  };
  storage_provider_config?: { provider: string };
  storage_config?: any; // legacy, kept for backward compat (dual-write)
  asr_config?: {
    enabled: boolean;
    model_id?: string;
    language?: string;
  };
  extract_config?: any;
  faq_config?: { index_mode: string; question_index_mode?: string };
  gaze_config?: {
    synthesis_model_id?: string;
    max_pages_per_ingest?: number;
    extraction_granularity?: 'focused' | 'standard' | 'exhaustive';
    content_instructions?: string;
    extraction_instructions?: string;
  };
  indexing_strategy?: {
    vector_enabled: boolean;
    keyword_enabled: boolean;
    gaze_enabled: boolean;
    graph_enabled: boolean;
  };
  graph_enabled?: boolean;
  card_coarse_enabled?: boolean;
}) {
  return post(`/api/v1/knowledge-bases`, data);
}

export function getKnowledgeBaseById(id: string, options?: { agent_id?: string; agent_source_tenant_id?: string }) {
  const query = new URLSearchParams();
  if (options?.agent_id) query.set('agent_id', options.agent_id);
  if (options?.agent_source_tenant_id) query.set('agent_source_tenant_id', options.agent_source_tenant_id);
  const qs = query.toString();
  return get(qs ? `/api/v1/knowledge-bases/${id}?${qs}` : `/api/v1/knowledge-bases/${id}`);
}

export function updateKnowledgeBase(id: string, data: {
  name: string;
  description?: string;
  config?: {
    chunking_config?: any;
    image_processing_config?: any;
    faq_config?: any;
    gaze_config?: {
      synthesis_model_id?: string;
      max_pages_per_ingest?: number;
      extraction_granularity?: 'focused' | 'standard' | 'exhaustive';
      content_instructions?: string;
      extraction_instructions?: string;
    };
    auto_tag_config?: { enabled: boolean; model_id?: string; max_tags?: number; skip_if_tagged?: boolean };
    indexing_strategy?: {
      vector_enabled: boolean;
      keyword_enabled: boolean;
      gaze_enabled: boolean;
      graph_enabled: boolean;
    };
    graph_enabled?: boolean;
    card_coarse_enabled?: boolean;
  }
}) {
  return put(`/api/v1/knowledge-bases/${id}`, data);
}

export function rebuildKBIndex(kbId: string) {
  return post(`/api/v1/knowledge-bases/${kbId}/rebuild-index`, {});
}

// 消费者门户发布标记: 仅 Admin+ 可调用(§2.13)
export function setKnowledgeBaseVisibility(kbId: string, visibility: 'private' | 'internal' | 'public') {
  return put(`/api/v1/knowledge-bases/${kbId}/visibility`, { visibility });
}

export function deleteKnowledgeBase(id: string) {
  return del(`/api/v1/knowledge-bases/${id}`);
}

export function copyKnowledgeBase(data: { source_id: string; target_id?: string }) {
  return post(`/api/v1/knowledge-bases/copy`, data);
}

export function duplicateKnowledgeBase(id: string) {
  return post(`/api/v1/knowledge-bases/${id}/duplicate`);
}

// 获取可移动目标知识库列表（同类型、同Embedding模型）
export function listMoveTargets(sourceKbId: string) {
  return get(`/api/v1/knowledge-bases/${sourceKbId}/move-targets`);
}

// 移动知识到其他知识库
export function moveKnowledge(data: {
  knowledge_ids: string[];
  source_kb_id: string;
  target_kb_id: string;
  mode: 'reuse_vectors' | 'reparse';
}) {
  return post('/api/v1/knowledge/move', data);
}

// 获取知识移动进度
export function getKnowledgeMoveProgress(taskId: string) {
  return get(`/api/v1/knowledge/move/progress/${taskId}`);
}

export function togglePinKnowledgeBase(id: string) {
  return put(`/api/v1/knowledge-bases/${id}/pin`);
}

// 知识文件 API（基于具体知识库）
// data.tag_ids: 可选，指定知识所属的多个标签 ID
export function uploadKnowledgeFile(
  kbId: string,
  data: {
    file: File
    tag_ids?: string[]
    fileName?: string
    process_config?: KnowledgeProcessOverrides | string
    [key: string]: any
  } = { file: new File([], '') },
  onProgress?: (progressEvent: any) => void,
) {
  const formData = new FormData();
  Object.keys(data).forEach(key => {
    const value = data[key];
    if (value === undefined) return;
    if (key === 'tag_ids' && Array.isArray(value)) {
      formData.append(key, value.join(','));
    } else if (key === 'process_config' && value && typeof value !== 'string') {
      formData.append(key, JSON.stringify(value));
    } else {
      formData.append(key, value);
    }
  });
  return postUpload(`/api/v1/knowledge-bases/${kbId}/knowledge/file`, formData, onProgress);
}

export function uploadKnowledgeArchive(
  kbId: string,
  data: {
    file: File
    tag_ids?: string[]
    process_config?: KnowledgeProcessOverrides | string
  },
  onProgress?: (progressEvent: any) => void,
) {
  const formData = new FormData();
  formData.append('file', data.file);
  if (data.tag_ids && data.tag_ids.length > 0) {
    formData.append('tag_ids', data.tag_ids.join(','));
  }
  if (data.process_config) {
    formData.append(
      'process_config',
      typeof data.process_config === 'string'
        ? data.process_config
        : JSON.stringify(data.process_config),
    );
  }
  return postUpload(`/api/v1/knowledge-bases/${kbId}/knowledge/archive`, formData, onProgress);
}

// 文件夹批量导入：Markdown 与图片一起上传，后端按 zip 同款管线解析引用并迁移图片。
// 浏览器 multipart 的 filename 会被服务端剥掉目录，所以相对路径单独走 paths 字段。
export function uploadKnowledgeFolder(
  kbId: string,
  data: {
    files: File[]
    target_folder?: string
    tag_ids?: string[]
    process_config?: KnowledgeProcessOverrides | string
  },
  onProgress?: (progressEvent: any) => void,
) {
  const formData = new FormData();
  for (const file of data.files) {
    const relative = (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name;
    formData.append('files', file, file.name);
    formData.append('paths', relative);
  }
  if (data.target_folder) {
    formData.append('target_folder', data.target_folder);
  }
  if (data.tag_ids && data.tag_ids.length > 0) {
    formData.append('tag_ids', data.tag_ids.join(','));
  }
  if (data.process_config) {
    formData.append(
      'process_config',
      typeof data.process_config === 'string'
        ? data.process_config
        : JSON.stringify(data.process_config),
    );
  }
  return postUpload(`/api/v1/knowledge-bases/${kbId}/knowledge/import-folder`, formData, onProgress);
}

// 从URL创建知识
// data.tag_ids: 可选，指定知识所属的多个标签 ID
export function createKnowledgeFromURL(
  kbId: string,
  data: { url: string; enable_multimodel?: boolean; tag_ids?: string[]; process_config?: KnowledgeProcessOverrides },
) {
  return post(`/api/v1/knowledge-bases/${kbId}/knowledge/url`, data);
}

// 手工创建知识
// data.tag_ids: 可选，指定知识所属的标签 ID
export function createManualKnowledge(
  kbId: string,
  data: {
    title: string
    content: string
    status: string
    tag_ids?: string[]
    process_config?: KnowledgeProcessOverrides
  },
) {
  return post(`/api/v1/knowledge-bases/${kbId}/knowledge/manual`, data);
}

export function listKnowledgeFiles(
  kbId: string,
  params: {
    page: number;
    page_size: number;
    tag_ids?: string;
    keyword?: string;
    file_type?: string;
    parse_status?: string;
    source?: string;
    start_time?: string;
    end_time?: string;
    /**
     * Folder to browse. An empty string means the knowledge base root, so the
     * parameter is only sent when it is defined — leaving it out lists every
     * folder (the flat view).
     */
    folder_path?: string;
    /** Authoritative real folder id; send this in new code. */
    folder_id?: string;
    /** Include documents stored in sub-folders. */
    folder_recursive?: boolean;
  },
) {
  const query = new URLSearchParams();
  query.append('page', String(params.page));
  query.append('page_size', String(params.page_size));
  if (params.tag_ids) query.append('tag_ids', params.tag_ids);
  if (params.keyword) query.append('keyword', params.keyword);
  if (params.file_type) query.append('file_type', params.file_type);
  if (params.parse_status) query.append('parse_status', params.parse_status);
  if (params.source) query.append('source', params.source);
  if (params.start_time) query.append('start_time', params.start_time);
  if (params.end_time) query.append('end_time', params.end_time);
  if (params.folder_id !== undefined) {
    query.append('folder_id', params.folder_id);
    if (params.folder_recursive) query.append('folder_recursive', 'true');
  } else if (params.folder_path !== undefined) {
    query.append('folder_path', params.folder_path);
    if (params.folder_recursive) query.append('folder_recursive', 'true');
  }
  const qs = query.toString();
  return get(`/api/v1/knowledge-bases/${kbId}/knowledge?${qs}`);
}

/** One node of the knowledge base folder tree. */
export interface KnowledgeFolderNode {
  /** Stable folder id used by folder CRUD. */
  id?: string;
  /** Parent folder id; empty for top-level folders. */
  parent_id?: string;
  is_root?: boolean;
  /** Canonical folder path, e.g. "docs/spec". */
  path: string;
  /** Last segment of the path, used as the row label. */
  name: string;
  /** Documents stored directly in this folder. */
  document_count: number;
  /** Documents in this folder plus every descendant folder. */
  total_count: number;
  children?: KnowledgeFolderNode[];
}

export interface KnowledgeFolderTree {
  /** Root folder id used for filing documents at the KB top level. */
  root_folder_id?: string;
  /** Documents that are not part of any uploaded folder. */
  root_document_count: number;
  /** Documents in the whole knowledge base. */
  total_document_count: number;
  folders: KnowledgeFolderNode[];
}

export function listKnowledgeFolders(kbId: string) {
  return get(`/api/v1/knowledge-bases/${kbId}/knowledge/folders`);
}

/** Create an empty real folder under parentId. */
export function createKnowledgeFolder(kbId: string, parentId: string, name: string) {
  return post(`/api/v1/knowledge-bases/${kbId}/knowledge/folders`, {
    parent_id: parentId,
    name,
  });
}

/** Rename and/or move a real folder by id. */
export function updateKnowledgeFolder(
  kbId: string,
  folderId: string,
  body: { name?: string; parent_id?: string },
) {
  return put(`/api/v1/knowledge-bases/${kbId}/knowledge/folders/${folderId}`, body);
}

/** Delete an empty real folder. */
export function deleteKnowledgeFolder(kbId: string, folderId: string) {
  return del(`/api/v1/knowledge-bases/${kbId}/knowledge/folders/${folderId}`);
}

/**
 * Re-file documents into a real folder id ('' = knowledge base root). Only the
 * grouping changes; documents are not re-parsed.
 */
export function moveKnowledgeToFolder(kbId: string, ids: string[], folderId: string) {
  return post('/api/v1/knowledge/folder', {
    kb_id: kbId,
    knowledge_ids: ids,
    folder_id: folderId,
  });
}

/** Rename or move a folder together with everything below it. */
export function renameKnowledgeFolder(kbId: string, from: string, to: string) {
  return put(`/api/v1/knowledge-bases/${kbId}/knowledge/folders`, { from, to });
}

export function getKnowledgeDetails(id: string, options?: { agent_id?: string; agent_source_tenant_id?: string }) {
  const query = new URLSearchParams();
  if (options?.agent_id) query.set('agent_id', options.agent_id);
  if (options?.agent_source_tenant_id) query.set('agent_source_tenant_id', options.agent_source_tenant_id);
  const qs = query.toString();
  return get(qs ? `/api/v1/knowledge/${id}?${qs}` : `/api/v1/knowledge/${id}`);
}

export function updateManualKnowledge(
  id: string,
  data: { title: string; content: string; status: string; process_config?: KnowledgeProcessOverrides },
) {
  return put(`/api/v1/knowledge/manual/${id}`, data);
}

export function reparseKnowledge(id: string, data?: { process_config?: KnowledgeProcessOverrides }) {
  return post(`/api/v1/knowledge/${id}/reparse`, data);
}

export function cancelKnowledgeParse(id: string) {
  return post(`/api/v1/knowledge/${id}/cancel-parse`);
}

export function getKnowledgeSpans(id: string, attempt?: number) {
  const qs = attempt ? `?attempt=${attempt}` : '';
  return get(`/api/v1/knowledge/${id}/spans${qs}`);
}

export function delKnowledgeDetails(id: string) {
  return del(`/api/v1/knowledge/${id}`);
}

// 批量删除（同一知识库内）。后端会校验所有 id 隶属于 kb_id 且具有编辑权限。
export function batchDeleteKnowledge(kbId: string, ids: string[]) {
  return post(`/api/v1/knowledge/batch-delete`, { kb_id: kbId, ids });
}

export function downKnowledgeDetails(id: string) {
  return getDown(`/api/v1/knowledge/${id}/download`);
}

export function previewKnowledgeFile(id: string) {
  return getDown(`/api/v1/knowledge/${id}/preview`);
}

/** @param idsQueryString - query string with ids (e.g. ids=xxx&ids=yyy) */
export function batchQueryKnowledge(idsQueryString: string, kbId?: string, agentId?: string, agentSourceTenantId?: string) {
  let qs = idsQueryString;
  if (kbId) qs += `&kb_id=${encodeURIComponent(kbId)}`;
  if (agentId) qs += `&agent_id=${encodeURIComponent(agentId)}`;
  if (agentSourceTenantId) qs += `&agent_source_tenant_id=${encodeURIComponent(agentSourceTenantId)}`;
  return get(`/api/v1/knowledge/batch?${qs}`);
}

export const KNOWLEDGE_CHUNK_PAGE_SIZE = 25;

export function getKnowledgeDetailsCon(id: string, page: number) {
  return get(`/api/v1/chunks/${id}?page=${page}&page_size=${KNOWLEDGE_CHUNK_PAGE_SIZE}`);
}

export function listKnowledgeChunks(id: string, page: number, pageSize = 100) {
  return get(`/api/v1/chunks/${id}?page=${page}&page_size=${pageSize}`);
}

export interface ChunkEditPayload {
  content?: string;
  is_enabled?: boolean;
  expected_revision?: number;
}

export function updateDocumentChunk(knowledgeId: string, chunkId: string, data: ChunkEditPayload) {
  return put(`/api/v1/chunks/${knowledgeId}/${chunkId}`, data);
}

export function listChunkRevisions(knowledgeId: string, chunkId: string) {
  return get(`/api/v1/chunks/${knowledgeId}/${chunkId}/revisions`);
}

export function revertDocumentChunk(knowledgeId: string, chunkId: string, revision: number, expectedRevision: number) {
  return post(`/api/v1/chunks/${knowledgeId}/${chunkId}/revert`, {
    revision,
    expected_revision: expectedRevision,
  });
}

export function updateKnowledgeMetadata(knowledgeId: string, customMetadata: Record<string, unknown>) {
  return put(`/api/v1/knowledge/${knowledgeId}`, { custom_metadata: customMetadata });
}

export function updateKnowledgeSummary(knowledgeId: string, description: string) {
  return put(`/api/v1/knowledge/${knowledgeId}`, { description });
}

export type KnowledgeLifecycleStatus = 'draft' | 'effective' | 'expired';

export function updateKnowledgeLifecycle(
  knowledgeId: string,
  data: {
    status: KnowledgeLifecycleStatus;
    effective_date?: string;
    expiry_date?: string;
    superseded_by?: string;
    reason?: string;
  },
) {
  return put(`/api/v1/knowledge/${knowledgeId}/lifecycle`, data);
}

export function regenerateKnowledgeSummary(knowledgeId: string) {
  return post(`/api/v1/knowledge/${knowledgeId}/regenerate-summary`, {});
}

// Get chunk by chunk_id only (new endpoint - to be added to backend)
export function getChunkByIdOnly(chunkId: string) {
  return get(`/api/v1/chunks/by-id/${chunkId}`);
}

// Delete a single generated question from a chunk by question ID
export function deleteGeneratedQuestion(chunkId: string, questionId: string) {
  return del(`/api/v1/chunks/by-id/${chunkId}/questions`, { question_id: questionId });
}

export function upsertGeneratedQuestion(chunkId: string, question: string, questionId?: string) {
  return put(`/api/v1/chunks/by-id/${chunkId}/questions`, {
    question_id: questionId || '',
    question,
  });
}

export function regenerateGeneratedQuestions(chunkId: string) {
  return post(`/api/v1/chunks/by-id/${chunkId}/questions/regenerate`, {});
}

export function listKnowledgeTags(
  kbId: string,
  params?: { page?: number; page_size?: number; keyword?: string },
) {
  const query = buildQuery(params);
  return get(`/api/v1/knowledge-bases/${kbId}/tags${query}`);
}

export function createKnowledgeBaseTag(
  kbId: string,
  data: { name: string; color?: string; sort_order?: number },
) {
  return post(`/api/v1/knowledge-bases/${kbId}/tags`, data);
}

export function updateKnowledgeBaseTag(
  kbId: string,
  tagId: string,
  data: { name?: string; color?: string; sort_order?: number },
) {
  return put(`/api/v1/knowledge-bases/${kbId}/tags/${tagId}`, data);
}

export function deleteKnowledgeBaseTag(kbId: string, tagSeqId: number, params?: { force?: boolean }) {
  const forceQuery = params?.force ? '?force=true' : '';
  return del(`/api/v1/knowledge-bases/${kbId}/tags/${tagSeqId}${forceQuery}`);
}

export function updateKnowledgeTagBatch(data: { updates: Record<string, string[]> }) {
  return put(`/api/v1/knowledge/tags`, data);
}


export function searchKnowledge(
  keyword: string,
  offset = 0,
  limit = 20,
  fileTypes?: string[],
  options?: { recent?: boolean; agent_id?: string; agent_source_tenant_id?: string },
) {
  const query = buildQuery({
    keyword,
    offset,
    limit,
    file_types: fileTypes?.length ? fileTypes.join(',') : undefined,
    recent: options?.recent ? 'true' : undefined,
    agent_id: options?.agent_id,
    agent_source_tenant_id: options?.agent_source_tenant_id,
  })
  return get(`/api/v1/knowledge/search${query}`)
}

export function knowledgeSemanticSearch(data: {
  query: string
  knowledge_base_ids?: string[]
  knowledge_ids?: string[]
  limit?: number
}) {
  return post('/api/v1/knowledge-search', data)
}

export function batchReparseKnowledge(kbId: string, ids: string[]) {
  return post('/api/v1/knowledge/batch-reparse', { kb_id: kbId, ids })
}

export interface CodeSourceRequest {
  kind: 'local' | 'git'
  path?: string
  url?: string
  branch?: string
  ignore?: string[]
  max_files?: number
}

export interface CodeSourceSyncResult {
  source_root: string
  commit?: string
  files: number
  chunks: number
  skipped: number
  deleted: number
  failed_files?: string[]
  warnings?: string[]
  graph_error?: string
  card_failed?: number
  duration_ms?: number
}

export type CodeSourceSyncStatus = 'pending' | 'running' | 'succeeded' | 'failed'
export type CodeSourceSyncStage = 'scanning' | 'saving' | 'pushing' | 'graphing' | 'cards' | ''

export interface CodeSourceSyncTask {
  id: string
  task_id: string
  knowledge_base_id: string
  source_key: string
  status: CodeSourceSyncStatus
  stage: CodeSourceSyncStage
  files_done: number
  files_total: number
  result?: CodeSourceSyncResult
  error?: string
  attempt: number
  created_at: string
  started_at?: string
  finished_at?: string
  heartbeat_at?: string
  updated_at: string
}

export function syncCodeSource(kbId: string, body: CodeSourceRequest) {
  return post(`/api/v1/knowledge-bases/${kbId}/code-source`, body) as unknown as Promise<{
    success: boolean
    data?: CodeSourceSyncTask
  }>
}

export function getCodeSourceSyncTask(kbId: string, taskId: string) {
  return get(`/api/v1/knowledge-bases/${kbId}/code-source/tasks/${encodeURIComponent(taskId)}`) as unknown as Promise<{
    success: boolean
    data?: CodeSourceSyncTask
  }>
}

export function getLatestCodeSourceSyncTask(kbId: string) {
  return get(`/api/v1/knowledge-bases/${kbId}/code-source/latest`) as unknown as Promise<{
    success: boolean
    data?: CodeSourceSyncTask | null
  }>
}

export function triggerEngineSync(kbId: string) {
  return post(`/api/v1/knowledge-bases/${kbId}/engine-sync`) as unknown as Promise<{
    success: boolean
    data?: { queued: number }
  }>
}
