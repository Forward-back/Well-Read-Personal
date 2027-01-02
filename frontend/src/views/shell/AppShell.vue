<template>
  <div
    ref="dropzone"
    class="app-shell"
    :class="{
      'app-shell--detail': isDetailRoute,
      'app-shell--landing': isLandingRoute,
      'app-shell--reading': isReadingRoute,
      'app-shell--agent': isAgentRoute,
      'app-shell--graph': isGraphRoute,
      'app-shell--fullscreen': fullscreenEligible && fullscreen,
      'app-shell--compact': shellLayout === 'compact',
      'app-shell--rail-collapsed': railCollapsed,
      'app-shell--window-hidden': windowHidden,
    }"
    :data-feature="featureKey || undefined"
  >
    <div
      class="app-shell__bg"
      aria-hidden="true"
      :style="{ backgroundImage: `url(${backgroundStore.imageUrl})` }"
    />

    <header class="app-topbar">
      <div class="app-topbar__inner">
        <div class="app-topbar__left">
          <button
            type="button"
            class="app-topbar__rail-toggle"
            :aria-label="railCollapsed ? $t('shell.expandRail') : $t('shell.collapseRail')"
            :title="railCollapsed ? $t('shell.expandRail') : $t('shell.collapseRail')"
            @click="toggleRail"
          >
            <t-icon :name="railCollapsed ? 'chevron-right' : 'chevron-left'" size="18px" />
          </button>
          <button
            type="button"
            class="app-topbar__menu"
             :aria-label="$t('shell.openNav')"
            @click="mobileNavVisible = true"
          >
            <svg viewBox="0 0 20 20" width="18" height="18" fill="none" aria-hidden="true">
              <path d="M3 5h14M3 10h14M3 15h14" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
            </svg>
          </button>
          <button type="button" class="app-brand"  :aria-label="$t('shell.homeAria')" @click="goHome">
            <span class="app-brand__name">WellRead</span>
          </button>
        </div>
        <div class="app-topbar__right">
          <t-tooltip v-if="fullscreenEligible" :content="fullscreen ? $t('shell.exitFullscreen') : $t('shell.fullscreen')" placement="bottom">
            <button
              type="button"
              class="app-fullscreen-btn"
              :aria-label="fullscreen ? $t('shell.exitFullscreen') : $t('shell.fullscreen')"
              @click="toggleFullscreen"
            >
              <svg v-if="!fullscreen" viewBox="0 0 20 20" width="18" height="18" fill="none" aria-hidden="true">
                <rect x="3.5" y="3.5" width="13" height="13" rx="2.5" stroke="currentColor" stroke-width="1.5" />
              </svg>
              <svg v-else viewBox="0 0 20 20" width="18" height="18" fill="none" aria-hidden="true">
                <path d="M5 5l10 10M15 5L5 15" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
              </svg>
            </button>
          </t-tooltip>
          <t-dropdown
            v-if="shellLayout === 'compact'"
            :options="accountMenuOptions"
            placement="bottom-right"
            @click="onAccountMenuAction"
          >
            <button type="button" class="app-profile-btn" :aria-label="$t('shell.accountMenu')">
              <img v-if="profileAvatar" class="app-profile-btn__img" :src="profileAvatar" alt="" />
              <span v-else class="app-profile-btn__initial">{{ profileInitial }}</span>
            </button>
          </t-dropdown>
          <t-tooltip v-else :content="$t('shell.personalSettings')" placement="bottom">
            <button type="button" class="app-profile-btn"  :aria-label="$t('shell.personalSettings')" @click="goSettings">
              <img v-if="profileAvatar" class="app-profile-btn__img" :src="profileAvatar" alt="" />
              <span v-else class="app-profile-btn__initial">{{ profileInitial }}</span>
            </button>
          </t-tooltip>
        </div>
      </div>
    </header>

    <aside class="app-rail app-rail--left"  :aria-label="$t('shell.sideRail')">
      <ul class="app-rail__list">
        <li v-for="item in primaryNav" :key="item.key" class="app-rail__cell">
          <button
            type="button"
            class="app-rail__item"
            :class="{ 'is-active': isPrimaryActive(item) }"
            @click="handlePrimary(item)"
          >
            <span class="app-rail__icon"><component :is="item.icon" /></span>
            <span class="app-rail__label">{{ item.label }}</span>
          </button>
        </li>
      </ul>
    </aside>

    <aside class="app-rail app-rail--right"  :aria-label="$t('shell.auxRail')">
      <ul class="app-rail__list">
        <li v-for="item in rightRail" :key="item.key" class="app-rail__cell">
          <button type="button" class="app-rail__item" @click="item.action">
            <span class="app-rail__icon"><component :is="item.icon" /></span>
            <span class="app-rail__label">{{ item.label }}</span>
          </button>
        </li>
      </ul>
    </aside>

    <main class="app-stage" :aria-hidden="windowHidden" :inert="windowHidden || undefined">
      <section class="app-window"  :aria-label="$t('shell.workspaceAria')">
        <div ref="contentEl" class="app-window__content">
          <RouterView v-if="isRouterAlive" v-slot="{ Component }">
            <Transition name="page-fade" mode="out-in">
              <component :is="Component" />
            </Transition>
          </RouterView>
        </div>
      </section>
    </main>

    <SessionDrawer v-model:visible="sessionDrawerVisible" />

    <Transition name="mobile-nav">
      <div v-if="mobileNavVisible" class="app-mobile-nav" role="dialog"  :aria-label="$t('shell.navTitle')">
        <div class="app-mobile-nav__head">
          <span>{{ $t('shell.navTitle') }}</span>
          <button type="button"  :aria-label="$t('shell.close')" @click="mobileNavVisible = false">
            <CloseIcon />
          </button>
        </div>
        <nav class="app-mobile-nav__list">
          <button
            v-for="item in primaryNav"
            :key="item.key"
            type="button"
            :class="{ 'is-active': isPrimaryActive(item) }"
            @click="handleMobilePrimary(item)"
          >
            <component :is="item.icon" />
            <span>{{ item.label }}</span>
          </button>
        </nav>
        <button type="button" class="app-mobile-nav__logout" @click="handleLogout">
          <LogoutIcon />
          <span>{{ $t('shell.logout') }}</span>
        </button>
      </div>
    </Transition>

    <div v-show="ismask" class="upload-mask">
      <UploadMask />
    </div>
    <!-- 全局设置模态框：设置路由自身已挂载一份，避免重复 -->
    <Settings v-if="route.path !== '/platform/settings'" />
    <GlobalCommandPalette />
    <AppHelpDialog v-model:visible="helpVisible" />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, provide, ref, watch, type Component } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  AiTerminalIcon,
  ArrowUpIcon,
  BookOpenIcon,
  ChartIcon,
  ChatIcon,
  CloseIcon,
  FolderIcon,
  HelpCircleIcon,
  HomeIcon,
  LogoutIcon,
  LogoGithubIcon,
  MoonIcon,
  SettingIcon,
  StarIcon,
  SunnyIcon,
} from 'tdesign-icons-vue-next'
import AppHelpDialog from '@/components/layout/AppHelpDialog.vue'
import SessionDrawer from '@/components/layout/SessionDrawer.vue'
import { collectDroppedFiles } from '@/components/layout/collectDroppedFiles'
import UploadMask from '@/components/upload-mask.vue'
import Settings from '@/views/settings/Settings.vue'
import GlobalCommandPalette from '@/components/GlobalCommandPalette.vue'
import { useCommandPaletteStore } from '@/stores/commandPalette'
import { useChatResourcesStore } from '@/stores/chatResources'
import { useChatLayoutStore } from '@/stores/chatLayout'
import { useChatReferencesStore } from '@/stores/chatReferences'
import { useAuthStore } from '@/stores/auth'
import { useBackgroundStore } from '@/stores/background'
import { useShellUiStore } from '@/stores/shellUi'
import { useTheme } from '@/composables/useTheme'
import { useShellLayout } from '@/composables/useShellLayout'
import { getKnowledgeBaseById } from '@/api/knowledge-base/index'
import { logout as logoutApi } from '@/api/auth'
import { useI18n } from 'vue-i18n'

