<template>
  <div ref="pageRoot" class="kb-graph-page" data-testid="graph-page">
    <PageTopbar>
      <template #lead>
        <h2 class="graph-breadcrumb">
          <button type="button" class="graph-breadcrumb-link" data-testid="graph-back-kb" @click="goKbDetail">
            {{ kbInfo?.name || $t('menu.knowledgeBase') }}
          </button>
          <t-icon name="chevron-right" class="graph-breadcrumb-sep" />
          <span class="graph-breadcrumb-title">{{ $t('graphView.title') }}</span>
          <span v-if="isLocal" class="graph-local-badge" data-testid="graph-local-badge">
            {{ $t('graphView.local.badge') }}
          </span>
          <t-button
            v-if="isLocal"
            size="small"
            variant="text"
            data-testid="graph-back-global"
            class="graph-back-global"
            @click="backToGlobal"
          >
            <template #icon><t-icon name="arrow-left" /></template>
            {{ $t('graphView.local.backToGlobal') }}
          </t-button>
        </h2>
      </template>
    </PageTopbar>

    <GraphToolbar
      v-if="showGraphChrome"
      :search-query="searchQuery"
      :match-count="searchIds.length"
      :current-match-index="currentMatchIndex"
      :node-types="filters.nodeTypes"
      :folder-options="folderOptions"
      :folder-path="filters.folderPath"
      :show-orphans="filters.showOrphans"
      :can-center="selectedId !== null && selectedId !== centerNodeId"
      :display="display"
      :is-local="isLocal"
      :local-depth="localDepth"
      @update:search-query="(v) => (searchQuery = v)"
      @search-next="onSearchNext"
      @update:node-types="(v) => (filters.nodeTypes = v)"
      @update:folder-path="(v) => (filters.folderPath = v)"
      @update:show-orphans="(v) => (filters.showOrphans = v)"
      @update:display="applyDisplay"
      @update:local-depth="onLocalDepthChange"
      @refresh-layout="onRefreshLayout"
      @fit="onFit"
      @open-local="openLocalForSelection"
    />

    <div ref="bodyRef" class="graph-body">
      <div v-if="loading && !data" class="graph-state-card" data-testid="graph-loading">
        <t-loading size="small" />
        <span>{{ $t('graphView.states.loading') }}</span>
      </div>

      <div v-else-if="loadError" class="graph-state-card" data-testid="graph-error">
        <p class="graph-state-title">{{ $t('graphView.states.errorTitle') }}</p>
        <p class="graph-state-desc">{{ loadError }}</p>
        <t-button size="small" theme="primary" data-testid="graph-retry" @click="loadGraph">
          {{ $t('graphView.states.retry') }}
        </t-button>
      </div>

      <div v-else-if="data && !data.graph_enabled" class="graph-state-card" data-testid="graph-disabled">
        <p class="graph-state-title">{{ $t('graphView.states.disabledTitle') }}</p>
        <p class="graph-state-desc">{{ $t('graphView.states.disabledDesc') }}</p>
        <t-button size="small" theme="primary" data-testid="graph-enable" @click="goEnableGraph">
          {{ $t('graphView.states.enableAction') }}
        </t-button>
      </div>

      <div v-else-if="data && datasetNodes.length === 0" class="graph-state-card" data-testid="graph-empty">
        <template v-if="pendingCount > 0">
          <p class="graph-state-title">{{ $t('graphView.states.pendingTitle', { count: pendingCount }) }}</p>
          <p class="graph-state-desc">{{ $t('graphView.states.pendingDesc') }}</p>
        </template>
        <template v-else-if="failedCount > 0">
          <p class="graph-state-title">{{ $t('graphView.states.failedTitle', { count: failedCount }) }}</p>
          <p class="graph-state-desc">{{ $t('graphView.states.failedDesc') }}</p>
        </template>
        <template v-else>
          <p class="graph-state-title">{{ $t('graphView.states.emptyTitle') }}</p>
          <p class="graph-state-desc">{{ $t('graphView.states.emptyDesc') }}</p>
        </template>
        <div class="graph-state-actions">
          <t-button size="small" theme="primary" variant="outline" data-testid="graph-empty-refresh" @click="loadGraph">
            {{ $t('graphView.states.refresh') }}
          </t-button>
          <t-button v-if="failedCount > 0" size="small" variant="outline" @click="goKbDetail">
            {{ $t('graphView.states.viewDocuments') }}
          </t-button>
        </div>
      </div>

      <div v-else-if="data" class="graph-canvas-wrap">
        <GraphCanvas
          :key="canvasKey"
          ref="canvasRef"
          @ready="onCanvasReady"
          @hover="onHover"
          @select="onSelect"
          @open="onOpen"
          @clear="onClear"
          @drag-start="onDragStart"
          @drag-move="onDragMove"
          @drag-end="onDragEnd"
          @context-lost="onContextLost"
          @context-restored="onContextRestored"
        />

        <div v-if="data.truncated" class="graph-banner graph-banner--truncated" data-testid="graph-truncated-banner">
          {{ $t('graphView.states.truncated', { returned: data.returned_node_count, total: data.total_node_count }) }}
        </div>

        <div v-if="contextLost" class="graph-banner graph-banner--error" data-testid="graph-context-lost">
          <span>{{ $t('graphView.states.webglLost') }}</span>
          <t-button size="small" theme="primary" variant="outline" data-testid="graph-context-reload" @click="reloadGraph">
            {{ $t('graphView.states.reload') }}
          </t-button>
        </div>

        <div v-if="filtered.nodes.length === 0" class="graph-state-card graph-state-card--overlay" data-testid="graph-filter-empty">
          <p class="graph-state-title">{{ $t('graphView.states.filterEmptyTitle') }}</p>
          <p class="graph-state-desc">{{ $t('graphView.states.filterEmptyDesc') }}</p>
          <t-button size="small" variant="outline" data-testid="graph-clear-filters" @click="clearFilters">
            {{ $t('graphView.states.clearFilters') }}
          </t-button>
        </div>

        <div v-if="refreshing" class="graph-refreshing" data-testid="graph-refreshing">
          <t-loading size="small" />
        </div>

        <div class="graph-legend" data-testid="graph-legend" role="group" :aria-label="$t('graphView.legend.title')">
          <span class="graph-legend__item">
            <i class="graph-legend__dot graph-legend__dot--code_file" :style="legendDotStyle('code_file')" />{{ $t('graphView.legend.code_file') }}
          </span>
          <span class="graph-legend__item">
            <i class="graph-legend__dot graph-legend__dot--doc" :style="legendDotStyle('doc')" />{{ $t('graphView.legend.doc') }}
          </span>
          <span class="graph-legend__item">
            <i class="graph-legend__dot graph-legend__dot--doc_section" :style="legendDotStyle('doc_section')" />{{ $t('graphView.legend.doc_section') }}
          </span>
          <span class="graph-legend__sep" />
          <button
            v-for="type in EDGE_LEGEND_TYPES"
            :key="type"
            type="button"
            class="graph-legend__item graph-legend__item--edge"
            :class="{ 'is-active': highlightEdgeTypes.includes(type) }"
            :aria-pressed="highlightEdgeTypes.includes(type)"
            :data-testid="`graph-legend-edge-${type}`"
            @click="onLegendEdgeClick(type)"
          >
            <i class="graph-legend__line" :class="`graph-legend__line--${type}`" :style="legendLineStyle(type)" />
            {{ $t(`graphView.edgeType.${type}`) }}
          </button>
          <span class="graph-legend__sep" />
          <span class="graph-legend__item">
            <i class="graph-legend__dot graph-legend__dot--orphan" />{{ $t('graphView.legend.orphan') }}
          </span>
        </div>
      </div>
    </div>

    <GraphSidePanel
      :visible="selectedId !== null"
      :node="selectedNode"
      :detail="detail"
      :loading="detailLoading"
      :error="detailError"
      :relations="selectedRelations"
      :relation-total="selectedRelationTotal"
      :can-center="selectedId !== null && selectedId !== centerNodeId"
      :node-colors="display.nodeColors"
      :edge-colors="display.edgeColors"
      @update:visible="(v) => { if (!v) onClear() }"
      @open-document="openDocument"
      @center="onCenter"
      @select-neighbor="onSelect"
      @retry="retryNodeDetail"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import PageTopbar from '@/components/layout/PageTopbar.vue'
