export const AGENT_TOOL_LABEL_KEYS: Record<string, string> = {
  use_skill: 'agentWorkspace.toolUseSkill',
  submit_plan: 'agentWorkspace.toolSubmitPlan',
  update_plan_progress: 'agentWorkspace.toolUpdatePlanProgress',
  list_documents: 'agentWorkspace.toolListDocuments',
  list_folders: 'agentWorkspace.toolListFolders',
  get_document: 'agentWorkspace.toolGetDocument',
  search_documents: 'agentWorkspace.toolSearchDocuments',
  web_search: 'agentWorkspace.toolWebSearch',
  web_fetch: 'agentWorkspace.toolWebFetch',
  extract_knowledge_points: 'agentWorkspace.toolExtractPoints',
  edit_document_section: 'agentWorkspace.toolEditSection',
  create_document: 'agentWorkspace.toolCreateDocument',
  split_document: 'agentWorkspace.toolSplitDocument',
  merge_documents: 'agentWorkspace.toolMergeDocuments',
  delete_document: 'agentWorkspace.toolDeleteDocument',
  restore_document: 'agentWorkspace.toolRestoreDocument',
  overwrite_document: 'agentWorkspace.toolOverwriteDocument',
  revert_document: 'agentWorkspace.toolRevertDocument',
}

/** Turns backend tool errors into the readable message part only. */
export function humanizeToolError(value: unknown): string {
  return String(value ?? '')
    .trim()
    .replace(/error code:\s*\d+,\s*error message:\s*/gi, '')
    .replace(/^Tool call was not executed:\s*/i, '')
}

/** Markdown-ish excerpts from search hits rendered as one plain line. */
export function plainSnippet(value: unknown, limit = 90): string {
  const text = String(value ?? '')
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!\[[^\]]*]\([^)]*\)/g, ' ')
    .replace(/\[\[([^\]|]+)(?:\|[^\]]+)?\]\]/g, '$1')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/^[#>\-\s]+/gm, ' ')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\|/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
  return text.length > limit ? `${text.slice(0, limit)}…` : text
}

export function diffStatFromText(text: unknown): { add: number; remove: number } | null {
  const match = String(text ?? '').match(/\+(\d+)(?:\s*行)?\s*\/\s*-(\d+)/)
  if (!match) return null
  return { add: Number(match[1]), remove: Number(match[2]) }
}

export function docTitleFromDiff(diff: unknown): string {
  const match = String(diff ?? '').match(/《(.+?)》/)
  return match ? match[1] : ''
}
