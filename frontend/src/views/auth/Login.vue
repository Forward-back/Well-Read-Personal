<template>
  <div
    ref="rootEl"
    class="wr-login"
    :class="{
      'wr-login--intro': introActive,
      'is-chrome': chromeIn,
      'wr-login--settled': settled,
      'wr-login--leaving': leaving,
    }"
    @click="onRootClick"
    @keydown="onKeydown"
  >
    <canvas ref="canvasEl" class="wr-constellation" aria-hidden="true" />

    <div class="wr-winbar" aria-hidden="true">
      <span class="wr-dots">
        <i class="wr-dot wr-dot--close" />
        <i class="wr-dot wr-dot--min" />
        <i class="wr-dot wr-dot--max" />
      </span>
    </div>

    <main class="wr-term">
      <header class="wr-head">
        <GazePixelPet
          ref="petRef"
          class="wr-pet"
          :class="{ 'wr-pet--hop': petHopping }"
          :label="t('auth.loginTerminal.petAlt')"
          @click="onPetClick"
        />
        <span ref="brandEl" class="wr-head-brand" :class="{ 'is-revealed': brandRevealed }">WellRead</span>
      </header>

      <div ref="scrollEl" class="wr-scroll">
        <div class="wr-scroll-inner">
          <div class="wr-history" role="log" aria-live="polite">
            <div
              v-for="line in lines"
              :key="line.id"
              class="wr-line"
              :class="`wr-line--${line.kind}`"
              :style="line.delay ? { animationDelay: `${line.delay}ms` } : undefined"
            >
              <span v-if="line.kind === 'cmd'" class="wr-glyph" aria-hidden="true">›</span>
              <span v-if="line.kind !== 'spacer'" class="wr-line-text">{{ line.text }}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="wr-dock">
        <div class="wr-prompt-wrap">
          <div v-if="menuVisible" ref="slashMenuEl" class="wr-slash" role="listbox" :aria-label="t('auth.loginTerminal.commandMenu')">
            <div
              v-for="(item, index) in menuItems"
              :key="item.name"
              class="wr-slash__item"
              role="option"
              :aria-selected="index === menuIndex"
              @mouseenter="menuIndex = index"
              @click="pickMenuItem(item)"
            >
              <span class="wr-slash__name">{{ item.name }}</span>
              <span class="wr-slash__desc">{{ item.desc }}</span>
            </div>
          </div>
          <div ref="promptLineEl" class="wr-prompt-line">
            <span class="wr-glyph" :class="{ 'wr-glyph--pop': glyphPop }" aria-hidden="true">{{ promptGlyph }}</span>
            <span
              v-show="blockCaretVisible"
              class="wr-block-caret"
              aria-hidden="true"
              :style="{ left: `${blockCaretLeft}px` }"
            >█</span>
            <input
              v-show="phase === 'command'"
              ref="cmdInputEl"
              class="wr-input"
              :class="{ 'wr-input--block-caret': blockCaretVisible && phase === 'command' }"
              type="text"
              :value="cmdValue"
              autocomplete="username"
              autocapitalize="off"
              autocorrect="off"
              spellcheck="false"
              :aria-label="t('auth.loginTerminal.commandInput')"
              aria-controls="login-slash-menu"
              aria-autocomplete="list"
              @input="onCmdValueInput"
              @focus="updateBlockCaret"
              @blur="onInputBlur"
            />
            <span v-show="phase === 'email' || phase === 'password'" class="wr-step-label">{{ stepLabel }}</span>
            <input
              v-show="phase === 'email'"
              ref="emailInputEl"
              class="wr-input"
              :class="{ 'wr-input--block-caret': blockCaretVisible && phase === 'email' }"
              type="email"
              :value="emailValue"
              autocomplete="email"
              autocapitalize="off"
              spellcheck="false"
              :aria-label="t('auth.loginTerminal.emailInput')"
              @input="onEmailValueInput"
              @focus="updateBlockCaret"
              @blur="onInputBlur"
            />
            <input
              v-show="phase === 'password'"
              ref="pwdInputEl"
              class="wr-input"
              :class="{ 'wr-input--block-caret': blockCaretVisible && phase === 'password' }"
              type="password"
              :value="pwdValue"
              autocomplete="current-password"
              :aria-label="t('auth.loginTerminal.passwordInput')"
              @input="onPwdValueInput"
              @focus="updateBlockCaret"
              @blur="onInputBlur"
            />
            <span v-show="phase === 'submitting' || phase === 'success'" class="wr-status-text">{{ promptStatus }}</span>
          </div>
        </div>
        <div class="wr-status-line">
          <span ref="statusLeftEl" class="wr-status-left"></span>
          <span ref="statusRightEl" class="wr-status-right"></span>
        </div>
      </div>
    </main>

    <aside v-show="helpPinned" class="wr-help" :aria-label="t('auth.loginTerminal.helpPanelTitle')">
      <div class="wr-help__head">
        <span class="wr-help__title">{{ t('auth.loginTerminal.helpPanelTitle') }}</span>
        <span class="wr-help__hint">{{ t('auth.loginTerminal.helpCloseHint') }}</span>
      </div>
      <div class="wr-help__body">
        <ul class="wr-help__cmds">
          <li v-for="item in commands" :key="item.name">
            <span class="wr-help__cmd">{{ item.name }}</span>
            <span class="wr-help__desc">{{ item.desc }}</span>
          </li>
        </ul>
        <p class="wr-help__section">{{ t('auth.loginTerminal.helpKeysTitle') }}</p>
        <div class="wr-help__keys">
          <div class="wr-help__key-row"><kbd>↑ / ↓</kbd><span>{{ t('auth.loginTerminal.keyHistory') }}</span></div>
          <div class="wr-help__key-row"><kbd>Tab</kbd><span>{{ t('auth.loginTerminal.keyTab') }}</span></div>
          <div class="wr-help__key-row"><kbd>Esc</kbd><span>{{ t('auth.loginTerminal.keyEsc') }}</span></div>
          <div class="wr-help__key-row"><kbd>Ctrl+L</kbd><span>{{ t('auth.loginTerminal.keyCtrlL') }}</span></div>
        </div>
      </div>
    </aside>

    <div v-show="introActive" class="wr-intro-hint">{{ t('auth.loginTerminal.skipHint') }}</div>

    <div v-show="archOpen" class="wr-arch">
      <div class="wr-arch__bar">
        <span class="wr-arch__title">{{ t('auth.loginTerminal.archTitle') }}</span>
        <span class="wr-arch__hint">{{ t('auth.loginTerminal.archHint') }}</span>
        <button ref="archCloseEl" type="button" class="wr-arch__close" @click.stop="closeArch">
          {{ t('auth.loginTerminal.archClose') }}
        </button>
      </div>
      <div ref="archStageEl" class="wr-arch__stage">
        <iframe
          ref="archFrameEl"
          class="wr-arch__frame"
          :title="t('auth.loginTerminal.archTitle')"
          :src="archFrameSrc"
          @load="onArchFrameLoad"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { login, userInfoFromApi } from '@/api/auth'
import { useAuthStore } from '@/stores/auth'
import { useTheme, type ThemeMode } from '@/composables/useTheme'
import GazePixelPet from './GazePixelPet.vue'

type Phase = 'command' | 'email' | 'password' | 'submitting' | 'success'
type LineKind = 'cmd' | 'out' | 'muted' | 'error' | 'success' | 'spacer'

interface TermLine {
  id: number
  kind: LineKind
  text: string
  delay?: number
}

interface CmdItem {
  name: string
  desc: string
}

interface PetRect {
  el: SVGRectElement
  bx: number
  by: number
  sx: number
  sy: number
  delay: number
  eye: boolean
}

interface Spark {
  x: number
  y: number
  vx: number
  vy: number
  age: number
  life: number
  size: number
  green: boolean
  alpha: number
}

interface SceneNode {
  hx: number
  hy: number
  x: number
  y: number
  ax: number
  ay: number
  fx: number
  fy: number
  px: number
  py: number
  r: number
  hub: boolean
  tw: number
  delay: number
}

interface EdgeSpec {
  a: number
  b: number
}

interface EdgePair {
  a: number
  b: number
  d: number
}

interface Pulse {
  a: number
  b: number
  t: number
  dur: number
}

interface Ripple {
  x: number
  y: number
  max: number
  age: number
  life: number
}

interface Pose {
  tx: number
  ty: number
  sx: number
  sy: number
  rot: number
  px?: number
  py?: number
  step?: number
}

const GITHUB_URL = 'https://github.com/Forward-back/Well-Read-Personal'
const GITHUB_PROFILE_URL = 'https://github.com/Forward-back'
const ARCH_PATH = '/diagrams/wellread-architecture.html'
const ARCH_ASPECT = 1130 / 652
const INTRO_MS = 8900
const SPINNER = ['⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏']
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const EMAIL_STORAGE_KEY = 'wr_login_email'
const COMMAND_NAMES = [
  '/login',
  '/arch',
  '/about',
  '/stack',
  '/services',
  '/history',
  '/whoami',
  '/theme',
  '/stars',
  '/gaze',
  '/github',
  '/author',
  '/clear',
  '/help',
]

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const { t } = useI18n()
const { currentTheme, setTheme } = useTheme()

const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches

const rootEl = ref<HTMLElement | null>(null)
const canvasEl = ref<HTMLCanvasElement | null>(null)
const scrollEl = ref<HTMLElement | null>(null)
const petRef = ref<InstanceType<typeof GazePixelPet> | null>(null)
const brandEl = ref<HTMLElement | null>(null)
const promptLineEl = ref<HTMLElement | null>(null)
const cmdInputEl = ref<HTMLInputElement | null>(null)
const emailInputEl = ref<HTMLInputElement | null>(null)
const pwdInputEl = ref<HTMLInputElement | null>(null)
const statusLeftEl = ref<HTMLElement | null>(null)
const statusRightEl = ref<HTMLElement | null>(null)
const slashMenuEl = ref<HTMLElement | null>(null)
const archStageEl = ref<HTMLElement | null>(null)
const archFrameEl = ref<HTMLIFrameElement | null>(null)
const archCloseEl = ref<HTMLButtonElement | null>(null)

const systemDark = ref(window.matchMedia('(prefers-color-scheme: dark)').matches)
const effectiveTheme = computed<'light' | 'dark'>(() => {
  if (currentTheme.value === 'system') return systemDark.value ? 'dark' : 'light'
  return currentTheme.value === 'dark' ? 'dark' : 'light'
})

