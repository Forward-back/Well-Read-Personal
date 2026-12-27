<template>
  <Teleport to="body" :disabled="isPageMode">
    <Transition name="modal" :css="!isPageMode">
      <div v-if="visible" :class="isPageMode ? 'settings-page' : 'settings-overlay'">
        <div :class="isPageMode ? 'settings-page__inner' : 'settings-modal'">
          <button v-if="!isPageMode" class="close-btn" @click="handleClose" :aria-label="$t('general.close')">
            <svg width="20" height="20" viewBox="0 0 20 20" fill="currentColor">
              <path d="M15 5L5 15M5 5L15 15" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
            </svg>
          </button>

          <div class="settings-container">
            <aside class="settings-sidebar">
              <div class="sidebar-header">
                <h2 class="sidebar-title">{{ $t('general.settings') }}</h2>
              </div>
              <nav class="settings-nav" :aria-label="$t('general.settings')">
                <button
                  v-for="item in navItems"
                  :key="item.key"
                  type="button"
                  :class="['nav-item', { active: currentSection === item.key }]"
                  :aria-current="currentSection === item.key ? 'page' : undefined"
                  @click="selectSection(item.key)"
                >
                  <t-icon :name="item.icon" class="nav-icon" />
                  <span class="nav-label">{{ item.label }}</span>
                </button>
              </nav>
            </aside>

            <main class="settings-content">
              <div class="content-wrapper">
                <header class="settings-pane-head">
                  <h1>{{ currentPane.label }}</h1>
                  <p>{{ currentPane.description }}</p>
                </header>

                <template v-if="currentSection === 'account'">
                  <div class="section"><UserProfile /></div>
                  <div class="section"><AnswerModeSettings /></div>
                  <div class="section"><WebSearchSettings /></div>
                  <div class="section"><ChatHistorySettings /></div>
                </template>

                <template v-else-if="currentSection === 'ui'">
                  <div class="section"><GeneralSettings /></div>
                  <div class="section"><DetailAppearanceSettings /></div>
                  <div class="section"><BackgroundSettings /></div>
                </template>

                <template v-else-if="currentSection === 'models'">
                  <div class="settings-subtabs" role="tablist" :aria-label="currentPane.label">
                    <button
                      v-for="panel in modelPanels"
                      :key="panel.key"
                      type="button"
                      role="tab"
                      :aria-selected="currentModelPanel === panel.key"
                      :class="['settings-subtab', { active: currentModelPanel === panel.key }]"
                      @click="selectModelPanel(panel.key)"
                    >
                      {{ panel.label }}
                    </button>
                  </div>
                  <div
                    v-if="visitedModelPanels.has('models')"
                    v-show="currentModelPanel === 'models'"
                    class="settings-subpane"
                  ><ModelSettings /></div>
                  <div
                    v-if="visitedModelPanels.has('reading')"
                    v-show="currentModelPanel === 'reading'"
                    class="settings-subpane"
                  ><ReadingModelSettings /></div>
                  <div
                    v-if="visitedModelPanels.has('direct')"
                    v-show="currentModelPanel === 'direct'"
                    class="settings-subpane"
                  ><DirectModelSettings /></div>
                  <div
                    v-if="visitedModelPanels.has('ollama')"
                    v-show="currentModelPanel === 'ollama'"
                    class="settings-subpane"
                  ><OllamaSettings /></div>
                  <div
                    v-if="visitedModelPanels.has('parser')"
                    v-show="currentModelPanel === 'parser'"
                    class="settings-subpane"
                  ><ParserEngineSettings /></div>
                  <div
                    v-if="visitedModelPanels.has('storage')"
                    v-show="currentModelPanel === 'storage'"
                    class="settings-subpane"
                  ><StorageBackendSettings /></div>
                </template>

                <template v-else-if="currentSection === 'agent'">
                  <div class="section"><AgentSettings /></div>
                  <div class="section"><GlobalPromptSettings /></div>
                </template>

                <div v-else-if="currentSection === 'integrations'" class="section section--wide">
                  <PersonalIntegrationSettings />
                </div>
              </div>
            </main>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useUIStore } from '@/stores/ui'