type PrimaryNavItem = { key: string; label: string; icon: Component; path?: string }

const route = useRoute()
const router = useRouter()
const isDetailRoute = computed(() => route.path.startsWith('/platform'))
const isLandingRoute = computed(() => route.path === '/')
const isReadingRoute = computed(() => route.path.startsWith('/platform/reading'))
const isAgentRoute = computed(() => route.path.startsWith('/platform/agent'))
const isGraphRoute = computed(() => /^\/platform\/knowledge-bases\/[^/]+\/graph\/?$/.test(route.path))
const featureKey = computed(() => {
  const path = route.path
  if (path.startsWith('/platform/chat/') || path === '/platform/creatChat' || path.endsWith('/creatChat')) return 'chat'
  if (path.startsWith('/platform/knowledge-bases')) return 'knowledge'
  if (path.startsWith('/platform/reading')) return 'reading'
  if (path.startsWith('/platform/review')) return 'review'
  if (path.startsWith('/platform/skills')) return 'skills'
  if (path.startsWith('/platform/agent')) return 'agent'
  return ''
})
const fullscreenEligible = computed(() => isDetailRoute.value || route.path === '/')

watch(
  () => route.fullPath,
  () => {
    windowHidden.value = false
  },
)
const { t } = useI18n()
const commandPaletteStore = useCommandPaletteStore()
const authStore = useAuthStore()
const backgroundStore = useBackgroundStore()
const shellUi = useShellUiStore()
const chatLayout = useChatLayoutStore()
const referencesStore = useChatReferencesStore()
const { currentTheme, setTheme } = useTheme()
const { currentLayout: shellLayout, railCollapsed, toggleRail } = useShellLayout()

const contentEl = ref<HTMLElement | null>(null)
const helpVisible = ref(false)
const sessionDrawerVisible = ref(false)
const mobileNavVisible = ref(false)
const fullscreen = computed({
  get: () => shellUi.fullscreen,
  set: (value: boolean) => shellUi.setFullscreen(value),
})
const windowHidden = ref(false)
const ismask = ref(false)
const isRouterAlive = ref(true)
const systemDark = ref(false)

const media = window.matchMedia('(prefers-color-scheme: dark)')
const updateSystemDark = () => {
  systemDark.value = media.matches
}
updateSystemDark()

const effectiveDark = computed(
  () => currentTheme.value === 'dark' || (currentTheme.value === 'system' && systemDark.value),
)

const profileAvatar = computed(() => authStore.user?.avatar || '')
const profileInitial = computed(() => {
  const source = authStore.user?.username || authStore.user?.email || 'W'
  return source.trim().slice(0, 1).toUpperCase()
})