const phase = ref<Phase>('command')
const cmdValue = ref('')
const emailValue = ref('')
const pwdValue = ref('')
const pendingEmail = ref('')
const lines = ref<TermLine[]>([])
const promptGlyph = ref('›')
const glyphPop = ref(false)
const menuIndex = ref(0)
const menuEnabled = ref(true)
const blockCaretVisible = ref(false)
const blockCaretLeft = ref(0)
const archOpen = ref(false)
const helpPinned = ref(false)
const sceneEnabled = ref(true)
const introActive = ref(!reduceMotion)
const brandRevealed = ref(false)
const chromeIn = ref(false)
const settled = ref(reduceMotion)
const leaving = ref(false)
const petHopping = ref(false)

const stepLabel = computed(() => (phase.value === 'email' ? 'email:' : phase.value === 'password' ? 'password:' : ''))
const promptStatus = computed(() =>
  phase.value === 'success' ? t('auth.loginTerminal.signedIn') : t('auth.loginTerminal.signingIn'),
)

const commands = computed<CmdItem[]>(() => [
  { name: '/login', desc: t('auth.loginTerminal.cmdLogin') },
  { name: '/arch', desc: t('auth.loginTerminal.cmdArch') },
  { name: '/about', desc: t('auth.loginTerminal.cmdAbout') },
  { name: '/stack', desc: t('auth.loginTerminal.cmdStack') },
  { name: '/services', desc: t('auth.loginTerminal.cmdServices') },
  { name: '/history', desc: t('auth.loginTerminal.cmdHistory') },
  { name: '/whoami', desc: t('auth.loginTerminal.cmdWhoami') },
  { name: '/theme', desc: t('auth.loginTerminal.cmdTheme') },
  { name: '/stars', desc: t('auth.loginTerminal.cmdStars') },
  { name: '/gaze', desc: t('auth.loginTerminal.cmdGaze') },
  { name: '/github', desc: t('auth.loginTerminal.cmdGithub') },
  { name: '/author', desc: t('auth.loginTerminal.cmdAuthor') },
  { name: '/clear', desc: t('auth.loginTerminal.cmdClear') },
  { name: '/help', desc: t('auth.loginTerminal.cmdHelp') },
])

const menuItems = computed<CmdItem[]>(() => {
  if (phase.value !== 'command' || !menuEnabled.value) return []
  const value = cmdValue.value
  if (!value || value.charAt(0) !== '/' || /\s/.test(value)) return []
  const lower = value.toLowerCase()
  return commands.value.filter((item) => item.name.startsWith(lower))
})
const menuVisible = computed(() => menuItems.value.length > 0)

const archFrameSrc = computed(() =>
  archOpen.value ? `${ARCH_PATH}?embed=1&theme=${effectiveTheme.value}` : 'about:blank',
)

watch(menuItems, (items) => {
  if (menuIndex.value >= items.length) menuIndex.value = 0
})
watch(menuVisible, () => {
  if (phase.value === 'command') refreshCommandStatus()
})
watch([menuIndex, menuVisible], () => {
  if (!menuVisible.value) return
  void nextTick(() => {
    const menu = slashMenuEl.value
    if (!menu) return
    const item = menu.children[menuIndex.value] as HTMLElement | undefined
    item?.scrollIntoView({ block: 'nearest' })
  })
})
watch(effectiveTheme, () => {
  syncSceneTheme()
})

let lineSeq = 0
const cmdHistory: string[] = []
let historyCursor = -1
let draftBeforeHistory = ''
let spinnerIndex = 0
let spinnerTimer: number | null = null
let petHopTimer: number | null = null
let glyphPopTimer: number | null = null
let rafId: number | null = null
let unmounted = false

function rand(min: number, max: number) {
  return min + Math.random() * (max - min)
}
function clamp01(v: number) {
  return v < 0 ? 0 : v > 1 ? 1 : v
}
function easeOutCubic(t: number) {
  const p = 1 - t
  return 1 - p * p * p
}
function easeInOutSine(t: number) {
  return 0.5 - 0.5 * Math.cos(Math.PI * t)
}
function introSeconds(now: number) {
  if (!introActive.value) return INTRO_MS / 1000
  return Math.max(0, (now - introStart) / 1000)
}
function wait(ms: number) {
  return new Promise<void>((resolve) => window.setTimeout(resolve, ms))
}

function saveLastEmail(email: string) {
  try {
    localStorage.setItem(EMAIL_STORAGE_KEY, email)
  } catch {
    /* ignore */
  }
}
function loadLastEmail() {
  try {
    return localStorage.getItem(EMAIL_STORAGE_KEY) || ''
  } catch {
    return ''
  }
}

/* ---------- history lines ---------- */

function scrollToBottom() {
  void nextTick(() => {
    const el = scrollEl.value
    if (el) el.scrollTop = el.scrollHeight
  })
}

function pushLine(kind: LineKind, text: string, delay?: number) {
  lineSeq += 1
  lines.value.push({ id: lineSeq, kind, text, delay })
  scrollToBottom()
}

function pushLinesFromKey(key: string) {
  const parts = t(key).split('\n')
  parts.forEach((line, index) => pushLine('out', line, index * 26))
}

function clearTerminal() {
  lines.value = []
}

/* ---------- status line ---------- */

function restartStatusAnim() {
  const left = statusLeftEl.value
  const right = statusRightEl.value
  ;[left, right].forEach((el) => {
    if (!el) return
    el.classList.remove('is-fresh')
    void el.offsetWidth
    el.classList.add('is-fresh')
  })
}

function setStatus(leftText: string, rightText: string, muted: boolean) {
  const left = statusLeftEl.value
  const right = statusRightEl.value
  if (!left || !right) return
  left.textContent = ''
  const arrows = document.createElement('span')
  arrows.className = 'wr-status-arrows'
  arrows.setAttribute('aria-hidden', 'true')
  arrows.textContent = '▸▸'
  left.appendChild(arrows)
  left.appendChild(document.createTextNode(' ' + leftText))
  right.textContent = rightText
  right.classList.toggle('wr-status-right--muted', muted)
  restartStatusAnim()
}

function refreshCommandStatus() {
  if (phase.value !== 'command') return
  if (menuVisible.value) {
    setStatus(t('auth.loginTerminal.statusCommandLeft'), t('auth.loginTerminal.statusMenuRight'), true)
  } else {
    setStatus(t('auth.loginTerminal.statusCommandLeft'), t('auth.loginTerminal.statusCommandRight'), false)
  }
}

/* ---------- spinner ---------- */

function stopSpinner() {
  if (spinnerTimer !== null) {
    window.clearInterval(spinnerTimer)
    spinnerTimer = null
  }
}

function startSpinner() {
  stopSpinner()
  spinnerIndex = 0
  promptGlyph.value = SPINNER[0] || ''
  spinnerTimer = window.setInterval(() => {
    spinnerIndex = (spinnerIndex + 1) % SPINNER.length
    promptGlyph.value = SPINNER[spinnerIndex] || ''
  }, 90)
}

/* ---------- block caret ---------- */

function activeInputEl(): HTMLInputElement | null {
  if (phase.value === 'command') return cmdInputEl.value
  if (phase.value === 'email') return emailInputEl.value
  if (phase.value === 'password') return pwdInputEl.value
  return null
}

function updateBlockCaret() {
  const input = activeInputEl()
  const show = !!input && document.activeElement === input && input.value === ''
  blockCaretVisible.value = show
  if (!show) return
  void nextTick(() => {
    const el = activeInputEl()
    const line = promptLineEl.value
    if (!el || !line || document.activeElement !== el || el.value !== '') {
      blockCaretVisible.value = false
      return
    }
    const pr = line.getBoundingClientRect()
    const ir = el.getBoundingClientRect()
    blockCaretLeft.value = Math.max(0, ir.left - pr.left)
  })
}

function onInputBlur() {
  window.setTimeout(updateBlockCaret, 0)
}

function focusActiveInput() {
  const input = activeInputEl()
  input?.focus()
  updateBlockCaret()
}

function moveCaretToEnd() {
  void nextTick(() => {
    const el = activeInputEl()
    if (!el) return
    const len = el.value.length
    el.setSelectionRange(len, len)
  })
}

/* ---------- menu ---------- */

function pickMenuItem(item: CmdItem) {
  cmdValue.value = ''
  menuIndex.value = 0
  executeCommand(item.name)
}

function onCmdValueInput(event: Event) {
  cmdValue.value = (event.target as HTMLInputElement).value
  menuEnabled.value = true
  menuIndex.value = 0
  updateBlockCaret()
}

function onEmailValueInput(event: Event) {
  emailValue.value = (event.target as HTMLInputElement).value
  updateBlockCaret()
}

function onPwdValueInput(event: Event) {
  pwdValue.value = (event.target as HTMLInputElement).value
  updateBlockCaret()
}

/* ---------- phases ---------- */

function popGlyph() {
  glyphPop.value = false
  if (glyphPopTimer !== null) window.clearTimeout(glyphPopTimer)
  window.requestAnimationFrame(() => {
    glyphPop.value = true
    glyphPopTimer = window.setTimeout(() => {
      glyphPop.value = false
    }, 280)
  })
}

function setPhase(next: Phase) {
  phase.value = next
  if (next === 'command') {
    promptGlyph.value = '›'
    menuEnabled.value = true
    refreshCommandStatus()
    void nextTick(() => {
      cmdInputEl.value?.focus()
      updateBlockCaret()
    })
  } else if (next === 'email') {
    promptGlyph.value = '›'
    setStatus(t('auth.loginTerminal.statusEmailLeft'), t('auth.loginTerminal.statusEmailRight'), true)
    void nextTick(() => {
      const el = emailInputEl.value
      el?.focus()
      if (el && el.value) el.select()
      updateBlockCaret()
    })
  } else if (next === 'password') {
    promptGlyph.value = '›'
    setStatus(t('auth.loginTerminal.statusPasswordLeft'), t('auth.loginTerminal.statusPasswordRight'), true)
    void nextTick(() => {
      pwdInputEl.value?.focus()
      updateBlockCaret()
    })
  } else if (next === 'submitting') {
    setStatus(t('auth.loginTerminal.statusSubmittingLeft'), '', true)
  } else {
    stopSpinner()
    promptGlyph.value = '✓'
    popGlyph()
    setStatus(t('auth.loginTerminal.statusSuccessLeft'), '', true)
  }
}

/* ---------- commands ---------- */

function rememberCommand(raw: string) {
  if (raw && cmdHistory[cmdHistory.length - 1] !== raw) cmdHistory.push(raw)
  historyCursor = -1
  draftBeforeHistory = ''
}

function levenshtein(a: string, b: string) {
  const m = a.length
  const n = b.length
  let prev: number[] = []
  let curr: number[] = []
  for (let j = 0; j <= n; j += 1) prev[j] = j
  for (let i = 1; i <= m; i += 1) {
    curr[0] = i
    for (let j = 1; j <= n; j += 1) {
      const cost = a.charAt(i - 1) === b.charAt(j - 1) ? 0 : 1
      curr[j] = Math.min((prev[j] ?? 0) + 1, (curr[j - 1] ?? 0) + 1, (prev[j - 1] ?? 0) + cost)
    }
    const tmp = prev
    prev = curr
    curr = tmp
  }
  return prev[n] ?? 0
}

