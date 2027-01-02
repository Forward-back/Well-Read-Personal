import { fetchEventSource } from '@microsoft/fetch-event-source'
import { del, get, post, put } from '@/utils/request'

export interface AgentWorkspace {
  id: string
  title: string
  knowledge_base_ids: string[]
  knowledge_ids?: string[]
  session_count: number
  created_at: string
  updated_at: string
}

export interface AgentWorkspaceSession {
  id: string
  workspace_id: string
  title: string
  surface: string
  model_id: string
  skill_id: string
  skill_name?: string
  write_mode?: 'plan' | 'approve' | 'full' | ''
  knowledge_base_ids: string[]
  knowledge_ids?: string[]
  is_pinned: boolean
  pinned_at?: string
  created_at: string
  updated_at: string
}

export interface AgentWorkspaceMessage {
  id: string
  session_id: string
  role: 'user' | 'assistant' | 'system'
  content: string
  agent_steps?: unknown[]
  agent_duration_ms?: number
  is_completed?: boolean
  model_id?: string
  created_at: string
}

export interface AgentWorkspaceStreamEvent {
  type: string
  content?: string
  done?: boolean
  data?: Record<string, unknown>
  [key: string]: unknown
}

export interface AgentWorkspaceStreamHandlers {
  onEvent: (event: AgentWorkspaceStreamEvent) => void
  onError: (error: Error) => void
  onClose?: () => void
}

function authHeaders(): Record<string, string> {
  const token = localStorage.getItem('gaze_token') || ''
  return token ? { Authorization: `Bearer ${token}` } : {}
}

export function createAgentWorkspace(payload: {
  title?: string
  knowledge_base_ids: string[]
  knowledge_ids?: string[]
}) {
  return post<{ data: AgentWorkspace }>('/api/v1/agent-workspace/workspaces', payload)
}

export function listAgentWorkspaces() {
  return get<{ data: AgentWorkspace[] }>('/api/v1/agent-workspace/workspaces')
}

export function updateAgentWorkspace(
  id: string,
  payload: { title?: string; knowledge_base_ids?: string[]; knowledge_ids?: string[] },
) {
  return put<{ data: AgentWorkspace }>(`/api/v1/agent-workspace/workspaces/${encodeURIComponent(id)}`, payload)
}

export function deleteAgentWorkspace(id: string) {
  return del<{ success: boolean }>(`/api/v1/agent-workspace/workspaces/${encodeURIComponent(id)}`)
}

export function createAgentWorkspaceSessionInWorkspace(
  workspaceId: string,
  payload: { title?: string; model_id?: string; skill_id?: string; write_mode?: string } = {},
) {
  return post<{ data: AgentWorkspaceSession }>(
    `/api/v1/agent-workspace/workspaces/${encodeURIComponent(workspaceId)}/sessions`,
    payload,
  )
}

export function createAgentWorkspaceSession(payload: {
  title?: string
  model_id?: string
  skill_id?: string
  write_mode?: string
  knowledge_base_ids?: string[]
  knowledge_ids?: string[]
}) {
  return post<{ data: AgentWorkspaceSession }>('/api/v1/agent-workspace/sessions', payload)
}

export function listAgentWorkspaceSessions(
  params: { page?: number; page_size?: number; keyword?: string; workspace_id?: string } = {},
) {
  const query = new URLSearchParams()
  if (params.page) query.set('page', String(params.page))
  if (params.page_size) query.set('page_size', String(params.page_size))
  if (params.keyword) query.set('keyword', params.keyword)
  if (params.workspace_id) query.set('workspace_id', params.workspace_id)
  const suffix = query.toString() ? `?${query.toString()}` : ''
  return get<{ data: AgentWorkspaceSession[]; total: number }>(`/api/v1/agent-workspace/sessions${suffix}`)
}

export function getAgentWorkspaceSession(id: string) {
  return get<{ data: AgentWorkspaceSession }>(`/api/v1/agent-workspace/sessions/${encodeURIComponent(id)}`)
}

export function updateAgentWorkspaceSession(
  id: string,
  payload: { title?: string; model_id?: string; skill_id?: string; write_mode?: string; is_pinned?: boolean },
) {
  return put<{ data: AgentWorkspaceSession }>(`/api/v1/agent-workspace/sessions/${encodeURIComponent(id)}`, payload)
}

export function deleteAgentWorkspaceSession(id: string) {
  return del<{ success: boolean }>(`/api/v1/agent-workspace/sessions/${encodeURIComponent(id)}`)
}

