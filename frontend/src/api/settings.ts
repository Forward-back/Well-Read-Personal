import { del, get, post, put } from '@/utils/request'

export interface PersonalAPIKey {
  id: number
  name: string
  masked_key: string
  last_used_at?: string
  created_at: string
}

export interface PersonalAPIKeyState {
  exists: boolean
  key?: PersonalAPIKey
}

export interface PersonalAPIKeyCreated extends PersonalAPIKey {
  token: string
}

export async function getPersonalAPIKey() {
  return await get('/api/v1/settings/api-key') as unknown as {
    success: boolean
    data?: PersonalAPIKeyState
  }
}

export async function createPersonalAPIKey() {
  return await post('/api/v1/settings/api-key') as unknown as {
    success: boolean
    data?: PersonalAPIKeyCreated
  }
}

export async function resetPersonalAPIKey() {
  return await post('/api/v1/settings/api-key/reset') as unknown as {
    success: boolean
    data?: PersonalAPIKeyCreated
  }
}

export async function deletePersonalAPIKey() {
  return await del('/api/v1/settings/api-key') as unknown as { success: boolean }
}

export interface PromptTemplate {
  id: string
  name: string
  description: string
  content: string
  user?: string
  mode?: string
  default?: boolean
}

export interface PromptTemplateState {
  agent_system_prompt?: PromptTemplate[]
}

export async function getPromptTemplates() {
  return await get('/api/v1/settings/kv/prompt-templates') as unknown as {
    success: boolean
    data?: PromptTemplateState
  }
}

export async function saveAgentSystemPrompt(agentSystemPrompt: string) {
  return await put('/api/v1/settings/kv/prompt-templates', {
    agent_system_prompt: agentSystemPrompt,
  }) as unknown as {
    success: boolean
    data?: { agent_system_prompt: string; is_custom: boolean }
  }
}

export interface DirectConfig {
  direct_model_id?: string
}

export async function getDirectConfig() {
  return await get('/api/v1/settings/kv/direct-config') as unknown as {
    success: boolean
    data?: DirectConfig
  }
}

export async function updateDirectConfig(directModelId: string) {
  return await put('/api/v1/settings/kv/direct-config', {
    direct_model_id: directModelId,
  }) as unknown as {
    success: boolean
    data?: DirectConfig
  }
}

export interface AgentStyleView {
  key: string
  default_prompt: string
  effective_prompt: string
  customized: boolean
}

export type AgentWriteMode = 'plan' | 'approve' | 'full'

export interface AgentSettingsView {
  nickname: string
  agent_name: string
  reply_style: string
  write_mode: AgentWriteMode
  global_instruction: string
  persona: string
  username: string
  styles: AgentStyleView[]
}

export interface AgentSettingsPayload {
  nickname: string
  agent_name: string
  reply_style: string
  write_mode: AgentWriteMode
  global_instruction: string
  persona: string
}

export async function getAgentSettings() {
  return await get('/api/v1/settings/agent') as unknown as {
    success: boolean
    data?: AgentSettingsView
  }
}

export async function updateAgentSettings(payload: AgentSettingsPayload) {
  return await put('/api/v1/settings/agent', payload) as unknown as {
    success: boolean
    data?: AgentSettingsView
  }
}

export async function resetAgentSettings() {
  return await post('/api/v1/settings/agent/reset') as unknown as {
    success: boolean
    data?: AgentSettingsView
  }
}

export async function setAgentStylePrompt(key: string, prompt: string) {
  return await put(`/api/v1/settings/agent/styles/${encodeURIComponent(key)}`, { prompt }) as unknown as {
    success: boolean
    data?: AgentSettingsView
  }
}

export async function resetAgentStylePrompt(key: string) {
  return await del(`/api/v1/settings/agent/styles/${encodeURIComponent(key)}`) as unknown as {
    success: boolean
    data?: AgentSettingsView
  }
}