function closestCommand(raw: string) {
  const target = raw.toLowerCase()
  let best: string | null = null
  let bestScore = 99
  COMMAND_NAMES.forEach((name) => {
    const d = levenshtein(target, name)
    if (d < bestScore) {
      bestScore = d
      best = name
    }
  })
  return bestScore <= 2 ? best : null
}

function handleThemeCommand(arg: string) {
  const mode = arg.trim().toLowerCase()
  if (!mode) {
    pushLine('out', t('auth.loginTerminal.themeCurrent', { mode: currentTheme.value }))
    return
  }
  if (mode !== 'light' && mode !== 'dark' && mode !== 'system') {
    pushLine('error', t('auth.loginTerminal.themeUnknown', { mode }))
    return
  }
  setTheme(mode as ThemeMode)
  pushLine('out', t('auth.loginTerminal.themeSet', { mode }))
}

function startLogin() {
  pendingEmail.value = ''
  emailValue.value = loadLastEmail()
  pwdValue.value = ''
  setPhase('email')
}

function openArch() {
  archOpen.value = true
  cmdInputEl.value?.blur()
  void nextTick(() => {
    layoutArchFrame()
    archCloseEl.value?.focus()
  })
}

function closeArch() {
  if (!archOpen.value) return
  archOpen.value = false
  focusActiveInput()
}

function layoutArchFrame() {
  const stage = archStageEl.value
  const frame = archFrameEl.value
  if (!archOpen.value || !stage || !frame) return
  const sw = stage.clientWidth - 16
  const sh = stage.clientHeight - 8
  if (sw <= 0 || sh <= 0) return
  const w = Math.min(sw, sh * ARCH_ASPECT)
  const h = w / ARCH_ASPECT
  frame.style.width = `${Math.round(w)}px`
  frame.style.height = `${Math.round(h)}px`
}

function onArchFrameLoad() {
  const frame = archFrameEl.value
  if (!frame || !archOpen.value) return
  try {
    frame.contentWindow?.addEventListener('keydown', (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault()
        closeArch()
      }
    })
  } catch {
    /* file:// opaque origin: use Close button */
  }
}

function toggleStars() {
  sceneEnabled.value = !sceneEnabled.value
  if (!sceneEnabled.value) {
    ctx?.clearRect(0, 0, W, H)
    pushLine('out', t('auth.loginTerminal.starsOff'))
  } else {
    if (reduceMotion) {
      stepScene(0)
      drawScene(performance.now())
    }
    pushLine('out', t('auth.loginTerminal.starsOn'))
  }
}