import { getKnowledgeBaseById } from '@/api/knowledge-base/index'
import {
  getKnowledgeGraph,
  getKnowledgeGraphLocal,
  type GraphEdgeType,
  type GraphLocalDepth,
  type KnowledgeGraphEdge,
  type KnowledgeGraphLocalView,
  type KnowledgeGraphNode,
  type KnowledgeGraphNodeDetail,
  type KnowledgeGraphView,
} from '@/api/knowledge-base/graph'
import { useAuthStore } from '@/stores/auth'
import GraphCanvas from './GraphCanvas.vue'
import GraphToolbar from './GraphToolbar.vue'
import GraphSidePanel from './GraphSidePanel.vue'
import { GraphLayoutClient } from './layoutClient'
import type { LayoutTick } from './layoutMessages'
import {
  GRAPH_NODE_TYPES,
  deriveGraphSeed,
  filterGraph,
  graphQueryParams,
  isDefaultServerFilters,
  nextSearchMatch,
  searchMatchIds,
  sidePanelRelations,
  type GraphFilters,
} from './model'
import {
  loadGraphSettings,
  saveGraphSettings,
  type GraphDisplaySettings,
} from './settings'

defineOptions({ name: 'KnowledgeGraphPage' })

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const authStore = useAuthStore()

const kbId = computed(() => String(route.params.kbId || ''))
const centerNodeId = computed(() =>
  typeof route.query.node_id === 'string' ? route.query.node_id : '',
)
const isLocal = computed(() => !!centerNodeId.value)
const localDepth = ref<GraphLocalDepth>(1)