import UserProfile from './UserProfile.vue'
import GeneralSettings from './GeneralSettings.vue'
import DetailAppearanceSettings from './DetailAppearanceSettings.vue'
import BackgroundSettings from './BackgroundSettings.vue'
import AnswerModeSettings from './AnswerModeSettings.vue'
import WebSearchSettings from './WebSearchSettings.vue'
import GlobalPromptSettings from './GlobalPromptSettings.vue'
import ChatHistorySettings from './ChatHistorySettings.vue'
import ModelSettings from './ModelSettings.vue'
import AgentSettings from './AgentSettings.vue'
import ReadingModelSettings from './ReadingModelSettings.vue'
import DirectModelSettings from './DirectModelSettings.vue'
import OllamaSettings from './OllamaSettings.vue'
import ParserEngineSettings from './ParserEngineSettings.vue'
import StorageBackendSettings from './StorageBackendSettings.vue'
import PersonalIntegrationSettings from './PersonalIntegrationSettings.vue'
import './settingsSurface.less'

type SectionKey = 'account' | 'ui' | 'models' | 'agent' | 'integrations'
type ModelPanelKey = 'models' | 'reading' | 'direct' | 'ollama' | 'parser' | 'storage'

const MODEL_PANEL_KEYS: ModelPanelKey[] = ['models', 'reading', 'direct', 'ollama', 'parser', 'storage']

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const uiStore = useUIStore()

const currentSection = ref<SectionKey>('account')
const currentModelPanel = ref<ModelPanelKey>('models')
const visitedModelPanels = reactive(new Set<ModelPanelKey>(['models']))

const navItems = computed(() => [
  { key: 'account' as const, icon: 'user', label: t('settingsNav.account'), description: t('settingsNav.desc.account') },
  { key: 'ui' as const, icon: 'image', label: t('settingsNav.ui'), description: t('settingsNav.desc.ui') },
  { key: 'models' as const, icon: 'control-platform', label: t('settingsNav.models'), description: t('settingsNav.desc.models') },
  { key: 'agent' as const, icon: 'chat-bubble-smile', label: t('settingsNav.agent'), description: t('settingsNav.desc.agent') },
  { key: 'integrations' as const, icon: 'secured', label: t('settingsNav.integrations'), description: t('settingsNav.desc.integrations') },
])

const currentPane = computed(() => navItems.value.find((item) => item.key === currentSection.value) ?? navItems.value[0])

const modelPanels = computed(() => [
  { key: 'models' as const, label: t('modelSettings.title') },
  { key: 'reading' as const, label: t('settingsPages.readingModel.title') },
  { key: 'direct' as const, label: t('settingsPages.directModel.title') },
  { key: 'ollama' as const, label: t('ollamaSettings.title') },
  { key: 'parser' as const, label: t('settings.parser.title') },
  { key: 'storage' as const, label: t('settings.storage.title') },
])

const SECTIONS = new Set<SectionKey>(['account', 'ui', 'models', 'agent', 'integrations'])

// Legacy section keys (bookmarks, menu deep links) map onto the seven panes.
const LEGACY_SECTION_MAP: Record<string, SectionKey> = {
  general: 'ui',
  userprofile: 'account',
  chathistory: 'account',
  models: 'models',
  ollama: 'models',
  parser: 'models',
  storage: 'models',
  integrations: 'integrations',
}

const MODEL_PANEL_ALIASES: Record<string, ModelPanelKey> = {
  models: 'models',
  chat: 'models',
  reading: 'reading',
  direct: 'direct',
  ollama: 'ollama',
  parser: 'parser',
  storage: 'storage',
}

const isModelPanelKey = (value: unknown): value is ModelPanelKey =>
  typeof value === 'string' && MODEL_PANEL_KEYS.includes(value as ModelPanelKey)