function executeCommand(raw: string) {
  const value = raw.trim()
  if (!value) return
  cmdValue.value = ''
  menuEnabled.value = true
  menuIndex.value = 0
  const space = value.indexOf(' ')
  const head = (space === -1 ? value : value.slice(0, space)).toLowerCase()
  const arg = space === -1 ? '' : value.slice(space + 1).trim()

  if (head === '/clear') {
    rememberCommand(value)
    clearTerminal()
    petHop()
    focusActiveInput()
    return
  }

  rememberCommand(value)
  if (lines.value.length) pushLine('spacer', '')
  pushLine('cmd', value)
  petHop()

  if (head === '/login') {
    startLogin()
  } else if (head === '/arch') {
    openArch()
  } else if (head === '/help') {
    const flag = arg.toLowerCase()
    if (flag === '-r') {
      helpPinned.value = true
      pushLine('out', t('auth.loginTerminal.helpPinned'))
    } else if (flag === '-close') {
      if (helpPinned.value) {
        helpPinned.value = false
        pushLine('out', t('auth.loginTerminal.helpClosed'))
      } else {
        pushLine('muted', t('auth.loginTerminal.helpNotOpen'))
      }
    } else {
      pushLinesFromKey('auth.loginTerminal.helpBody')
    }
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/about') {
    pushLinesFromKey('auth.loginTerminal.aboutBody')
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/stack') {
    pushLinesFromKey('auth.loginTerminal.stackBody')
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/services') {
    pushLinesFromKey('auth.loginTerminal.servicesBody')
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/history') {
    if (!cmdHistory.length) {
      pushLine('muted', t('auth.loginTerminal.historyEmpty'))
    } else {
      cmdHistory.forEach((item, index) => {
        const n = String(index + 1).padStart(2, ' ')
        pushLine('out', `${n}  ${item}`, index * 26)
      })
    }
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/whoami') {
    const savedEmail = loadLastEmail()
    const rows = [
      t('auth.loginTerminal.whoamiStatus'),
      t('auth.loginTerminal.whoamiLast', { email: savedEmail || t('auth.loginTerminal.whoamiNone') }),
      t('auth.loginTerminal.whoamiHint'),
    ]
    rows.forEach((row, index) => pushLine('out', row, index * 26))
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/theme') {
    handleThemeCommand(arg)
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/stars') {
    toggleStars()
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/gaze') {
    petHop()
    window.setTimeout(petHop, 160)
    pushLine('out', t('auth.loginTerminal.gazeOut'))
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/github') {
    try {
      window.open(GITHUB_URL, '_blank', 'noopener')
    } catch {
      /* ignore */
    }
    pushLine('out', t('auth.loginTerminal.repoOut', { url: GITHUB_URL }))
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else if (head === '/author') {
    try {
      window.open(GITHUB_PROFILE_URL, '_blank', 'noopener')
    } catch {
      /* ignore */
    }
    pushLine('out', t('auth.loginTerminal.authorOut', { url: GITHUB_PROFILE_URL }))
    cmdInputEl.value?.focus()
    updateBlockCaret()
  } else {
    const suggestion = closestCommand(head)
    pushLine(
      'error',
      suggestion
        ? t('auth.loginTerminal.unknownSuggest', { value, suggestion })
        : t('auth.loginTerminal.unknownFallback', { value }),
    )
    cmdInputEl.value?.focus()
    updateBlockCaret()
  }
}

function submitEmail() {
  if (phase.value !== 'email') return
  const email = emailValue.value.trim()
  if (!email) {
    pushLine('error', t('auth.loginTerminal.emailRequired'))
    emailInputEl.value?.focus()
    return
  }
  if (!EMAIL_RE.test(email)) {
    pushLine('error', t('auth.loginTerminal.emailInvalid'))
    emailInputEl.value?.focus()
    return
  }
  pendingEmail.value = email
  pwdValue.value = ''
  setPhase('password')
}

function backToEmail() {
  emailValue.value = pendingEmail.value
  pwdValue.value = ''
  setPhase('email')
}

function cancelToCommand() {
  emailValue.value = ''
  pwdValue.value = ''
  setPhase('command')
}

const persistLoginResponse = async (response: any) => {
  const tenant = response.tenant
  if (response.user && response.token) {
    const homeTenantIdRaw = response.user.tenant_id ?? tenant?.id ?? ''
    authStore.setUser(userInfoFromApi(response.user, homeTenantIdRaw))
    authStore.setToken(response.token)
    if (response.refresh_token) {
      authStore.setRefreshToken(response.refresh_token)
    }
    if (tenant) {
      authStore.setTenant({
        id: String(tenant.id) || '',
        name: tenant.name || '',
        owner_id: response.user.id || '',
        created_at: tenant.created_at || new Date().toISOString(),
        updated_at: tenant.updated_at || new Date().toISOString(),
      })
    } else {
      authStore.setTenant(null)
    }
  }
  await nextTick()
  const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : ''
  const safeRedirect =
    redirect.startsWith('/') && !redirect.startsWith('//') && !redirect.startsWith('/login')
  await router.replace(safeRedirect ? redirect : '/')
}

async function submitPassword() {
  if (phase.value !== 'password') return
  const email = pendingEmail.value
  const password = pwdValue.value
  if (!password) {
    pushLine('error', t('auth.loginTerminal.passwordRequired'))
    pwdInputEl.value?.focus()
    return
  }
  pwdValue.value = ''
  setPhase('submitting')
  startSpinner()
  try {
    const response = await login({ email, password })
    if (!response.success) {
      pushLine('error', `✗ ${response.message || t('auth.loginError')}`)
      backToEmail()
      return
    }
    saveLastEmail(email)
    stopSpinner()
    setPhase('success')
    petHop()
    window.setTimeout(petHop, 160)
    await wait(700)
    leaving.value = true
    await wait(240)
    if (unmounted) return
    await persistLoginResponse(response)
  } catch (error: any) {
    pushLine('error', `✗ ${error?.message || t('auth.loginErrorRetry')}`)
    backToEmail()
  }
}

function historyPrevious() {
  if (!cmdHistory.length) return
  if (historyCursor === -1) {
    draftBeforeHistory = cmdValue.value
    historyCursor = cmdHistory.length - 1
  } else if (historyCursor > 0) {
    historyCursor -= 1
  } else {
    return
  }
  cmdValue.value = cmdHistory[historyCursor] || ''
  menuEnabled.value = false
  menuIndex.value = 0
  moveCaretToEnd()
  updateBlockCaret()
}

function historyNext() {
  if (historyCursor === -1) return
  historyCursor += 1
  if (historyCursor >= cmdHistory.length) {
    historyCursor = -1
    cmdValue.value = draftBeforeHistory
  } else {
    cmdValue.value = cmdHistory[historyCursor] || ''
  }
  menuEnabled.value = false
  menuIndex.value = 0
  moveCaretToEnd()
  updateBlockCaret()
}

/* ---------- pet ---------- */

function petSvg(): SVGSVGElement | null {
  const el = petRef.value?.$el as unknown as SVGSVGElement | null | undefined
  return el ?? null
}

const petRects: PetRect[] = []
let introFx: Spark[] = []
const introPet = { homeX: 0, homeY: 0, height: 48, assembled: false, lastStep: -1 }
let introStart = 0
let introMarks: Record<string, boolean> = {}

const pet = {
  offsetX: 0,
  offsetY: 0,
  targetX: 0,
  targetY: 0,
  blinkUntil: 0,
  nextBlink: performance.now() + 1800,
  sleeping: false,
  lastActivity: performance.now(),
}

function petHop() {
  if (reduceMotion) return
  petHopping.value = false
  window.requestAnimationFrame(() => {
    petHopping.value = true
    if (petHopTimer !== null) window.clearTimeout(petHopTimer)
    petHopTimer = window.setTimeout(() => {
      petHopping.value = false
    }, 320)
  })
}

function markActivity() {
  pet.lastActivity = performance.now()
  if (pet.sleeping) pet.sleeping = false
}

function updatePetPointer(event: PointerEvent) {
  const svg = petSvg()
  if (!svg) return
  const r = svg.getBoundingClientRect()
  if (!r.width) return
  const cx = r.left + r.width / 2
  const cy = r.top + r.height / 2
  const nx = Math.max(-1, Math.min(1, (event.clientX - cx) / 220))
  const ny = Math.max(-1, Math.min(1, (event.clientY - cy) / 170))
  pet.targetX = nx * 0.26
  pet.targetY = ny * 0.2
}

function spawnSpark(x: number, y: number, vx: number, vy: number, life: number, size: number, green: boolean) {
  introFx.push({ x, y, vx, vy, age: 0, life, size, green, alpha: 0.8 })
}

function preparePetScatter() {
  petRects.length = 0
  const svg = petSvg()
  if (!svg) return
  const rects = Array.from(svg.querySelectorAll('rect'))
  const count = rects.length || 1
  rects.forEach((el, i) => {
    const bx = parseFloat(el.getAttribute('x') || '0') || 0
    const by = parseFloat(el.getAttribute('y') || '0') || 0
    const dx = (((i * 37 + 11) % 23) / 23 - 0.5) * 10
    const dy = (((i * 53 + 7) % 19) / 19 - 0.5) * 7
    petRects.push({
      el,
      bx,
      by,
      sx: bx + dx,
      sy: by + dy,
      delay: (((i * 7) % count) / count) * 0.1,
      eye: el.parentElement?.classList.contains('gaze-pet__eyes') === true,
    })
  })
}

function restorePetRects() {
  for (const item of petRects) {
    item.el.removeAttribute('opacity')
    item.el.setAttribute('x', String(item.bx))
    item.el.setAttribute('y', String(item.by))
    if (item.eye) item.el.setAttribute('height', '0.5')
  }
}

function squashAt(t: number, tLand: number) {
  const d = t - tLand
  if (d < -10 || d > 280) return null
  if (d < 100) {
    const p = clamp01((d + 10) / 110)
    const s = Math.sin(Math.PI * p)
    return { sx: 1 + 0.15 * s, sy: 1 - 0.19 * s }
  }
  const p2 = clamp01((d - 100) / 180)
  const q = Math.sin(Math.PI * p2) * (1 - p2)
  return { sx: 1 - 0.05 * q, sy: 1 + 0.06 * q }
}

function petWaypoints() {
  const cx = W * 0.5
  const cy = H * 0.44
  return {
    c: { x: cx, y: cy },
    pA: { x: cx + Math.min(W * 0.1, 130), y: cy - 16 },
    pB: { x: cx + Math.min(W * 0.3, 400), y: cy - 4 },
    pC: { x: cx - Math.min(W * 0.2, 280), y: cy + 32 },
    pD: { x: cx - Math.min(W * 0.27, 370), y: cy + 54 },
    pE: { x: cx - Math.min(W * 0.36, 500), y: cy + 10 },
    home: { x: introPet.homeX, y: introPet.homeY },
  }
}

function hopPose(
  from: { x: number; y: number },
  to: { x: number; y: number },
  t: number,
  t0: number,
  dur: number,
  lift: number,
  tilt: number,
) {
  const p = clamp01((t - t0) / dur)
  const e = easeInOutSine(p)
  return {
    px: from.x + (to.x - from.x) * e,
    py: from.y + (to.y - from.y) * e - Math.sin(Math.PI * p) * lift,
    rot: tilt * Math.sin(Math.PI * p),
    takeoff: easeOutCubic(clamp01((t - t0) / 80)),
  }
}

function runPose(
  from: { x: number; y: number },
  to: { x: number; y: number },
  t: number,
  t0: number,
  dur: number,
  steps: number,
  lean: number,
) {
  const p = clamp01((t - t0) / dur)
  const e = easeInOutSine(p)
  const px = from.x + (to.x - from.x) * e
  let py = from.y + (to.y - from.y) * e
  const stepPhase = p * steps
  const bob = Math.abs(Math.sin(stepPhase * Math.PI))
  py -= bob * 3.4
  const rampIn = easeInOutSine(clamp01(p / 0.14))
  const rampOut = easeInOutSine(clamp01((1 - p) / 0.14))
  return {
    px,
    py,
    rot: Math.min(rampIn, rampOut) * lean,
    sx: 1 - 0.015 * bob,
    sy: 1 + 0.035 * bob,
    step: Math.floor(stepPhase),
  }
}

function petPoseAt(t: number): Pose {
  const w = petWaypoints()
  let px = w.c.x
  let py = w.c.y
  let sx = 1
  let sy = 1
  let rot = 0
  let step: number | undefined
  let h: { px: number; py: number; rot: number; takeoff: number }
  let r: { px: number; py: number; rot: number; sx: number; sy: number; step: number }
  let sq: { sx: number; sy: number } | null

  if (t < 2360) {
    const pop =
      t < 2230
        ? 0.72 + 0.35 * easeOutCubic(clamp01((t - 2000) / 230))
        : 1.07 - 0.07 * easeInOutSine(clamp01((t - 2230) / 130))
    sx = pop
    sy = pop
  } else if (t < 2560) {
    const breathe = Math.sin(((t - 2360) / 100) * Math.PI) * 0.02
    sy = 1 + breathe
    sx = 1 - breathe * 0.5
  } else if (t < 2650) {
    const c1 = easeInOutSine(clamp01((t - 2560) / 90))
    sy = 1 - 0.13 * c1
    sx = 1 + 0.08 * c1
  } else if (t < 2960) {
    h = hopPose(w.c, w.pA, t, 2650, 310, 38, 8)
    px = h.px
    py = h.py
    rot = h.rot
    sy = 1 + 0.12 * h.takeoff
    sx = 1 - 0.06 * h.takeoff
  } else if (t < 3220) {
    px = w.pA.x
    py = w.pA.y
    sq = squashAt(t, 2960)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 3980) {
    r = runPose(w.pA, w.pB, t, 3220, 760, 6, 3.5)
    px = r.px
    py = r.py
    rot = r.rot
    sx = r.sx
    sy = r.sy
    step = r.step
  } else if (t < 4160) {
    px = w.pB.x
    py = w.pB.y
    const k1 = 1 - easeInOutSine(clamp01((t - 3980) / 180))
    rot = -6 * k1
    sq = squashAt(t, 3980)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 4260) {
    px = w.pB.x
    py = w.pB.y
    const c2 = easeInOutSine(clamp01((t - 4160) / 100))
    sy = 1 - 0.14 * c2
    sx = 1 + 0.09 * c2
  } else if (t < 4880) {
    const pj = clamp01((t - 4260) / 620)
    const ej = easeInOutSine(pj)
    px = w.pB.x + (w.pC.x - w.pB.x) * ej
    py = w.pB.y + (w.pC.y - w.pB.y) * ej - Math.sin(Math.PI * pj) * 135
    rot = 360 * pj
    if (t < 4330) {
      const tk = easeOutCubic(clamp01((t - 4260) / 70))
      sy = 1 + 0.13 * tk
      sx = 1 - 0.065 * tk
    }
  } else if (t < 5160) {
    px = w.pC.x
    py = w.pC.y
    sq = squashAt(t, 4880)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 5260) {
    px = w.pC.x
    py = w.pC.y
    const c3 = easeInOutSine(clamp01((t - 5160) / 100))
    sy = 1 - 0.13 * c3
    sx = 1 + 0.08 * c3
  } else if (t < 5520) {
    h = hopPose(w.pC, w.pD, t, 5260, 260, 24, -5)
    px = h.px
    py = h.py
    rot = h.rot
    sy = 1 + 0.09 * h.takeoff
    sx = 1 - 0.045 * h.takeoff
  } else if (t < 5800) {
    px = w.pD.x
    py = w.pD.y
    sq = squashAt(t, 5520)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 5900) {
    px = w.pD.x
    py = w.pD.y
    const c4 = easeInOutSine(clamp01((t - 5800) / 100))
    sy = 1 - 0.12 * c4
    sx = 1 + 0.075 * c4
  } else if (t < 6380) {
    r = runPose(w.pD, w.pE, t, 5900, 480, 4, -3.5)
    px = r.px
    py = r.py
    rot = r.rot
    sx = r.sx
    sy = r.sy
    step = r.step
  } else if (t < 6540) {
    px = w.pE.x
    py = w.pE.y
    const k2 = 1 - easeInOutSine(clamp01((t - 6380) / 160))
    rot = 5 * k2
    sq = squashAt(t, 6380)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 6650) {
    px = w.pE.x
    py = w.pE.y
    const c5 = easeInOutSine(clamp01((t - 6540) / 110))
    sy = 1 - 0.15 * c5
    sx = 1 + 0.09 * c5
    rot = -3 * c5
  } else if (t < 7210) {
    const dist = Math.hypot(w.home.x - w.pE.x, w.home.y - w.pE.y)
    const lift = Math.min(150, Math.max(80, dist * 0.16))
    h = hopPose(w.pE, w.home, t, 6650, 560, lift, -7)
    px = h.px
    py = h.py
    rot = h.rot
    sy = 1 + 0.13 * h.takeoff
    sx = 1 - 0.065 * h.takeoff
  } else if (t < 7550) {
    px = w.home.x
    py = w.home.y
    sq = squashAt(t, 7210)
    if (sq) {
      sx = sq.sx
      sy = sq.sy
    }
  } else if (t < 7650) {
    px = w.home.x
    py = w.home.y - Math.sin(Math.PI * clamp01((t - 7550) / 100)) * 8
  } else {
    px = w.home.x
    py = w.home.y
  }
  const pose: Pose = { tx: px - introPet.homeX, ty: py - introPet.homeY, sx, sy, rot }
  if (step !== undefined) {
    pose.px = px
    pose.py = py
    pose.step = step
  }
  return pose
}

function petTransform(pose: Pose) {
  return `translate(${pose.tx.toFixed(1)}px,${pose.ty.toFixed(1)}px) rotate(${pose.rot.toFixed(2)}deg) scale(${pose.sx.toFixed(3)},${pose.sy.toFixed(3)})`
}

function tickPet(now: number, dt: number) {
  const svg = petSvg()
  if (!svg) return
  if (introActive.value) {
    const introT = now - introStart
    const centerX = W * 0.5
    const centerY = H * 0.44
    if (introT < 2000) {
      for (const item of petRects) item.el.setAttribute('opacity', '0')
      svg.style.transform = `translate(${(centerX - introPet.homeX).toFixed(1)}px,${(centerY - introPet.homeY).toFixed(1)}px) scale(0.72)`
      return
    }
    if (introT < 2360) {
      const base = (introT - 2000) / 1000
      for (const item of petRects) {
        const p = clamp01((base - item.delay) / 0.25)
        const e = easeOutCubic(p)
        item.el.setAttribute('opacity', String(p))
        item.el.setAttribute('x', (item.sx + (item.bx - item.sx) * e).toFixed(3))
        item.el.setAttribute('y', (item.sy + (item.by - item.sy) * e).toFixed(3))
        if (item.eye) item.el.setAttribute('height', '0.5')
      }
      svg.style.transform = petTransform(petPoseAt(introT))
      return
    }
    if (!introPet.assembled) {
      introPet.assembled = true
      restorePetRects()
    }
    const poseNow = petPoseAt(introT)
    svg.style.transform = petTransform(poseNow)
    if (poseNow.step !== undefined && poseNow.step !== introPet.lastStep) {
      if (poseNow.step > 0 && poseNow.px !== undefined && poseNow.py !== undefined) {
        spawnSpark(
          poseNow.px - 4,
          poseNow.py + introPet.height * 0.42,
          -14 + Math.random() * 28,
          -10,
          0.28,
          2,
          poseNow.step % 2 === 0,
        )
      }
      introPet.lastStep = poseNow.step
    }
    if (introT < 7210) {
      if (introT < 2650) {
        pet.targetX = 0.24
        pet.targetY = 0
      } else if (introT < 2960) {
        pet.targetX = 0.26
        pet.targetY = 0.02
      } else if (introT < 3220) {
        pet.targetX = 0.22
        pet.targetY = 0
      } else if (introT < 3980) {
        pet.targetX = 0.26
        pet.targetY = 0.04
      } else if (introT < 4160) {
        pet.targetX = 0.1
        pet.targetY = 0
      } else if (introT < 4260) {
        pet.targetX = -0.24
        pet.targetY = 0.02
      } else if (introT < 4880) {
        pet.targetX = -0.24
        pet.targetY = 0.02
      } else if (introT < 5160) {
        pet.targetX = -0.1
        pet.targetY = 0.02
      } else if (introT < 5520) {
        pet.targetX = -0.24
        pet.targetY = 0.04
      } else if (introT < 5900) {
        pet.targetX = -0.22
        pet.targetY = 0
      } else if (introT < 6380) {
        pet.targetX = -0.26
        pet.targetY = 0.04
      } else if (introT < 6540) {
        pet.targetX = 0
        pet.targetY = 0
      } else if (introT < 6650) {
        pet.targetX = -0.24
        pet.targetY = -0.18
      } else {
        pet.targetX = -0.24
        pet.targetY = -0.18
      }
    } else {
      pet.targetX = 0
      pet.targetY = 0.12
    }
  }
  if (pet.sleeping) {
    // still sleeping until activity
  } else if (now - pet.lastActivity > 20000) {
    pet.sleeping = true
  }
  if (!pet.sleeping && now >= pet.nextBlink) {
    pet.blinkUntil = now + 110
    pet.nextBlink = now + rand(2600, 6200)
  }
  const blinkActive = now < pet.blinkUntil
  const closed = pet.sleeping || blinkActive
  const k = Math.min(1, dt * 9)
  pet.offsetX += (pet.targetX - pet.offsetX) * k
  pet.offsetY += (pet.targetY - pet.offsetY) * k
  const h = closed ? 0.08 : 0.5
  const y = (closed ? 0.71 : 0.5) + (closed ? 0 : pet.offsetY)
  const eyeEls = svg.querySelectorAll('.gaze-pet__eyes rect')
  const eyeL = eyeEls[0] as SVGRectElement | undefined
  const eyeR = eyeEls[1] as SVGRectElement | undefined
  if (eyeL) {
    eyeL.setAttribute('x', (2.5 + pet.offsetX).toFixed(3))
    eyeL.setAttribute('y', y.toFixed(3))
    eyeL.setAttribute('height', String(h))
  }
  if (eyeR) {
    eyeR.setAttribute('x', (6 + pet.offsetX).toFixed(3))
    eyeR.setAttribute('y', y.toFixed(3))
    eyeR.setAttribute('height', String(h))
  }
}

/* ---------- background: organic knowledge network ---------- */

const scene = {
  palette: { ink: [35, 37, 29] as [number, number, number], green: [7, 192, 95] as [number, number, number] },
  target: { ink: [35, 37, 29] as [number, number, number], green: [7, 192, 95] as [number, number, number] },
}

let ctx: CanvasRenderingContext2D | null = null
let W = 0
let H = 0
let nodes: SceneNode[] = []
let edgeSpecs: EdgeSpec[] = []
let pairs: EdgePair[] = []
let pulses: Pulse[] = []
let ripples: Ripple[] = []
let pulseTimer = 2
let sceneTime = 0
let spacing = 140
let lineLimit = 280
const pointer = { x: -9999, y: -9999, active: false }

function poissonDisk(minX: number, minY: number, maxX: number, maxY: number, r: number) {
  const cell = r / Math.SQRT2
  const w = maxX - minX
  const h = maxY - minY
  const cols = Math.max(1, Math.ceil(w / cell))
  const rows = Math.max(1, Math.ceil(h / cell))
  const grid: Record<string, number> = {}
  const points: { x: number; y: number }[] = []
  const active: number[] = []
  function insert(x: number, y: number) {
    const idx = points.length
    points.push({ x, y })
    active.push(idx)
    grid[`${Math.floor((x - minX) / cell)},${Math.floor((y - minY) / cell)}`] = idx
  }
  insert(rand(minX, maxX), rand(minY, maxY))
  while (active.length) {
    const slot = Math.floor(Math.random() * active.length)
    const p = points[active[slot]!]!
    let found = false
    for (let tries = 0; tries < 18; tries += 1) {
      const angle = Math.random() * Math.PI * 2
      const dist = r * (1 + Math.random())
      const nx = p.x + Math.cos(angle) * dist
      const ny = p.y + Math.sin(angle) * dist
      if (nx < minX || ny < minY || nx > maxX || ny > maxY) continue
      const gx = Math.floor((nx - minX) / cell)
      const gy = Math.floor((ny - minY) / cell)
      let ok = true
      for (let yy = Math.max(gy - 2, 0); yy <= Math.min(gy + 2, rows - 1) && ok; yy += 1) {
        for (let xx = Math.max(gx - 2, 0); xx <= Math.min(gx + 2, cols - 1); xx += 1) {
          const other = grid[`${xx},${yy}`]
          if (other === undefined) continue
          const q = points[other]!
          const dx = q.x - nx
          const dy = q.y - ny
          if (dx * dx + dy * dy < r * r) {
            ok = false
            break
          }
        }
      }
      if (ok) {
        insert(nx, ny)
        found = true
        break
      }
    }
    if (!found) active.splice(slot, 1)
  }
  return points
}

function buildNodes() {
  nodes = []
  edgeSpecs = []
  const pad = 26
  spacing = Math.max(92, Math.min(130, Math.min(W, H) * 0.13))
  const maxLink = spacing * 1.5
  lineLimit = spacing * 2.0
  const pts = poissonDisk(pad, pad, W - pad, H - pad, spacing)
  pts.forEach((p) => {
    nodes.push({
      hx: p.x,
      hy: p.y,
      x: p.x,
      y: p.y,
      ax: rand(6, 18),
      ay: rand(6, 16),
      fx: rand(0.05, 0.13),
      fy: rand(0.05, 0.13),
      px: rand(0, Math.PI * 2),
      py: rand(0, Math.PI * 2),
      r: rand(0.9, 1.8),
      hub: false,
      tw: rand(0, Math.PI * 2),
      delay: 0,
    })
  })
  const order = nodes.map((_, i) => i).sort((a, b) => (nodes[a]?.hx ?? 0) - (nodes[b]?.hx ?? 0))
  order.forEach((idx, k) => {
    if (k % 11 === 4) nodes[idx]!.hub = true
  })
  const degree = nodes.map(() => 0)
  const seen: Record<string, boolean> = {}
  nodes.forEach((n, i) => {
    const cands: { j: number; d: number }[] = []
    nodes.forEach((m, j) => {
      if (i === j) return
      const dx = n.hx - m.hx
      const dy = n.hy - m.hy
      const d = Math.sqrt(dx * dx + dy * dy)
      if (d <= maxLink) cands.push({ j, d })
    })
    cands.sort((a, b) => a.d - b.d)
    let added = 0
    for (let c = 0; c < cands.length && added < 2; c += 1) {
      const j = cands[c]!.j
      const key = i < j ? `${i}-${j}` : `${j}-${i}`
      if (seen[key]) continue
      if ((degree[i] ?? 0) >= 2 || (degree[j] ?? 0) >= 2) continue
      seen[key] = true
      edgeSpecs.push({ a: i, b: j })
      degree[i] = (degree[i] ?? 0) + 1
      degree[j] = (degree[j] ?? 0) + 1
      added += 1
    }
  })
  const maxDist = Math.hypot(W * 0.5, H * 0.44) || 1
  nodes.forEach((n) => {
    const d = Math.hypot(n.hx - W * 0.5, n.hy - H * 0.44)
    n.delay = 0.8 + Math.min(1, d / maxDist) * 0.8
  })
  updateNodePositions(0)
}

function updateNodePositions(time: number) {
  for (const n of nodes) {
    n.x = n.hx + Math.sin(time * n.fx + n.px) * n.ax
    n.y = n.hy + Math.cos(time * n.fy + n.py) * n.ay
  }
}

function resizeScene() {
  const canvas = canvasEl.value
  if (!canvas || !ctx) return
  W = window.innerWidth
  H = window.innerHeight
  const dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.round(W * dpr)
  canvas.height = Math.round(H * dpr)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  buildNodes()
  if (reduceMotion) {
    stepScene(0)
    drawScene(performance.now())
  }
}

function setSceneTheme(isDark: boolean) {
  scene.target.ink = isDark ? [243, 239, 232] : [35, 37, 29]
  scene.target.green = [7, 192, 95]
  if (reduceMotion) {
    scene.palette.ink = [...scene.target.ink] as [number, number, number]
    scene.palette.green = [...scene.target.green] as [number, number, number]
    stepScene(0)
    drawScene(performance.now())
  }
}

function syncSceneTheme() {
  setSceneTheme(effectiveTheme.value === 'dark')
}

function rgba(rgb: [number, number, number], alpha: number) {
  return `rgba(${Math.round(rgb[0])},${Math.round(rgb[1])},${Math.round(rgb[2])},${alpha.toFixed(3)})`
}

function stepScene(dt: number) {
  const pal = scene.palette
  for (let c = 0; c < 3; c += 1) {
    pal.ink[c] = (pal.ink[c] ?? 0) + ((scene.target.ink[c] ?? 0) - (pal.ink[c] ?? 0)) * Math.min(1, dt * 6)
    pal.green[c] = (pal.green[c] ?? 0) + ((scene.target.green[c] ?? 0) - (pal.green[c] ?? 0)) * Math.min(1, dt * 6)
  }
  sceneTime += dt
  updateNodePositions(sceneTime)
  const introT = introSeconds(performance.now())
  if (introT < INTRO_MS / 1000) {
    const zoom = 1 + 0.06 * (1 - easeOutCubic(clamp01((introT - 0.8) / 1.6)))
    if (zoom !== 1) {
      const zx = W * 0.5
      const zy = H * 0.44
      for (const n of nodes) {
        n.x = zx + (n.x - zx) * zoom
        n.y = zy + (n.y - zy) * zoom
      }
    }
  }
  for (const n of nodes) n.tw += dt * 0.55

  pairs = []
  for (const spec of edgeSpecs) {
    const na = nodes[spec.a]!
    const nb = nodes[spec.b]!
    const ddx = na.x - nb.x
    const ddy = na.y - nb.y
    pairs.push({ a: spec.a, b: spec.b, d: Math.sqrt(ddx * ddx + ddy * ddy) })
  }

  if (introT >= 2.3) pulseTimer -= dt
  if (pulseTimer <= 0 && pairs.length) {
    const edge = pairs[Math.floor(Math.random() * pairs.length)]
    if (edge) pulses.push({ a: edge.a, b: edge.b, t: 0, dur: rand(2.4, 3.8) })
    pulseTimer = rand(1.5, 3.0)
  }
  for (let p = pulses.length - 1; p >= 0; p -= 1) {
    const pulse = pulses[p]!
    pulse.t += dt / pulse.dur
    if (pulse.t >= 1) pulses.splice(p, 1)
  }
  for (let r = ripples.length - 1; r >= 0; r -= 1) {
    const ripple = ripples[r]!
    ripple.age += dt
    if (ripple.age >= ripple.life) ripples.splice(r, 1)
  }
  for (let f = introFx.length - 1; f >= 0; f -= 1) {
    const spark = introFx[f]!
    spark.age += dt
    if (spark.age >= spark.life) introFx.splice(f, 1)
  }
}

function drawScene(now: number) {
  if (!ctx || !W || !H) return
  const pal = scene.palette
  ctx.clearRect(0, 0, W, H)

  const dark = effectiveTheme.value === 'dark'
  const baseLine = dark ? 0.22 : 0.15
  const baseNode = dark ? 0.5 : 0.38

  const introT = introSeconds(now)
  const introOn = introT < INTRO_MS / 1000

  const offX = pointer.active && !reduceMotion && !introOn ? (pointer.x - W / 2) * 0.006 : 0
  const offY = pointer.active && !reduceMotion && !introOn ? (pointer.y - H / 2) * 0.004 : 0

  const vis: number[] = []
  for (let v = 0; v < nodes.length; v += 1) {
    vis[v] = introOn ? easeOutCubic(clamp01((introT - (nodes[v]?.delay ?? 0)) / 0.32)) : 1
  }

  for (const edge of pairs) {
    const na = nodes[edge.a]!
    const nb = nodes[edge.b]!
    const va = vis[edge.a] ?? 0
    const vb = vis[edge.b] ?? 0
    if (va <= 0 || vb <= 0) continue
    const edgeT = introOn ? clamp01((introT - Math.max(na.delay, nb.delay) - 0.08) / 0.55) : 1
    if (edgeT <= 0) continue
    const dax = na.x - pointer.x
    const day = na.y - pointer.y
    const dbx = nb.x - pointer.x
    const dby = nb.y - pointer.y
    const near =
      !introOn &&
      pointer.active &&
      !reduceMotion &&
      (dax * dax + day * day < 150 * 150 || dbx * dbx + dby * dby < 150 * 150)
    const factor = Math.max(0.15, 1 - edge.d / lineLimit)
    const alpha = factor * baseLine * (near ? 2.8 : 1) * Math.min(va, vb)
    if (alpha < 0.008) continue
    ctx.strokeStyle = rgba(pal.ink, alpha)
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(na.x + offX, na.y + offY)
    ctx.lineTo(na.x + offX + (nb.x - na.x) * edgeT, na.y + offY + (nb.y - na.y) * edgeT)
    ctx.stroke()
  }

  if (introOn && introT < 1.4) {
    const seedA = clamp01(introT / 0.45) * (1 - clamp01((introT - 0.8) / 0.5))
    if (seedA > 0) {
      const sx = W * 0.5
      const sy = H * 0.44
      ctx.fillStyle = rgba(pal.green, 0.14 * seedA)
      ctx.beginPath()
      ctx.arc(sx, sy, 12, 0, Math.PI * 2)
      ctx.fill()
      ctx.fillStyle = rgba(pal.green, 0.9 * seedA)
      ctx.beginPath()
      ctx.arc(sx, sy, 2 + Math.sin(introT * 7) * 0.5, 0, Math.PI * 2)
      ctx.fill()
    }
  }

  for (let i = 0; i < nodes.length; i += 1) {
    const node = nodes[i]!
    const v = vis[i] ?? 0
    if (v <= 0) continue
    const nx = node.x + offX
    const ny = node.y + offY
    const dnx = node.x - pointer.x
    const dny = node.y - pointer.y
    const hovered = !introOn && pointer.active && !reduceMotion && dnx * dnx + dny * dny < 150 * 150
    const twinkle = 0.5 + 0.5 * Math.sin(node.tw)
    const radius = node.r * (0.55 + 0.45 * v)
    if (hovered) {
      ctx.fillStyle = rgba(pal.green, 0.85)
      ctx.beginPath()
      ctx.arc(nx, ny, radius + 0.7, 0, Math.PI * 2)
      ctx.fill()
    } else if (node.hub) {
      ctx.fillStyle = rgba(pal.green, (0.48 + twinkle * 0.16) * v)
      ctx.beginPath()
      ctx.arc(nx, ny, radius + 0.3, 0, Math.PI * 2)
      ctx.fill()
    } else {
      ctx.fillStyle = rgba(pal.ink, baseNode * (0.8 + twinkle * 0.25) * v)
      ctx.beginPath()
      ctx.arc(nx, ny, radius, 0, Math.PI * 2)
      ctx.fill()
    }
  }

  for (const pulse of pulses) {
    const pa = nodes[pulse.a]
    const pb = nodes[pulse.b]
    if (!pa || !pb) continue
    const t = pulse.t
    const fade = Math.sin(Math.PI * t)
    const px = pa.x + offX + (pb.x - pa.x) * t
    const py = pa.y + offY + (pb.y - pa.y) * t
    ctx.fillStyle = rgba(pal.green, 0.16 * fade)
    ctx.beginPath()
    ctx.arc(px, py, 5, 0, Math.PI * 2)
    ctx.fill()
    ctx.fillStyle = rgba(pal.green, 0.85 * fade)
    ctx.beginPath()
    ctx.arc(px, py, 1.5, 0, Math.PI * 2)
    ctx.fill()
  }

  for (const rp of ripples) {
    const progress = rp.age / rp.life
    const radius2 = rp.max * (1 - Math.pow(1 - progress, 2))
    ctx.strokeStyle = rgba(pal.green, 0.32 * (1 - progress))
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.arc(rp.x, rp.y, radius2, 0, Math.PI * 2)
    ctx.stroke()
  }

  for (const fx of introFx) {
    const fk = 1 - fx.age / fx.life
    if (fk <= 0) continue
    ctx.fillStyle = rgba(fx.green ? pal.green : pal.ink, fk * fx.alpha)
    const fsz = fx.size * (0.6 + 0.4 * fk)
    ctx.fillRect(
      fx.x + fx.vx * fx.age - fsz / 2,
      fx.y + fx.vy * fx.age + fx.age * fx.age * 60 - fsz / 2,
      fsz,
      fsz,
    )
  }
}

/* ---------- intro sequence ---------- */

function introOnce(key: string) {
  if (introMarks[key]) return false
  introMarks[key] = true
  return true
}

function tickIntro(now: number) {
  if (!introActive.value) return
  const t = now - introStart
  const w = petWaypoints()
  const feet = introPet.height * 0.42

  function puff(p: { x: number; y: number }, dx: number, big: boolean) {
    spawnSpark(p.x + dx, p.y + feet, dx * 2.4, -14, 0.32, big ? 2.8 : 2.2, true)
    spawnSpark(p.x - dx, p.y + feet + 2, -dx * 2, -18, 0.3, big ? 2.4 : 2, false)
  }

  if (t >= 600 && introOnce('ripple')) {
    ripples.push({ x: w.c.x, y: w.c.y, max: Math.min(W, H) * 0.42, age: 0, life: 1.25 })
  }
  if (t >= 2360 && introOnce('hatch')) puff(w.c, 8, true)
  if (t >= 2440 && introOnce('hatchBlink')) pet.blinkUntil = now + 120
  if (t >= 2650 && introOnce('takeoff1')) puff(w.c, -6, false)
  if (t >= 2800 && introOnce('airBlink1')) pet.blinkUntil = now + 110
  if (t >= 2960 && introOnce('land1')) {
    puff(w.pA, 7, false)
    pet.blinkUntil = now + 110
  }
  if (t >= 3220 && introOnce('runStart')) puff(w.pA, -6, false)
  if (t >= 3980 && introOnce('skid1')) {
    puff(w.pB, 8, true)
    pet.blinkUntil = now + 110
  }
  if (t >= 4260 && introOnce('takeoff2')) puff(w.pB, -8, true)
  if (t >= 4580 && introOnce('airBlink2')) pet.blinkUntil = now + 120
  if (t >= 4880 && introOnce('land2')) {
    puff(w.pC, 10, true)
    pet.blinkUntil = now + 120
  }
  if (t >= 5260 && introOnce('skip1')) puff(w.pC, 6, false)
  if (t >= 5520 && introOnce('land3')) {
    puff(w.pD, -6, false)
    pet.blinkUntil = now + 110
  }
  if (t >= 5900 && introOnce('runStart2')) puff(w.pD, 6, false)
  if (t >= 6380 && introOnce('skid2')) {
    puff(w.pE, -7, true)
    pet.blinkUntil = now + 110
  }
  if (t >= 6650 && introOnce('takeoffHome')) puff(w.pE, 8, true)
  if (t >= 6910 && introOnce('airBlink3')) pet.blinkUntil = now + 120
  if (t >= 7210 && introOnce('landHome')) {
    spawnSpark(w.home.x - 10, w.home.y + feet, -34, -16, 0.44, 3, true)
    spawnSpark(w.home.x + 10, w.home.y + feet, 32, -14, 0.42, 2.6, false)
    spawnSpark(w.home.x, w.home.y + feet + 2, 0, -26, 0.4, 2.2, true)
    pet.blinkUntil = now + 120
  }
  if (t >= 7230 && introOnce('brand')) brandRevealed.value = true
  if (t >= 7590 && introOnce('hopBlink')) pet.blinkUntil = now + 100
  if (t >= 7730 && introOnce('chrome')) chromeIn.value = true
  if (t >= INTRO_MS) finishIntro()
}

function finishIntro() {
  if (!introActive.value) return
  introActive.value = false
  chromeIn.value = false
  settled.value = true
  brandRevealed.value = false
  restorePetRects()
  const svg = petSvg()
  if (svg) svg.style.transform = ''
  pet.blinkUntil = 0
  pet.offsetX = 0
  pet.offsetY = 0
  pet.targetX = 0
  pet.targetY = 0
  focusActiveInput()
}

function startIntro() {
  if (reduceMotion) {
    introActive.value = false
    settled.value = true
    return
  }
  const svg = petSvg()
  if (!svg) return
  const hr = svg.getBoundingClientRect()
  introPet.homeX = hr.left + hr.width / 2
  introPet.homeY = hr.top + hr.height / 2
  introPet.height = hr.height || 48
  introPet.assembled = false
  introPet.lastStep = -1
  introFx = []
  preparePetScatter()
  introStart = performance.now()
  introMarks = {}
  pet.nextBlink = performance.now() + 8000
  introActive.value = true
}

function frame(now: number) {
  const dt = Math.min(0.05, Math.max(0, (now - lastFrame) / 1000))
  lastFrame = now
  tickIntro(now)
  if (ctx && sceneEnabled.value) {
    stepScene(dt)
    drawScene(now)
  } else if (ctx) {
    ctx.clearRect(0, 0, W, H)
  }
  tickPet(now, dt)
  rafId = window.requestAnimationFrame(frame)
}
let lastFrame = performance.now()

/* ---------- events ---------- */

function onKeydown(event: KeyboardEvent) {
  markActivity()
  if (introActive.value) {
    event.preventDefault()
    finishIntro()
    return
  }
  if (archOpen.value) {
    if (event.key === 'Escape') {
      event.preventDefault()
      closeArch()
    }
    return
  }
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'l') {
    event.preventDefault()
    clearTerminal()
    return
  }
  if (event.isComposing || event.keyCode === 229) return

  if (phase.value === 'command') {
    if (menuVisible.value) {
      if (event.key === 'ArrowDown') {
        event.preventDefault()
        menuIndex.value = (menuIndex.value + 1) % menuItems.value.length
        return
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault()
        menuIndex.value = (menuIndex.value - 1 + menuItems.value.length) % menuItems.value.length
        return
      }
      if (event.key === 'Enter') {
        event.preventDefault()
        const chosen = menuItems.value[menuIndex.value]
        if (chosen) executeCommand(chosen.name)
        return
      }
      if (event.key === 'Tab') {
        event.preventDefault()
        const picked = menuItems.value[menuIndex.value]
        if (picked) {
          cmdValue.value = `${picked.name} `
          menuEnabled.value = false
          menuIndex.value = 0
          moveCaretToEnd()
          updateBlockCaret()
        }
        return
      }
      if (event.key === 'Escape') {
        event.preventDefault()
        cmdValue.value = ''
        menuIndex.value = 0
        menuEnabled.value = true
        void nextTick(updateBlockCaret)
        return
      }
    }
    if (event.key === 'Enter') {
      event.preventDefault()
      executeCommand(cmdValue.value)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      historyPrevious()
    } else if (event.key === 'ArrowDown') {
      event.preventDefault()
      historyNext()
    }
  } else if (phase.value === 'email') {
    if (event.key === 'Enter') {
      event.preventDefault()
      submitEmail()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      cancelToCommand()
    } else if (event.key === 'Tab') {
      event.preventDefault()
      if (!emailValue.value) {
        const saved = loadLastEmail()
        if (saved) {
          emailValue.value = saved
          moveCaretToEnd()
          updateBlockCaret()
        }
      }
    }
  } else if (phase.value === 'password') {
    if (event.key === 'Enter') {
      event.preventDefault()
      void submitPassword()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      backToEmail()
    }
  }
}