const pageRoot = ref<HTMLElement | null>(null)
const bodyRef = ref<HTMLElement | null>(null)
const canvasRef = ref<InstanceType<typeof GraphCanvas> | null>(null)
const canvasKey = ref(0)
const kbInfo = ref<{ id: string; name: string } | null>(null)

function storageOrNull(): Storage | null {
  try {
    return typeof localStorage !== 'undefined' ? localStorage : null
  } catch {
    return null
  }
}

const stored = loadGraphSettings(storageOrNull(), authStore.user?.id || '', kbId.value)
const display = reactive<GraphDisplaySettings>({ ...stored.display })
const filters = reactive<GraphFilters>({
  nodeTypes: [...stored.filters.nodeTypes],
  folderPath: stored.filters.folderPath,
  showOrphans: stored.filters.showOrphans,
})

const data = ref<KnowledgeGraphView | KnowledgeGraphLocalView | null>(null)
const loading = ref(true)
const refreshing = ref(false)
const loadError = ref('')
const serverMode = ref(false)
const datasetNodes = ref<KnowledgeGraphNode[]>([])
const datasetEdges = ref<KnowledgeGraphEdge[]>([])
const layoutSettled = ref(false)
const contextLost = ref(false)

const hoveredId = ref<string | null>(null)
const selectedId = ref<string | null>(null)
const highlightEdgeTypes = ref<GraphEdgeType[]>([])
const EDGE_LEGEND_TYPES: GraphEdgeType[] = ['contains', 'imports', 'references']
const searchQuery = ref('')
const searchCurrentId = ref<string | null>(null)

const detail = ref<KnowledgeGraphNodeDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref('')

let loadSeq = 0
let detailSeq = 0
let layoutSeed = 1
let serverFilterTimer: number | null = null
let displayApplyTimer: number | null = null
let layout: GraphLayoutClient | null = null
let resizeObserver: ResizeObserver | null = null
let themeObserver: MutationObserver | null = null
let lastCanvasSize = { width: 0, height: 0 }
let layoutTickCount = 0
let lastTickSettleMs = 0
let applyTotalMs = 0
let applyMaxMs = 0
let dbgFetchDoneAt = 0
let dbgSettledAt = 0
let suppressAutoFitOnSettle = false

const filtered = computed(() => filterGraph(datasetNodes.value, datasetEdges.value, filters))
const visibleNodeIds = computed(() => new Set(filtered.value.nodes.map((node) => node.id)))
const nodesById = computed(() => new Map(datasetNodes.value.map((node) => [node.id, node])))
const searchActive = computed(() => !!searchQuery.value.trim())
const searchIds = computed(() => searchMatchIds(filtered.value.nodes, searchQuery.value))
const searchMatchIdSet = computed(() => new Set(searchIds.value))
const currentMatchIndex = computed(() => {
  if (!searchIds.value.length) return 0
  if (!searchCurrentId.value) return 0
  return Math.max(0, searchIds.value.indexOf(searchCurrentId.value))
})

const effectiveHighlightEdgeTypes = computed(() =>
  highlightEdgeTypes.value.filter((type) => filtered.value.edges.some((edge) => edge.edge_type === type)),
)

const pendingCount = computed(() => data.value?.pending_knowledge_count ?? 0)
const failedCount = computed(() => data.value?.failed_knowledge_count ?? 0)

const showGraphChrome = computed(
  () => !!data.value && data.value.graph_enabled && datasetNodes.value.length > 0 && !loadError.value,
)

const folderOptions = computed(() => {
  const folders = new Set<string>()
  for (const node of datasetNodes.value) {
    if (node.folder_path) folders.add(node.folder_path)
  }
  const options = [{ label: t('graphView.rootFolder'), value: '' }]
  for (const folder of [...folders].sort()) options.push({ label: folder, value: folder })
  return options
})

