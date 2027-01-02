import { ref } from 'vue'
import { loadPreference, savePreference } from './preferenceStorage'

export type ShellLayout = 'desktop' | 'compact'

const LAYOUT_KEY = 'shell_layout'
const RAIL_COLLAPSED_KEY = 'shell_rail_collapsed'

function isShellLayout(value: unknown): value is ShellLayout {
  return value === 'desktop' || value === 'compact'
}

function readLayout(): ShellLayout {
  const saved = loadPreference(LAYOUT_KEY)
  return isShellLayout(saved) ? saved : 'desktop'
}

const currentLayout = ref<ShellLayout>(readLayout())
const railCollapsed = ref(loadPreference(RAIL_COLLAPSED_KEY) === '1')

export function useShellLayout() {
  function setShellLayout(value: ShellLayout): boolean {
    if (!isShellLayout(value)) return false
    currentLayout.value = value
    savePreference(LAYOUT_KEY, value)
    return true
  }

  function setRailCollapsed(value: boolean) {
    railCollapsed.value = value
    savePreference(RAIL_COLLAPSED_KEY, value ? '1' : '0')
  }

  function toggleRail() {
    setRailCollapsed(!railCollapsed.value)
  }

  return { currentLayout, setShellLayout, railCollapsed, setRailCollapsed, toggleRail }
}