function onRootClick(event: MouseEvent) {
  if (archOpen.value) return
  const target = event.target as HTMLElement | null
  if (target && target.closest && target.closest('input,button,.wr-slash')) return
  focusActiveInput()
}

function onPetClick() {
  if (introActive.value) return
  petHop()
  pet.blinkUntil = performance.now() + 120
  markActivity()
}

function onPointerMove(event: PointerEvent) {
  pointer.x = event.clientX
  pointer.y = event.clientY
  pointer.active = true
  markActivity()
  updatePetPointer(event)
}

function onPointerDown(event: PointerEvent) {
  markActivity()
  if (introActive.value) {
    finishIntro()
    return
  }
  if (archOpen.value || reduceMotion) return
  const target = event.target as HTMLElement | null
  if (target && target.closest && target.closest('input,button,.wr-slash')) return
  ripples.push({ x: event.clientX, y: event.clientY, max: rand(70, 110), age: 0, life: 0.65 })
  if (ripples.length > 4) ripples.shift()
}

function onWindowResize() {
  resizeScene()
  updateBlockCaret()
  layoutArchFrame()
}

function onSystemThemeChange(event: MediaQueryListEvent) {
  systemDark.value = event.matches
}

/* ---------- lifecycle ---------- */

let mediaQuery: MediaQueryList | null = null