const selectedNode = computed(() => (selectedId.value ? nodesById.value.get(selectedId.value) ?? null : null))
const selectedRelationsAll = computed(() => {
  if (!selectedId.value) return []
  return sidePanelRelations(selectedId.value, nodesById.value, datasetEdges.value, 1000)
})
const selectedRelations = computed(() => selectedRelationsAll.value.slice(0, 20))
const selectedRelationTotal = computed(() => selectedRelationsAll.value.length)

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
}

function applyStoredSettings() {
  const loaded = loadGraphSettings(storageOrNull(), authStore.user?.id || '', kbId.value)
  Object.assign(display, loaded.display)
  filters.nodeTypes = [...loaded.filters.nodeTypes]
  filters.folderPath = loaded.filters.folderPath
  filters.showOrphans = loaded.filters.showOrphans
}

function sortedById(nodes: KnowledgeGraphNode[]): KnowledgeGraphNode[] {
  return [...nodes].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
}

function syncCanvasState() {
  canvasRef.value?.setState({
    hoverId: hoveredId.value ?? searchCurrentId.value,
    selectedId: selectedId.value,
    centerId: isLocal.value ? centerNodeId.value : null,
    searchActive: searchActive.value,
    searchMatchIds: searchMatchIdSet.value,
    hideUnmatched: display.hideUnmatched,
    edgeTypes: effectiveHighlightEdgeTypes.value,
  })
}

function pushDataset() {
  const canvas = canvasRef.value
  if (!canvas) return
  const nodes = datasetNodes.value
  const edges = datasetEdges.value
  layoutSettled.value = false
  layoutTickCount = 0
  lastTickSettleMs = 0
  applyTotalMs = 0
  applyMaxMs = 0
  layout?.stop()
  // Kick the worker simulation before the synchronous renderer rebuild so the
  // force layout runs on the worker thread while the main thread builds
  // particles/labels; ticks only arrive after this task yields.
  if (layout && nodes.length) {
    const indexById = new Map(nodes.map((node, index) => [node.id, index]))
    const nodeInputs = nodes.map((node) => ({ id: node.id, degree: node.degree }))
    const edgeInputs = edges
      .map((edge) => ({
        source: indexById.get(edge.from_node_id) ?? -1,
        target: indexById.get(edge.to_node_id) ?? -1,
        weight: edge.weight,
      }))
      .filter((edge) => edge.source >= 0 && edge.target >= 0)
    const size = canvas.getSize()
    lastCanvasSize = size
    layout.init(
      nodeInputs,
      edgeInputs,
      Math.max(1, size.width),
      Math.max(1, size.height),
      layoutSeed,
      prefersReducedMotion(),
      nodes.length <= 1500,
    )
  }
  canvas.setVisibility(visibleNodeIds.value)
  canvas.setData(nodes, edges, layoutSeed)
  syncCanvasState()
  canvas.setDisplay({ ...display })
}

function resetSelection() {
  selectedId.value = null
  detail.value = null
  detailError.value = ''
  detailLoading.value = false
  hoveredId.value = null
  searchCurrentId.value = null
  highlightEdgeTypes.value = []
}

function applyLoadedData() {
  const view = data.value
  if (!view) {
    datasetNodes.value = []
    datasetEdges.value = []
    return
  }
  datasetNodes.value = sortedById(view.nodes || [])
  datasetEdges.value = [...(view.edges || [])]
  detailSeq++
  detailError.value = ''
  detailLoading.value = false
  if (isLocal.value) {
    const local = view as KnowledgeGraphLocalView
    if (local.center) {
      selectedId.value = local.center.id
      detail.value = { ...local.center }
    } else {
      selectedId.value = null
      detail.value = null
    }
  } else {
    selectedId.value = null
    detail.value = null
  }
  hoveredId.value = null
  searchCurrentId.value = null
  pushDataset()
}

