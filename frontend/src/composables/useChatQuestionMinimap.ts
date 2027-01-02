import {
  computed,
  onBeforeUnmount,
  onMounted,
  ref,
  toValue,
  watch,
  type ComputedRef,
  type Ref,
} from 'vue'
import {
  activeQuestionId,
  collectPromptOutline,
  isChatOverflowing,
  offsetFromScrollContent,
  shouldShowQuestionMinimap,
  type ChatMessageLike,
  type PromptOutlineItem,
} from '@/utils/chatQuestionMinimap'

export function useChatQuestionMinimap(options: {
  scrollContainer: Ref<HTMLElement | null>
  messages: ChatMessageLike[] | Ref<ChatMessageLike[]>
}): {
  visible: ComputedRef<boolean>
  prompts: ComputedRef<PromptOutlineItem[]>
  anchoredIds: Ref<Set<string>>
  activeId: Ref<string | null>
  scrollbarGutterPx: Ref<number>
  viewportHeight: Ref<number>
} {
  const prompts = computed(() => collectPromptOutline(toValue(options.messages)))
  const overflowing = ref(false)
  const activeId = ref<string | null>(null)
  const anchoredIds = ref<Set<string>>(new Set())
  const scrollbarGutterPx = ref(0)
  const viewportHeight = ref(0)

  const visible = computed(() => (
    shouldShowQuestionMinimap(overflowing.value, prompts.value.length)
  ))

  let resizeObserver: ResizeObserver | null = null
  let observedContainer: HTMLElement | null = null
  let observedContent: Element | null = null
  let frameId: number | null = null

  const reset = () => {
    overflowing.value = false
    activeId.value = null
    anchoredIds.value = new Set()
    scrollbarGutterPx.value = 0
    viewportHeight.value = 0
  }

  const disconnectObserver = () => {
    resizeObserver?.disconnect()
    resizeObserver = null
    observedContainer = null
    observedContent = null
  }

  const measureNow = () => {
    const el = options.scrollContainer.value
    if (!el) {
      reset()
      return
    }

    overflowing.value = isChatOverflowing(el.scrollHeight, el.clientHeight)
    const anchors = Array.from(el.querySelectorAll<HTMLElement>('[data-message-id]'))
    const anchorByMessageId = new Map<string, HTMLElement>()
    for (const anchor of anchors) {
      const messageId = anchor.dataset.messageId
      if (messageId) anchorByMessageId.set(messageId, anchor)
    }
    const containerTop = el.getBoundingClientRect().top
    scrollbarGutterPx.value = Math.max(0, el.offsetWidth - el.clientWidth)
    viewportHeight.value = el.clientHeight
    const measured = prompts.value.flatMap((prompt) => {
      const anchor = anchorByMessageId.get(prompt.id)
      if (!anchor) return []
      const rect = anchor.getBoundingClientRect()
      if (rect.height <= 0) return []

      return [{
        id: prompt.id,
        offsetTop: offsetFromScrollContent(rect.top, containerTop, el.scrollTop),
        offsetBottom: offsetFromScrollContent(rect.bottom, containerTop, el.scrollTop),
      }]
    })

    activeId.value = activeQuestionId(measured, el.scrollTop)
    anchoredIds.value = new Set(measured.map((item) => item.id))
  }

  const scheduleMeasure = () => {
    if (frameId !== null) return

    frameId = window.requestAnimationFrame(() => {
      frameId = null
      measureNow()
    })
  }

  const observeCurrentContainer = () => {
    const el = options.scrollContainer.value
    if (!el || typeof ResizeObserver === 'undefined') return

    const content = el.firstElementChild
    if (resizeObserver && observedContainer === el && observedContent === content) return

    disconnectObserver()
    resizeObserver = new ResizeObserver(scheduleMeasure)
    resizeObserver.observe(el)
    if (content) resizeObserver.observe(content)
    observedContainer = el
    observedContent = content
  }

  const bind = () => {
    const el = options.scrollContainer.value
    if (!el) {
      disconnectObserver()
      reset()
      return
    }

    el.addEventListener('scroll', scheduleMeasure, { passive: true })
    window.addEventListener('resize', scheduleMeasure)
    observeCurrentContainer()
    scheduleMeasure()
  }

  const unbind = (el: HTMLElement | null) => {
    el?.removeEventListener('scroll', scheduleMeasure)
    window.removeEventListener('resize', scheduleMeasure)
    disconnectObserver()
  }

  watch(options.scrollContainer, (el, previousEl) => {
    unbind(previousEl)
    if (el) bind()
    else reset()
  }, { flush: 'post' })

  watch(prompts, () => {
    observeCurrentContainer()
    scheduleMeasure()
  }, { flush: 'post' })

  onMounted(bind)

  onBeforeUnmount(() => {
    unbind(options.scrollContainer.value)
    if (frameId !== null) {
      window.cancelAnimationFrame(frameId)
      frameId = null
    }
  })

  return {
    visible,
    prompts,
    anchoredIds,
    activeId,
    scrollbarGutterPx,
    viewportHeight,
  }
}
