import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { getAgentSettings, type AgentSettingsView } from '@/api/settings'

export const DEFAULT_AGENT_NAME = 'Gaze'

/**
 * Cached Agent-workspace identity. The settings page writes the fresh view;
 * the workbench reads the name without its own request.
 */
export const useAgentIdentityStore = defineStore('agentIdentity', () => {
  const settings = ref<AgentSettingsView | null>(null)
  const loading = ref(false)

  const agentName = computed(() => settings.value?.agent_name?.trim() || DEFAULT_AGENT_NAME)

  async function load(force = false) {
    if (settings.value && !force) return settings.value
    if (loading.value) return settings.value
    loading.value = true
    try {
      const response = await getAgentSettings()
      if (response?.data) settings.value = response.data
      return settings.value
    } finally {
      loading.value = false
    }
  }

  function apply(view: AgentSettingsView | undefined | null) {
    if (view) settings.value = view
  }

  return { settings, loading, agentName, load, apply }
})