async function loadGraph() {
  if (!kbId.value) return
  const seq = ++loadSeq
  loading.value = true
  loadError.value = ''
  contextLost.value = false
  layoutSettled.value = false
  resetSelection()
  try {
    dbgSettledAt = 0
    if (isLocal.value) {
      const res: any = await getKnowledgeGraphLocal(kbId.value, centerNodeId.value, localDepth.value)
      dbgFetchDoneAt = performance.now()
      if (seq !== loadSeq) return
      data.value = res?.data ?? null
      serverMode.value = false
    } else {
      const res: any = await getKnowledgeGraph(kbId.value)
      dbgFetchDoneAt = performance.now()
      if (seq !== loadSeq) return
      data.value = res?.data ?? null
      const view = data.value as KnowledgeGraphView | null
      if (view?.truncated) {
        // Truncated dataset: filters must go to the server for full coverage.
        serverMode.value = true
        if (!isDefaultServerFilters(filters)) {
          const filteredRes: any = await getKnowledgeGraph(kbId.value, graphQueryParams(filters))
          dbgFetchDoneAt = performance.now()
          if (seq !== loadSeq) return
          data.value = filteredRes?.data ?? null
        }
      } else {
        serverMode.value = false
      }
    }
    layoutSeed = deriveGraphSeed(kbId.value)
    applyLoadedData()
  } catch (err: any) {
    if (seq !== loadSeq) return
    data.value = null
    datasetNodes.value = []
    datasetEdges.value = []
    loadError.value = err?.message || t('graphView.errors.loadFailed')
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

function scheduleServerRefetch() {
  if (serverFilterTimer) window.clearTimeout(serverFilterTimer)
  serverFilterTimer = window.setTimeout(() => {
    serverFilterTimer = null
    void refetchServerFiltered()
  }, 300)
}

async function refetchServerFiltered() {
  const seq = ++loadSeq
  refreshing.value = true
  loadError.value = ''
  layoutSettled.value = false
  try {
    dbgSettledAt = 0
    const res: any = await getKnowledgeGraph(kbId.value, graphQueryParams(filters))
    dbgFetchDoneAt = performance.now()
    if (seq !== loadSeq) return
    data.value = res?.data ?? null
    applyLoadedData()
  } catch (err: any) {
    if (seq !== loadSeq) return
    loadError.value = err?.message || t('graphView.errors.loadFailed')
  } finally {
    if (seq === loadSeq) refreshing.value = false
  }
}

async function loadKbInfo() {
  kbInfo.value = null
  if (!kbId.value) return
  try {
    const res: any = await getKnowledgeBaseById(kbId.value)
    const kb = res?.data
    if (kb) kbInfo.value = { id: kb.id || kbId.value, name: kb.name || '' }
  } catch {
    // Breadcrumb falls back to the generic "Knowledge Base" label.
  }
}

async function loadNodeDetail(id: string) {
  const seq = ++detailSeq
  detailError.value = ''
  if (isLocal.value && data.value) {
    const local = data.value as KnowledgeGraphLocalView
    if (local.center && local.center.id === id) {
      detail.value = { ...local.center }
      detailLoading.value = false
      return
    }
  }
  detailLoading.value = true
  detail.value = null
  try {
    const res: any = await getKnowledgeGraphLocal(kbId.value, id, 1)
    if (seq !== detailSeq) return
    const center = (res?.data as KnowledgeGraphLocalView | undefined)?.center ?? null
    detail.value = center
    if (!center) detailError.value = t('graphView.errors.nodeDetailMissing')
  } catch (err: any) {
    if (seq !== detailSeq) return
    detailError.value = err?.message || t('graphView.errors.loadFailed')
  } finally {
    if (seq === detailSeq) detailLoading.value = false
  }
}

function retryNodeDetail() {
  if (selectedId.value) void loadNodeDetail(selectedId.value)
}

function onCanvasReady() {
  if (data.value) pushDataset()
}

function onHover(id: string | null) {
  hoveredId.value = id
}

function onSelect(id: string) {
  highlightEdgeTypes.value = []
  selectedId.value = id
  hoveredId.value = null
  void loadNodeDetail(id)
}

function onClear() {
  selectedId.value = null
  detail.value = null
  detailError.value = ''
  detailLoading.value = false
  searchCurrentId.value = null
  hoveredId.value = null
  highlightEdgeTypes.value = []
  detailSeq++
}

function onLegendEdgeClick(type: GraphEdgeType) {
  if (highlightEdgeTypes.value.includes(type)) {
    highlightEdgeTypes.value = highlightEdgeTypes.value.filter((item) => item !== type)
    return
  }
  if (!filtered.value.edges.some((edge) => edge.edge_type === type)) {
    void MessagePlugin.info(t('graphView.legend.noEdges'))
    return
  }
  highlightEdgeTypes.value = [...highlightEdgeTypes.value, type]
}

function legendLineStyle(type: GraphEdgeType): Record<string, string> | undefined {
  const override = display.edgeColors?.[type]
  return override ? { borderTopColor: override } : undefined
}

function openDocument(knowledgeId: string) {
  if (!knowledgeId) return
  void router.push({
    path: `/platform/knowledge-bases/${kbId.value}`,
    query: { knowledge_id: knowledgeId },
  })
}

function onOpen(id: string) {
  const node = nodesById.value.get(id)
  if (node?.knowledge_id) openDocument(node.knowledge_id)
  else void MessagePlugin.warning(t('graphView.errors.noDocument'))
}

function onCenter(id: string) {
  if (!id) return
  void router.replace({ query: { ...route.query, node_id: id } })
}

function openLocalForSelection() {
  if (selectedId.value) onCenter(selectedId.value)
}

function onLocalDepthChange(depth: GraphLocalDepth) {
  if (localDepth.value === depth) return
  localDepth.value = depth
  if (isLocal.value) void loadGraph()
}

function backToGlobal() {
  const { node_id: _omit, ...rest } = route.query
  void router.replace({ query: rest })
}

function onSearchNext() {
  if (!searchIds.value.length) return
  const next = nextSearchMatch(searchIds.value, searchCurrentId.value)
  if (!next) return
  searchCurrentId.value = next
  canvasRef.value?.centerOnNode(next, 0.9)
}

function onFit() {
  canvasRef.value?.fitView()
}

function onRefreshLayout() {
  if (!datasetNodes.value.length) return
  suppressAutoFitOnSettle = false
  layoutSeed = Math.floor(Math.random() * 1_000_000_000) || 1
  layoutSettled.value = false
  layout?.restart(layoutSeed, prefersReducedMotion())
}

function onDragStart(payload: { id: string; x: number; y: number }) {
  suppressAutoFitOnSettle = true
  layout?.pin(payload.id, payload.x, payload.y)
}

function onDragMove(payload: { id: string; x: number; y: number }) {
  layout?.pin(payload.id, payload.x, payload.y)
}

function onDragEnd(payload: { id: string }) {
  layout?.release(payload.id)
}

function onContextLost() {
  contextLost.value = true
}

function onContextRestored() {
  contextLost.value = false
}

function reloadGraph() {
  contextLost.value = false
  canvasKey.value++
  if (!data.value) void loadGraph()
}

function clearFilters() {
  filters.nodeTypes = [...GRAPH_NODE_TYPES]
  filters.folderPath = ''
  filters.showOrphans = true
}

function applyDisplay(next: GraphDisplaySettings) {
  Object.assign(display, next)
}

function legendDotStyle(type: 'code_file' | 'doc' | 'doc_section'): Record<string, string> | undefined {
  const override = display.nodeColors?.[type]
  return override ? { backgroundColor: override } : undefined
}

function goKbDetail() {
  void router.push({ path: `/platform/knowledge-bases/${kbId.value}` })
}

function goEnableGraph() {
  void router.push({
    name: 'knowledgeBaseSettings',
    params: { kbId: kbId.value },
    query: { section: 'advanced' },
  })
}

function onLayoutTick(tick: LayoutTick) {
  const started = performance.now()
  canvasRef.value?.applyPositions(tick.positions, tick.settled)
  const elapsed = performance.now() - started
  layoutTickCount++
  applyTotalMs += elapsed
  if (elapsed > applyMaxMs) applyMaxMs = elapsed
  if (tick.settled) {
    lastTickSettleMs = tick.settleMs
    dbgSettledAt = performance.now()
    layoutSettled.value = true
    if (suppressAutoFitOnSettle) {
      suppressAutoFitOnSettle = false
    } else {
      canvasRef.value?.fitView()
    }
  }
}

watch(visibleNodeIds, (ids) => {
  canvasRef.value?.setVisibility(ids)
})

watch(
  [
    hoveredId,
    selectedId,
    searchCurrentId,
    isLocal,
    centerNodeId,
    searchActive,
    searchMatchIdSet,
    effectiveHighlightEdgeTypes,
    () => display.hideUnmatched,
  ],
  () => syncCanvasState(),
)

watch(
  () => ({ ...display }),
  (next) => {
    if (displayApplyTimer) window.clearTimeout(displayApplyTimer)
    displayApplyTimer = window.setTimeout(() => {
      displayApplyTimer = null
      canvasRef.value?.setDisplay(next)
    }, 120)
  },
  { deep: true },
)

watch(
  [display, filters],
  () => {
    saveGraphSettings(storageOrNull(), authStore.user?.id || '', kbId.value, {
      display: { ...display },
      filters: {
        nodeTypes: [...filters.nodeTypes],
        folderPath: filters.folderPath,
        showOrphans: filters.showOrphans,
      },
    })
  },
  { deep: true },
)

watch(
  () => `${filters.nodeTypes.join(',')}|${filters.folderPath}`,
  (next, prev) => {
    if (next === prev) return
    if (isLocal.value || !serverMode.value) return
    scheduleServerRefetch()
  },
)

watch(searchIds, (ids) => {
  if (!searchActive.value || !ids.length) {
    searchCurrentId.value = null
    return
  }
  if (!searchCurrentId.value || !ids.includes(searchCurrentId.value)) {
    searchCurrentId.value = ids[0] ?? null
  }
})

watch(centerNodeId, () => {
  void loadGraph()
})

watch(isLocal, (local) => {
  if (!local) localDepth.value = 1
})

watch(kbId, () => {
  localDepth.value = 1
  applyStoredSettings()
  void loadKbInfo()
  void loadGraph()
})

declare global {
  interface Window {
    __knowledgeGraphView?: Record<string, unknown>
  }
}

onMounted(() => {
  layout = new GraphLayoutClient({
    onTick: onLayoutTick,
    onError: (message) => {
      console.warn('[graph] layout degraded:', message)
    },
  })
  resizeObserver = new ResizeObserver(() => {
    const canvas = canvasRef.value
    if (!canvas) return
    const size = canvas.getSize()
    if (size.width === lastCanvasSize.width && size.height === lastCanvasSize.height) return
    lastCanvasSize = size
    layout?.resize(Math.max(1, size.width), Math.max(1, size.height))
  })
  if (bodyRef.value) resizeObserver.observe(bodyRef.value)
  themeObserver = new MutationObserver(() => canvasRef.value?.applyTheme())
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['theme-mode'] })
  window.__knowledgeGraphView = {
    reload: () => loadGraph(),
    fit: onFit,
    refreshLayout: onRefreshLayout,
    reloadCanvas: reloadGraph,
    stats: () => ({
      mode: isLocal.value ? 'local' : 'global',
      localDepth: localDepth.value,
      loading: loading.value,
      refreshing: refreshing.value,
      graphEnabled: data.value?.graph_enabled ?? false,
      nodeCount: datasetNodes.value.length,
      edgeCount: datasetEdges.value.length,
      visibleNodeCount: filtered.value.nodes.length,
      totalNodeCount: data.value?.total_node_count ?? 0,
      totalEdgeCount: data.value?.total_edge_count ?? 0,
      returnedNodeCount: data.value?.returned_node_count ?? 0,
      truncated: !!data.value?.truncated,
      pending: pendingCount.value,
      failed: failedCount.value,
      layoutSettled: layoutSettled.value,
      layoutTickCount,
      lastTickSettleMs,
      applyTotalMs,
      applyMaxMs,
      settledAfterFetchMs: dbgSettledAt && dbgFetchDoneAt ? dbgSettledAt - dbgFetchDoneAt : 0,
      renderMetrics: canvasRef.value?.getMetrics?.() ?? null,
      camera: canvasRef.value?.getCamera?.() ?? null,
      seed: layoutSeed,
      searchMatches: searchIds.value.length,
      selectedNodeId: selectedId.value,
      serverMode: serverMode.value,
      contextLost: contextLost.value,
      filters: {
        nodeTypes: [...filters.nodeTypes],
        folderPath: filters.folderPath,
        showOrphans: filters.showOrphans,
      },
      settings: {
        arrows: display.arrows,
        labelFade: display.labelFade,
        nodeSizeMode: display.nodeSizeMode,
        edgeThicknessByWeight: display.edgeThicknessByWeight,
        hideUnmatched: display.hideUnmatched,
        nodeColors: { ...display.nodeColors },
        edgeColors: { ...display.edgeColors },
      },
      highlightEdgeTypes: [...effectiveHighlightEdgeTypes.value],
    }),
    nodePosition: (id: string) => canvasRef.value?.nodePosition(id) ?? null,
    centerOnNode: (id: string) => canvasRef.value?.centerOnNode(id, 1),
    focusCanvas: () => canvasRef.value?.focusCanvas(),
    viewportCenter: () => canvasRef.value?.viewportCenter() ?? null,
  }
  layout.prewarm()
  void loadKbInfo()
  void loadGraph()
})

