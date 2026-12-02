import { del, get, post, put } from '@/utils/request'
import type { DocVersion } from './versions'

export interface DocDraft {
  knowledge_id: string
  content: string
  base_version_id: string
  updated_at: string
  locked?: boolean
  latest_version_id?: string
  latest_version_label?: string
  conflict?: {
    content: string
    base_version_id: string
    version_id: string
    created_at: string
  }
}

export interface DocDraftConflictActivation {
  draft: DocDraft
  latest_content: string
  latest_version?: DocVersion
  conflict?: DocDraft['conflict']
}

export interface DocDraftCommitResult {
  knowledge_id: string
  version: DocVersion
}

export function getDocDraft(knowledgeID: string) {
  return get<{ data: DocDraft | null }>(`/api/v1/knowledge/${encodeURIComponent(knowledgeID)}/draft`)
}

export function saveDocDraft(
  knowledgeID: string,
  payload: { content: string; base_version_id: string },
) {
  return put<{ data: DocDraft }>(`/api/v1/knowledge/${encodeURIComponent(knowledgeID)}/draft`, payload)
}

export function deleteDocDraft(knowledgeID: string) {
  return del<{ success: boolean }>(`/api/v1/knowledge/${encodeURIComponent(knowledgeID)}/draft`)
}

export function activateDocDraftConflict(knowledgeID: string) {
  return post<{ data: DocDraftConflictActivation }>(
    `/api/v1/knowledge/${encodeURIComponent(knowledgeID)}/draft/conflict`,
    {},
  )
}

export function commitDocDraft(
  knowledgeID: string,
  payload: { content: string; base_version_id: string; message?: string },
) {
  return post<{ data: DocDraftCommitResult }>(
    `/api/v1/knowledge/${encodeURIComponent(knowledgeID)}/draft/commit`,
    payload,
  )
}