export function loadAgentWorkspaceMessages(id: string, params: { page?: number; page_size?: number } = {}) {
  const query = new URLSearchParams()
  query.set('page', String(params.page || 1))
  query.set('page_size', String(params.page_size || 100))
  return get<{ data: { messages: AgentWorkspaceMessage[] } }>(
    `/api/v1/agent-workspace/sessions/${encodeURIComponent(id)}/messages?${query.toString()}`,
  )
}

/** Stream one workspace turn; returns an abort handle. */
/** The backend emits StreamResponse frames (`response_type`); the turn
 * reducer expects a normalized `type` field. */
function toAgentStreamEvent(raw: Record<string, unknown>): AgentWorkspaceStreamEvent {
  const type = typeof raw.type === 'string' && raw.type ? raw.type : String(raw.response_type || '')
  return { ...(raw as AgentWorkspaceStreamEvent), type }
}

export function streamAgentWorkspaceMessage(
  id: string,
  query: string,
  handlers: AgentWorkspaceStreamHandlers,
  options: { planID?: string; draftKnowledgeID?: string } = {},
) {
  const controller = new AbortController()
  let settled = false
  const fail = (error: Error) => {
    if (settled) return
    settled = true
    handlers.onError(error)
  }
  fetchEventSource(`/api/v1/agent-workspace/sessions/${encodeURIComponent(id)}/messages`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      ...authHeaders(),
    },
    body: JSON.stringify({ query, plan_id: options.planID || '', draft_knowledge_id: options.draftKnowledgeID || '' }),
    signal: controller.signal,
    openWhenHidden: true,
    onopen: async (response) => {
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
    },
    onmessage: (message) => {
      if (!message.data) return
      try {
        const event = toAgentStreamEvent(JSON.parse(message.data) as Record<string, unknown>)
        if (event.type === 'complete' || event.type === 'stop') settled = true
        handlers.onEvent(event)
      } catch (error) {
        fail(error instanceof Error ? error : new Error(String(error)))
      }
    },
    onerror: (error) => {
      fail(error instanceof Error ? error : new Error(String(error)))
      throw error
    },
    onclose: () => {
      if (!settled) fail(new Error('连接已关闭'))
      handlers.onClose?.()
    },
  }).catch((error) => {
    fail(error instanceof Error ? error : new Error(String(error)))
  })
  return {
    close: () => {
      settled = true
      controller.abort()
    },
  }
}

/** Re-attach to a turn that is still running after a reload/refresh. The
 * backend replays every buffered stream event from offset 0. */
export function resumeAgentWorkspaceStream(
  id: string,
  messageID: string,
  handlers: AgentWorkspaceStreamHandlers,
) {
  const controller = new AbortController()
  let settled = false
  const fail = (error: Error) => {
    if (settled) return
    settled = true
    handlers.onError(error)
  }
  fetchEventSource(
    `/api/v1/sessions/continue-stream/${encodeURIComponent(id)}?message_id=${encodeURIComponent(messageID)}`,
    {
      method: 'GET',
      headers: { Accept: 'text/event-stream', ...authHeaders() },
      signal: controller.signal,
      openWhenHidden: true,
      onopen: async (response) => {
        if (!response.ok) throw new Error(`HTTP ${response.status}`)
      },
      onmessage: (message) => {
        if (!message.data) return
        try {
          const event = toAgentStreamEvent(JSON.parse(message.data) as Record<string, unknown>)
          if (event.type === 'complete' || event.type === 'stop') settled = true
          handlers.onEvent(event)
        } catch (error) {
          fail(error instanceof Error ? error : new Error(String(error)))
        }
      },
      onerror: (error) => {
        fail(error instanceof Error ? error : new Error(String(error)))
        throw error
      },
      onclose: () => {
        if (!settled) fail(new Error('连接已关闭'))
        handlers.onClose?.()
      },
    },
  ).catch((error) => {
    fail(error instanceof Error ? error : new Error(String(error)))
  })
  return {
    close: () => {
      settled = true
      controller.abort()
    },
  }
}

export interface AgentPendingView {
  id: string
  session_id?: string
  message_id?: string
  tool_name: string
  risk_level: 'L2' | 'L3' | string
  status: string
  expires_at: string
  dry_run?: {
    tool?: string
    plan?: Record<string, unknown>
    diff?: string
    diff_lines?: Array<{ type: string; text: string }>
  }
  error?: string
  applied_version_ids?: string[]
}

