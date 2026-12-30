import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

type ReactModule = typeof import('react')
type ReactDomClientModule = typeof import('react-dom/client')
type ReactRoot = ReturnType<ReactDomClientModule['createRoot']>

// Shares the React island lifecycle: lazy load the runtime, bail out under
// reduced motion or chunk-load failure, and unmount on leaves.
export function useReactIsland<M>(
  loadModule: () => Promise<M>,
  render: (react: ReactModule, module: M, root: ReactRoot) => void,
  watchSource: () => unknown,
) {
  const host = ref<HTMLElement | null>(null)
  const mounted = ref(false)
  let root: ReactRoot | null = null
  let reactMod: ReactModule | null = null
  let loadedMod: M | null = null
  let cancelled = false

  function rerender() {
    if (!root || !reactMod || !loadedMod) return
    render(reactMod, loadedMod, root)
  }

  onMounted(async () => {
    if (!host.value) return
    if (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return
    try {
      const [reactM, domM, mod] = await Promise.all([
        import('react'),
        import('react-dom/client'),
        loadModule(),
      ])
      if (cancelled || !host.value) return
      reactMod = reactM
      loadedMod = mod
      root = domM.createRoot(host.value)
      mounted.value = true
      rerender()
    } catch (error) {
      console.warn('[magicui] animation runtime failed to load; keeping static fallback', error)
    }
  })

  watch(watchSource, rerender)

  onBeforeUnmount(() => {
    cancelled = true
    root?.unmount()
    root = null
  })

  return { host, mounted }
}