const resolveLocation = (value: unknown, panelValue?: unknown): { section: SectionKey; panel?: ModelPanelKey } => {
  let section: SectionKey = 'account'
  if (typeof value === 'string') {
    if (SECTIONS.has(value as SectionKey)) section = value as SectionKey
    else if (value.startsWith('integration-')) section = 'integrations'
    else section = LEGACY_SECTION_MAP[value] ?? 'account'
  }
  if (section !== 'models') return { section }
  const explicit = isModelPanelKey(panelValue)
    ? panelValue
    : (typeof panelValue === 'string' ? MODEL_PANEL_ALIASES[panelValue] : undefined)
  const alias = typeof value === 'string' ? MODEL_PANEL_ALIASES[value] : undefined
  return { section, panel: explicit ?? alias ?? 'models' }
}

const visible = computed(() => route.path === '/platform/settings' || uiStore.showSettingsModal)
const isPageMode = computed(() => route.path === '/platform/settings')

const syncRoute = (section: SectionKey, panel?: ModelPanelKey) => {
  if (route.path !== '/platform/settings') return
  const nextQuery: Record<string, any> = { ...route.query, section }
  if (section === 'models') nextQuery.panel = panel ?? currentModelPanel.value
  else delete nextQuery.panel
  if (route.query.section === nextQuery.section && (route.query.panel ?? '') === (nextQuery.panel ?? '')) return
  void router.replace({ path: '/platform/settings', query: nextQuery })
}

const applyLocation = (loc: { section: SectionKey; panel?: ModelPanelKey }) => {
  currentSection.value = loc.section
  if (loc.section === 'models') {
    const panel = loc.panel ?? 'models'
    currentModelPanel.value = panel
    visitedModelPanels.add(panel)
  }
}

const selectLocation = (loc: { section: SectionKey; panel?: ModelPanelKey }) => {
  applyLocation(loc)
  syncRoute(loc.section, loc.section === 'models' ? (loc.panel ?? 'models') : undefined)
}

const selectSection = (section: SectionKey) => {
  if (section === 'models') {
    const panel = currentSection.value === 'models' ? currentModelPanel.value : 'models'
    selectLocation({ section, panel })
    return
  }
  selectLocation({ section })
}

const selectModelPanel = (panel: ModelPanelKey) => {
  currentModelPanel.value = panel
  visitedModelPanels.add(panel)
  syncRoute('models', panel)
}

const applyRouteLocation = () => {
  if (route.path !== '/platform/settings') return
  applyLocation(resolveLocation(route.query.section, route.query.panel))
}

const handleClose = () => {
  if (document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
  uiStore.closeSettings()
  if (route.path === '/platform/settings') {
    router.back()
  }
}

const handleEscape = (e: KeyboardEvent) => {
  if (e.key === 'Escape' && visible.value && !isPageMode.value) {
    handleClose()
  }
}

const handleSettingsNav = (event: Event) => {
  const detail = (event as CustomEvent).detail
  if (detail?.section) {
    const subsection = detail.subsection ?? detail.panel
    if (typeof detail.subsection === 'string' && detail.subsection) {
      uiStore.settingsInitialSubSection = detail.subsection
    }
    selectLocation(resolveLocation(detail.section, subsection))
  }
}

watch(
  () => [visible.value, route.path, route.query.section, route.query.panel] as const,
  () => {
    if (visible.value) applyRouteLocation()
  },
  { immediate: true },
)

watch(
  () => uiStore.settingsInitialSection,
  (section) => {
    if (section && visible.value) {
      selectLocation(resolveLocation(section))
    }
  },
)

onMounted(() => {
  window.addEventListener('keydown', handleEscape)
  window.addEventListener('settings-nav', handleSettingsNav)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleEscape)
  window.removeEventListener('settings-nav', handleSettingsNav)
})
</script>

<style lang="less" scoped>
.settings-page {
  width: 100%;
  height: 100%;
  min-height: 0;
  background: transparent;
}

.settings-page__inner {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: transparent;
}

html[theme-mode="dark"] .settings-page,
html[theme-mode="dark"] .settings-page__inner {
  background: var(--td-bg-color-page);
}

.settings-overlay {
  position: fixed;
  inset: 0;
  z-index: 1100;
  background: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  backdrop-filter: blur(4px);
}