const primaryNav = computed<PrimaryNavItem[]>(() => [
  { key: 'home', label: t('menu.welcome'), icon: HomeIcon, path: '/' },
  { key: 'chat', label: t('menu.chat'), icon: ChatIcon },
  { key: 'knowledge', label: t('menu.knowledgeBase'), icon: FolderIcon, path: '/platform/knowledge-bases' },
  { key: 'reading', label: t('menu.reading'), icon: BookOpenIcon, path: '/platform/reading' },
  { key: 'review', label: t('menu.review'), icon: ChartIcon, path: '/platform/review' },
  { key: 'skills', label: t('menu.skills'), icon: StarIcon, path: '/platform/skills' },
  { key: 'agent', label: t('menu.agent'), icon: AiTerminalIcon, path: '/platform/agent' },
])

const rightRail = computed(() => [
  {
    key: 'help',
    label: t('shell.help'),
    icon: HelpCircleIcon,
    action: () => {
      helpVisible.value = true
    },
  },
  {
    key: 'settings',
    label: t('shell.settings'),
    icon: SettingIcon,
    action: goSettings,
  },
  {
    key: 'theme',
    label: effectiveDark.value ? t('shell.themeLight') : t('shell.themeDark'),
    icon: effectiveDark.value ? SunnyIcon : MoonIcon,
    action: toggleTheme,
  },
  {
    key: 'github',
    label: 'GitHub',
    icon: LogoGithubIcon,
    action: openGithub,
  },
  {
    key: 'top',
    label: t('shell.backToTop'),
    icon: ArrowUpIcon,
    action: scrollToTop,
  },
  {
    key: 'logout',
    label: t('shell.logout'),
    icon: LogoutIcon,
    action: handleLogout,
  },
])

const accountMenuOptions = computed(() =>
  rightRail.value.map((item) => ({ content: item.label, value: item.key })),
)

function onAccountMenuAction(item: { value?: string }) {
  const hit = rightRail.value.find((entry) => entry.key === item?.value)
  hit?.action()
}

function toggleTheme() {
  setTheme(effectiveDark.value ? 'light' : 'dark')
}

function toggleFullscreen() {
  fullscreen.value = !fullscreen.value
  if (fullscreen.value) {
    sessionDrawerVisible.value = false
    mobileNavVisible.value = false
  }
}

watch(fullscreen, (value) => {
  if (!value) return
  sessionDrawerVisible.value = false
  mobileNavVisible.value = false
})

function goHome() {
  windowHidden.value = false
  router.push('/')
  mobileNavVisible.value = false
}

function goSettings() {
  windowHidden.value = false
  router.push('/platform/settings')
  mobileNavVisible.value = false
}

function openGithub() {
  window.open('https://github.com/Forward-back/Well-Read-Personal', '_blank', 'noopener,noreferrer')
}

function toggleWindow() {
  windowHidden.value = !windowHidden.value
  sessionDrawerVisible.value = false
  mobileNavVisible.value = false
  if (document.activeElement instanceof HTMLElement) {
    document.activeElement.blur()
  }
}

function handlePrimary(item: PrimaryNavItem) {
  if (isPrimaryActive(item)) {
    toggleWindow()
    return
  }
  windowHidden.value = false
  sessionDrawerVisible.value = false
  if (item.key === 'chat') {
    router.push('/platform/creatChat')
    return
  }
  if (item.path) {
    router.push(item.path)
  }
}

function handleMobilePrimary(item: PrimaryNavItem) {
  mobileNavVisible.value = false
  if (item.key === 'chat') {
    if (referencesStore.visible) return
    if (!isChatWorkspaceRoute.value) {
      sessionDrawerVisible.value = false
      router.push('/platform/creatChat')
      return
    }
    sessionDrawerVisible.value = true
    return
  }
  if (item.path) {
    sessionDrawerVisible.value = false
    router.push(item.path)
  }
}

const isChatRoute = computed(() => {
  const name = String(route.name || '')
  return (
    name === 'chat' ||
    name === 'globalCreatChat' ||
    name === 'kbCreatChat' ||
    route.path === '/platform/creatChat' ||
    route.path.startsWith('/platform/chat/')
  )
})

const isChatWorkspaceRoute = computed(() => {
  const name = String(route.name || '')
  return name === 'chat' || name === 'globalCreatChat'
})

function isPrimaryActive(item: PrimaryNavItem) {
  if (item.key === 'home') return route.path === '/' || route.path === '/platform/activity'
  if (item.key === 'chat') return isChatRoute.value
  if (item.key === 'knowledge') return route.path.startsWith('/platform/knowledge-bases')
  if (item.key === 'reading') return route.path.startsWith('/platform/reading')
  if (item.key === 'review') return route.path.startsWith('/platform/review')
  if (item.key === 'skills') return route.path.startsWith('/platform/skills')
  if (item.key === 'agent') return route.path.startsWith('/platform/agent')
  return false
}

function scrollToTop() {
  const root = contentEl.value
  if (!root) return
  const landingScroller = root.querySelector<HTMLElement>('.landing__scroll')
  if (landingScroller) {
    landingScroller.scrollTo({ top: 0, behavior: 'smooth' })
    return
  }
  const scroller = Array.from(root.querySelectorAll<HTMLElement>('*')).find(el => {
    const style = getComputedStyle(el)
    return (style.overflowY === 'auto' || style.overflowY === 'scroll') && el.scrollHeight > el.clientHeight + 2
  })
  scroller?.scrollTo({ top: 0, behavior: 'smooth' })
}

async function handleLogout() {
  sessionDrawerVisible.value = false
  mobileNavVisible.value = false
  try {
    await logoutApi()
  } catch {
    /* local logout still proceeds */
  }
  authStore.logout()
  router.push('/login')
}