export interface AgentPendingExecuteResult {
  pending_id: string
  status: string
  applied_version_ids: string[]
  message: string
}

export interface AgentPendingEvent {
  type: 'pending_snapshot' | 'pending_terminal' | string
  session_id?: string
  pending?: AgentPendingView[]
  task?: AgentPendingView
}

export function getAgentPending(id: string) {
  return get<{ data: AgentPendingView }>(`/api/v1/agent-workspace/pending/${encodeURIComponent(id)}`)
}

export function listAgentSessionPending(sessionId: string) {
  return get<{ data: { pending: AgentPendingView[] } }>(
    `/api/v1/agent-workspace/sessions/${encodeURIComponent(sessionId)}/pending`,
  )
}

/** Stream session pending snapshots and terminal events; returns a close handle. */
export function streamAgentSessionPendingEvents(
  sessionId: string,
  handlers: { onEvent: (event: AgentPendingEvent) => void; onError?: (error: Error) => void },
): { close: () => void } {
  const controller = new AbortController()
  let fatal = false
  fetchEventSource(`/api/v1/agent-workspace/sessions/${encodeURIComponent(sessionId)}/events`, {
    method: 'GET',
    headers: { Accept: 'text/event-stream', ...authHeaders() },
    signal: controller.signal,
    openWhenHidden: true,
    onopen: async (response) => {
      if (!response.ok) {
        if ([400, 401, 403, 404].includes(response.status)) fatal = true
        throw new Error(`HTTP ${response.status}`)
      }
    },
    onmessage: (message) => {
      if (!message.data) return
      try {
        handlers.onEvent(JSON.parse(message.data) as AgentPendingEvent)
      } catch (error) {
        handlers.onError?.(error instanceof Error ? error : new Error(String(error)))
      }
    },
    onerror: (error) => {
      handlers.onError?.(error instanceof Error ? error : new Error(String(error)))
      if (fatal) throw error
    },
  }).catch(() => {})
  return { close: () => controller.abort() }
}

export function confirmAgentPending(id: string, comment = '') {
  return post<{ data: AgentPendingExecuteResult }>(
    `/api/v1/agent-workspace/pending/${encodeURIComponent(id)}/confirm`,
    { comment },
  )
}

export function rejectAgentPending(id: string, comment = '') {
  return post<{ data: AgentPendingView }>(
    `/api/v1/agent-workspace/pending/${encodeURIComponent(id)}/reject`,
    { comment },
  )
}

export interface AgentPlanStep {
  index: number
  title: string
  status: 'pending' | 'in_progress' | 'waiting_confirm' | 'done' | 'blocked'
}

export interface AgentPlan {
  id: string
  session_id: string
  message_id?: string
  title: string
  status: 'draft' | 'approved' | 'executing' | 'paused' | 'executed' | 'failed' | 'rejected'
  steps: AgentPlanStep[]
  base_documents?: Array<{ knowledge_id: string; title?: string; version_id: string }>
  revision: number
  execution_mode?: 'approve' | 'full' | ''
  content: string
  read_only: boolean
  stale_documents?: Array<{ knowledge_id: string; title?: string; version_id: string }>
  approved_at?: string
  executed_at?: string
  created_at: string
  updated_at: string
}

export function listAgentPlans(sessionID: string) {
  return get<{ data: AgentPlan[] }>(`/api/v1/agent-workspace/plans?session_id=${encodeURIComponent(sessionID)}`)
}

export function getAgentPlan(id: string) {
  return get<{ data: AgentPlan }>(`/api/v1/agent-workspace/plans/${encodeURIComponent(id)}`)
}

export function updateAgentPlan(id: string, content: string) {
  return put<{ data: AgentPlan }>(`/api/v1/agent-workspace/plans/${encodeURIComponent(id)}`, { content })
}

export function saveAgentPlanRevision(id: string) {
  return post<{ data: AgentPlan }>(`/api/v1/agent-workspace/plans/${encodeURIComponent(id)}/revision`, {})
}

export function approveAgentPlan(id: string, executionMode: 'approve' | 'full') {
  return post<{ data: AgentPlan }>(`/api/v1/agent-workspace/plans/${encodeURIComponent(id)}/approve`, {
    execution_mode: executionMode,
  })
}

export function rejectAgentPlan(id: string) {
  return post<{ data: AgentPlan }>(`/api/v1/agent-workspace/plans/${encodeURIComponent(id)}/reject`, {})
}