onBeforeUnmount(() => {
  loadSeq++
  detailSeq++
  if (serverFilterTimer) window.clearTimeout(serverFilterTimer)
  if (displayApplyTimer) window.clearTimeout(displayApplyTimer)
  layout?.destroy()
  layout = null
  resizeObserver?.disconnect()
  resizeObserver = null
  themeObserver?.disconnect()
  themeObserver = null
  delete window.__knowledgeGraphView
})
</script>

<style scoped>
.kb-graph-page {
  --graph-node-code: #0f4a85;
  --graph-node-doc: #5e6ad2;
  --graph-node-section: #8f9a94;
  --graph-edge-contains: #a9a397;
  --graph-edge-imports: #5f8792;
  --graph-edge-references: #b08966;
  --graph-label-fg: #3a352d;
  --graph-label-muted: #6b655b;
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  min-width: 0;
}

:global(html[theme-mode='dark'] .kb-graph-page) {
  --graph-node-code: #74b9ff;
  --graph-node-doc: #828fff;
  --graph-node-section: #9aa39c;
  --graph-edge-contains: #7a7266;
  --graph-edge-imports: #8fb3bd;
  --graph-edge-references: #c2a184;
  --graph-label-fg: #d7d0c4;
  --graph-label-muted: #978e80;
}