.settings-modal {
  position: relative;
  width: 100%;
  max-width: 1080px;
  height: 780px;
  max-height: calc(100vh - 40px);
  background: var(--td-bg-color-container);
  border-radius: 12px;
  box-shadow: 0 6px 28px rgba(15, 23, 42, 0.08);
  overflow: hidden;
}

.close-btn {
  position: absolute;
  top: 16px;
  right: 16px;
  width: 32px;
  height: 32px;
  border: none;
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s ease;
  z-index: 10;

  &:hover {
    background: var(--td-bg-color-container-hover);
    color: var(--td-text-color-primary);
  }
}

.settings-container {
  display: flex;
  height: 100%;
}

.settings-sidebar {
  width: 208px;
  flex-shrink: 0;
  border-right: 1px solid var(--td-component-stroke);
  overflow-y: auto;
}

.sidebar-header {
  padding: 22px 18px 10px;
}

.sidebar-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.settings-nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 4px 10px 20px;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 9px 12px;
  border: none;
  border-radius: 6px;
  background: transparent;
  cursor: pointer;
  font: inherit;
  font-size: 14px;
  text-align: left;
  color: var(--td-text-color-primary);
  transition: background 0.18s ease, color 0.18s ease;

  &:hover {
    background: var(--td-bg-color-container-hover);
  }

  &:focus-visible {
    outline: 2px solid var(--td-brand-color);
    outline-offset: -2px;
  }

  &.active {
    background: var(--td-brand-color-light);
    color: var(--td-brand-color);
    font-weight: 600;
  }
}

.nav-icon {
  font-size: 17px;
}

.settings-content {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
}

.content-wrapper {
  max-width: 960px;
  padding: 20px 28px 48px;
}

.settings-pane-head {
  padding-bottom: 14px;
  border-bottom: 1px solid var(--td-component-stroke);

  h1 {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
    color: var(--td-text-color-primary);
  }

  p {
    margin: 4px 0 0;
    font-size: 13px;
    line-height: 1.6;
    color: var(--td-text-color-secondary);
  }
}

.section {
  padding-top: 20px;
}

.section + .section {
  margin-top: 20px;
  padding-top: 20px;
  border-top: 1px solid var(--td-component-stroke);
}

.section--wide {
  padding-bottom: 8px;
}

.settings-subtabs {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  margin: 14px 0 0;
  border-bottom: 1px solid var(--td-component-stroke);
}

.settings-subtab {
  position: relative;
  padding: 9px 12px;
  border: none;
  border-radius: 6px 6px 0 0;
  background: transparent;
  color: var(--td-text-color-secondary);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: color 0.18s ease, background 0.18s ease;

  &:hover {
    color: var(--td-text-color-primary);
    background: var(--td-bg-color-container-hover);
  }

  &:focus-visible {
    outline: 2px solid var(--td-brand-color);
    outline-offset: -2px;
  }

  &.active {
    color: var(--td-brand-color);
    font-weight: 600;

    &::after {
      content: '';
      position: absolute;
      left: 10px;
      right: 10px;
      bottom: -1px;
      height: 2px;
      border-radius: 2px;
      background: var(--td-brand-color);
    }
  }
}

.settings-subpane {
  padding-top: 18px;
}

.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.2s ease;
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}

@media (max-width: 900px) {
  .settings-container {
    flex-direction: column;
  }

  .settings-sidebar {
    width: 100%;
    border-right: none;
    border-bottom: 1px solid var(--td-component-stroke);
    overflow: visible;
  }

  .sidebar-header {
    padding: 14px 16px 4px;
  }

  .settings-nav {
    flex-direction: row;
    gap: 4px;
    padding: 4px 10px 10px;
    overflow-x: auto;
    scrollbar-width: none;

    &::-webkit-scrollbar {
      display: none;
    }
  }

  .nav-item {
    width: auto;
    flex-shrink: 0;
    white-space: nowrap;
  }

  .content-wrapper {
    padding: 18px 16px 36px;
  }
}
</style>