const reloadApp = () => {
  isRouterAlive.value = false
  nextTick(() => {
    isRouterAlive.value = true
  })
}
provide('app:reload', reloadApp)

// Wails desktop only: soft reload instead of a full page reload.
// @ts-ignore
const isWailsDesktop = typeof window !== 'undefined' && !!(window as any).runtime?.EventsOn

const handleGlobalKeyDown = (e: KeyboardEvent) => {
  if (!isWailsDesktop) return
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'r') {
    e.preventDefault()
    reloadApp()
  }
}

let dragCounter = 0

const getCurrentKbId = (): string | null => {
  return (route.params as any)?.kbId as string || null
}

const CHAT_DROP_ROUTE_NAMES = new Set(['chat', 'globalCreatChat', 'kbCreatChat'])
const isChatDropRoute = () => CHAT_DROP_ROUTE_NAMES.has(String(route.name || ''))

const checkKnowledgeBaseInitialization = async (): Promise<boolean> => {
  const currentKbId = getCurrentKbId()
  if (!currentKbId) {
    MessagePlugin.error(t('knowledgeBase.missingId'))
    return false
  }
  try {
    const kbResponse = await getKnowledgeBaseById(currentKbId)
    const kb = kbResponse.data
    if (!kb.summary_model_id) {
      MessagePlugin.warning(t('knowledgeBase.notInitialized'))
      return false
    }
    const strategy = kb.indexing_strategy
    const needsEmbedding = !strategy || strategy.vector_enabled || strategy.keyword_enabled
    if (needsEmbedding && !kb.embedding_model_id) {
      MessagePlugin.warning(t('knowledgeBase.notInitialized'))
      return false
    }
    return true
  } catch {
    MessagePlugin.error(t('knowledgeBase.getInfoFailed'))
    return false
  }
}

const isFileDrag = (event: DragEvent): boolean => {
  const types = event.dataTransfer?.types
  if (!types) return false
  return Array.from(types).includes('Files')
}

const handleGlobalDragEnter = (event: DragEvent) => {
  if (!isFileDrag(event)) return
  event.preventDefault()
  dragCounter++
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'all'
  ismask.value = true
}

const handleGlobalDragOver = (event: DragEvent) => {
  if (!isFileDrag(event)) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
}

const handleGlobalDragLeave = (event: DragEvent) => {
  if (!isFileDrag(event)) return
  event.preventDefault()
  dragCounter--
  if (dragCounter === 0) ismask.value = false
}

const handleGlobalDrop = async (event: DragEvent) => {
  if (!isFileDrag(event)) return
  event.preventDefault()
  dragCounter = 0
  ismask.value = false
  const droppedFiles = await collectDroppedFiles(event)
  if (droppedFiles.length === 0) {
    MessagePlugin.warning(t('knowledgeBase.dragFileNotText'))
    return
  }
  if (isChatDropRoute()) {
    event.stopPropagation()
    window.dispatchEvent(new CustomEvent('gaze:chat-file-drop', { detail: { files: droppedFiles } }))
    return
  }
  const isInitialized = await checkKnowledgeBaseInitialization()
  if (!isInitialized) return
  window.dispatchEvent(new CustomEvent('gaze:knowledge-file-drop', {
    detail: { kbId: getCurrentKbId(), files: droppedFiles },
  }))
}

function maybeOpenCmdkFromRoute() {
  if (!('cmdk' in route.query)) return
  const q = String(route.query.cmdk ?? '')
  commandPaletteStore.openPalette(q)
  const newQuery = { ...route.query }
  delete (newQuery as any).cmdk
  router.replace({ path: route.path, query: newQuery, hash: route.hash })
}

watch(() => route.query.cmdk, () => {
  maybeOpenCmdkFromRoute()
})

watch(() => route.fullPath, () => {
  mobileNavVisible.value = false
  sessionDrawerVisible.value = false
})

watch(fullscreenEligible, eligible => {
  if (!eligible) fullscreen.value = false
})

onMounted(() => {
  document.addEventListener('dragenter', handleGlobalDragEnter, true)
  document.addEventListener('dragover', handleGlobalDragOver, true)
  document.addEventListener('dragleave', handleGlobalDragLeave, true)
  document.addEventListener('drop', handleGlobalDrop, true)
  media.addEventListener('change', updateSystemDark)
  if (isWailsDesktop) {
    window.addEventListener('keydown', handleGlobalKeyDown)
    // @ts-ignore
    window.runtime.EventsOn('app:reload', () => {
      reloadApp()
    })
  }
  maybeOpenCmdkFromRoute()
  void useChatResourcesStore().prefetchChatInput()
  void backgroundStore.load()
})

onUnmounted(() => {
  document.removeEventListener('dragenter', handleGlobalDragEnter, true)
  document.removeEventListener('dragover', handleGlobalDragOver, true)
  document.removeEventListener('dragleave', handleGlobalDragLeave, true)
  document.removeEventListener('drop', handleGlobalDrop, true)
  media.removeEventListener('change', updateSystemDark)
  if (isWailsDesktop) {
    window.removeEventListener('keydown', handleGlobalKeyDown)
    // @ts-ignore
    if (window.runtime?.EventsOff) {
      // @ts-ignore
      window.runtime.EventsOff('app:reload')
    }
  }
  dragCounter = 0
})
</script>