onMounted(() => {
  if (authStore.isLoggedIn) {
    void router.replace('/')
    return
  }
  ctx = canvasEl.value?.getContext('2d') ?? null
  window.addEventListener('pointermove', onPointerMove, { passive: true })
  window.addEventListener('pointerdown', onPointerDown, { passive: true })
  window.addEventListener('resize', onWindowResize)
  mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')
  mediaQuery.addEventListener('change', onSystemThemeChange)
  syncSceneTheme()
  resizeScene()
  setPhase('command')
  if (reduceMotion) {
    settled.value = true
  } else {
    startIntro()
    lastFrame = performance.now()
    rafId = window.requestAnimationFrame(frame)
  }
})

onUnmounted(() => {
  unmounted = true
  if (rafId !== null) window.cancelAnimationFrame(rafId)
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerdown', onPointerDown)
  window.removeEventListener('resize', onWindowResize)
  mediaQuery?.removeEventListener('change', onSystemThemeChange)
  stopSpinner()
  if (petHopTimer !== null) window.clearTimeout(petHopTimer)
  if (glyphPopTimer !== null) window.clearTimeout(glyphPopTimer)
})
</script>

<style lang="less" scoped>
.wr-login {
  --lg-paper: #f7f5f0;
  --lg-ink: #23251d;
  --lg-green: #07c05f;
  --lg-danger: #b5200d;
  --lg-muted: color-mix(in srgb, var(--lg-ink) 60%, var(--lg-paper));
  --lg-faint: color-mix(in srgb, var(--lg-ink) 42%, var(--lg-paper));
  --lg-line: color-mix(in srgb, var(--lg-ink) 18%, var(--lg-paper));
  --lg-line-soft: color-mix(in srgb, var(--lg-ink) 9%, var(--lg-paper));
  --lg-titlebar: color-mix(in srgb, var(--lg-ink) 5%, var(--lg-paper));

  position: relative;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100vh;
  height: 100dvh;
  overflow: hidden;
  background-color: var(--lg-paper);
  background-image: radial-gradient(
    ellipse 46% 40% at 50% 45%,
    color-mix(in srgb, var(--lg-green) 5%, transparent),
    transparent 72%
  );
  color: var(--lg-ink);
  font-family: ui-monospace, SFMono-Regular, 'SF Mono', Menlo, Monaco, Consolas, 'Liberation Mono', 'Courier New', monospace;
  font-size: 14px;
  line-height: 1.6;
  -webkit-font-smoothing: antialiased;
  transition: background-color 0.25s ease, color 0.25s ease, opacity 0.22s ease;
}