.graph-breadcrumb {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  min-width: 0;
}

.graph-back-global {
  flex: none;
  margin-left: 2px;
}

.graph-breadcrumb-link {
  padding: 0;
  border: none;
  background: none;
  color: var(--td-text-color-secondary);
  font: inherit;
  font-weight: 500;
  cursor: pointer;
}

.graph-breadcrumb-link:hover {
  color: var(--w-page-accent, #07c05f);
}

.graph-breadcrumb-sep {
  color: var(--td-text-color-placeholder);
}

.graph-breadcrumb-title {
  white-space: nowrap;
}

.graph-local-badge {
  padding: 1px 8px;
  font-size: 12px;
  font-weight: 400;
  border-radius: 4px;
  border: 1px solid var(--w-hairline, #e6e1d7);
  color: var(--td-text-color-secondary);
}

.graph-body {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.graph-canvas-wrap {
  position: relative;
  flex: 1;
  min-height: 0;
}

.graph-state-card {
  margin: auto;
  max-width: 460px;
  padding: 28px 32px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  text-align: center;
  background: var(--td-bg-color-container);
  border: 1px solid var(--w-hairline, #e6e1d7);
  border-radius: var(--w-card-radius, 4px);
}

.graph-state-card--overlay {
  position: absolute;
  inset: 50% auto auto 50%;
  transform: translate(-50%, -50%);
  z-index: 3;
  background: color-mix(in srgb, var(--td-bg-color-container) 92%, transparent);
}

.graph-state-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.graph-state-desc {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--td-text-color-secondary);
}

.graph-state-actions {
  display: flex;
  gap: 8px;
  margin-top: 4px;
}

.graph-banner {
  position: absolute;
  top: 10px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 12px;
  font-size: 12px;
  border-radius: 4px;
  border: 1px solid var(--w-hairline, #e6e1d7);
  background: var(--td-bg-color-container);
  color: var(--td-text-color-secondary);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}

.graph-banner--error {
  border-color: color-mix(in srgb, var(--td-error-color) 45%, transparent);
  color: var(--td-error-color);
  border-radius: 4px;
}

.graph-refreshing {
  position: absolute;
  top: 10px;
  right: 12px;
  z-index: 2;
}

.graph-legend {
  position: absolute;
  left: 16px;
  bottom: 12px;
  z-index: 2;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  max-width: calc(100% - 32px);
  padding: 6px 10px;
  font-size: 12px;
  line-height: 16px;
  color: var(--td-text-color-secondary);
  background: color-mix(in srgb, var(--td-bg-color-container) 88%, transparent);
  border: 1px solid var(--w-hairline, #e6e1d7);
  border-radius: 4px;
  pointer-events: none;
}

.graph-legend__item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.graph-legend__item--edge {
  pointer-events: auto;
  padding: 1px 6px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  color: inherit;
  font: inherit;
  line-height: 16px;
  cursor: pointer;
}

.graph-legend__item--edge:hover {
  background: var(--td-bg-color-container-hover);
}

.graph-legend__item--edge.is-active {
  background: var(--w-page-accent-soft, #e9f8ec);
  border-color: var(--w-page-accent-line, #9adfb9);
  color: var(--td-text-color-primary);
}

.graph-legend__item--edge:focus-visible {
  outline: 2px solid var(--w-page-accent, var(--td-brand-color));
  outline-offset: 1px;
}

.graph-legend__dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  flex: none;
}

.graph-legend__dot--code_file {
  background: var(--graph-node-code, #0f4a85);
}

.graph-legend__dot--doc {
  background: var(--graph-node-doc, #5e6ad2);
}

.graph-legend__dot--doc_section {
  background: var(--graph-node-section, #8f9a94);
}

.graph-legend__dot--orphan {
  width: 5px;
  height: 5px;
  margin: 0 2px;
  background: var(--graph-node-section, #8f9a94);
}

.graph-legend__line {
  width: 16px;
  height: 0;
  border-top: 2px solid var(--graph-edge-references, #b08966);
  flex: none;
}

.graph-legend__line--contains {
  border-color: var(--graph-edge-contains, #a9a397);
}

.graph-legend__line--imports {
  border-color: var(--graph-edge-imports, #5f8792);
}

.graph-legend__line--references {
  border-color: var(--graph-edge-references, #b08966);
}

.graph-legend__sep {
  width: 1px;
  height: 12px;
  background: var(--w-hairline, #e6e1d7);
}
</style>