<style lang="less">
.app-shell {
  --w-base: #eeefe9;
  --w-topbar: #cbd5b9;
  --w-window: #d3dac6;
  --w-cream: #fbfbfc;
  --w-paper: #ffffff;
  --w-accent: #eceef1;
  --w-ink: #111827;
  --w-body: #374151;
  --w-muted: #646b73;
  --w-line: #d0d4d9;
  --w-hairline: #e1e4e8;
  --w-line-strong: #b9bfc7;
  --w-surface: #ffffff;
  --w-surface-raised: #f5f6f7;
  --w-surface-hover: #eef0f2;
  --w-card-radius: 12px;
  --w-control-radius: 8px;
  --w-panel-radius: 16px;
  --w-page-accent-source: #07c05f;
  --w-page-accent: var(--w-page-accent-source);
  --w-page-accent-hover: color-mix(in srgb, var(--w-page-accent) 82%, white);
  --w-page-accent-active: color-mix(in srgb, var(--w-page-accent) 78%, black);
  --w-page-accent-soft: color-mix(in srgb, var(--w-page-accent) 13%, white);
  --w-page-accent-line: color-mix(in srgb, var(--w-page-accent) 36%, white);
  --w-page-accent-focus: color-mix(in srgb, var(--w-page-accent) 24%, transparent);
  --w-page-accent-ink: #ffffff;
  --w-page-accent-text: color-mix(in srgb, var(--w-page-accent) 55%, black);
  --w-green: #07c05f;
  --w-green-dark: #07c05f;
  --w-green-deep: #06b04d;
  --w-green-soft: #e9f8ec;
  /* Overlay-only shadow (drawers, popovers, mobile nav). Chrome and page
     surfaces use hairlines instead — see ADR 0020. */
  --w-shadow: 0 25px 50px -12px rgba(9, 12, 16, 0.25);
  --w-window-shadow: 0 24px 48px -24px rgba(9, 12, 16, 0.28);
  --w-font: var(--app-font-family, "DM Sans", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif);

  --td-brand-color: var(--w-green-dark);
  --td-brand-color-hover: #08dd6e;
  --td-brand-color-active: var(--w-green-deep);
  --td-brand-color-focus: rgba(7, 192, 95, 0.18);
  --td-brand-color-light: var(--w-green-soft);
  --td-brand-color-disabled: #8ce0af;

  position: fixed;
  inset: 0;
  z-index: 10;
  overflow: hidden;
  color: var(--w-body);
  font-family: var(--w-font);
  background: var(--w-base);
  -webkit-font-smoothing: antialiased;
}

.app-shell *,
.app-shell *::before,
.app-shell *::after {
  box-sizing: border-box;
}

/* Hide scrollbars inside the app shell while keeping wheel/touch scrolling. */
.app-shell,
.app-shell * {
  scrollbar-width: none !important;
  -ms-overflow-style: none !important;
}

.app-shell::-webkit-scrollbar,
.app-shell *::-webkit-scrollbar {
  width: 0 !important;
  height: 0 !important;
  display: none !important;
}

html[theme-mode="dark"] .app-shell {
  /* Linear cool-neutral ramp (ADR 0020); the agent workbench keeps its own
     GitHub dark-high-contrast tokens. */
  --w-base: #08090a;
  --w-topbar: #0f1011;
  --w-window: #0f1011;
  --w-cream: #16171a;
  --w-paper: #1c1d21;
  --w-accent: #1c1d21;
  --w-ink: #f7f8f8;
  --w-body: #c7ccc9;
  --w-muted: #8a9190;
  --w-line: #2e3035;
  --w-hairline: #23252a;
  --w-line-strong: #3a3d42;
  --w-surface: #16171a;
  --w-surface-raised: #1c1d21;
  --w-surface-hover: #23252a;
  --w-green: #5edb95;
  --w-green-dark: #5edb95;
  --w-green-deep: #8be8b3;
  --w-green-soft: #1e3a2b;
  --w-page-accent-text: var(--w-page-accent);
  --w-shadow: 0 25px 50px -12px rgba(0, 0, 0, 0.55);
  --w-window-shadow: 0 24px 48px -24px rgba(0, 0, 0, 0.6);
  --td-bg-color-container: #16171a;
  --td-bg-color-container-hover: #23252a;
  --td-bg-color-container-active: #2e3035;
  --td-bg-color-secondarycontainer: #1c1d21;
  --td-bg-color-secondarycontainer-hover: #2e3035;
  --td-bg-color-secondarycontainer-active: #3a3d42;
  --td-bg-color-page: #0f1011;
  --td-component-stroke: #23252a;
  --td-component-border: #2e3035;
  --td-text-color-primary: #f7f8f8;
  --td-text-color-secondary: #c7ccc9;
  --td-text-color-placeholder: #8a9190;
  --td-text-color-disabled: #6e757a;
  --td-brand-color: #5edb95;
  --td-brand-color-hover: #82e8ae;
  --td-brand-color-active: #4fcf88;
  --td-brand-color-focus: rgba(94, 219, 149, 0.24);
  --td-brand-color-light: #1e3a2b;
}

/* Per-feature primary action colour. The owner can override any page from
   UI settings; unset pages keep the shared bright green. */