:global(html[theme-mode='dark'] .wr-login) {
  --lg-paper: #191714;
  --lg-ink: #f3efe8;
  --lg-green: #07c05f;
  --lg-danger: #ff9492;
}

.wr-login--leaving {
  opacity: 0;
}

.wr-winbar,
.wr-head-brand,
.wr-prompt-line,
.wr-input,
.wr-step-label,
.wr-status-left,
.wr-status-right,
.wr-slash,
.wr-slash__item,
.wr-line,
.wr-glyph,
.wr-block-caret {
  transition: background-color 0.25s ease, border-color 0.25s ease, color 0.25s ease;
}

.wr-constellation {
  position: absolute;
  inset: 0;
  z-index: 0;
  width: 100%;
  height: 100%;
  display: block;
  pointer-events: none;
}

.wr-winbar {
  position: relative;
  z-index: 2;
  flex: none;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 38px;
  padding: 0 16px;
  background: var(--lg-titlebar);
  border-bottom: 1px solid var(--lg-line-soft);
  user-select: none;
}

.wr-dots {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.wr-dot {
  display: block;
  width: 12px;
  height: 12px;
  border-radius: 50%;

  &--close {
    background: #ff5f57;
  }

  &--min {
    background: #febc2e;
  }

  &--max {
    background: #28c840;
  }
}

.wr-term {
  position: relative;
  z-index: 1;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.wr-help {
  position: absolute;
  top: 92px;
  right: 40px;
  z-index: 3;
  width: min(320px, calc(100% - 80px));
  max-height: calc(100% - 190px);
  display: flex;
  flex-direction: column;
  background: transparent;
  color: var(--lg-ink);
  animation: help-in 200ms ease-out;
}

.wr-help__head {
  flex: none;
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  padding: 0 2px 6px;
}

.wr-help__title {
  font-size: 13px;
  font-weight: 600;
}

.wr-help__hint {
  font-size: 12px;
  color: var(--lg-faint);
  white-space: nowrap;
}

.wr-help__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 2px;
  scrollbar-width: thin;
  scrollbar-color: var(--lg-line) transparent;
}

.wr-help__cmds {
  list-style: none;
  margin: 0;
  padding: 0;

  li {
    display: flex;
    align-items: baseline;
    gap: 10px;
    padding: 3px 0;
    font-size: 13px;
    line-height: 1.5;
  }
}

.wr-help__cmd {
  flex: none;
  min-width: 64px;
  font-weight: 600;
  white-space: nowrap;
}

.wr-help__desc {
  min-width: 0;
  font-size: 12px;
  color: var(--lg-muted);
}

.wr-help__section {
  margin: 10px 0 4px;
  font-size: 12px;
  color: var(--lg-faint);
}

.wr-help__keys {
  display: flex;
  flex-direction: column;
}

.wr-help__key-row {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 3px 0;
  font-size: 12px;
  color: var(--lg-muted);

  kbd {
    flex: none;
    min-width: 64px;
    font-family: inherit;
    font-size: 12px;
    color: var(--lg-ink);
  }
}

@keyframes help-in {
  from {
    opacity: 0;
    transform: translateX(6px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

.wr-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: thin;
  scrollbar-color: var(--lg-line) transparent;
}

.wr-scroll-inner {
  display: flex;
  flex-direction: column;
  min-height: 100%;
}

.wr-head {
  flex: none;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 20px 10px;
  animation: head-in 380ms ease-out both;
}

.wr-pet {
  flex: none;
  width: 63px;
  height: 48px;
  cursor: pointer;
  transform-origin: 50% 50%;
  -webkit-tap-highlight-color: transparent;
}

.wr-pet--hop {
  animation: pet-hop 280ms ease-out;
}

.wr-head-brand {
  font-family: 'WellReadSerif', Georgia, serif;
  font-size: 31px;
  font-weight: 400;
  line-height: 1;
  letter-spacing: 0;
  color: var(--lg-ink);
  white-space: nowrap;
}

.wr-history {
  margin-top: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 12px 20px 8px;
}

.wr-history:empty {
  padding: 0;
}

.wr-line {
  display: flex;
  gap: 8px;
  font-size: 13px;
  line-height: 1.7;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  animation: line-in 180ms ease-out both;

  &--cmd,
  &--out {
    color: var(--lg-ink);
  }

  &--muted {
    color: var(--lg-faint);
  }

  &--error {
    color: var(--lg-danger);
    animation: err-in 200ms ease-out both;
  }

  &--success {
    color: var(--lg-green);
  }

  &--spacer {
    height: 10px;
  }

  &--cmd .wr-glyph {
    color: var(--lg-green);
  }

  &--cmd .wr-line-text {
    font-weight: 600;
  }
}

.wr-glyph {
  flex: none;
  font-size: 13px;
  line-height: inherit;
  color: var(--lg-ink);
  user-select: none;
}

.wr-glyph--pop {
  animation: glyph-pop 240ms ease-out;
}

.wr-line-text {
  min-width: 0;
}

.wr-dock {
  flex: none;
  position: relative;
}

.wr-prompt-wrap {
  position: relative;
}

.wr-slash {
  position: absolute;
  left: 16px;
  bottom: 100%;
  margin-bottom: 6px;
  width: min(480px, calc(100% - 32px));
  max-height: 260px;
  overflow-y: auto;
  padding: 4px;
  background: var(--lg-paper);
  border: 1px solid var(--lg-line);
  border-radius: 6px;
  z-index: 4;
  animation: menu-in 120ms ease-out;
}

.wr-slash__item {
  display: flex;
  align-items: baseline;
  gap: 12px;
  padding: 5px 10px;
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
  transition: background-color 0.12s ease;
}

.wr-slash__item[aria-selected='true'] {
  background: color-mix(in srgb, var(--lg-green) 14%, var(--lg-paper));
}

.wr-slash__name {
  flex: none;
  font-weight: 600;
  color: var(--lg-ink);
}

.wr-slash__desc {
  min-width: 0;
  font-size: 12px;
  color: var(--lg-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.wr-prompt-line {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 44px;
  padding: 8px 16px;
  border-top: 1px solid var(--lg-line);
  border-bottom: 1px solid var(--lg-line);
  animation: prompt-line-in 480ms 100ms ease-out both;
}

.wr-prompt-line > :not(.wr-block-caret) {
  animation: fade-in 240ms 300ms ease-out both;
}

.wr-prompt-line .wr-glyph {
  font-size: 15px;
  color: var(--lg-ink);
}

.wr-block-caret {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  z-index: 2;
  font-size: 14px;
  line-height: 1;
  color: var(--lg-green);
  pointer-events: none;
  user-select: none;
  animation: block-blink 1.06s steps(1, end) infinite;
}

.wr-input {
  flex: 1;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--lg-ink);
  font-family: inherit;
  font-size: 14px;
  line-height: 1.6;
  caret-color: var(--lg-green);

  &--block-caret {
    caret-color: transparent;
  }

  &:-webkit-autofill {
    -webkit-text-fill-color: var(--lg-ink);
    transition: background-color 99999s ease-in-out 0s;
  }
}

.wr-step-label {
  flex: none;
  font-size: 13px;
  color: var(--lg-muted);
}

.wr-status-text {
  min-width: 0;
  font-size: 14px;
  color: var(--lg-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.wr-status-line {
  display: flex;
  align-items: baseline;
  gap: 12px;
  padding: 6px 16px 10px;
  font-size: 12px;
  line-height: 1.5;
  animation: status-line-in 300ms 360ms ease-out both;
}

.wr-status-left {
  flex: 1;
  min-width: 0;
  color: var(--lg-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.wr-status-arrows {
  color: var(--lg-green);
  margin-right: 7px;
  letter-spacing: -1px;
}

.wr-status-right {
  flex: none;
  color: var(--lg-danger);
  white-space: nowrap;
}

.wr-status-right--muted {
  color: var(--lg-faint);
}

.wr-status-left.is-fresh,
.wr-status-right.is-fresh {
  animation: status-in 160ms ease-out;
}

/* 8.9s opening sequence */
.wr-login--intro .wr-head {
  animation: none;
}

.wr-login--intro .wr-head-brand {
  opacity: 0;
  clip-path: inset(0 100% 0 0);
}

.wr-login--intro .wr-head-brand.is-revealed {
  opacity: 1;
  animation: brand-reveal 820ms cubic-bezier(0.2, 0.7, 0.2, 1) both;
}

.wr-login--intro .wr-prompt-line {
  animation: none;
  clip-path: inset(0 50% 0 50%);
}

.wr-login--intro.is-chrome .wr-prompt-line {
  animation: prompt-reveal 520ms ease-out both;
}

.wr-login--intro .wr-prompt-line > :not(.wr-block-caret) {
  opacity: 0;
  animation: none;
}

.wr-login--intro.is-chrome .wr-prompt-line > :not(.wr-block-caret) {
  opacity: 1;
  animation: fade-in 240ms 200ms ease-out both;
}

.wr-login--intro .wr-status-line {
  opacity: 0;
  animation: none;
}

.wr-login--intro.is-chrome .wr-status-line {
  opacity: 1;
  animation: status-line-in 320ms 320ms ease-out both;
}

.wr-login--settled .wr-head,
.wr-login--settled .wr-head-brand,
.wr-login--settled .wr-prompt-line,
.wr-login--settled .wr-prompt-line > :not(.wr-block-caret),
.wr-login--settled .wr-status-line {
  animation: none !important;
  opacity: 1;
  clip-path: none;
  text-shadow: none;
}

.wr-intro-hint {
  position: absolute;
  left: 50%;
  bottom: 10px;
  transform: translateX(-50%);
  z-index: 4;
  font-size: 12px;
  color: var(--lg-faint);
  opacity: 0;
  transition: opacity 0.35s ease;
  pointer-events: none;
  user-select: none;
}

.wr-login--intro .wr-intro-hint {
  opacity: 1;
  transition: opacity 0.35s ease 0.45s;
}

/* Architecture overlay (/arch) */
.wr-arch {
  position: absolute;
  top: 38px;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 5;
  display: flex;
  flex-direction: column;
  background: var(--lg-paper);
  animation: arch-in 200ms ease-out;
}

.wr-arch__bar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 42px;
  padding: 0 16px;
  border-bottom: 1px solid var(--lg-line-soft);
  font-size: 12px;
  color: var(--lg-muted);
  user-select: none;
}

.wr-arch__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--lg-ink);
}

.wr-arch__hint {
  flex: 1;
  text-align: right;
  color: var(--lg-faint);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.wr-arch__close {
  appearance: none;
  flex: none;
  border: 1px solid var(--lg-line);
  border-radius: 4px;
  padding: 4px 10px;
  background: transparent;
  color: var(--lg-ink);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  transition: border-color 0.12s ease, color 0.12s ease;

  &:hover {
    border-color: var(--lg-green);
    color: var(--lg-green);
  }
}

.wr-arch__stage {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 8px 16px 12px;
  overflow: hidden;
}

.wr-arch__frame {
  flex: none;
  display: block;
  border: 0;
  background: transparent;
}

@keyframes head-in {
  from {
    opacity: 0;
    transform: translateY(-4px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@keyframes fade-in {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@keyframes prompt-line-in {
  from {
    border-color: transparent;
  }
  to {
    border-color: var(--lg-line);
  }
}

@keyframes prompt-reveal {
  from {
    clip-path: inset(0 50% 0 50%);
  }
  to {
    clip-path: inset(0 0 0 0);
  }
}

@keyframes brand-reveal {
  from {
    clip-path: inset(0 100% 0 0);
  }
  to {
    clip-path: inset(0 0 0 0);
  }
}

@keyframes status-line-in {
  from {
    opacity: 0;
  }
  to {
    opacity: 1;
  }
}

@keyframes status-in {
  from {
    opacity: 0;
    transform: translateY(2px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@keyframes line-in {
  from {
    opacity: 0;
    transform: translateY(2px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@keyframes err-in {
  0% {
    opacity: 0;
    transform: translateX(-4px);
  }
  35% {
    opacity: 1;
    transform: translateX(3px);
  }
  65% {
    transform: translateX(-2px);
  }
  100% {
    opacity: 1;
    transform: none;
  }
}

@keyframes menu-in {
  from {
    opacity: 0;
    transform: translateY(2px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@keyframes glyph-pop {
  0% {
    transform: scale(0.8);
    opacity: 0.4;
  }
  60% {
    transform: scale(1.25);
    opacity: 1;
  }
  100% {
    transform: scale(1);
  }
}

@keyframes block-blink {
  0%,
  49% {
    opacity: 1;
  }
  50%,
  100% {
    opacity: 0;
  }
}

@keyframes pet-hop {
  0% {
    transform: translateY(0);
  }
  40% {
    transform: translateY(-4px);
  }
  100% {
    transform: translateY(0);
  }
}

@keyframes arch-in {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

@media (max-width: 760px) {
  .wr-help {
    top: 76px;
    right: 16px;
    width: calc(100% - 32px);
    max-height: calc(100% - 160px);
  }
}

@media (max-width: 600px) {
  .wr-head {
    padding: 14px 14px 8px;
    gap: 12px;
  }

  .wr-pet {
    width: 54px;
    height: 42px;
  }

  .wr-head-brand {
    font-size: 26px;
  }

  .wr-history {
    padding: 10px 14px 8px;
  }

  .wr-prompt-line {
    padding: 8px 14px;
  }

  .wr-status-line {
    padding: 6px 14px 10px;
  }

  .wr-slash {
    left: 14px;
    width: calc(100% - 28px);
  }

  .wr-status-right {
    max-width: 50%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
}

@media (prefers-reduced-motion: reduce) {
  .wr-login,
  .wr-login *,
  .wr-login *::before,
  .wr-login *::after {
    animation-duration: 0.001ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.001ms !important;
  }

  .wr-block-caret {
    animation: none !important;
    opacity: 1 !important;
  }
}
</style>