.app-shell[data-feature] {
  --w-page-accent: var(--w-page-accent-source);
  --w-page-accent-hover: color-mix(in srgb, var(--w-page-accent) 82%, white);
  --w-page-accent-active: color-mix(in srgb, var(--w-page-accent) 78%, black);
  --w-page-accent-soft: color-mix(in srgb, var(--w-page-accent) 13%, white);
  --w-page-accent-line: color-mix(in srgb, var(--w-page-accent) 36%, white);
  --w-page-accent-focus: color-mix(in srgb, var(--w-page-accent) 24%, transparent);
  --td-brand-color: var(--w-page-accent);
  --td-brand-color-hover: var(--w-page-accent-hover);
  --td-brand-color-active: var(--w-page-accent-active);
  --td-brand-color-focus: var(--w-page-accent-focus);
  --td-brand-color-light: var(--w-page-accent-soft);
  --td-brand-color-disabled: color-mix(in srgb, var(--w-page-accent) 45%, white);
}

.app-shell[data-feature="chat"] { --w-page-accent-source: var(--w-accent-chat, #07c05f); }
.app-shell[data-feature="knowledge"] { --w-page-accent-source: var(--w-accent-knowledge, #07c05f); }
.app-shell[data-feature="reading"] { --w-page-accent-source: var(--w-accent-reading, #07c05f); }
.app-shell[data-feature="review"] { --w-page-accent-source: var(--w-accent-review, #07c05f); }
.app-shell[data-feature="skills"] { --w-page-accent-source: var(--w-accent-skills, #07c05f); }
.app-shell[data-feature="agent"] { --w-page-accent-source: var(--w-accent-agent, #0f4a85); }

.app-shell[data-feature="chat"],
.app-shell[data-feature="knowledge"] {
  --td-component-stroke: var(--w-hairline);
  --td-component-border: var(--w-hairline);
}

html[theme-mode="dark"] .app-shell[data-feature] {
  --w-page-accent: color-mix(in srgb, var(--w-page-accent-source) 70%, var(--w-ink));
  --w-page-accent-hover: color-mix(in srgb, var(--w-page-accent-source) 55%, var(--w-ink));
  --w-page-accent-active: color-mix(in srgb, var(--w-page-accent-source) 82%, var(--w-window));
  --w-page-accent-soft: color-mix(in srgb, var(--w-page-accent-source) 18%, var(--w-window));
  --w-page-accent-line: color-mix(in srgb, var(--w-page-accent-source) 42%, var(--w-window));
  --w-page-accent-focus: color-mix(in srgb, var(--w-page-accent-source) 35%, transparent);
  --w-page-accent-ink: #0e130f;
  --w-page-accent-text: var(--w-page-accent);
  --td-brand-color: var(--w-page-accent);
  --td-brand-color-hover: var(--w-page-accent-hover);
  --td-brand-color-active: var(--w-page-accent-active);
  --td-brand-color-light: var(--w-page-accent-soft);
  --td-brand-color-focus: var(--w-page-accent-focus);
  --td-brand-color-disabled: color-mix(in srgb, var(--w-page-accent-source) 38%, var(--w-window));
}

.page-fade-enter-active,
.page-fade-leave-active {
  transition: opacity 0.14s ease;
}

.page-fade-enter-from,
.page-fade-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .page-fade-enter-active,
  .page-fade-leave-active {
    transition: none;
  }
}

.app-shell__bg {
  position: fixed;
  inset: 0;
  z-index: 0;
  background-color: var(--w-base);
  background-position: center;
  background-repeat: no-repeat;
  background-size: cover;
}

html[theme-mode="dark"] .app-shell__bg {
  filter: brightness(0.32) saturate(0.7);
}

.app-topbar {
  position: fixed;
  top: 8px;
  left: 8px;
  right: 8px;
  z-index: 50;
  height: 40px;
  background: var(--w-topbar);
  border-radius: 4px;
  border-bottom: 1px solid var(--w-hairline);
}

.app-topbar__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 100%;
  padding: 0 8px;
}

.app-topbar__left,
.app-topbar__right {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.app-topbar__menu {
  display: none;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-ink);
  cursor: pointer;
}

.app-topbar__rail-toggle {
  display: inline-grid;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-ink);
  cursor: pointer;
}

.app-topbar__rail-toggle:focus-visible {
  outline: 2px solid var(--w-page-accent);
  outline-offset: 1px;
}

@media (hover: hover) and (pointer: fine) {
  .app-topbar__rail-toggle:hover {
    background: rgba(31, 35, 40, 0.07);
  }

  html[theme-mode="dark"] .app-topbar__rail-toggle:hover {
    background: rgba(255, 255, 255, 0.08);
  }
}

.app-brand {
  display: inline-flex;
  align-items: center;
  height: 32px;
  padding: 0 4px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-ink);
  cursor: pointer;

  &:hover {
    background: rgba(31, 35, 40, 0.07);
  }
}

html[theme-mode="dark"] .app-brand:hover {
  background: rgba(255, 255, 255, 0.08);
}

.app-brand__name {
  font-family: "WellReadSerif", Georgia, serif;
  font-size: 24px;
  font-weight: 400;
  letter-spacing: 0;
  line-height: 1;
  white-space: nowrap;
}

.app-profile-btn {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  padding: 0;
  overflow: hidden;
  border: 1px solid rgba(31, 35, 40, 0.25);
  border-radius: 4px;
  background: var(--w-cream);
  cursor: pointer;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;

  &:hover {
    border-color: var(--w-page-accent);
    box-shadow: 0 0 0 2px var(--w-page-accent-focus);
  }
}

html[theme-mode="dark"] .app-profile-btn {
  border-color: rgba(255, 255, 255, 0.28);
}

.app-profile-btn__img {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: cover;
}

.app-profile-btn__initial {
  color: var(--w-page-accent);
  font-size: 12px;
  font-weight: 700;
  line-height: 1;
}

.app-fullscreen-btn {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-muted);
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;

  &:hover {
    background: rgba(31, 35, 40, 0.07);
    color: var(--w-ink);
  }
}

html[theme-mode="dark"] .app-fullscreen-btn:hover {
  background: rgba(255, 255, 255, 0.08);
}

.app-rail {
  position: fixed;
  top: 66px;
  bottom: 8px;
  z-index: 20;
  display: flex;
  flex-direction: column;
  align-items: center;
  width: 112px;
}

.app-rail--left {
  left: 4px;
}

.app-rail--right {
  right: 4px;
}

.app-rail__list {
  width: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
}

.app-rail__cell {
  width: 100%;
}

.app-rail__item {
  position: relative;
  top: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 112px;
  min-height: 84px;
  padding: 8px 4px;
  border: 0;
  background: transparent;
  color: #fff;
  font: inherit;
  cursor: pointer;
  transition: top 0.15s cubic-bezier(0.4, 0, 0.2, 1);

  &::before {
    content: "";
    position: absolute;
    inset: 8px 18px 20px;
    background: radial-gradient(circle at 50% 45%, color-mix(in srgb, var(--w-page-accent) 62%, transparent), color-mix(in srgb, var(--w-page-accent) 22%, transparent) 58%, transparent 76%);
    filter: blur(12px);
    opacity: 0;
    transition: opacity 0.2s ease;
    pointer-events: none;
  }

  &:hover {
    top: -0.5px;

    &::before {
      opacity: 1;
    }
  }

  &:active {
    top: 0.5px;
  }

  &.is-active::before {
    opacity: 1;
  }
}

.app-rail__icon {
  display: grid;
  place-items: center;
  font-size: 36px;
  line-height: 1;
  filter: drop-shadow(0 1px 2px rgba(20, 30, 15, 0.35));

  svg {
    width: 1em;
    height: 1em;
  }
}

.app-rail__label {
  max-width: 96px;
  color: #fff;
  font-size: 13px;
  font-weight: 500;
  line-height: 16px;
  text-align: center;
  text-shadow: 0 1px 3px rgba(15, 24, 10, 0.65);
}

.app-stage {
  position: fixed;
  top: 48px;
  right: 8px;
  bottom: 0;
  left: 8px;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  transition: opacity 0.22s ease, transform 0.22s ease;
}

.app-shell--window-hidden .app-stage {
  opacity: 0;
  transform: translateY(18px) scale(0.985);
  pointer-events: none;
}

.app-window {
  width: 85%;
  max-width: 1280px;
  height: 95%;
  overflow: hidden;
  border-radius: 4px;
  background: var(--w-detail-bg, #f5f6f7);
  box-shadow:
    var(--w-window-shadow),
    0 0 0 1px rgba(176, 183, 192, 0.35);
  pointer-events: auto;
}

html[theme-mode="dark"] .app-window {
  background: var(--w-window);
}

.app-window__content {
  position: relative;
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* 页面版心：最大 1200px 居中，左右留白 max(24px, 5%)；精读保留自身工作台版心。 */
.app-shell:not(.app-shell--reading):not(.app-shell--agent) .app-window__content > * {
  width: 100%;
  max-width: 1200px;
  margin-left: auto;
  margin-right: auto;
  padding-left: 24px;
  padding-right: 24px;
  box-sizing: border-box;
}

/* The relationship graph canvas spans the full width of the detail page. */
.app-shell.app-shell--detail.app-shell--graph .app-window__content > * {
  max-width: none;
  padding-left: 0;
  padding-right: 0;
}

/* 复习页原有 10% 版心由壳层统一接管，避免叠加。 */
.app-shell:not(.app-shell--reading) .review-v3__inner,
.app-shell:not(.app-shell--reading) .cluster-page__inner {
  padding-left: 0;
  padding-right: 0;
}

/* Detail pages and the landing use the configurable canvas; other pages keep
   the global window canvas. The canvas is painted once on .app-window so the
   transparency slider stays predictable instead of stacking translucent page
   roots. */
.app-shell--detail {
  --td-bg-color-page: transparent;
}

/* Font-colour overrides are light-only; dark mode keeps the TDesign white
   grayscale. Brand, link, status and syntax colours are intentionally not
   overridden here. */
html[theme-mode="light"] .app-shell--detail {
  --td-text-color-primary: var(--w-detail-text-primary, var(--td-font-gray-1));
  --td-text-color-secondary: var(--w-detail-text-secondary, var(--td-font-gray-2));
  --td-text-color-placeholder: var(--w-detail-text-placeholder, var(--td-font-gray-3));
}

.app-shell--detail .app-window,
.app-shell--landing .app-window {
  background-color: var(--w-detail-bg, #f5f6f7);
}

.app-shell--detail .app-window__content,
.app-shell--detail .app-window__content > * {
  background-color: transparent;
}

.app-shell--detail .app-window__content > * {
  background-color: transparent !important;
}

html[theme-mode="dark"] .app-shell--detail {
  --td-bg-color-page: var(--w-window);
}

html[theme-mode="dark"] .app-shell--landing .app-window {
  background-color: var(--w-window);
}

html[theme-mode="dark"] .app-shell--detail .app-window,
html[theme-mode="dark"] .app-shell--detail .app-window__content,
html[theme-mode="dark"] .app-shell--detail .app-window__content > * {
  background-color: var(--w-window);
}

html[theme-mode="dark"] .app-shell--detail .app-window__content > * {
  background-color: var(--w-window) !important;
}

.app-shell--fullscreen .app-topbar {
  border-radius: 4px 4px 0 0;
}

.app-shell--fullscreen .app-stage {
  top: 48px;
  right: 8px;
  bottom: 0;
  left: 8px;
  align-items: stretch;
  justify-content: stretch;
}

.app-shell--fullscreen .app-window {
  width: 100%;
  max-width: none;
  height: 100%;
  border-radius: 0;
}

.app-shell--fullscreen .app-rail {
  display: none;
}

.app-shell--fullscreen .app-topbar__rail-toggle {
  display: none;
}

.app-mobile-nav {
  position: fixed;
  top: 56px;
  right: 8px;
  bottom: 8px;
  left: 8px;
  z-index: 70;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 18px;
  overflow-y: auto;
  border: 1px solid var(--w-line);
  border-radius: 4px;
  background: var(--w-cream);
  box-shadow: var(--w-shadow);
  color: var(--w-ink);
}

.app-mobile-nav__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: var(--w-ink);
  font-size: 14px;
  font-weight: 700;

  button {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 0;
    border-radius: 4px;
    background: rgba(31, 35, 40, 0.08);
    color: var(--w-ink);
    cursor: pointer;
  }
}

.app-mobile-nav__list {
  display: flex;
  flex-direction: column;
  gap: 4px;

  button {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px;
    border: 0;
    border-radius: 4px;
    background: transparent;
    color: var(--w-body);
    font: inherit;
    font-size: 15px;
    font-weight: 500;
    text-align: left;
    cursor: pointer;

    svg {
      width: 22px;
      height: 22px;
      color: var(--w-page-accent);
    }

    &:hover,
    &.is-active {
      background: var(--w-page-accent-soft);
      color: var(--w-ink);
    }
  }
}

.app-mobile-nav__logout {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: auto;
  padding: 12px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--w-body);
  font: inherit;
  font-size: 15px;
  font-weight: 500;
  text-align: left;
  cursor: pointer;

  svg {
    width: 22px;
    height: 22px;
    color: var(--w-page-accent);
  }

  &:hover {
    background: rgba(255, 0, 0, 0.06);
  }
}

.mobile-nav-enter-active,
.mobile-nav-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.mobile-nav-enter-from,
.mobile-nav-leave-to {
  opacity: 0;
  transform: translateY(8px);
}

/* Compact (full-width) shell: left rail stays, the right rail folds into the
   account menu, and content fills the viewport instead of floating. */
.app-shell--compact {
  background: var(--w-detail-bg, #f5f6f7);
}

.app-shell--compact .app-shell__bg {
  display: none;
}

.app-shell--compact .app-topbar {
  top: 0;
  left: 0;
  right: 0;
  height: 48px;
  border-radius: 0;
  background: var(--w-surface);
  border-bottom-color: var(--w-hairline);
}

.app-shell--compact .app-rail--right {
  display: none;
}

.app-shell--compact .app-rail--left {
  top: 48px;
  bottom: 0;
  left: 0;
  padding-top: 4px;
  background: var(--w-surface);
  border-right: 1px solid var(--w-hairline);
}

.app-shell--compact .app-rail__item {
  width: 104px;
  margin: 2px auto;
  border-radius: 4px;
  color: var(--w-body);
  transition: background-color 0.15s ease, color 0.15s ease;

  &::before {
    opacity: 0;
  }

  &:hover {
    top: 0;
    background: var(--w-surface-hover);
    color: var(--w-ink);
  }

  &.is-active {
    background: var(--w-page-accent-soft);
    color: var(--w-page-accent);
  }
}

.app-shell--compact .app-rail__icon {
  filter: none;
}

.app-shell--compact .app-rail__label {
  color: inherit;
  text-shadow: none;
}

.app-shell--compact .app-stage {
  top: 48px;
  left: 112px;
  right: 0;
  bottom: 0;
}

.app-shell--rail-collapsed .app-rail--left {
  display: none;
}

.app-shell--compact.app-shell--rail-collapsed .app-stage {
  left: 0;
}

.app-shell--compact .app-window {
  width: 100%;
  max-width: none;
  height: 100%;
  border-radius: 0;
  box-shadow: none;
  background: var(--w-detail-bg, #f5f6f7);
}

.app-shell--compact.app-shell--fullscreen .app-stage {
  top: 48px;
  left: 0;
  right: 0;
}

html[theme-mode="dark"] .app-shell--compact {
  background: var(--w-window);
}

html[theme-mode="dark"] .app-shell--compact .app-topbar,
html[theme-mode="dark"] .app-shell--compact .app-rail--left {
  background: var(--w-window);
}

html[theme-mode="dark"] .app-shell--compact .app-window {
  background: var(--w-window);
}

@media (max-width: 1100px) {
  .app-window {
    width: 88%;
  }

  .app-rail--right {
    display: none;
  }
}

@media (max-width: 900px) {
  .app-topbar__menu {
    display: grid;
  }

  .app-rail--left {
    display: none;
  }

  .app-window {
    width: 94%;
  }

  .app-shell--compact .app-stage {
    left: 0;
  }

  .app-topbar__rail-toggle {
    display: none;
  }
}

@media (max-width: 600px) {
  .app-window {
    width: calc(100% - 8px);
    height: calc(100% - 4px);
    border-radius: 4px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .app-shell *,
  .app-shell *::before,
  .app-shell *::after {
    scroll-behavior: auto !important;
    transition-duration: 0.001ms !important;
    animation-duration: 0.001ms !important;
    animation-iteration-count: 1 !important;
  }
}
</style>
