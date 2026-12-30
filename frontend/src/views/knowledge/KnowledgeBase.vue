<script setup lang="ts">
import { ref, onMounted, onUnmounted, watch, reactive, computed, nextTick } from "vue";
import { DialogPlugin, MessagePlugin } from "tdesign-vue-next";
import DocContent from "@/components/doc-content.vue";
import useKnowledgeBase from '@/hooks/useKnowledgeBase';
import { useRoute, useRouter } from 'vue-router';
import EmptyKnowledge from '@/components/empty-knowledge.vue';
import ContextualGuide from '@/components/ContextualGuide.vue';
import KBInfoPopover from '@/components/KBInfoPopover.vue';
import PageTopbar from '@/components/layout/PageTopbar.vue';
import MagicBorderBeam from '@/components/magicui/MagicBorderBeam.vue';
import MagicShinyText from '@/components/magicui/MagicShinyText.vue';
import KBSwitcherDropdown from '@/components/KBSwitcherDropdown.vue';
import { getSessionsList, createSessions, generateSessionsTitle } from "@/api/chat/index";
import { useMenuStore } from '@/stores/menu';
import { useUIStore } from '@/stores/ui';
import { useAuthStore } from '@/stores/auth';
import { useChatResourcesStore } from '@/stores/chatResources';
import { useEditorResourcesStore } from '@/stores/editorResources';
import KnowledgeBaseEditorModal from './KnowledgeBaseEditorModal.vue';
import CodeSourceDialog from './components/CodeSourceDialog.vue';
const usemenuStore = useMenuStore();
const uiStore = useUIStore();
const authStore = useAuthStore();
const chatResources = useChatResourcesStore();
const editorResources = useEditorResourcesStore();
const router = useRouter();
import {
  batchQueryKnowledge,
  listKnowledgeTags,
  updateKnowledgeTagBatch,
  uploadKnowledgeFile,
  uploadKnowledgeArchive,
  uploadKnowledgeFolder,
  createKnowledgeFromURL,
  reparseKnowledge,
  cancelKnowledgeParse,
  batchDeleteKnowledge,
  delKnowledgeDetails,
  batchReparseKnowledge,
  clearKnowledgeBase,
  getKnowledgeSpans,
  getKnowledgeDetails,
  listKnowledgeFolders,
  createKnowledgeFolder,
  updateKnowledgeFolder,
  deleteKnowledgeFolder,
  moveKnowledgeToFolder,
  downKnowledgeDetails,
  listKnowledgeFiles,
  updateKnowledgeLifecycle,
  triggerEngineSync,
  type KnowledgeFolderTree,
} from "@/api/knowledge-base/index";
import { listKnowledgeTrash, restoreKnowledgeTrash, purgeKnowledgeTrash, type KnowledgeTrashItem } from '@/api/knowledge-base/trash';
import { waitForKnowledgeDeletion } from '@/utils/knowledgeDeletion';
import { knowledgeSpansPayloadHasTrace } from '@/utils/knowledgeTrace';
import DocumentListView from './components/DocumentListView.vue';
import DocumentCardView from './components/DocumentCardView.vue';
import DocumentBoardView from './components/DocumentBoardView.vue';
import DocumentBatchBar from './components/DocumentBatchBar.vue';
import KbUploadSourceDropdown from './components/KbUploadSourceDropdown.vue';
import KbFolderTree from './components/KbFolderTree.vue';
import TagEditDialog from './components/TagEditDialog.vue';
import BatchTagDialog from './components/BatchTagDialog.vue';
import KbTagManageDrawer from './components/KbTagManageDrawer.vue';
import type { KnowledgeProcessOverrides } from '@/types/knowledgeProcess';
import { useUploadConfirmStore, type UploadConfirmResult } from '@/stores/uploadConfirm';
import GazeBrowser from './gaze/GazeBrowser.vue';
import { getGazeStats } from '@/api/gaze';
import {
  isKnowledgeParseInFlight,
  knowledgeNeedsStatusPolling,
  shouldRefreshGazeStatusAfterKnowledgePoll,
} from './gazeStatusRefresh';
import { listMoveTargets, moveKnowledge, getKnowledgeMoveProgress } from '@/api/knowledge-base';
import { resolveKnowledgeDownloadFileName } from './knowledgeDownloadFileName';
import {
  buildUploadFileName,
  canMoveFolderTo,
  childFolders,
  folderBreadcrumbs as buildFolderBreadcrumbs,
  folderIdForPath,
  folderPathExists as folderExistsInTree,
  isFilteringDocuments,
  isFolderUpload,
  ROOT_FOLDER_PATH,
} from './folderTree';
import { useI18n } from 'vue-i18n';
import { useMarqueeSelect } from '@/hooks/useMarqueeSelect';
import type { ParserEngineInfo } from '@/api/system';
const route = useRoute();
const { t } = useI18n();
const kbId = computed(() => (route.params as any).kbId as string || '');
const kbInfo = ref<any>(null);
const codeSourceVisible = ref(false);
const trashVisible = ref(false);
const trashLoading = ref(false);
const trashItems = ref<KnowledgeTrashItem[]>([]);
const trashTotal = ref(0);
const trashPage = ref(1);
const TRASH_PAGE_SIZE = 10;
const engineSyncing = ref(false);
const uploadSourceRef = ref<InstanceType<typeof KbUploadSourceDropdown> | null>(null);
const uploading = ref(false);
const kbLoading = ref(false);
const docListLoading = ref(true);
const isFAQ = computed(() => (kbInfo.value?.type || '') === 'faq');
const isGaze = computed(() => !!kbInfo.value?.indexing_strategy?.gaze_enabled);
const validTabs = ['documents', 'gaze', 'graph'] as const
type KbTab = typeof validTabs[number]
const initTab = validTabs.includes(route.query.tab as any) ? (route.query.tab as KbTab) : 'documents'
const activeKbTab = ref<KbTab>(initTab);

// Gaze 状态用于面包屑上的索引中指示。父组件自行拉取，避免依赖 GazeBrowser 挂载状态
// （用户切到"文档" tab 时 GazeBrowser 会卸载，这里仍需持续反映后台索引进度）。
const gazeStatus = ref<{ pendingTasks: number; isActive: boolean; pendingIssues: number }>({
  pendingTasks: 0,
  isActive: false,
  pendingIssues: 0,
})
const gazeIsIndexing = computed(() => gazeStatus.value.isActive || gazeStatus.value.pendingTasks > 0)
const gazeIndexingTip = computed(() => {
  if (!gazeIsIndexing.value) return ''
  return t('knowledgeEditor.gazeBrowser.queueStatus', { count: gazeStatus.value.pendingTasks || 0 })
})
const onGazeStatusChange = (payload: { pendingTasks: number; isActive: boolean; pendingIssues: number }) => {
  gazeStatus.value = payload
}
const onViewGazeInGraph = async (slug: string) => {
  // Write tab+slug first so the activeKbTab watcher's later replace
  // (which spreads route.query) preserves slug instead of clobbering it.
  await router.replace({ query: { ...route.query, tab: 'graph', slug } })
  activeKbTab.value = 'graph'
}

let gazeStatusTimer: ReturnType<typeof setInterval> | null = null
let gazeStatusProbeTimers: Array<ReturnType<typeof setTimeout>> = []
const stopGazeStatusPolling = () => {
  if (gazeStatusTimer) {
    clearInterval(gazeStatusTimer)
    gazeStatusTimer = null
  }
}
const clearGazeStatusProbes = () => {
  gazeStatusProbeTimers.forEach(t => clearTimeout(t))
  gazeStatusProbeTimers = []
}
const fetchGazeStatusOnce = async () => {
  if (!kbId.value || !isGaze.value) return
  try {
    const res: any = await getGazeStats(kbId.value)
    const data = res?.data || res
    if (!data) return
    gazeStatus.value = {
      pendingTasks: data.pending_tasks || 0,
      isActive: !!data.is_active,
      pendingIssues: data.pending_issues || 0,
    }
    // 活跃时轮询，空闲时停掉定时器，避免无谓请求
    if (gazeIsIndexing.value) {
      if (!gazeStatusTimer) {
        gazeStatusTimer = setInterval(fetchGazeStatusOnce, 5000)
      }
    } else {
      stopGazeStatusPolling()
    }
  } catch (_) { /* ignore */ }
}
// 用户刚触发了一个上传 / reparse / URL 导入之类的动作后，后台通常要过
// 一小段时间才会把 gaze 任务真正塞进队列；如果这时空闲轮询刚好停了，
// 面包屑的"索引中"会延迟很久才亮起。所以这里安排几次退避重试，
// 主动把面包屑的 loading 尽快点亮，一旦探测到任务就会走正常的 5s 轮询。
const scheduleGazeStatusProbes = () => {
  if (!kbId.value || !isGaze.value) return
  clearGazeStatusProbes()
  const delays = [500, 2000, 5000, 10000]
  delays.forEach(delay => {
    const timer = setTimeout(() => { fetchGazeStatusOnce() }, delay)
    gazeStatusProbeTimers.push(timer)
  })
}
watch([kbId, isGaze], ([newKbId, newIsGaze]) => {
  stopGazeStatusPolling()
  clearGazeStatusProbes()
  gazeStatus.value = { pendingTasks: 0, isActive: false, pendingIssues: 0 }
  if (newKbId && newIsGaze) {
    fetchGazeStatusOnce()
  }
}, { immediate: true })
onUnmounted(() => {
  stopGazeStatusPolling()
  clearGazeStatusProbes()
})
const missingStorageEngine = computed(() => {
  if (!kbInfo.value || isFAQ.value) return false
  // storage_backend_id is authoritative; storage_provider_config.provider is a
  // compatibility projection for older clients. Either being present means the
  // KB has a bound storage instance and uploads should not be blocked.
  if (kbInfo.value.storage_backend_id) return false
  const spc = kbInfo.value.storage_provider_config
  return !spc || !spc.provider
})
const parserEngines = computed<ParserEngineInfo[]>(() => editorResources.parserEngines);

const supportedFileTypes = computed<Set<string>>(() => {
  // Markdown zip import is handled by the app itself and does not depend on a
  // parser engine, so it stays available even before the engine list loads.
  const available = new Set<string>(['zip'])
  const engines = parserEngines.value
  if (!engines.length) return available

  const rules: { file_types: string[]; engine: string }[] =
    kbInfo.value?.chunking_config?.parser_engine_rules || []

  const ruleMap = new Map<string, string>()
  for (const r of rules) {
    for (const ft of r.file_types) ruleMap.set(ft, r.engine)
  }

  const availableEngineNames = new Set(
    engines.filter(e => e.Available !== false).map(e => e.Name)
  )

  for (const engine of engines) {
    for (const ft of engine.FileTypes || []) {
      if (available.has(ft)) continue

      const explicitEngine = ruleMap.get(ft)
      if (explicitEngine) {
        if (availableEngineNames.has(explicitEngine)) available.add(ft)
      } else {
        if (engine.Available !== false) available.add(ft)
      }
    }
  }
  return available
})

const acceptFileTypes = computed(() =>
  [...supportedFileTypes.value].map(t => '.' + t).join(',')
)

const unsupportedFileTypes = computed<string[]>(() => {
  const engines = parserEngines.value
  if (!engines.length) return []

  const allTypes = new Set<string>()
  for (const engine of engines) {
    for (const ft of engine.FileTypes || []) allTypes.add(ft)
  }

  const supported = supportedFileTypes.value
  return [...allTypes].filter(ft => !supported.has(ft)).sort()
})

const goToParserSettings = () => {
  if (kbId.value) {
    router.push({
      name: 'knowledgeBaseSettings',
      params: { kbId: kbId.value },
      query: { section: 'parser' },
    })
  }
}

const knowledgeList = ref<Array<{ id: string; name: string; type?: string }>>([]);
let { cardList, total, moreIndex, details, getKnowled, openMore, onVisibleChange: _onVisibleChange, getCardDetails, getfDetails } = useKnowledgeBase(kbId.value)

const showKbDetailContextualGuide = computed(() => {
  return Boolean(kbId.value)
    && !isFAQ.value
    && !docListLoading.value
    && cardList.value.length === 0;
});

const onVisibleChange = (visible: boolean) => {
  _onVisibleChange(visible);
  if (!visible) {
    moveMenuMode.value = 'normal';
  }
};

/** Per-knowledge cache: whether /spans has a real trace (see knowledgeSpansPayloadHasTrace). */
const traceAvailableById = reactive<Record<string, boolean>>({});
const traceProbeInflight = new Set<string>();

function clearTraceAvailabilityCache() {
  for (const key of Object.keys(traceAvailableById)) {
    delete traceAvailableById[key];
  }
  traceProbeInflight.clear();
}

// Parse phases where the backend pipeline is still actively running
// (primary parse OR post-process fan-out). Trace data exists and the
// UI should treat the row as "in flight" rather than terminal.
function isParseInFlight(status?: string): boolean {
  return isKnowledgeParseInFlight(status);
}

function isTraceMenuVisible(item: KnowledgeCard): boolean {
  if (!item?.id) return false;
  if (isParseInFlight(item.parse_status)) {
    return true;
  }
  return traceAvailableById[item.id] === true;
}

async function probeTraceAvailable(item: KnowledgeCard) {
  const id = item.id;
  if (!id || traceProbeInflight.has(id)) return;
  if (isParseInFlight(item.parse_status)) {
    traceAvailableById[id] = true;
    return;
  }
  if (Object.prototype.hasOwnProperty.call(traceAvailableById, id)) return;
  traceProbeInflight.add(id);
  try {
    const res: any = await getKnowledgeSpans(id);
    traceAvailableById[id] = !!(res?.success && knowledgeSpansPayloadHasTrace(res.data));
  } catch {
    traceAvailableById[id] = false;
  } finally {
    traceProbeInflight.delete(id);
  }
}

const onCardMoreVisibleChange = (visible: boolean, item: KnowledgeCard) => {
  onVisibleChange(visible);
  if (visible) {
    probeTraceAvailable(item);
  }
};
let isCardDetails = ref(false);
const docInitialTab = ref<'content' | 'collab' | 'versions'>('content');
let timeout: ReturnType<typeof setTimeout> | null = null;
let knowledgeScroll = ref()
let page = 1;
let pageSize = 35;
let scrollLoading = false;
const resetPage = () => { page = 1; scrollLoading = false; };

// Header "more" menu: clear knowledge base (async move-to-trash)
const kbMoreVisible = ref(false);
const clearingKnowledge = ref(false);
let clearPollTimer: ReturnType<typeof setInterval> | null = null;
let clearPollAttempts = 0;
let clearPollGeneration = 0;

function stopClearPoll() {
  if (clearPollTimer) clearInterval(clearPollTimer);
  clearPollTimer = null;
  clearPollAttempts = 0;
}

function startClearPoll(targetKbId: string, generation: number) {
  stopClearPoll();
  clearPollTimer = setInterval(async () => {
    if (generation !== clearPollGeneration || kbId.value !== targetKbId) {
      stopClearPoll();
      return;
    }
    clearPollAttempts += 1;
    try {
      const res: any = await listKnowledgeFiles(targetKbId, { page: 1, page_size: 1 });
      const total = Number(res?.total ?? (Array.isArray(res?.data) ? res.data.length : 0));
      if (total === 0) {
        stopClearPoll();
        clearingKnowledge.value = false;
        MessagePlugin.success(t('knowledgeBase.clearKbSuccess'));
        await loadKnowledgeFiles(targetKbId);
        await loadFolderTree(targetKbId);
        return;
      }
    } catch {
      /* transient poll failure: keep trying */
    }
    if (clearPollAttempts >= 50) {
      stopClearPoll();
      clearingKnowledge.value = false;
      MessagePlugin.warning(t('knowledgeBase.clearKbTimeout'));
      await loadKnowledgeFiles(targetKbId);
      await loadFolderTree(targetKbId);
    }
  }, 1200);
}

function confirmClearKnowledgeBase() {
  kbMoreVisible.value = false;
  if (!kbId.value || clearingKnowledge.value) return;
  const targetKbId = kbId.value;
  const kbName = kbInfo.value?.name || '';
  const dialog = DialogPlugin.confirm({
    header: t('knowledgeBase.clearKbTitle'),
    body: t('knowledgeBase.clearKbConfirm', { name: kbName }),
    theme: 'danger',
    confirmBtn: t('knowledgeBase.clearKb'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide();
      clearingKnowledge.value = true;
      const generation = ++clearPollGeneration;
      try {
        const res = await clearKnowledgeBase(targetKbId);
        if (generation !== clearPollGeneration) return;
        const count = res?.data?.deleted_count ?? 0;
        if (!count) {
          clearingKnowledge.value = false;
          MessagePlugin.info(t('knowledgeBase.clearKbEmpty'));
          return;
        }
        MessagePlugin.info(t('knowledgeBase.clearKbStarted'));
        selectedIds.value = new Set();
        batchMode.value = false;
        resetPage();
        startClearPoll(targetKbId, generation);
      } catch (error) {
        clearingKnowledge.value = false;
        MessagePlugin.error(error instanceof Error ? error.message : t('knowledgeBase.clearKbFailed'));
      }
    },
  });
}

// Move state — inline in card menu
const moveMenuMode = ref<'normal' | 'targets' | 'confirm'>('normal');
const moveKnowledgeId = ref('');
const moveTargetKbs = ref<any[]>([]);
const moveTargetsLoading = ref(false);
const moveSelectedTargetId = ref('');
const moveSelectedTargetName = ref('');
const moveMode = ref<'reuse_vectors' | 'reparse'>('reuse_vectors');
const moveSubmitting = ref(false);
let movePollTimer: ReturnType<typeof setInterval> | null = null;

// View mode (grid / list / board) — persisted per browser
type DocViewMode = 'grid' | 'list' | 'board';
const VIEW_MODE_KEY = 'gaze.kb.docs.viewMode';
const initViewMode = (): DocViewMode => {
  try {
    const stored = localStorage.getItem(VIEW_MODE_KEY);
    if (stored === 'list' || stored === 'board') return stored;
    return 'grid';
  } catch { return 'grid'; }
};
const viewMode = ref<DocViewMode>(initViewMode());
watch(viewMode, (v) => {
  try { localStorage.setItem(VIEW_MODE_KEY, v); } catch { /* ignore */ }
});
const setListMode = (mode: 'grid' | 'list') => {
  viewMode.value = mode;
};

// Multi-select state — shared between grid and list views.
// Vue 3.5 tracks Set#add/delete natively, so direct mutation is reactive.
const selectedIds = ref<Set<string>>(new Set());
let lastSelectedIndex = -1;
const batchDeleting = ref(false);
const batchReparsing = ref(false);
const batchTagging = ref(false);
const batchTagDialogVisible = ref(false);
const batchTagPreSelectedIds = computed(() => {
  const ids = Array.from(selectedIds.value);
  if (ids.length === 0) return [];
  const cards = ids
    .map((id) => cardList.value.find((c) => c.id === id))
    .filter((c): c is KnowledgeCard => Boolean(c));
  if (cards.length === 0) return [];
  const firstTagIds = new Set((cards[0].tags || []).map((t) => t.id));
  for (let i = 1; i < cards.length; i++) {
    const cur = new Set((cards[i].tags || []).map((t) => t.id));
    for (const tid of firstTagIds) {
      if (!cur.has(tid)) firstTagIds.delete(tid);
    }
  }
  return Array.from(firstTagIds);
});
// IDs submitted for async batch reparse; hold optimistic pending until the worker updates DB.
const pendingReparseAck = ref<Set<string>>(new Set());

const applyOptimisticBatchReparse = (ids: string[]) => {
  const idSet = new Set(ids);
  for (const card of cardList.value) {
    if (!idSet.has(card.id)) continue;
    pendingReparseAck.value.add(card.id);
    card.parse_status = 'pending';
    card.summary_status = undefined;
    card.description = '';
    delete traceAvailableById[card.id];
    traceAvailableById[card.id] = true;
  }
};

const syncReparseAckFromServer = (ids: string[]) => {
  for (const id of ids) {
    if (!pendingReparseAck.value.has(id)) continue;
    const card = cardList.value.find((c) => c.id === id);
    if (card && isParseInFlight(card.parse_status)) {
      pendingReparseAck.value.delete(id);
    }
  }
};

const awaitBatchReparseReflection = async (ids: string[]) => {
  const maxPolls = 30;
  const delayMs = 400;
  for (let i = 0; i < maxPolls && pendingReparseAck.value.size > 0; i++) {
    await loadKnowledgeFiles(kbId.value);
    syncReparseAckFromServer(ids);
    applyOptimisticBatchReparse(Array.from(pendingReparseAck.value));
    await new Promise<void>((r) => setTimeout(r, delayMs));
  }
  pendingReparseAck.value.clear();
};

const confirmBatchReparse = async () => {
  if (batchReparsing.value || batchDeleting.value || selectedIds.value.size === 0) return;
  const allIds = Array.from(selectedIds.value);
  const ids = allIds.filter((id) => {
    const item = cardList.value.find((c) => c.id === id);
    return !item || !isParseInFlight(item.parse_status);
  });
  const skipped = allIds.length - ids.length;
  if (ids.length === 0) {
    MessagePlugin.info(t('knowledgeBase.rebuildInProgress'));
    return;
  }
  if (skipped > 0) {
    MessagePlugin.warning(t('knowledgeBase.batchReparseSkippedInFlight', { count: skipped }));
  }
  batchReparsing.value = true;
  try {
    const res: any = await batchReparseKnowledge(kbId.value, ids);
    if (res?.success) {
      MessagePlugin.success(t('knowledgeBase.batchReparseSuccess', { count: ids.length }));
      applyOptimisticBatchReparse(ids);
      clearSelection();
      batchMode.value = false;
      scheduleGazeStatusProbes();
      void awaitBatchReparseReflection(ids);
    } else {
      MessagePlugin.error(res?.message || t('knowledgeBase.batchReparseFailed'));
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('knowledgeBase.batchReparseFailed'));
  } finally {
    batchReparsing.value = false;
  }
};

const tagFilterPanelVisible = ref(false);
const tagFilterTriggerHover = ref(false);
const tagFilterCleared = ref(false);
const tagManageDrawerVisible = ref(false);

const showTagFilterClear = computed(
  () => selectedTagIds.value.length > 0 && tagFilterTriggerHover.value,
);

const isTagFilterPlaceholder = computed(
  () => selectedTagIds.value.length === 0 && tagFilterCleared.value,
);

const selectedTagIds = ref<string[]>([]);
const tagList = ref<any[]>([]);
const tagLoading = ref(false);
const tagSearchQuery = ref('');
const TAG_PAGE_SIZE = 50;
const tagPage = ref(1);
const tagHasMore = ref(false);
const tagLoadingMore = ref(false);
const tagTotal = ref(0);
let tagSearchDebounce: number | null = null;
let docSearchDebounce: number | null = null;
const docSearchKeyword = ref('');
const selectedFileType = ref('');
const FILE_TYPE_PREFERRED_ORDER = ['pdf', 'docx', 'xlsx', 'txt', 'md'];
const fileTypeOptions = computed(() => {
  const types = [...supportedFileTypes.value]
    .filter(type => !['zip', 'url', 'manual'].includes(type))
    .sort((a, b) => {
      const ai = FILE_TYPE_PREFERRED_ORDER.indexOf(a);
      const bi = FILE_TYPE_PREFERRED_ORDER.indexOf(b);
      if (ai !== -1 && bi !== -1) return ai - bi;
      if (ai !== -1) return -1;
      if (bi !== -1) return 1;
      return a.localeCompare(b);
    });
  return [
    { label: t('knowledgeBase.allFileTypes'), value: '' },
    ...types.map(value => ({
      label: value === 'markdown' ? 'Markdown' : value.toUpperCase(),
      value,
    })),
    { label: 'URL', value: 'url' },
    { label: t('knowledgeBase.typeManual'), value: 'manual' },
  ];
});
// UI 状态桶(4 态): 后端 7 态聚合,deleting 后端默认排除。
// 手动内容草稿(draft)归入「处理中」桶。
type UiStatusBucket = 'processing' | 'completed' | 'failed' | 'cancelled';
const UI_STATUS_ORDER: UiStatusBucket[] = ['processing', 'completed', 'failed', 'cancelled'];
const UI_STATUS_BACKEND: Record<UiStatusBucket, string[]> = {
  processing: ['pending', 'processing', 'finalizing', 'draft'],
  completed: ['completed'],
  failed: ['failed'],
  cancelled: ['cancelled'],
};
const uiStatusChipLabel = (key: string) => {
  const map: Record<string, string> = {
    processing: t('knowledgeBase.statusChipProcessing'),
    completed: t('knowledgeBase.statusChipCompleted'),
    failed: t('knowledgeBase.statusChipFailed'),
    cancelled: t('knowledgeBase.statusChipCancelled'),
  };
  return map[key] || key;
};
// 细分态文案(tooltip 用,后端原始值)
const parseStatusDetailLabel = (status: string) => {
  const map: Record<string, string> = {
    pending: t('knowledgeBase.parseStatusPending'),
    processing: t('knowledgeBase.parseStatusProcessing'),
    finalizing: t('knowledgeBase.parseStatusFinalizing'),
    draft: t('knowledgeBase.parseStatusDraft'),
  };
  return map[status] || '';
};
const selectedUiStatuses = ref<UiStatusBucket[]>([]);
// 状态下拉弹层(仿「全部标签」交互): 触发按钮 + 复选面板,不在输入框堆标签
const statusFilterPanelVisible = ref(false);
const toggleUiStatus = (key: UiStatusBucket, checked: boolean) => {
  const idx = selectedUiStatuses.value.indexOf(key);
  if (checked && idx < 0) {
    selectedUiStatuses.value.push(key);
  } else if (!checked && idx >= 0) {
    selectedUiStatuses.value.splice(idx, 1);
  }
};
const activeStatusFilterLabel = computed(() => {
  if (selectedUiStatuses.value.length === 0) {
    return t('knowledgeBase.allParseStatuses');
  }
  return selectedUiStatuses.value.map((k) => uiStatusChipLabel(k)).join('、');
});
// 选中桶展开为后端状态,逗号分隔传给 parse_status(空 = 全部)
const parseStatusFilterValue = computed(() =>
  selectedUiStatuses.value.flatMap((k) => UI_STATUS_BACKEND[k]).join(','),
);
const selectedSource = ref('');
// Source filter combines ingestion channels and the "manual"/"url" virtual
// sources that the backend routes onto the `type` column.
const sourceOptions = computed(() => [
  { label: t('knowledgeBase.allSources'), value: '' },
  { label: t('knowledgeBase.sourceUpload'), value: 'web' },
  { label: t('knowledgeBase.sourceUrl'), value: 'url' },
  { label: t('knowledgeBase.sourceManual'), value: 'manual' },
  { label: t('knowledgeBase.sourceApi'), value: 'api' },
]);
// Date range as [start, end] in "YYYY-MM-DD" form (t-date-range-picker default).
const updatedTimeRange = ref<string[]>([]);
// Disable any date after today so users cannot filter into the future.
const disableFutureDate = { after: new Date(new Date().setHours(23, 59, 59, 999)) };

// ── Folder tree (documents uploaded as a folder keep their relative path) ──
const FOLDER_TREE_COLLAPSED_KEY = 'gaze.kbFolderTreeCollapsed';
const readStoredFlag = (key: string, fallback = false) => {
  try {
    const raw = localStorage.getItem(key);
    return raw === null ? fallback : raw === 'true';
  } catch {
    return fallback;
  }
};
const writeStoredFlag = (key: string, value: boolean) => {
  try {
    localStorage.setItem(key, String(value));
  } catch {
    // Private-mode storage failures must not break navigation.
  }
};
const folderTree = ref<KnowledgeFolderTree | null>(null);
const folderTreeLoading = ref(false);
const dialogHostRef = ref<HTMLElement | null>(null);
const attachToDetail = () => dialogHostRef.value || document.body;
// The folder being browsed; ROOT_FOLDER_PATH ('') is the knowledge base top
// level, a real node of the tree rather than a separate mode.
const selectedFolderPath = ref<string>(ROOT_FOLDER_PATH);
const folderCreateVisible = ref(false);
const folderCreateParentId = ref('');
const folderCreateParentPath = ref(ROOT_FOLDER_PATH);
const folderCreateName = ref('');
const folderCreating = ref(false);
const folderMoveVisible = ref(false);
const folderMoveTarget = ref<{ id: string; path: string; name: string } | null>(null);
const folderMoveParentId = ref('');
const folderMoving = ref(false);
const folderTreeCollapsed = ref(readStoredFlag(FOLDER_TREE_COLLAPSED_KEY));
const hasFolders = computed(() => (folderTree.value?.folders?.length ?? 0) > 0);
// 单 owner 版非 FAQ 知识库始终展示文件夹栏。
const showFolderTree = computed(() => !isFAQ.value);
// Browsing lists one folder's own contents; filtering searches its whole
// subtree. There is no mode switch: the list follows what the user is doing.
const isFiltering = computed(() =>
  isFilteringDocuments({
    keyword: docSearchKeyword.value,
    tagIds: selectedTagIds.value,
    fileType: selectedFileType.value,
    parseStatus: parseStatusFilterValue.value,
    source: selectedSource.value,
    timeRange: updatedTimeRange.value,
  }),
);
// Sub-folder entries shown at the top of the list while browsing. Search results
// are flat, so they are dropped as soon as a filter is active. When the sidebar
// tree is open it already lists the same folders, so skip the duplicate rows.
const currentChildFolders = computed(() => {
  if (isFiltering.value) return [];
  if (showFolderTree.value && !folderTreeCollapsed.value) return [];
  return childFolders(folderTree.value, selectedFolderPath.value);
});
// A row's folder is worth showing only when the list can span folders.
const showDocumentFolderPath = computed(() => hasFolders.value && isFiltering.value);
const folderBreadcrumbs = computed(() => buildFolderBreadcrumbs(selectedFolderPath.value));
const selectedFolderId = computed(() => folderIdForPath(folderTree.value, selectedFolderPath.value));

const folderMoveParentOptions = computed(() => {
  const target = folderMoveTarget.value;
  const options: Array<{ value: string; label: string }> = [];
  if (folderTree.value?.root_folder_id) {
    options.push({
      value: folderTree.value.root_folder_id,
      label: t('knowledgeBase.folderTree.rootRow'),
    });
  }
  const walk = (nodes: KnowledgeFolderTree['folders'], depth: number) => {
    for (const node of nodes) {
      if (!node.id) continue;
      const excluded = target && (
        node.id === target.id ||
        node.path === target.path ||
        node.path.startsWith(`${target.path}/`)
      );
      if (!excluded) {
        options.push({
          value: node.id,
          label: `${'　'.repeat(depth)}${node.name}`,
        });
      }
      walk(node.children || [], depth + 1);
    }
  };
  walk(folderTree.value?.folders || [], 1);
  return options;
});

const filterParams = computed(() => {
  const [start, end] = updatedTimeRange.value || [];
  return {
    tag_ids: selectedTagIds.value.length > 0 ? selectedTagIds.value.join(',') : undefined,
    keyword: docSearchKeyword.value ? docSearchKeyword.value.trim() : undefined,
    file_type: selectedFileType.value || undefined,
    parse_status: parseStatusFilterValue.value || undefined,
    source: selectedSource.value || undefined,
    start_time: start ? `${start} 00:00:00` : undefined,
    end_time: end ? `${end} 23:59:59` : undefined,
    folder_id: selectedFolderId.value || undefined,
    // Searching descends into sub-folders; browsing shows one level, with the
    // sub-folders themselves rendered as entries in the list.
    folder_recursive: isFiltering.value,
  };
});
const tagMap = computed<Record<string, any>>(() => {
  const map: Record<string, any> = {};
  tagList.value.forEach((tag) => {
    map[tag.id] = tag;
  });
  return map;
});
const sidebarCategoryCount = computed(() => tagTotal.value || tagList.value.length);
const sidebarTags = computed(() => {
  const list = tagList.value;
  const selectedIds = selectedTagIds.value;
  if (selectedIds.length === 0) {
    return list;
  }
  const missing = selectedIds
    .filter((id) => !list.some((tag) => tag.id === id))
    .map((id) => tagMap.value[id])
    .filter(Boolean);
  if (missing.length === 0) {
    return list;
  }
  return [...missing, ...list];
});

const activeTagFilterLabel = computed(() => {
  if (selectedTagIds.value.length === 0) {
    return tagFilterCleared.value
      ? t('knowledgeBase.tagFilterPlaceholder')
      : t('knowledgeBase.allTags');
  }
  if (selectedTagIds.value.length === 1) {
    const id = selectedTagIds.value[0];
    return tagMap.value[id]?.name || t('knowledgeBase.allTags');
  }
  return t('knowledgeBase.tagFilterMulti', { count: selectedTagIds.value.length });
});

const activeTagFilterTitle = computed(() => {
  if (selectedTagIds.value.length === 0) {
    return t('knowledgeBase.tagFilterTitle');
  }
  const names = selectedTagIds.value
    .map((id) => tagMap.value[id]?.name)
    .filter(Boolean);
  return names.length > 0 ? names.join('、') : t('knowledgeBase.tagFilterTitle');
});

const isTagFilterActive = (tagId: string) => selectedTagIds.value.includes(tagId);

// 标签编辑弹窗
const tagEditDialogVisible = ref(false);
const tagEditTarget = ref<KnowledgeCard | null>(null);

function openTagEditDialog(item: KnowledgeCard) {
  tagEditTarget.value = item;
  tagEditDialogVisible.value = true;
}

function onTagEditConfirm(tagIds: string[]) {
  if (tagEditTarget.value) {
    handleKnowledgeTagChange(tagEditTarget.value.id, tagIds);
  }
}
const getPageSize = () => {
  const viewportHeight = window.innerHeight || document.documentElement.clientHeight;
  const itemHeight = 148;
  let itemsInView = Math.floor(viewportHeight / itemHeight) * 5;
  pageSize = Math.max(35, itemsInView);
}
getPageSize()
// 直接调用 API 获取知识库文件列表
const getTagName = (tagId?: string | number) => {
  if (!tagId && tagId !== 0) return '';
  const key = String(tagId);
  return tagMap.value[key]?.name || '';
};

const openTrashDialog = () => {
  trashVisible.value = true;
  trashPage.value = 1;
  void loadTrash();
};

const loadTrash = async () => {
  if (!kbId.value) return;
  trashLoading.value = true;
  try {
    const response = await listKnowledgeTrash({ kb_id: kbId.value, page: trashPage.value, page_size: TRASH_PAGE_SIZE });
    trashItems.value = response.data?.items || [];
    trashTotal.value = response.data?.total || 0;
  } catch (error) {
    MessagePlugin.error(error instanceof Error ? error.message : String(error));
  } finally {
    trashLoading.value = false;
  }
};

const trashPageCount = computed(() => Math.max(1, Math.ceil(trashTotal.value / TRASH_PAGE_SIZE)));

const shiftTrashPage = (delta: number) => {
  const next = Math.min(trashPageCount.value, Math.max(1, trashPage.value + delta));
  if (next === trashPage.value) return;
  trashPage.value = next;
  void loadTrash();
};

const handleRestoreTrash = async (item: KnowledgeTrashItem) => {
  try {
    await restoreKnowledgeTrash(item.id);
    MessagePlugin.success(t('knowledgeBase.trash.restored'));
    await loadTrash();
    await loadKnowledgeFiles(kbId.value);
  } catch (error) {
    MessagePlugin.error(error instanceof Error ? error.message : String(error));
  }
};

const handlePurgeTrash = (item: KnowledgeTrashItem) => {
  const dialog = DialogPlugin.confirm({
    header: t('knowledgeBase.trash.purgeTitle'),
    body: t('knowledgeBase.trash.purgeConfirm', { title: item.title }),
    theme: 'danger',
    confirmBtn: t('knowledgeBase.trash.purge'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide();
      try {
        await purgeKnowledgeTrash(item.id);
        MessagePlugin.success(t('knowledgeBase.trash.purged'));
        await loadTrash();
      } catch (error) {
        MessagePlugin.error(error instanceof Error ? error.message : String(error));
      }
    },
  });
};

const loadKnowledgeFiles = (kbIdValue: string): Promise<void> => {
  if (!kbIdValue) return Promise.resolve();
  if (!isFAQ.value) {
    docListLoading.value = true;
  }
  return getKnowled(
    {
      page: 1,
      page_size: pageSize,
      ...filterParams.value,
    },
    kbIdValue,
  ).finally(() => {
    if (isCurrentKb(kbIdValue) && !isFAQ.value) {
      docListLoading.value = false;
      if (viewMode.value === 'board') loadBoardAll();
    }
  });
};

const isCurrentKb = (targetKbId: string) => targetKbId === kbId.value;

const loadFolderTree = async (kbIdValue: string) => {
  if (!kbIdValue || isFAQ.value) {
    folderTree.value = null;
    return;
  }
  folderTreeLoading.value = true;
  try {
    const res: any = await listKnowledgeFolders(kbIdValue);
    if (!isCurrentKb(kbIdValue)) return;
    folderTree.value = (res?.data as KnowledgeFolderTree) || null;
    // A folder can disappear (its last document was deleted or moved); fall
    // back to the root instead of leaving an empty, unreachable view.
    if (!folderExistsInTree(folderTree.value?.folders || [], selectedFolderPath.value)) {
      selectedFolderPath.value = ROOT_FOLDER_PATH;
    }
  } catch (error) {
    if (!isCurrentKb(kbIdValue)) return;
    console.error('Failed to load knowledge folders', error);
    folderTree.value = null;
  } finally {
    if (isCurrentKb(kbIdValue)) {
      folderTreeLoading.value = false;
    }
  }
};

const handleFolderSelect = (path: string) => {
  if (selectedFolderPath.value === path) return;
  selectedFolderPath.value = path;
};

// ── Re-filing documents and renaming folders ──
// folder_path is display-only, so both operations are a plain column update:
// nothing is re-parsed, re-chunked or re-embedded.

// Flat folder list shared by every "move to folder" picker.
const folderOptions = computed(() => {
  const result: Array<{ path: string; name: string; depth: number }> = [];
  const walk = (nodes: KnowledgeFolderTree['folders'], depth: number) => {
    nodes.forEach((node) => {
      result.push({ path: node.path, name: node.name, depth });
      walk(node.children || [], depth + 1);
    });
  };
  walk(folderTree.value?.folders || [], 0);
  return result;
});

const moveKnowledgeIntoFolder = async (ids: string[], folderPath: string) => {
  if (!kbId.value || ids.length === 0) return;
  const folderId = folderIdForPath(folderTree.value, folderPath);
  if (!folderId) {
    MessagePlugin.error(t('knowledgeBase.moveToFolder.failed'));
    return;
  }
  try {
    await moveKnowledgeToFolder(kbId.value, ids, folderId);
    MessagePlugin.success(t('knowledgeBase.moveToFolder.success', { count: ids.length }));
    clearSelection();
    batchMode.value = false;
    resetPage();
    await loadKnowledgeFiles(kbId.value);
    await loadFolderTree(kbId.value);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.moveToFolder.failed'));
  }
};

const handleFolderRename = async ({ from, to }: { from: string; to: string }) => {
  if (!kbId.value || !to || from === to) return;
  if (!canMoveFolderTo(from, to)) {
    MessagePlugin.warning(t('knowledgeBase.folderTree.renameInvalid'));
    return;
  }
  try {
    const folderId = folderIdForPath(folderTree.value, from);
    if (!folderId) {
      MessagePlugin.warning(t('knowledgeBase.folderTree.renameFailed'));
      await loadFolderTree(kbId.value);
      return;
    }
    const targetName = to.split('/').filter(Boolean).pop() || '';
    const res: any = await updateKnowledgeFolder(kbId.value, folderId, { name: targetName });
    const newPath = res?.data?.path || to;
    MessagePlugin.success(t('knowledgeBase.folderTree.renameSuccess'));
    // Follow the folder to its new path so the user stays where they were.
    if (selectedFolderPath.value === from) {
      selectedFolderPath.value = newPath;
    } else if (selectedFolderPath.value.startsWith(`${from}/`)) {
      selectedFolderPath.value = newPath + selectedFolderPath.value.slice(from.length);
    }
    resetPage();
    await loadKnowledgeFiles(kbId.value);
    await loadFolderTree(kbId.value);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.folderTree.renameFailed'));
  }
};

const openFolderCreate = (payload: { parentId: string; parentPath: string }) => {
  folderCreateParentId.value = payload.parentId;
  folderCreateParentPath.value = payload.parentPath;
  folderCreateName.value = '';
  folderCreateVisible.value = true;
};

const submitFolderCreate = async () => {
  if (!kbId.value) return;
  const name = folderCreateName.value.trim();
  if (!name) {
    MessagePlugin.warning(t('knowledgeBase.folderTree.nameRequired'));
    return;
  }
  folderCreating.value = true;
  try {
    const res: any = await createKnowledgeFolder(kbId.value, folderCreateParentId.value, name);
    const created = res?.data;
    folderCreateVisible.value = false;
    MessagePlugin.success(t('knowledgeBase.folderTree.createSuccess'));
    await loadFolderTree(kbId.value);
    if (created?.path) {
      selectedFolderPath.value = created.path;
      resetPage();
      await loadKnowledgeFiles(kbId.value);
    }
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.folderTree.createFailed'));
  } finally {
    folderCreating.value = false;
  }
};

const openFolderMove = (payload: { id: string; path: string; name: string }) => {
  folderMoveTarget.value = payload;
  folderMoveParentId.value = folderTree.value?.root_folder_id || '';
  folderMoveVisible.value = true;
};

const submitFolderMove = async () => {
  if (!kbId.value || !folderMoveTarget.value || !folderMoveParentId.value) return;
  folderMoving.value = true;
  try {
    const res: any = await updateKnowledgeFolder(kbId.value, folderMoveTarget.value.id, {
      parent_id: folderMoveParentId.value,
    });
    const newPath = res?.data?.path || '';
    const oldPath = folderMoveTarget.value.path;
    folderMoveVisible.value = false;
    MessagePlugin.success(t('knowledgeBase.folderTree.moveSuccess'));
    if (newPath && selectedFolderPath.value === oldPath) {
      selectedFolderPath.value = newPath;
    } else if (newPath && selectedFolderPath.value.startsWith(`${oldPath}/`)) {
      selectedFolderPath.value = newPath + selectedFolderPath.value.slice(oldPath.length);
    }
    await loadFolderTree(kbId.value);
    await loadKnowledgeFiles(kbId.value);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.folderTree.moveFailed'));
  } finally {
    folderMoving.value = false;
  }
};

const handleFolderDrop = async (payload: { id: string; parentId: string }) => {
  if (!kbId.value || !payload.id || !payload.parentId) return;
  try {
    await updateKnowledgeFolder(kbId.value, payload.id, { parent_id: payload.parentId });
    MessagePlugin.success(t('knowledgeBase.folderTree.moveSuccess'));
    await loadFolderTree(kbId.value);
    await loadKnowledgeFiles(kbId.value);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.folderTree.moveFailed'));
  }
};

const handleFolderDelete = (payload: { id: string; path: string; name: string }) => {
  if (!kbId.value) return;
  const dialog = DialogPlugin.confirm({
    header: t('knowledgeBase.folderTree.deleteTitle'),
    body: t('knowledgeBase.folderTree.deleteConfirm', { name: payload.name }),
    confirmBtn: { content: t('common.delete'), theme: 'danger' },
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide();
      try {
        await deleteKnowledgeFolder(kbId.value, payload.id);
        MessagePlugin.success(t('knowledgeBase.folderTree.deleteSuccess'));
        if (
          selectedFolderPath.value === payload.path ||
          selectedFolderPath.value.startsWith(`${payload.path}/`)
        ) {
          selectedFolderPath.value = ROOT_FOLDER_PATH;
        }
        resetPage();
        await loadFolderTree(kbId.value);
        await loadKnowledgeFiles(kbId.value);
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('knowledgeBase.folderTree.deleteFailed'));
      }
    },
  });
};

const handleFolderTreeCollapsedChange = (value: boolean) => {
  folderTreeCollapsed.value = value;
  writeStoredFlag(FOLDER_TREE_COLLAPSED_KEY, value);
};

const loadTags = async (kbIdValue: string, reset = false) => {
  if (!kbIdValue) {
    tagList.value = [];
    tagTotal.value = 0;
    tagHasMore.value = false;
    tagPage.value = 1;
    return;
  }

  if (reset) {
    tagPage.value = 1;
    tagList.value = [];
    tagTotal.value = 0;
    tagHasMore.value = false;
  } else if (tagLoading.value || tagLoadingMore.value) {
    return;
  }

  const currentPage = tagPage.value || 1;
  tagLoading.value = currentPage === 1;
  tagLoadingMore.value = currentPage > 1;

  try {
    const res: any = await listKnowledgeTags(kbIdValue, {
      page: currentPage,
      page_size: TAG_PAGE_SIZE,
      keyword: tagSearchQuery.value || undefined,
    });
    if (!isCurrentKb(kbIdValue)) return;

    const pageData = (res?.data || {}) as {
      data?: any[];
      total?: number;
    };
    const pageTags = (pageData.data || []).map((tag: any) => ({
      ...tag,
      id: String(tag.id),
    }));

    if (currentPage === 1) {
      tagList.value = pageTags;
    } else {
      tagList.value = [...tagList.value, ...pageTags];
    }

    tagTotal.value = pageData.total || tagList.value.length;
    tagHasMore.value = tagList.value.length < tagTotal.value;
    if (tagHasMore.value) {
      tagPage.value = currentPage + 1;
    }
  } catch (error) {
    if (!isCurrentKb(kbIdValue)) return;
    console.error('Failed to load tags', error);
  } finally {
    if (isCurrentKb(kbIdValue)) {
      tagLoading.value = false;
      tagLoadingMore.value = false;
    }
  }
};

const handleTagFilterChange = (tagIds: string[]) => {
  selectedTagIds.value = tagIds;
  // 同步更新 store 中的 selectedTagIds，供 menu.vue 上传时使用
  uiStore.clearSelectedTagIds();
  tagIds.forEach(id => uiStore.toggleSelectedTagId(id));
  resetPage();
};

const handleTagRowClick = (tagId: string) => {
  const next = new Set(selectedTagIds.value);
  if (next.has(tagId)) {
    next.delete(tagId);
  } else {
    next.add(tagId);
  }
  if (next.size > 0) {
    tagFilterCleared.value = false;
  }
  handleTagFilterChange([...next]);
};

const clearTagFilter = () => {
  tagFilterCleared.value = true;
  handleTagFilterChange([]);
};

const openTagManageDrawer = () => {
  tagFilterPanelVisible.value = false;
  tagManageDrawerVisible.value = true;
};

const openTagManageFromEditDialog = () => {
  tagEditDialogVisible.value = false;
  tagManageDrawerVisible.value = true;
};

const openTagManageFromBatchDialog = () => {
  batchTagDialogVisible.value = false;
  tagManageDrawerVisible.value = true;
};

const onTagManageChanged = (payload?: { deletedTagId?: string }) => {
  if (!kbId.value) return;
  void loadTags(kbId.value, true);
  if (payload?.deletedTagId && selectedTagIds.value.includes(payload.deletedTagId)) {
    selectedTagIds.value = [];
    handleTagFilterChange([]);
    resetPage();
    loadKnowledgeFiles(kbId.value);
    return;
  }
  if (payload?.deletedTagId) {
    void (async () => {
      await new Promise((resolve) => setTimeout(resolve, 800));
      if (!kbId.value) return;
      resetPage();
      await loadKnowledgeFiles(kbId.value);
      await loadTags(kbId.value, true);
    })();
    return;
  }
  resetPage();
  loadKnowledgeFiles(kbId.value);
};

const handleKnowledgeTagChange = async (knowledgeId: string, tagIds: string[]) => {
  try {
    await updateKnowledgeTagBatch({ updates: { [knowledgeId]: tagIds } });
    MessagePlugin.success(t('knowledgeBase.tagUpdateSuccess'));
    resetPage(); // Reset page counter to 1 when reloading files after tag change
    loadKnowledgeFiles(kbId.value);
    loadTags(kbId.value, true);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('common.operationFailed'));
  }
};

const loadKnowledgeBaseInfo = async (targetKbId: string, force = false) => {
  if (!targetKbId) {
    kbInfo.value = null;
    cardList.value = [];
    total.value = 0;
    return;
  }
  kbLoading.value = true;
  try {
    const data = await chatResources.fetchKnowledgeBaseById(targetKbId, force);
    if (!isCurrentKb(targetKbId)) return;

    kbInfo.value = data;
    selectedTagIds.value = [];
    tagFilterCleared.value = false;
    uiStore.clearSelectedTagIds();
    // 重置store中的标签选择状态，避免上传文档时自动带上之前选择的标签
    uiStore.clearSelectedTagIds();
    if (!isFAQ.value) {
      loadKnowledgeFiles(targetKbId);
      void loadFolderTree(targetKbId);
    } else {
      cardList.value = [];
      total.value = 0;
      folderTree.value = null;
    }
    loadTags(targetKbId, true);
  } catch (error) {
    if (!isCurrentKb(targetKbId)) return;

    console.error('Failed to load knowledge base info:', error);
    kbInfo.value = null;
    cardList.value = [];
    total.value = 0;
  } finally {
    if (isCurrentKb(targetKbId)) {
      kbLoading.value = false;
    }
  }
};

const loadKnowledgeList = async () => {
  try {
    await chatResources.ensureKnowledgeBases();
    const myKbs = chatResources.rawKnowledgeBases.map((item: any) => ({
      id: String(item.id),
      name: item.name,
      type: item.type || 'document',
    }));

    knowledgeList.value = myKbs;
  } catch (error) {
    console.error('Failed to load knowledge list:', error);
  }
};

// 监听路由参数变化，重新获取知识库内容
// Sync activeKbTab to URL query so it survives page refresh
watch(activeKbTab, (tab) => {
  const query = { ...route.query }
  if (tab === 'documents') {
    delete query.tab
  } else {
    query.tab = tab
  }
  router.replace({ query })
})

watch(() => kbId.value, (newKbId, oldKbId) => {
  if (!newKbId) {
    kbInfo.value = null;
    cardList.value = [];
    total.value = 0;
    return;
  }
  if (newKbId === oldKbId && kbInfo.value) return;

  if (newKbId !== oldKbId) {
    clearTraceAvailabilityCache();
    cardList.value = [];
    total.value = 0;
    docListLoading.value = true;
    resetPage();
    tagSearchQuery.value = '';
    tagPage.value = 1;
    uiStore.clearSelectedTagIds();
    folderTree.value = null;
    selectedFolderPath.value = ROOT_FOLDER_PATH;
  }
  loadKnowledgeBaseInfo(newKbId);
}, { immediate: true });

watch(selectedTagIds, (newVal, oldVal) => {
  if (oldVal === undefined) return;
  if (kbId.value) {
    loadKnowledgeFiles(kbId.value);
  }
}, { deep: true });

watch(tagSearchQuery, (newVal, oldVal) => {
  if (newVal === oldVal) return;
  if (tagSearchDebounce) {
    window.clearTimeout(tagSearchDebounce);
  }
  tagSearchDebounce = window.setTimeout(() => {
    if (kbId.value) {
      loadTags(kbId.value, true);
    }
  }, 300);
});

// 监听文档搜索关键词变化
watch(docSearchKeyword, (newVal, oldVal) => {
  if (newVal === oldVal) return;
  if (docSearchDebounce) {
    window.clearTimeout(docSearchDebounce);
  }
  docSearchDebounce = window.setTimeout(() => {
    if (kbId.value) {
      resetPage();
      loadKnowledgeFiles(kbId.value);
    }
  }, 300);
});

// 监听文件类型筛选变化
watch(selectedFileType, (newVal, oldVal) => {
  if (newVal === oldVal) return;
  if (kbId.value) {
    resetPage();
    loadKnowledgeFiles(kbId.value);
  }
});

// 监听解析状态/来源/更新时间范围筛选变化（与文件类型行为一致）
watch([selectedUiStatuses, selectedSource, updatedTimeRange], () => {
  if (kbId.value) {
    resetPage();
    loadKnowledgeFiles(kbId.value);
  }
}, { deep: true });

// 切换目录只改变列表范围，行为与其他筛选一致。浏览态与筛选态之间的切换由各筛选项
// 自身的 watcher 触发刷新，这里不重复请求。
watch(selectedFolderPath, () => {
  if (!kbId.value || isFAQ.value) return;
  clearSelection();
  resetPage();
  loadKnowledgeFiles(kbId.value);
});

// The first folder-tree load introduces the root folder id. Reload once so the
// list switches from the temporary no-filter state to folder_id=root.
watch(
  () => folderTree.value?.root_folder_id,
  (id, previous) => {
    if (!id || previous || !kbId.value || isFAQ.value) return;
    resetPage();
    loadKnowledgeFiles(kbId.value);
  },
);

// 监听文件上传事件
const handleFileUploaded = (event: CustomEvent) => {
  const uploadedKbId = event.detail.kbId;
  console.log('接收到文件上传事件，上传的知识库ID:', uploadedKbId, '当前知识库ID:', kbId.value);
  if (uploadedKbId && uploadedKbId === kbId.value && !isFAQ.value) {
    console.log('匹配当前知识库，开始刷新文件列表');
    // 如果上传的文件属于当前知识库，使用 loadKnowledgeFiles 刷新文件列表
    resetPage(); // Reset page counter when reloading files after upload
    loadKnowledgeFiles(uploadedKbId);
    loadTags(uploadedKbId);
    void loadFolderTree(uploadedKbId);
    // 启动几次探测，尽快让面包屑的"索引中"亮起。
    scheduleGazeStatusProbes();
  }
};


// 监听从菜单触发的URL导入事件
const handleOpenURLImportDialog = (event: CustomEvent) => {
  const eventKbId = event.detail.kbId;
  console.log('接收到URL导入对话框打开事件，知识库ID:', eventKbId, '当前知识库ID:', kbId.value);
  if (eventKbId && eventKbId === kbId.value && !isFAQ.value) {
    if (ensureDocumentKbReady()) {
      uploadSourceRef.value?.openUrlDialog();
    }
  }
};

// Global file drops are captured by the platform shell. Route them back into
// the same confirmation flow as the page upload button so tags and per-batch
// processing settings are never skipped.
const handleKnowledgeFileDrop = (event: CustomEvent) => {
  const eventKbId = event.detail?.kbId;
  const files = Array.isArray(event.detail?.files) ? event.detail.files : [];
  if (eventKbId !== kbId.value || isFAQ.value || files.length === 0) return;
  handleUploadSourceFiles(files);
};

// Auto-open document detail when navigated with ?knowledge_id=xxx.
// Note: this runs both when the KB page mounts with a query param AND when a
// subsequent in-page navigation (e.g. from the global command palette) only
// changes the query without re-mounting the component — in that case kbId is
// the same and cardList may already be populated, so relying solely on the
// cardList watcher misses the trigger.
const pendingKnowledgeId = ref<string | null>(
  (route.query.knowledge_id as string) || null
);
const pendingChunkId = ref<string>(
  typeof route.query.chunk_id === 'string' ? route.query.chunk_id : ''
);

let autoOpenRequest = 0;

const tryAutoOpenDocument = async () => {
  if (!pendingKnowledgeId.value) return;
  const targetId = pendingKnowledgeId.value;
  pendingKnowledgeId.value = null;
  pendingChunkId.value = typeof route.query.chunk_id === 'string' ? route.query.chunk_id : '';
  const initialTab: 'content' | 'collab' | 'versions' =
    route.query.doc_tab === 'collab' ? 'collab'
      : route.query.doc_tab === 'versions' ? 'versions'
        : 'content';
  const request = ++autoOpenRequest;
  const card = cardList.value.find((c: KnowledgeCard) => c.id === targetId);

  // The current card list only contains the folder being browsed. A document
  // opened from chat references may live in any nested folder, so resolve its
  // folder from the detail endpoint before opening the drawer. Otherwise the
  // drawer opens correctly while the page misleadingly remains at KB root.
  let target = card || ({ id: targetId } as KnowledgeCard);
  try {
    const response: any = await getKnowledgeDetails(targetId);
    if (request !== autoOpenRequest) return;
    const detail = response?.data || response;
    if (detail && typeof detail === 'object') {
      target = { ...target, ...detail, id: targetId } as KnowledgeCard;
      selectedFolderPath.value = detail.folder_path || ROOT_FOLDER_PATH;
    }
  } catch (error) {
    // Keep the previous ID-only fallback: getCardDetails will surface the
    // normal detail loading error, while links to root-level files still work.
    console.error('Failed to resolve referenced document folder', error);
  }

  if (request !== autoOpenRequest) return;
  await nextTick();
  openCardDetails(target, initialTab);
};

// React to later ?knowledge_id= changes on the same KB route (no remount).
watch(
  () => route.query.knowledge_id,
  (newId) => {
    if (typeof newId !== 'string' || !newId) return;
    pendingKnowledgeId.value = newId;
    tryAutoOpenDocument();
  },
);

// Deep links from review sources carry ?chunk_id=; jump after the drawer opens
// the requested document. If the drawer is already on that document, the prop
// change alone is enough for DocContent to scroll to the chunk.
watch(
  () => route.query.chunk_id,
  (newChunkId) => {
    if (typeof newChunkId !== 'string' || !newChunkId) return;
    pendingChunkId.value = newChunkId;
    const knowledgeId = typeof route.query.knowledge_id === 'string' ? route.query.knowledge_id : '';
    if (!knowledgeId) return;
    pendingKnowledgeId.value = knowledgeId;
    tryAutoOpenDocument();
  },
);

// QA「打开文档协作页」在已打开同一文档时只会改变 doc_tab，不会改变
// knowledge_id，因此单独监听一次，确保抽屉切到协作标签页。
watch(
  () => route.query.doc_tab,
  (docTab) => {
    if (docTab !== 'collab' && docTab !== 'versions') return;
    const knowledgeId = typeof route.query.knowledge_id === 'string' ? route.query.knowledge_id : '';
    if (!knowledgeId) return;
    pendingKnowledgeId.value = knowledgeId;
    tryAutoOpenDocument();
  },
);

// Dispatched by the global command palette when the user picks a chunk that
// lives in the KB they are already viewing — vue-router dedupes identical
// navigations, so we rely on this event instead of a URL change.
const handleOpenKnowledgeEvent = (e: Event) => {
  const detail = (e as CustomEvent<{ kbId: string; knowledgeId: string }>).detail;
  if (!detail || !detail.knowledgeId) return;
  if (detail.kbId && detail.kbId !== kbId.value) return;
  pendingKnowledgeId.value = detail.knowledgeId;
  tryAutoOpenDocument();
};

onMounted(() => {
  loadKnowledgeList();
  editorResources.ensureParserEngines();

  window.addEventListener('knowledgeFileUploaded', handleFileUploaded as EventListener);
  window.addEventListener('openURLImportDialog', handleOpenURLImportDialog as EventListener);
  window.addEventListener('gaze:knowledge-file-drop', handleKnowledgeFileDrop as EventListener);
  window.addEventListener('gaze:open-knowledge', handleOpenKnowledgeEvent as EventListener);
});

onUnmounted(() => {
  window.removeEventListener('knowledgeFileUploaded', handleFileUploaded as EventListener);
  window.removeEventListener('openURLImportDialog', handleOpenURLImportDialog as EventListener);
  window.removeEventListener('gaze:knowledge-file-drop', handleKnowledgeFileDrop as EventListener);
  window.removeEventListener('gaze:open-knowledge', handleOpenKnowledgeEvent as EventListener);
  stopMovePoll();
  clearPollGeneration += 1;
  stopClearPoll();
  if (timeout !== null) {
    clearTimeout(timeout);
    timeout = null;
  }
});
watch(() => cardList.value, (newValue) => {
  if (isFAQ.value) return;
  docListLoading.value = false;

  // Auto-open document if navigated with ?knowledge_id=xxx.
  if (pendingKnowledgeId.value) {
    tryAutoOpenDocument();
  }

  let analyzeList = [];
  // Filter items that need polling: parsing in progress OR summary generation in progress
  analyzeList = newValue.filter(needsStatusPolling);
  if (timeout !== null) {
    clearTimeout(timeout);
    timeout = null;
  }
  if (analyzeList.length) {
    updateStatus(analyzeList)
  }

}, { deep: true })
type KnowledgeCard = {
  id: string;
  knowledge_base_id?: string;
  parse_status: string;
  summary_status?: string;
  description?: string;
  file_name?: string;
  original_file_name?: string;
  display_name?: string;
  title?: string;
  type?: string;
  updated_at?: string;
  file_type?: string;
  isMore?: boolean;
  metadata?: any;
  error_message?: string;
  tags?: Array<{ id: string; name: string; color?: string }>;
  lifecycle_status?: string;
};
// needsStatusPolling decides whether a card row is still "in flight"
// enough that the doc list should keep refreshing it. Keep in sync with
// the backend lifecycle: pending / processing are the primary parse
// phase, finalizing is the post-process fan-out (summary / question /
// graph extract still running), and a `completed` row whose summary
// hasn't landed yet keeps polling so the description fills in.
const needsStatusPolling = (item: KnowledgeCard) => {
  return knowledgeNeedsStatusPolling(item);
};

const updateStatus = (analyzeList: KnowledgeCard[]) => {
  if (timeout !== null) {
    clearTimeout(timeout);
    timeout = null;
  }
  if (!analyzeList.length) return;

  let query = ``;
  for (let i = 0; i < analyzeList.length; i++) {
    query += `ids=${analyzeList[i].id}&`;
  }
  timeout = setTimeout(() => {
    batchQueryKnowledge(query).then((result: any) => {
      let hasChanges = false;
      let shouldRefreshGazeStatus = false;
      if (result.success && result.data) {
        (result.data as KnowledgeCard[]).forEach((item: KnowledgeCard) => {
          const index = cardList.value.findIndex(card => card.id == item.id);
          if (index == -1) return;

          let parseStatus = item.parse_status;
          if (pendingReparseAck.value.has(item.id)) {
            if (isParseInFlight(item.parse_status)) {
              pendingReparseAck.value.delete(item.id);
            } else {
              parseStatus = 'pending';
            }
          }

          if (cardList.value[index].parse_status !== parseStatus ||
            cardList.value[index].summary_status !== item.summary_status ||
            cardList.value[index].description !== item.description) {
            shouldRefreshGazeStatus ||= shouldRefreshGazeStatusAfterKnowledgePoll(
              cardList.value[index],
              { ...item, parse_status: parseStatus },
            );

            // Always update the card data
            cardList.value[index].parse_status = parseStatus;
            cardList.value[index].summary_status = item.summary_status;
            cardList.value[index].description = item.description;
            delete traceAvailableById[item.id];
            hasChanges = true;
          }
        });
      }
      if (shouldRefreshGazeStatus) {
        void fetchGazeStatusOnce();
      }
      // If there are no changes, the watch won't trigger, so we must manually poll again
      // Even if there are changes, we can manually poll again just to be safe.
      // The watch will clear this timeout if it triggers.
      const stillPending = cardList.value.filter(needsStatusPolling);
      if (stillPending.length > 0) {
        updateStatus(stillPending);
      }
    }).catch((_err) => {
      // 错误处理
      const stillPending = cardList.value.filter(needsStatusPolling);
      if (stillPending.length > 0) {
        updateStatus(stillPending);
      }
    });
  }, 1500);
};


// 恢复文档处理状态（用于刷新后恢复）

const closeDoc = () => {
  isCardDetails.value = false;
  pendingChunkId.value = '';
};
const openCardDetails = (item: KnowledgeCard, initialTab: 'content' | 'collab' | 'versions' = 'content') => {
  docInitialTab.value = initialTab;
  isCardDetails.value = true;
  getCardDetails(item);
};

// Open source document preview from GazeBrowser
const openSourceDoc = (knowledgeId: string) => {
  openCardDetails({ id: knowledgeId } as KnowledgeCard);
};

const closeCardMoreMenu = (index: number) => {
  if (cardList.value?.[index]) {
    cardList.value[index].isMore = false;
  }
  moreIndex.value = -1;
};

const confirmDeleteKnowledge = (index: number, item: KnowledgeCard) => {
  closeCardMoreMenu(index);
  void deleteKnowledgeDocuments([item.id], () => delKnowledgeDetails(item.id), false);
};

const onReparseMenuClick = (index: number, item: KnowledgeCard) => {
  if (isParseInFlight(item.parse_status)) {
    MessagePlugin.info(t('knowledgeBase.rebuildInProgress'));
  }
};

const handleMoveKnowledge = async (item: KnowledgeCard) => {
  moveKnowledgeId.value = item.id;
  moveMenuMode.value = 'targets';
  moveTargetsLoading.value = true;
  moveTargetKbs.value = [];
  try {
    const res: any = await listMoveTargets(kbId.value);
    moveTargetKbs.value = res.data || [];
  } catch {
    moveTargetKbs.value = [];
  } finally {
    moveTargetsLoading.value = false;
  }
};

const handleMoveSelectTarget = (kb: any) => {
  moveSelectedTargetId.value = kb.id;
  moveSelectedTargetName.value = kb.name;
  moveMode.value = 'reuse_vectors';
  moveMenuMode.value = 'confirm';
};

const handleMoveBack = () => {
  if (moveMenuMode.value === 'confirm') {
    moveMenuMode.value = 'targets';
  } else {
    moveMenuMode.value = 'normal';
  }
};

const handleMoveConfirm = async () => {
  if (!moveSelectedTargetId.value || moveSubmitting.value) return;
  moveSubmitting.value = true;
  try {
    const res: any = await moveKnowledge({
      knowledge_ids: [moveKnowledgeId.value],
      source_kb_id: kbId.value,
      target_kb_id: moveSelectedTargetId.value,
      mode: moveMode.value,
    });
    const taskId = res.data?.task_id;
    MessagePlugin.info(t('knowledgeBase.moveStarted'));
    // Close the card menu
    moveMenuMode.value = 'normal';
    cardList.value.forEach(c => { c.isMore = false; });

    if (taskId) {
      startMovePoll(taskId);
    } else {
      moveSubmitting.value = false;
      resetPage(); // Reset page counter when reloading files after move
      loadKnowledgeFiles(kbId.value);
      void loadFolderTree(kbId.value);
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('knowledgeBase.moveFailed'));
    moveSubmitting.value = false;
  }
};

const startMovePoll = (taskId: string) => {
  if (movePollTimer) clearInterval(movePollTimer);
  movePollTimer = setInterval(async () => {
    try {
      const res: any = await getKnowledgeMoveProgress(taskId);
      const data = res.data;
      if (!data) return;
      if (data.status === 'completed') {
        stopMovePoll();
        moveSubmitting.value = false;
        const failed = data.failed || 0;
        if (failed > 0) {
          MessagePlugin.warning(t('knowledgeBase.moveCompletedWithErrors', { success: (data.processed || 0) - failed, failed }));
        } else {
          MessagePlugin.success(t('knowledgeBase.moveCompleted'));
        }
        resetPage(); // Reset page counter when reloading files after move completion
        loadKnowledgeFiles(kbId.value);
        void loadFolderTree(kbId.value);
      } else if (data.status === 'failed') {
        stopMovePoll();
        moveSubmitting.value = false;
        MessagePlugin.error(t('knowledgeBase.moveFailed'));
      }
    } catch {
      // ignore poll errors
    }
  }, 2000);
};

const stopMovePoll = () => {
  if (movePollTimer) {
    clearInterval(movePollTimer);
    movePollTimer = null;
  }
};

const manualEditorSuccess = ({ kbId: savedKbId }: { kbId: string; knowledgeId: string; status: 'draft' | 'publish' }) => {
  if (savedKbId === kbId.value && !isFAQ.value) {
    resetPage(); // Reset page counter when reloading files after manual edit
    loadKnowledgeFiles(savedKbId);
    void loadFolderTree(savedKbId);
  }
};

const documentTitle = computed(() => {
  if (kbInfo.value?.name) {
    return `${kbInfo.value.name} · ${t('knowledgeEditor.document.title')}`;
  }
  return t('knowledgeEditor.document.title');
});

const ensureDocumentKbReady = () => {
  if (isFAQ.value) {
    MessagePlugin.warning(t('knowledgeBase.operationNotSupportedForType'));
    return false;
  }
  if (!kbId.value) {
    MessagePlugin.warning(t('knowledgeEditor.messages.missingId'));
    return false;
  }
  if (!kbInfo.value || !kbInfo.value.summary_model_id) {
    MessagePlugin.warning(t('knowledgeBase.notInitialized'));
    return false;
  }
  // Embedding model only required when RAG indexing is enabled
  const strategy = (kbInfo.value as any).indexing_strategy
  const needsEmbedding = !strategy || strategy.vector_enabled || strategy.keyword_enabled
  if (needsEmbedding && !kbInfo.value.embedding_model_id) {
    MessagePlugin.warning(t('knowledgeBase.notInitialized'));
    return false;
  }
  if (missingStorageEngine.value) {
    MessagePlugin.warning(t('knowledgeBase.missingStorageEngineUpload'));
    return false;
  }
  return true;
};


const IMAGE_EXTENSIONS = ['jpg', 'jpeg', 'png', 'gif', 'bmp', 'webp'];
const AUDIO_EXTENSIONS = ['mp3', 'wav', 'm4a', 'flac', 'ogg'];

const uploadConfirmStore = useUploadConfirmStore();

const getFolderUploadFileName = (file: File, targetFolder: string) =>
  buildUploadFileName(file, targetFolder);

const showUploadResultMessages = (
  successCount: number,
  failCount: number,
  totalCount: number,
  mode: 'document' | 'folder',
) => {
  if (mode === 'folder') {
    if (failCount === 0) {
      MessagePlugin.success(t('knowledgeBase.uploadAllSuccess', { count: successCount }));
    } else if (successCount > 0) {
      MessagePlugin.warning(t('knowledgeBase.uploadPartialSuccess', { success: successCount, fail: failCount }));
    } else {
      MessagePlugin.error(t('knowledgeBase.uploadAllFailed'));
    }
    return;
  }

  if (totalCount === 1) {
    if (successCount === 1) {
      MessagePlugin.success(t('knowledgeBase.uploadSuccess'));
    }
    return;
  }

  if (failCount === 0) {
    MessagePlugin.success(t('knowledgeBase.allUploadSuccess', { count: successCount }));
  } else if (successCount > 0) {
    MessagePlugin.warning(t('knowledgeBase.partialUploadSuccess', { success: successCount, fail: failCount }));
  } else {
    MessagePlugin.error(t('knowledgeBase.allUploadFailed', { count: failCount }));
  }
};

const uploadFileExt = (name: string) => {
  const dot = name.lastIndexOf('.');
  return dot >= 0 ? name.substring(dot + 1).toLowerCase() : '';
};

const showMarkdownArchiveResult = (data: any, mode: 'archive' | 'folder' = 'archive') => {
  const documents = Array.isArray(data?.documents) ? data.documents : [];
  const errors = Array.isArray(data?.errors) ? data.errors : [];
  const importedImages = Number(data?.images_imported || 0);
  const skippedImages = Number(data?.images_skipped || 0);

  if (documents.length === 0) {
    const detail = errors[0] ? `${errors[0].entry}: ${errors[0].message}` : '';
    const fallbackKey = mode === 'folder'
      ? 'knowledgeBase.markdownFolderFailedAll'
      : 'knowledgeBase.markdownArchiveFailedAll';
    MessagePlugin.error(detail || t(fallbackKey));
    return;
  }

  const summaryKey = mode === 'folder'
    ? 'knowledgeBase.markdownFolderSummary'
    : 'knowledgeBase.markdownArchiveSummary';
  let message = t(summaryKey, {
    docs: documents.length,
    images: importedImages,
  });
  if (skippedImages > 0) {
    message += t('knowledgeBase.markdownArchiveSkipped', { count: skippedImages });
  }
  if (errors.length > 0) {
    message += t('knowledgeBase.markdownArchiveFailed', { count: errors.length });
  }
  if (errors.length > 0 || skippedImages > 0) {
    MessagePlugin.warning(message);
  } else {
    MessagePlugin.success(message);
  }
};

const executeUploadBatch = async (
  files: File[],
  options: {
    processConfig?: KnowledgeProcessOverrides;
    tagIds?: string[];
    /** Destination folder confirmed in the upload dialog; '' is the root. */
    targetFolder?: string;
  } = {},
) => {
  const targetKbId = kbId.value;
  if (!targetKbId || files.length === 0) {
    return { successCount: 0, failCount: files.length };
  }

  const tagIdsToUpload = options.tagIds && options.tagIds.length > 0
    ? [...options.tagIds]
    : undefined;
  let successCount = 0;
  let failCount = 0;
  let archiveCount = 0;
  const totalCount = files.length;
  const hasFolderPaths = files.some(isFolderUpload);
  const isMarkdownFile = (file: File) => ['md', 'markdown'].includes(uploadFileExt(file.name));
  const isImportImageFile = (file: File) => (
    ['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp', 'tif', 'tiff'].includes(uploadFileExt(file.name))
  );

  // A folder that contains Markdown goes through the batch endpoint once so
  // the backend can migrate referenced images and rewrite the links. Other
  // folder files (PDF and friends) keep the per-file path.
  const folderBatchFiles = hasFolderPaths
    ? files.filter(file => isFolderUpload(file) && (isMarkdownFile(file) || isImportImageFile(file)))
    : [];
  const useFolderBatch = folderBatchFiles.some(isMarkdownFile);
  const batchFiles = useFolderBatch ? folderBatchFiles : [];
  const individualFiles = useFolderBatch
    ? files.filter(file => !batchFiles.includes(file))
    : files;

  if (useFolderBatch) {
    try {
      const responseData: any = await uploadKnowledgeFolder(targetKbId, {
        files: batchFiles,
        target_folder: options.targetFolder || ROOT_FOLDER_PATH,
        tag_ids: tagIdsToUpload,
        process_config: options.processConfig,
      });
      const data = responseData?.data ?? responseData;
      const documents = Array.isArray(data?.documents) ? data.documents : [];
      if (documents.length > 0) {
        successCount += documents.length;
      } else {
        failCount += batchFiles.length;
      }
      showMarkdownArchiveResult(data, 'folder');
    } catch (error: any) {
      failCount += batchFiles.length;
      MessagePlugin.error(error?.error?.message || error?.message || t('knowledgeBase.markdownFolderFailedAll'));
    }
  }

  for (const file of individualFiles) {
    if (uploadFileExt(file.name) === 'zip') {
      archiveCount++;
      try {
        const responseData: any = await uploadKnowledgeArchive(targetKbId, {
          file,
          tag_ids: tagIdsToUpload,
          process_config: options.processConfig,
        });
        const data = responseData?.data ?? responseData;
        const documents = Array.isArray(data?.documents) ? data.documents : [];
        if (documents.length > 0) {
          successCount++;
        } else {
          failCount++;
        }
        showMarkdownArchiveResult(data);
      } catch (error: any) {
        failCount++;
        MessagePlugin.error(error?.error?.message || error?.message || t('knowledgeBase.markdownArchiveFailedAll'));
      }
      continue;
    }

    try {
      const uploadData: {
        file: File
        tag_ids?: string[]
        fileName?: string
        process_config?: KnowledgeProcessOverrides
      } = { file, tag_ids: tagIdsToUpload };

      const fileName = getFolderUploadFileName(file, options.targetFolder || ROOT_FOLDER_PATH);
      if (fileName) uploadData.fileName = fileName;
      if (options.processConfig) {
        uploadData.process_config = options.processConfig;
      }

      const responseData: any = await uploadKnowledgeFile(targetKbId, uploadData);
      const isSuccess = responseData?.success || responseData?.code === 200 || responseData?.status === 'success' || (!responseData?.error && responseData);
      if (isSuccess) {
        successCount++;
      } else {
        failCount++;
        if (totalCount === 1) {
          let errorMessage = t('knowledgeBase.uploadFailed');
          if (responseData?.error?.message) {
            errorMessage = responseData.error.message;
          } else if (responseData?.message) {
            errorMessage = responseData.message;
          }
          if (responseData?.code === 'duplicate_file' || responseData?.error?.code === 'duplicate_file') {
            errorMessage = t('knowledgeBase.fileExists');
          }
          MessagePlugin.error(errorMessage);
        }
      }
    } catch (error: any) {
      failCount++;
      if (totalCount === 1) {
        let errorMessage = error?.error?.message || error?.message || t('knowledgeBase.uploadFailed');
        if (error?.code === 'duplicate_file') {
          errorMessage = t('knowledgeBase.fileExists');
        }
        MessagePlugin.error(errorMessage);
      }
    }
  }

  if (successCount > 0) {
    window.dispatchEvent(new CustomEvent('knowledgeFileUploaded', {
      detail: { kbId: targetKbId },
    }));
  }

  if (!(totalCount === 1 && archiveCount === 1) && (!useFolderBatch || individualFiles.length > 0)) {
    showUploadResultMessages(successCount, failCount, totalCount, hasFolderPaths ? 'folder' : 'document');
  }
  return { successCount, failCount };
};

const executeUrlImport = async (
  url: string,
  processConfig?: KnowledgeProcessOverrides,
  tagIds?: string[],
) => {
  const targetKbId = kbId.value;
  if (!targetKbId) {
    MessagePlugin.error(t('error.missingKbId'));
    return;
  }

  const tagIdsToUpload = tagIds && tagIds.length > 0 ? [...tagIds] : undefined;
  try {
    const responseData: any = await createKnowledgeFromURL(targetKbId, {
      url,
      tag_ids: tagIdsToUpload,
      process_config: processConfig,
    });
    window.dispatchEvent(new CustomEvent('knowledgeFileUploaded', {
      detail: { kbId: targetKbId },
    }));
    const isSuccess = responseData?.success || responseData?.code === 200 || responseData?.status === 'success' || (!responseData?.error && responseData);
    if (isSuccess) {
      MessagePlugin.success(t('knowledgeBase.urlImportSuccess'));
    } else {
      let errorMessage = t('knowledgeBase.urlImportFailed');
      if (responseData?.error?.message) {
        errorMessage = responseData.error.message;
      } else if (responseData?.message) {
        errorMessage = responseData.message;
      }
      if (responseData?.code === 'duplicate_url' || responseData?.error?.code === 'duplicate_url') {
        errorMessage = t('knowledgeBase.urlExists');
      }
      MessagePlugin.error(errorMessage);
    }
  } catch (error: any) {
    let errorMessage = error?.error?.message || error?.message || t('knowledgeBase.urlImportFailed');
    if (error?.code === 'duplicate_url') {
      errorMessage = t('knowledgeBase.urlExists');
    }
    MessagePlugin.error(errorMessage);
  }
};

const handleUploadConfirmResult = async (result: UploadConfirmResult) => {
  if (result.mode === 'manual') {
    return;
  }

  const files = result.files || [];
  const urls = result.urls || [];
  const processConfig = result.processConfig;
  const tagIds = result.tagIds || [];

  if (files.length > 0) {
    const hasFolderPaths = files.some(isFolderUpload);
    if (hasFolderPaths) {
      MessagePlugin.info(t('knowledgeBase.uploadingFolder', { total: files.length }));
    }
    await executeUploadBatch(files, {
      processConfig,
      tagIds,
      targetFolder: result.targetFolder || ROOT_FOLDER_PATH,
    });
  }

  for (const url of urls) {
    await executeUrlImport(url, processConfig, tagIds);
  }
};

const openUploadConfirmDialog = async (files: File[], urls: string[] = []) => {
  if (!kbInfo.value) return;
  if (files.length === 0 && urls.length === 0) return;
  try {
    const result = await uploadConfirmStore.open({
      mode: 'file',
      kbInfo: kbInfo.value,
      tagIds: [...selectedTagIds.value],
      files,
      urls,
      acceptFileTypes: acceptFileTypes.value,
      supportedFileTypes: [...supportedFileTypes.value],
      // Pre-fill the destination with the folder being browsed; the dialog shows
      // it and lets the user pick another folder (or the root) before confirming.
      targetFolder: selectedFolderPath.value,
      folderOptions: folderOptions.value,
    });
    await handleUploadConfirmResult(result);
  } catch {
    // cancelled
  }
};

const handleUploadSourceFiles = (files: File[]) => {
  if (!ensureDocumentKbReady()) return;
  if (files.length === 0) return;
  openUploadConfirmDialog(files);
};

const handleUploadSourceUrl = (url: string) => {
  if (!ensureDocumentKbReady()) return;
  openUploadConfirmDialog([], [url]);
};

const handleManualCreate = () => {
  if (!ensureDocumentKbReady()) return;
  uiStore.openManualEditor({
    mode: 'create',
    kbId: kbId.value,
    status: 'draft',
    onSuccess: manualEditorSuccess,
  });
};

function handleCodeSourceSynced() {
  if (!kbId.value) return
  void loadKnowledgeFiles(kbId.value)
  // Sync updates document counts and storage; refresh KB info. Graph stays
  // under explicit user control (no auto-enable on sync).
  void loadKnowledgeBaseInfo(kbId.value, true)
}

const handleTriggerEngineSync = () => {
  if (!kbId.value || engineSyncing.value) return;
  const dialog = DialogPlugin.confirm({
    header: t('knowledgeBase.engineSync.title'),
    body: t('knowledgeBase.engineSync.confirm'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide();
      engineSyncing.value = true;
      try {
        const res = await triggerEngineSync(kbId.value);
        const queued = res?.data?.queued ?? 0;
        if (queued > 0) {
          MessagePlugin.success(t('knowledgeBase.engineSync.queued', { count: queued }));
        } else {
          MessagePlugin.info(t('knowledgeBase.engineSync.none'));
        }
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('knowledgeBase.engineSync.failed'));
      } finally {
        engineSyncing.value = false;
      }
    },
  });
};

const handleOpenKBSettings = () => {
  if (!kbId.value) {
    MessagePlugin.warning(t('knowledgeEditor.messages.missingId'));
    return;
  }
  router.push({ name: 'knowledgeBaseSettings', params: { kbId: kbId.value } });
};

const openGraphView = () => {
  if (!kbId.value) return;
  router.push({ name: 'knowledgeGraphView', params: { kbId: kbId.value } });
};

const handleNavigateToKbList = () => {
  router.push('/platform/knowledge-bases');
};

const handleNavigateToCurrentKB = () => {
  if (!kbId.value) return;
  router.push(`/platform/knowledge-bases/${kbId.value}`);
};

const handleKnowledgeDropdownSelect = (data: { value: string }) => {
  if (!data?.value) return;
  if (data.value === kbId.value) return;
  router.push(`/platform/knowledge-bases/${data.value}`);
};

const handleManualEdit = (index: number, item: KnowledgeCard) => {
  if (isFAQ.value) return;
  if (cardList.value[index]) {
    cardList.value[index].isMore = false;
  }
  uiStore.openManualEditor({
    mode: 'edit',
    kbId: item.knowledge_base_id || kbId.value,
    knowledgeId: item.id,
    onSuccess: manualEditorSuccess,
  });
};

// Opens ONLY the trace drawer for this card — does NOT pop the
// document detail drawer behind it. The trace drawer attaches to
// body so it renders independent of its host's visibility; we just
// need `details` populated so the timeline component knows which
// knowledge_id to fetch. getCardDetails resets details synchronously
// then fills asynchronously, so we re-stamp the id/parse_status
// right after the call to avoid the brief empty-id window that
// would otherwise prevent the drawer from mounting.
const docContentRef = ref<any>(null);
const handleViewTrace = (index: number, item: KnowledgeCard) => {
  if (cardList.value[index]) {
    cardList.value[index].isMore = false;
  }
  moreIndex.value = -1;
  getCardDetails(item);
  details.id = item.id;
  details.parse_status = item.parse_status;
  nextTick(() => {
    docContentRef.value?.openTimeline?.();
  });
};

const confirmRebuildKnowledge = async (index: number, item: KnowledgeCard) => {
  if (isFAQ.value) return;
  if (!item?.id) {
    MessagePlugin.warning(t('knowledgeEditor.messages.missingId'));
    return;
  }
  if (isParseInFlight(item.parse_status)) {
    MessagePlugin.info(t('knowledgeBase.rebuildInProgress'));
    return;
  }
  closeCardMoreMenu(index);

  // No KB context to seed the dialog defaults — fall back to a direct reparse
  // that reuses the overrides stored at upload time.
  if (!kbInfo.value) {
    await submitReparse(item.id);
    return;
  }

  // Prefill the confirm dialog with the overrides this doc was last parsed with.
  let processOverrides: KnowledgeProcessOverrides | null = item.metadata?.process_overrides ?? null;
  let fileName = item.file_name || item.title || '';
  let fileType = item.file_type || '';
  try {
    const detail: any = await getKnowledgeDetails(item.id);
    if (detail?.success && detail.data) {
      processOverrides = detail.data.metadata?.process_overrides ?? processOverrides;
      fileName = detail.data.file_name || detail.data.title || fileName;
      fileType = detail.data.file_type || fileType;
    }
  } catch {
    // fall back to the list item's fields
  }

  try {
    const result = await uploadConfirmStore.open({
      mode: 'reparse',
      kbInfo: kbInfo.value,
      reparse: { knowledgeId: item.id, fileName, fileType, processOverrides },
    });
    if (result.mode === 'reparse' && result.reparse) {
      await submitReparse(result.reparse.knowledgeId, result.processConfig);
    }
  } catch {
    // cancelled
  }
};

const submitReparse = async (id: string, processConfig?: KnowledgeProcessOverrides) => {
  try {
    await reparseKnowledge(id, processConfig ? { process_config: processConfig } : undefined);
    delete traceAvailableById[id];
    traceAvailableById[id] = true;
    MessagePlugin.success(t('knowledgeBase.rebuildSubmitted'));
    resetPage();
    loadKnowledgeFiles(kbId.value);
    scheduleGazeStatusProbes();
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.rebuildFailed'));
  }
};

const handleScroll = () => {
  if (isFAQ.value) return;
  if (docListLoading.value) return;
  if (scrollLoading) return;
  const currentKbId = kbId.value;
  if (!currentKbId) return;
  const element = knowledgeScroll.value;
  if (element) {
    let pageNum = Math.ceil(total.value / pageSize)
    const { scrollTop, scrollHeight, clientHeight } = element;
    if (scrollTop + clientHeight >= scrollHeight - 10) {
      if (cardList.value.length < total.value && page < pageNum) {
        page++;
        scrollLoading = true;
        getKnowled({ page, page_size: pageSize, ...filterParams.value }, currentKbId).finally(() => {
          if (isCurrentKb(currentKbId)) {
            scrollLoading = false;
          }
        });
      }
    }
  }
};
const getDoc = (page: number) => {
  getfDetails(details.id, page)
};

const onDocContentCommitted = () => {
  if (details?.id) getfDetails(details.id, 1)
};

// ── 看板视图:每 UI 状态桶一栏,栏内独立分页滚动加载 ──
const BOARD_PAGE_SIZE = 20;
interface BoardColumnState {
  items: any[];
  page: number;
  total: number;
  loading: boolean;
  loadingMore: boolean;
}
const boardState = reactive<Record<UiStatusBucket, BoardColumnState>>({
  processing: { items: [], page: 1, total: 0, loading: false, loadingMore: false },
  completed: { items: [], page: 1, total: 0, loading: false, loadingMore: false },
  failed: { items: [], page: 1, total: 0, loading: false, loadingMore: false },
  cancelled: { items: [], page: 1, total: 0, loading: false, loadingMore: false },
});
const boardVisibleBuckets = computed<UiStatusBucket[]>(() =>
  selectedUiStatuses.value.length > 0 ? selectedUiStatuses.value : [...UI_STATUS_ORDER],
);

const loadBoardColumn = async (key: UiStatusBucket) => {
  if (!kbId.value || isFAQ.value) return;
  const col = boardState[key];
  col.loading = true;
  try {
    const res: any = await listKnowledgeFiles(kbId.value, {
      page: 1,
      page_size: BOARD_PAGE_SIZE,
      ...filterParams.value,
      // 看板没有文件夹行,必须递归整棵子树,否则子目录文档永远不出现
      folder_recursive: true,
      parse_status: UI_STATUS_BACKEND[key].join(','),
    });
    if (!isCurrentKb(kbId.value)) return;
    col.items = res?.data || [];
    col.total = res?.total ?? 0;
    col.page = 1;
  } catch (error) {
    console.error('Failed to load board column', key, error);
    if (isCurrentKb(kbId.value)) {
      col.items = [];
      col.total = 0;
      col.page = 1;
    }
  } finally {
    col.loading = false;
    scheduleBoardPoll();
  }
};

const loadBoardAll = () => {
  boardVisibleBuckets.value.forEach((key) => { void loadBoardColumn(key); });
};

let boardPollTimer: ReturnType<typeof setTimeout> | null = null;
const scheduleBoardPoll = () => {
  if (boardPollTimer) {
    clearTimeout(boardPollTimer);
    boardPollTimer = null;
  }
  if (viewMode.value !== 'board' || isFAQ.value || !kbId.value) return;
  const hasProcessing = boardVisibleBuckets.value.includes('processing')
    && boardState.processing.items.some((item: any) => knowledgeNeedsStatusPolling(item));
  if (!hasProcessing) return;
  boardPollTimer = setTimeout(() => {
    boardPollTimer = null;
    if (viewMode.value === 'board' && kbId.value && !isFAQ.value) loadBoardAll();
  }, 4000);
};

const loadBoardMore = async (key: UiStatusBucket) => {
  if (!kbId.value) return;
  const col = boardState[key];
  if (col.loading || col.loadingMore) return;
  if (col.items.length >= col.total) return;
  const nextPage = col.page + 1;
  col.loadingMore = true;
  try {
    const res: any = await listKnowledgeFiles(kbId.value, {
      page: nextPage,
      page_size: BOARD_PAGE_SIZE,
      ...filterParams.value,
      folder_recursive: true,
      parse_status: UI_STATUS_BACKEND[key].join(','),
    });
    if (!isCurrentKb(kbId.value)) return;
    col.items = col.items.concat(res?.data || []);
    col.total = res?.total ?? col.total;
    col.page = nextPage;
  } catch (error) {
    console.error('Failed to load more board rows', key, error);
  } finally {
    col.loadingMore = false;
    scheduleBoardPoll();
  }
};

// 进入看板 / 切换知识库时重载各栏；筛选与操作触发的刷新统一走 loadKnowledgeFiles。
watch(
  () => [viewMode.value, kbId.value, isFAQ.value],
  () => {
    if (boardPollTimer) {
      clearTimeout(boardPollTimer);
      boardPollTimer = null;
    }
    if (viewMode.value === 'board' && kbId.value && !isFAQ.value) {
      loadBoardAll();
    }
  },
  { immediate: true },
);
onUnmounted(() => {
  if (boardPollTimer) {
    clearTimeout(boardPollTimer);
    boardPollTimer = null;
  }
});

const syncDocumentSummaryState = (state: { id?: string; summary_status?: string; description?: string }) => {
  if (!state?.id) return;
  const card = cardList.value.find((item: KnowledgeCard) => item.id === state.id);
  if (!card) return;
  if (typeof state.summary_status === 'string' && state.summary_status) {
    card.summary_status = state.summary_status;
  }
  if (typeof state.description === 'string') {
    card.description = state.description;
  }
};

const toggleSelectRow = (id: string, checked: boolean, shiftKey?: boolean) => {
  const items = cardList.value || [];
  const idx = items.findIndex((i: KnowledgeCard) => i.id === id);
  if (shiftKey && lastSelectedIndex >= 0 && idx >= 0) {
    const [s, e] = idx < lastSelectedIndex
      ? [idx, lastSelectedIndex]
      : [lastSelectedIndex, idx];
    for (let i = s; i <= e; i++) {
      if (checked) selectedIds.value.add(items[i].id);
      else selectedIds.value.delete(items[i].id);
    }
  } else {
    if (checked) selectedIds.value.add(id);
    else selectedIds.value.delete(id);
  }
  lastSelectedIndex = idx;
};

const onCardGridCheckboxChange = (id: string, checked: boolean, ctx?: { e?: Event }) => {
  const me = ctx?.e as MouseEvent | undefined;
  toggleSelectRow(id, checked, !!me?.shiftKey);
};

const toggleSelectAll = (checked: boolean) => {
  if (checked) {
    for (const item of cardList.value || []) selectedIds.value.add(item.id);
  } else {
    for (const item of cardList.value || []) selectedIds.value.delete(item.id);
  }
};

const toggleBoardSelect = (id: string, checked: boolean) => {
  if (checked) selectedIds.value.add(id);
  else selectedIds.value.delete(id);
};

const toggleBoardColumn = (key: string, checked: boolean) => {
  for (const item of boardState[key as UiStatusBucket]?.items || []) {
    if (checked) selectedIds.value.add(item.id);
    else selectedIds.value.delete(item.id);
  }
};

const clearSelection = () => {
  selectedIds.value.clear();
  lastSelectedIndex = -1;
};

// Batch (multi-select) mode mirrors the session list's "批量管理" UX: while off,
// no checkbox is rendered so the title doesn't jitter on hover; while on,
// checkboxes are persistent and clicking a card toggles its selection.
const batchMode = ref(false);
const toggleBatchMode = () => {
  batchMode.value = !batchMode.value;
  if (!batchMode.value) clearSelection();
};
// "取消选择" / 退出批量管理：清空选择，并退出 grid 视图下的批量模式。
const handleBatchCancel = () => {
  clearSelection();
  batchMode.value = false;
};
// 切到卡片视图时，如果列表视图里已经勾选过文档，需要自动开启批量管理模式，
// 否则卡片视图默认不渲染 checkbox，会看不到勾选态。
// 列表视图 checkbox 联动：切到卡片时保留选择并进入批量态。
// 进入/离开看板时清空选择，避免跨视图隐藏项留在批量条里。
watch(viewMode, (mode, previous) => {
  if (mode === 'board' || previous === 'board') {
    clearSelection();
    batchMode.value = false;
  } else if (mode === 'grid' && selectedIds.value.size > 0) {
    batchMode.value = true;
  }
});
// Triggered from a card / row "..." menu — match the session-list UX where
// the menu item simply opens batch mode (no auto-selection).
const handleEnterBatchFromCard = (item: any) => {
  if (item) item.isMore = false;
  moreIndex.value = -1;
  clearSelection();
  batchMode.value = true;
};
const {
  onContainerMouseDown: onDocMarqueeMouseDown,
  marqueeVisible: docMarqueeVisible,
  marqueeMode: docMarqueeMode,
  boxStyle: docMarqueeBoxStyle,
  shouldSuppressClick: shouldSuppressDocClick,
} = useMarqueeSelect({
  containerRef: knowledgeScroll,
  itemSelector: '.knowledge-card[data-select-id], .doc-list-row[data-select-id]',
  selectedIds,
  getItemId: (el) => el.dataset.selectId || null,
  enabled: computed(() => !isFAQ.value && cardList.value.length > 0),
  onSelectionStart: () => {
    batchMode.value = true;
  },
});

const isManualDraftKnowledge = (item: KnowledgeCard) =>
  item.type === 'manual' && item.parse_status === 'draft';

const openKnowledgeItem = (item: KnowledgeCard) => {
  if (shouldSuppressDocClick()) return;
  if (isManualDraftKnowledge(item)) {
    const index = cardList.value.findIndex((c) => c.id === item.id);
    if (index >= 0) {
      handleManualEdit(index, item);
      return;
    }
  }
  openCardDetails(item);
};

// Stop observing a previous KB when navigating, including away and back.
let deleteGeneration = 0;
watch(kbId, () => {
  deleteGeneration++;
  batchDeleting.value = false;
});
onUnmounted(() => { deleteGeneration++; });

const deleteKnowledgeDocuments = async (
  ids: string[],
  submit: () => Promise<any>,
  batch: boolean,
) => {
  if (batchDeleting.value || batchReparsing.value || ids.length === 0) return;
  const targetKbId = kbId.value;
  const generation = ++deleteGeneration;
  const isActive = () => generation === deleteGeneration && isCurrentKb(targetKbId);
  batchDeleting.value = true;
  let submitted = false;
  try {
    const res = await submit();
    if (!isActive()) return;
    if (!res?.success) {
      MessagePlugin.error(res?.message || t('knowledgeBase.batchDeleteFailed'));
      return;
    }
    submitted = true;
    MessagePlugin.info(t('knowledgeBase.deleteSubmitted'));
    if (batch) {
      clearSelection();
      batchMode.value = false;
    }
    const result = await waitForKnowledgeDeletion(
      ids,
      async (queryIds) => {
        const query = new URLSearchParams();
        queryIds.forEach(id => query.append('ids', id));
        return await batchQueryKnowledge(query.toString(), targetKbId) as any;
      },
      { isActive },
    );
    if (!isActive() || result === 'cancelled') return;
    if (result === 'completed') {
      MessagePlugin.success(batch
        ? t('knowledgeBase.batchDeleteSuccess', { count: ids.length })
        : t('knowledgeBase.deleteSuccess'));
    } else if (result === 'failed') {
      MessagePlugin.error(t('knowledgeBase.deleteTaskFailed'));
    } else {
      MessagePlugin.info(t('knowledgeBase.deletePending'));
    }
  } catch (e: any) {
    if (!isActive()) return;
    if (submitted) {
      MessagePlugin.warning(t('knowledgeBase.deleteStatusUnavailable'));
    } else {
      MessagePlugin.error(e?.message || t('knowledgeBase.batchDeleteFailed'));
    }
  } finally {
    if (isActive()) {
      batchDeleting.value = false;
      if (submitted) {
        resetPage();
        await loadKnowledgeFiles(targetKbId);
        if (isActive()) {
          void loadTags(targetKbId, true);
          void loadFolderTree(targetKbId);
        }
      }
    }
  }
};

const confirmBatchDelete = () => {
  const targetKbId = kbId.value;
  const ids = Array.from(selectedIds.value);
  return deleteKnowledgeDocuments(ids, () => batchDeleteKnowledge(targetKbId, ids), true);
};

const handleBatchTag = () => {
  if (batchDeleting.value || batchReparsing.value || batchTagging.value || selectedIds.value.size === 0) return;
  batchTagDialogVisible.value = true;
};

const onBatchTagConfirm = async (tagIds: string[]) => {
  if (batchTagging.value || selectedIds.value.size === 0) return;
  const ids = Array.from(selectedIds.value);
  const updateMap: Record<string, string[]> = {};
  for (const id of ids) {
    updateMap[id] = tagIds;
  }
  batchTagging.value = true;
  try {
    await updateKnowledgeTagBatch({ updates: updateMap });
    MessagePlugin.success(t('knowledgeBase.batchTagSuccess', { count: ids.length }));
    batchTagDialogVisible.value = false;
    clearSelection();
    batchMode.value = false;
    resetPage();
    loadKnowledgeFiles(kbId.value);
    loadTags(kbId.value, true);
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('knowledgeBase.batchTagFailed'));
  } finally {
    batchTagging.value = false;
  }
};

const confirmCancelParseKnowledge = async (item: KnowledgeCard) => {
  if (!item?.id) return;
  try {
    await cancelKnowledgeParse(item.id);
    MessagePlugin.success(t('knowledgeBase.cancelParseSubmitted'));
    loadKnowledgeFiles(kbId.value);
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('knowledgeBase.cancelParseFailed'));
  }
};

const downloadKnowledge = async (item: KnowledgeCard) => {
  if (!item?.id) return;
  try {
    const file = await downKnowledgeDetails(item.id);
    const objectUrl = URL.createObjectURL(file);
    const link = document.createElement('a');
    const fileName = resolveKnowledgeDownloadFileName(item);
    link.style.display = 'none';
    link.href = objectUrl;
    link.download = fileName;
    document.body.appendChild(link);
    link.click();
    nextTick(() => {
      link.remove();
      URL.revokeObjectURL(objectUrl);
    });
  } catch {
    MessagePlugin.error(t('file.downloadFailed'));
  }
};

// Bridge card-view actions back to existing per-card handlers.
const handleCardAction = (
  action: 'download' | 'edit' | 'reparse' | 'cancel-parse' | 'move' | 'move-folder' | 'delete' | 'view-trace' | 'batch-manage' | 'lifecycle',
  item: KnowledgeCard,
) => {
  const idx = (cardList.value || []).findIndex((i: KnowledgeCard) => i.id === item.id);
  if (action === 'download') return downloadKnowledge(item);
  if (action === 'edit') return handleManualEdit(idx, item);
  if (action === 'reparse') {
    if (isParseInFlight(item.parse_status)) return onReparseMenuClick(idx, item);
    return confirmRebuildKnowledge(idx, item);
  }
  if (action === 'cancel-parse') return confirmCancelParseKnowledge(item);
  if (action === 'move') return handleMoveKnowledge(item);
  if (action === 'delete') return confirmDeleteKnowledge(idx, item);
  if (action === 'view-trace') return handleViewTrace(idx, item);
  if (action === 'batch-manage') return handleEnterBatchFromCard(item);
  if (action === 'lifecycle') return confirmLifecycleChange(item);
};

// Bridge list-view actions back to existing per-card handlers.
const handleListAction = (
  action: 'download' | 'edit' | 'reparse' | 'cancel-parse' | 'move' | 'move-folder' | 'delete' | 'view-trace' | 'batch-manage' | 'lifecycle',
  item: KnowledgeCard,
) => {
  const idx = (cardList.value || []).findIndex((i: KnowledgeCard) => i.id === item.id);
  if (action === 'download') return downloadKnowledge(item);
  if (action === 'edit') return handleManualEdit(idx, item);
  if (action === 'reparse') return confirmRebuildKnowledge(idx, item);
  if (action === 'cancel-parse') return confirmCancelParseKnowledge(item);
  if (action === 'move') return handleMoveKnowledge(item);
  if (action === 'delete') return confirmDeleteKnowledge(idx, item);
  if (action === 'view-trace') return handleViewTrace(idx, item);
  if (action === 'batch-manage') return handleEnterBatchFromCard(item);
  if (action === 'lifecycle') return confirmLifecycleChange(item);
};

const handleBoardAction = (action: any, item: any) => handleListAction(action, item);

// 废止/恢复生效：状态变化立即重推检索侧，这里只做一次确认。
const confirmLifecycleChange = (item: KnowledgeCard) => {
  const restoring = item.lifecycle_status === 'expired';
  const fileName = item.file_name || item.title || item.id;
  const dialog = DialogPlugin.confirm({
    header: t(restoring ? 'knowledgeBase.restoreEffective' : 'knowledgeBase.markExpired'),
    body: t(
      restoring ? 'knowledgeBase.restoreEffectiveConfirm' : 'knowledgeBase.markExpiredConfirm',
      { fileName },
    ),
    confirmBtn: {
      content: t('common.confirm'),
      theme: restoring ? 'primary' : 'danger',
    },
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      dialog.hide();
      try {
        await updateKnowledgeLifecycle(item.id, {
          status: restoring ? 'effective' : 'expired',
        });
        MessagePlugin.success(t(
          restoring ? 'knowledgeBase.restoreEffectiveDone' : 'knowledgeBase.markExpiredDone',
        ));
        await loadKnowledgeList();
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('knowledgeBase.lifecycleFailed'));
      }
    },
  });
};

// Clear selection on filter/tag/kb change to avoid acting on hidden items.
watch(
  [selectedTagIds, docSearchKeyword, selectedFileType, selectedUiStatuses, selectedSource, updatedTimeRange, kbId],
  () => {
    clearSelection();
  },
);

// After cardList reloads: stable keys rely on correct indices for shift-range; clamp anchor index.
watch(cardList, () => {
  const items = cardList.value || [];
  const n = items.length;
  if (lastSelectedIndex >= n) {
    lastSelectedIndex = n > 0 ? n - 1 : -1;
  }
  if (moreIndex.value >= n) {
    moreIndex.value = -1;
  }
  if (selectedIds.value.size === 0) return;
  const visible = new Set(items.map((i: KnowledgeCard) => i.id));
  if (viewMode.value === 'board') {
    for (const key of boardVisibleBuckets.value) {
      for (const item of boardState[key]?.items || []) visible.add(item.id);
    }
  }
  for (const id of selectedIds.value) {
    if (!visible.has(id)) selectedIds.value.delete(id);
  }
}, { deep: false });

// 处理知识库编辑成功后的回调
const handleKBEditorSuccess = (kbIdValue: string) => {
  chatResources.invalidateKnowledgeBaseDetail(kbIdValue);
  chatResources.invalidate('knowledgeBases');
  loadKnowledgeList();
  if (kbIdValue === kbId.value) {
    loadKnowledgeBaseInfo(kbIdValue, true);
  }
};

const getTitle = (session_id: string, value: string) => {
  const now = new Date().toISOString();
  let obj = {
    title: t('knowledgeBase.newSession'),
    path: `chat/${session_id}`,
    id: session_id,
    isMore: false,
    isNoTitle: true,
    created_at: now,
    updated_at: now
  };
  usemenuStore.updataMenuChildren(obj);
  usemenuStore.changeIsFirstSession(true);
  usemenuStore.changeFirstQuery(value);
  router.push(`/platform/chat/${session_id}`);
};

async function createNewSession(value: string): Promise<void> {
  // Session 不再和知识库绑定，直接创建 Session
  createSessions({}).then(res => {
    if (res.data && res.data.id) {
      getTitle(res.data.id, value);
    } else {
      // 错误处理
      console.error(t('knowledgeBase.createSessionFailed'));
    }
  }).catch(error => {
    console.error(t('knowledgeBase.createSessionError'), error);
  });
}
</script>

<template>
  <div class="kb-detail-root">
  <template v-if="!isFAQ">
    <div ref="dialogHostRef" class="knowledge-layout">
      <div class="document-header">
        <PageTopbar>
          <template #lead>
            <h2 class="document-breadcrumb">
              <button type="button" class="breadcrumb-link" @click="handleNavigateToKbList">
                {{ $t('menu.knowledgeBase') }}
              </button>
              <t-icon name="chevron-right" class="breadcrumb-separator" />
              <KBSwitcherDropdown v-if="knowledgeList.length" :kb-list="knowledgeList" :current-kb-id="kbId"
                @select="(id) => handleKnowledgeDropdownSelect({ value: id })">
                <button type="button" class="breadcrumb-link dropdown" :disabled="!kbId">
                  <template v-if="!kbInfo">
                    <t-skeleton animation="gradient" :row-col="[{ width: '120px', height: '20px' }]" />
                  </template>
                  <template v-else>
                    <span>{{ kbInfo.name }}</span>
                    <t-icon name="chevron-down" />
                  </template>
                </button>
              </KBSwitcherDropdown>
              <button v-else type="button" class="breadcrumb-link" :disabled="!kbId" @click="handleNavigateToCurrentKB">
                <template v-if="!kbInfo">
                  <t-skeleton animation="gradient" :row-col="[{ width: '120px', height: '20px' }]" />
                </template>
                <template v-else>
                  {{ kbInfo.name }}
                </template>
              </button>
              <t-icon name="chevron-right" class="breadcrumb-separator" />
              <template v-if="isGaze">
                <span :class="['breadcrumb-tab', { active: activeKbTab === 'documents' }]"
                  @click="activeKbTab = 'documents'">{{ $t('knowledgeEditor.gazeBrowser.tabDocuments') }}</span>
                <span class="breadcrumb-tab-sep">/</span>
                <span :class="['breadcrumb-tab', { active: activeKbTab === 'gaze', indexing: gazeIsIndexing }]"
                  @click="activeKbTab = 'gaze'">
                  Gaze
                  <t-tooltip v-if="gazeIsIndexing" :content="gazeIndexingTip" placement="bottom">
                    <t-loading size="small" class="breadcrumb-tab-indicator" />
                  </t-tooltip>
                </span>
                <span class="breadcrumb-tab-sep">/</span>
                <t-tooltip :content="$t('knowledgeEditor.gazeBrowser.tabGraphTip')" placement="bottom">
                  <span :class="['breadcrumb-tab', { active: activeKbTab === 'graph', indexing: gazeIsIndexing }]"
                    @click="activeKbTab = 'graph'">
                    {{ $t('knowledgeEditor.gazeBrowser.tabGraph') }}
                    <t-tooltip v-if="gazeIsIndexing" :content="gazeIndexingTip" placement="bottom">
                      <t-loading size="small" class="breadcrumb-tab-indicator" />
                    </t-tooltip>
                  </span>
                </t-tooltip>
              </template>
              <template v-else>
                <span :class="['breadcrumb-tab', { active: activeKbTab === 'documents' }]"
                  @click="activeKbTab = 'documents'">{{ $t('knowledgeEditor.document.title') }}</span>
              </template>
            </h2>
          </template>
          <template #actions>
            <div class="kb-title-actions">
              <KBInfoPopover v-if="kbInfo && !authStore.isLiteMode" :kb-info="kbInfo"
                :supported-file-types="[...supportedFileTypes]" />
              <t-tooltip v-if="kbId" content="添加代码项目" placement="top">
                <button type="button" class="kb-settings-button" @click="codeSourceVisible = true">
                  <t-icon name="code" size="16px" />
                </button>
              </t-tooltip>
              <t-tooltip v-if="kbId" :content="$t('graphView.entry.tooltip')" placement="top">
                <button type="button" class="kb-settings-button" data-testid="kb-open-graph"
                  :aria-label="$t('graphView.entry.tooltip')" @click="openGraphView">
                  <t-icon name="relation" size="16px" />
                </button>
              </t-tooltip>
              <t-popup v-model:visible="kbMoreVisible" trigger="click" placement="bottom-right" overlay-class-name="card-more">
                <button
                  type="button"
                  class="kb-settings-button"
                  :aria-label="$t('knowledgeBase.moreActions')"
                  :title="$t('knowledgeBase.moreActions')"
                  :disabled="clearingKnowledge || !kbId"
                >
                  <t-loading v-if="clearingKnowledge" size="small" />
                  <t-icon v-else name="more" size="16px" />
                </button>
                <template #content>
                  <div class="kb-more-menu" @click.stop>
                    <button
                      type="button"
                      class="kb-more-menu__item"
                      :disabled="engineSyncing || !kbId"
                      @click="kbMoreVisible = false; handleTriggerEngineSync()"
                    >
                      <t-icon name="refresh" size="15px" />
                      <span>{{ $t('knowledgeBase.engineSync.title') }}</span>
                    </button>
                    <button
                      type="button"
                      class="kb-more-menu__item"
                      :disabled="!kbId"
                      @click="kbMoreVisible = false; handleOpenKBSettings()"
                    >
                      <t-icon name="setting" size="15px" />
                      <span>{{ $t('knowledgeBase.settings') }}</span>
                    </button>
                    <button
                      type="button"
                      class="kb-more-menu__item"
                      :disabled="!kbId"
                      @click="kbMoreVisible = false; openTrashDialog()"
                    >
                      <t-icon name="delete" size="15px" />
                      <span>{{ $t('knowledgeBase.trash.title') }}</span>
                    </button>
                    <div class="kb-more-menu__divider" aria-hidden="true" />
                    <button
                      type="button"
                      class="kb-more-menu__item kb-more-menu__item--danger"
                      :disabled="clearingKnowledge || !kbId"
                      @click="confirmClearKnowledgeBase"
                    >
                      <t-icon name="close-circle" size="15px" />
                      <span>{{ clearingKnowledge ? $t('knowledgeBase.clearingKb') : $t('knowledgeBase.clearKb') }}</span>
                    </button>
                  </div>
                </template>
              </t-popup>
            </div>
          </template>
        </PageTopbar>
        <div class="knowledge-header-notes">
          <p class="document-subtitle">
            <MagicShinyText :text="$t('knowledgeEditor.document.subtitle')" :shimmer-width="140" />
          </p>
          <p v-if="unsupportedFileTypes.length" class="parser-hint" @click="goToParserSettings">
            <t-icon name="info-circle" class="parser-hint-icon" />
            <span>{{$t('knowledgeBase.unsupportedTypesHint', {
              types: unsupportedFileTypes.map(t => '.' + t).join('、')
            })
              }}</span>
            <span class="parser-hint-link">{{ $t('knowledgeBase.goToParserSettings') }} →</span>
          </p>
          <p v-if="missingStorageEngine" class="storage-engine-warning" @click="handleOpenKBSettings">
            <t-icon name="info-circle" class="warning-icon" />
            <span>{{ $t('knowledgeBase.missingStorageEngine') }}</span>
            <span class="warning-link">{{ $t('knowledgeBase.goToStorageSettings') }} →</span>
          </p>
        </div>
      </div>

      <!-- Gaze Browser / Graph (shown when gaze or graph tab is active) -->
      <div v-if="isGaze && (activeKbTab === 'gaze' || activeKbTab === 'graph')" class="gaze-main-area">
        <GazeBrowser v-if="kbId" :knowledge-base-id="kbId" :view="activeKbTab === 'graph' ? 'graph' : 'browser'"
          @open-source-doc="openSourceDoc" @status-change="onGazeStatusChange"
          @view-graph="onViewGazeInGraph" />
      </div>

      <template v-if="activeKbTab === 'documents' || !isGaze">
        <div class="knowledge-main">
          <KbFolderTree v-if="showFolderTree && !folderTreeCollapsed" :tree="folderTree" :selected-path="selectedFolderPath"
            :loading="folderTreeLoading"
            @select="handleFolderSelect" @update:collapsed="handleFolderTreeCollapsedChange"
            @rename="handleFolderRename" @create="openFolderCreate" @move="openFolderMove" @delete="handleFolderDelete"
            @drop-move="handleFolderDrop" />
          <div class="tag-content">
            <div class="doc-card-area">
              <nav v-if="showFolderTree" class="doc-folder-path"
                :aria-label="$t('knowledgeBase.folderTree.title')">
                <t-tooltip v-if="folderTreeCollapsed" :content="$t('knowledgeBase.folderTree.expand')" placement="top">
                  <button type="button" class="doc-folder-path__tree-toggle"
                    :aria-label="$t('knowledgeBase.folderTree.expand')"
                    @click="handleFolderTreeCollapsedChange(false)">
                    <t-icon name="folder" size="14px" />
                  </button>
                </t-tooltip>
                <span v-if="!folderBreadcrumbs.length" class="doc-folder-path__crumb is-current">
                  {{ $t('knowledgeBase.folderTree.rootRow') }}
                </span>
                <button v-else type="button" class="doc-folder-path__crumb"
                  @click="handleFolderSelect('')">
                  {{ $t('knowledgeBase.folderTree.rootRow') }}
                </button>
                <template v-for="(crumb, index) in folderBreadcrumbs" :key="crumb.path">
                  <t-icon name="chevron-right" class="doc-folder-path__sep" />
                  <span v-if="index === folderBreadcrumbs.length - 1" class="doc-folder-path__crumb is-current">
                    {{ crumb.name }}
                  </span>
                  <button v-else type="button" class="doc-folder-path__crumb" @click="handleFolderSelect(crumb.path)">
                    {{ crumb.name }}
                  </button>
                </template>
                <!-- Filtering silently widens the scope to sub-folders, so say so. -->
                <span v-if="isFiltering" class="doc-folder-path__scope">
                  {{ $t('knowledgeBase.folderTree.searchingSubtree') }}
                </span>
              </nav>
              <div class="doc-filter-bar">
                <t-input v-model.trim="docSearchKeyword" :placeholder="$t('knowledgeBase.docSearchPlaceholder')"
                  clearable class="doc-search-input" @clear="loadKnowledgeFiles(kbId)"
                  @enter="loadKnowledgeFiles(kbId)">
                  <template #prefix-icon>
                    <t-icon name="search" size="16px" />
                  </template>
                </t-input>
                <div class="doc-filter-bar__filters">
                <t-popup v-model:visible="tagFilterPanelVisible" trigger="click" placement="bottom-left"
                  overlay-class-name="tag-filter-popup" :overlay-inner-style="{ padding: 0 }">
                  <template #content>
                    <div class="tag-filter-panel" @click.stop>
                      <div class="tag-filter-panel__header">
                        <div class="tag-filter-panel__title">
                          <span>{{ $t('knowledgeBase.tagFilterTitle') }}</span>
                          <span class="tag-filter-panel__count">({{ sidebarCategoryCount }})</span>
                        </div>
                      </div>
                      <div class="tag-search-bar">
                        <t-input v-model.trim="tagSearchQuery" size="small"
                          :placeholder="$t('knowledgeBase.tagSearchPlaceholder')" clearable>
                          <template #prefix-icon>
                            <t-icon name="search" size="14px" />
                          </template>
                        </t-input>
                      </div>
                      <div class="tag-filter-panel__body">
                        <template v-if="tagLoading && !sidebarTags.length">
                          <div class="tag-filter-chips">
                            <div v-for="n in 8" :key="'skel-tag-' + n" class="tag-filter-chip-skeleton">
                              <t-skeleton animation="gradient"
                                :row-col="[{ width: '56px', height: '24px', type: 'rect' }]" />
                            </div>
                          </div>
                        </template>
                        <template v-else>
                          <div class="tag-filter-chips">
                            <button
                              v-for="tag in sidebarTags"
                              :key="tag.id"
                              type="button"
                              class="tag-filter-chip"
                              :class="{ active: isTagFilterActive(tag.id) }"
                              :title="`${tag.name} (${tag.knowledge_count || 0})`"
                              @click="handleTagRowClick(tag.id)"
                            >
                              <span class="tag-filter-chip__label">{{ tag.name }}</span>
                              <span class="tag-filter-chip__count">{{ tag.knowledge_count || 0 }}</span>
                            </button>
                          </div>
                          <div v-if="!sidebarTags.length" class="tag-empty-state">
                            {{ $t('knowledgeBase.tagEmptyResult') }}
                          </div>
                          <div v-if="tagHasMore" class="tag-load-more">
                            <t-button variant="text" size="small" :loading="tagLoadingMore"
                              @click.stop="kbId && loadTags(kbId)">
                              {{ $t('tenant.loadMore') }}
                            </t-button>
                          </div>
                        </template>
                      </div>
                      <div class="tag-filter-panel__footer">
                        <t-button variant="text" size="small" class="tag-manage-link" @click="openTagManageDrawer">
                          {{ $t('knowledgeBase.tagManageLink') }}
                        </t-button>
                      </div>
                    </div>
                  </template>
                  <div class="doc-filter-field">
                    <button type="button" class="doc-tag-filter-trigger doc-filter-field__control"
                      :class="{ open: tagFilterPanelVisible, 'is-placeholder': isTagFilterPlaceholder }"
                      :aria-label="$t('knowledgeBase.tagFilterTitle')"
                      :title="activeTagFilterTitle"
                      @mouseenter="tagFilterTriggerHover = true"
                      @mouseleave="tagFilterTriggerHover = false">
                      <span class="doc-tag-filter-trigger__prefix" aria-hidden="true">
                        <svg class="doc-tag-filter-trigger__icon" :class="{ 'is-active': tagFilterPanelVisible }" viewBox="0 0 50 50" aria-hidden="true">
  <path class="tag-light" fill-rule="evenodd" d="M36.00 2.50L35.50 3.00L36.00 3.50L36.50 4.00L37.00 4.50L37.50 5.00L38.00 5.50L38.50 6.00L39.00 6.50L39.50 7.00L40.00 7.50L40.50 8.00L41.00 8.50L41.50 9.00L41.00 9.50L40.50 10.00L41.00 10.50L41.50 11.00L42.00 11.50L42.50 12.00L43.00 12.50L43.50 13.00L44.00 13.50L44.50 14.00L44.50 15.00L44.50 16.00L44.50 17.00L44.50 18.00L44.50 19.00L44.50 20.00L44.50 21.00L44.50 22.00L44.50 23.00L44.50 24.00L44.50 25.00L44.00 25.50L43.50 26.00L43.00 26.50L42.50 27.00L42.00 27.50L41.00 27.50L40.50 28.00L40.00 28.50L39.50 29.00L39.50 30.00L39.00 30.50L38.50 31.00L38.00 31.50L37.50 32.00L37.00 32.50L36.50 33.00L36.00 33.50L35.50 34.00L35.00 34.50L34.50 35.00L34.00 35.50L33.50 36.00L33.00 36.50L32.50 37.00L32.00 37.50L31.50 38.00L31.00 38.50L30.50 39.00L30.00 39.50L29.50 40.00L29.00 40.50L28.50 41.00L28.00 41.50L27.50 42.00L27.00 42.50L26.50 43.00L26.00 43.50L25.50 44.00L25.00 44.50L24.00 44.50L23.50 44.00L23.00 43.50L22.50 43.00L22.00 42.50L21.50 42.00L21.00 41.50L20.50 41.00L20.00 40.50L19.50 40.00L19.00 39.50L18.50 39.00L18.00 38.50L17.50 38.00L17.00 37.50L16.50 38.00L17.00 38.50L17.50 39.00L17.00 39.50L16.50 40.00L17.00 40.50L17.50 41.00L18.00 41.50L18.50 42.00L19.00 42.50L19.50 43.00L20.00 43.50L20.50 44.00L21.00 44.50L21.50 45.00L22.00 45.50L22.50 45.00L23.00 44.50L23.50 45.00L24.00 45.50L25.00 45.50L25.50 46.00L26.00 46.50L26.50 46.00L27.00 45.50L27.50 45.00L28.00 44.50L28.50 44.00L29.00 43.50L29.50 43.00L30.00 42.50L30.50 42.00L31.00 41.50L31.50 41.00L32.00 40.50L32.50 40.00L33.00 39.50L33.50 39.00L34.00 38.50L34.50 38.00L35.00 37.50L35.50 37.00L36.00 36.50L36.50 36.00L37.00 35.50L37.50 35.00L38.00 34.50L38.50 34.00L39.00 33.50L39.50 33.00L40.00 32.50L40.50 32.00L41.00 31.50L41.50 32.00L42.00 32.50L42.50 33.00L43.00 33.50L43.50 33.00L44.00 32.50L45.00 32.50L45.50 33.00L46.00 33.50L46.50 33.00L46.00 32.50L45.50 32.00L45.00 31.50L44.00 31.50L43.50 32.00L43.00 32.50L42.50 32.00L42.00 31.50L41.50 31.00L42.00 30.50L42.50 30.00L43.00 29.50L43.50 29.00L44.00 28.50L44.50 29.00L45.00 29.50L45.50 29.00L46.00 28.50L46.50 28.00L46.50 27.00L46.00 26.50L45.50 27.00L45.50 28.00L45.00 28.50L44.50 28.00L44.00 27.50L43.50 27.00L44.00 26.50L44.50 26.00L45.00 25.50L45.50 25.00L45.50 24.00L45.50 23.00L45.50 22.00L45.50 21.00L45.50 20.00L45.50 19.00L45.50 18.00L45.50 17.00L45.50 16.00L45.50 15.00L45.50 14.00L46.00 13.50L46.50 13.00L46.00 12.50L45.50 12.00L45.00 11.50L44.50 11.00L44.00 10.50L43.50 10.00L43.00 9.50L42.50 9.00L42.00 8.50L41.50 8.00L41.00 7.50L40.50 7.00L40.00 6.50L39.50 6.00L39.00 5.50L38.50 5.00L38.00 4.50L37.50 4.00L37.00 3.50L36.50 3.00L36.00 2.50Z M22.00 3.50L21.50 4.00L21.00 4.50L20.50 5.00L20.00 5.50L19.50 6.00L19.00 6.50L18.50 7.00L18.00 7.50L17.50 8.00L17.00 8.50L16.50 9.00L16.00 9.50L15.50 10.00L15.00 10.50L14.50 11.00L15.00 11.50L15.50 11.00L16.00 10.50L16.50 10.00L17.00 9.50L17.50 9.00L18.00 8.50L18.50 8.00L19.00 7.50L19.50 7.00L20.00 6.50L20.50 6.00L21.00 5.50L21.50 5.00L22.00 4.50L22.50 4.00L22.00 3.50Z M30.00 8.50L29.50 9.00L30.00 9.50L31.00 9.50L32.00 9.50L33.00 9.50L34.00 9.50L35.00 9.50L36.00 9.50L37.00 9.50L38.00 9.50L39.00 9.50L39.50 9.00L39.00 8.50L38.00 8.50L37.00 8.50L36.00 8.50L35.00 8.50L34.00 8.50L33.00 8.50L32.00 8.50L31.00 8.50L30.00 8.50Z M42.00 9.50L41.50 10.00L42.00 10.50L42.50 10.00L42.00 9.50Z M43.00 10.50L42.50 11.00L43.00 11.50L43.50 11.00L43.00 10.50Z M26.00 11.50L25.50 12.00L25.00 12.50L24.50 13.00L24.00 13.50L23.50 14.00L23.00 14.50L22.50 15.00L22.00 15.50L21.50 16.00L21.00 16.50L20.50 17.00L21.00 17.50L21.50 17.00L22.00 16.50L22.50 16.00L23.00 15.50L23.50 15.00L24.00 14.50L24.50 14.00L25.00 13.50L25.50 13.00L26.00 12.50L26.50 12.00L26.00 11.50Z M39.00 11.50L38.50 12.00L39.00 12.50L39.50 12.00L39.00 11.50Z M44.00 11.50L43.50 12.00L44.00 12.50L44.50 12.00L44.00 11.50Z M37.00 12.50L36.50 13.00L37.00 13.50L37.50 14.00L38.00 14.50L38.50 14.00L38.00 13.50L37.50 13.00L37.00 12.50Z M41.00 12.50L40.50 13.00L40.00 13.50L39.50 14.00L40.00 14.50L40.50 14.00L41.00 13.50L41.50 13.00L41.00 12.50Z M45.00 12.50L44.50 13.00L45.00 13.50L45.50 13.00L45.00 12.50Z M42.00 14.50L41.50 15.00L42.00 15.50L42.50 15.00L42.00 14.50Z M38.00 15.50L37.50 16.00L37.00 16.50L36.50 17.00L37.00 17.50L37.50 18.00L37.50 19.00L38.00 19.50L38.50 19.00L38.50 18.00L38.00 17.50L37.50 17.00L38.00 16.50L38.50 16.00L38.00 15.50Z M40.00 15.50L39.50 16.00L40.00 16.50L40.50 17.00L41.00 17.50L41.50 17.00L41.00 16.50L40.50 16.00L40.00 15.50Z M8.00 16.50L7.50 17.00L7.00 17.50L6.50 18.00L6.00 18.50L5.50 19.00L5.00 19.50L4.50 20.00L5.00 20.50L5.50 20.00L6.00 19.50L6.50 19.00L7.00 18.50L7.50 18.00L8.00 17.50L8.50 17.00L8.00 16.50Z M27.00 16.50L26.50 17.00L27.00 17.50L27.50 17.00L27.00 16.50Z M24.00 18.50L23.50 19.00L23.00 19.50L22.50 20.00L22.00 20.50L21.50 21.00L21.00 21.50L20.50 22.00L21.00 22.50L21.50 22.00L22.00 21.50L22.50 21.00L23.00 20.50L23.50 20.00L24.00 19.50L24.50 19.00L24.00 18.50Z M31.00 19.50L30.50 20.00L31.00 20.50L31.50 21.00L32.00 21.50L32.50 22.00L33.00 22.50L33.50 23.00L34.00 23.50L34.50 24.00L35.00 24.50L35.50 25.00L36.00 25.50L36.50 25.00L36.00 24.50L35.50 24.00L35.00 23.50L34.50 23.00L34.00 22.50L33.50 22.00L33.00 21.50L32.50 21.00L32.00 20.50L31.50 20.00L31.00 19.50Z M40.00 21.50L39.50 22.00L39.50 23.00L39.50 24.00L39.00 24.50L38.50 25.00L38.50 26.00L39.00 26.50L39.50 26.00L40.00 25.50L40.50 25.00L40.50 24.00L40.50 23.00L40.50 22.00L40.00 21.50Z M6.00 25.50L5.50 26.00L6.00 26.50L6.50 27.00L7.00 27.50L7.50 27.00L7.00 26.50L6.50 26.00L6.00 25.50Z M43.00 27.50L42.50 28.00L43.00 28.50L43.50 28.00L43.00 27.50Z M8.00 28.50L7.50 29.00L8.00 29.50L8.50 29.00L8.00 28.50Z M37.00 28.50L36.50 29.00L36.00 29.50L35.50 30.00L35.00 30.50L34.50 31.00L34.00 31.50L33.50 32.00L33.00 32.50L32.50 33.00L32.00 33.50L31.50 34.00L31.00 34.50L30.50 35.00L30.00 35.50L29.50 36.00L29.00 36.50L28.50 37.00L29.00 37.50L29.50 37.00L30.00 36.50L30.50 36.00L31.00 35.50L31.50 35.00L32.00 34.50L32.50 34.00L33.00 33.50L33.50 33.00L34.00 32.50L34.50 32.00L35.00 31.50L35.50 31.00L36.00 30.50L36.50 30.00L37.00 29.50L37.50 29.00L37.00 28.50Z M41.00 28.50L40.50 29.00L40.50 30.00L41.00 30.50L41.50 30.00L42.00 29.50L42.50 29.00L42.00 28.50L41.00 28.50Z M10.00 29.50L9.50 30.00L9.00 30.50L8.50 31.00L9.00 31.50L9.50 32.00L10.00 32.50L10.50 33.00L11.00 33.50L11.50 34.00L12.00 34.50L12.50 35.00L13.00 35.50L13.50 35.00L14.00 34.50L14.50 34.00L14.00 33.50L13.50 33.00L13.00 32.50L12.50 32.00L12.00 31.50L11.50 31.00L11.00 30.50L10.50 30.00L10.00 29.50Z M15.00 29.50L14.50 30.00L15.00 30.50L15.50 31.00L16.00 31.50L16.50 32.00L17.00 32.50L17.50 33.00L18.00 33.50L18.50 33.00L18.00 32.50L17.50 32.00L17.00 31.50L16.50 31.00L16.00 30.50L15.50 30.00L15.00 29.50Z M10.00 30.50L9.50 31.00L10.00 31.50L10.50 31.00L10.00 30.50Z M40.00 30.50L39.50 31.00L40.00 31.50L40.50 31.00L40.00 30.50Z M47.00 30.50L46.50 31.00L47.00 31.50L47.50 31.00L47.00 30.50Z M11.00 31.50L10.50 32.00L11.00 32.50L11.50 32.00L11.00 31.50Z M39.00 31.50L38.50 32.00L39.00 32.50L39.50 32.00L39.00 31.50Z M12.00 32.50L11.50 33.00L12.00 33.50L12.50 33.00L12.00 32.50Z M38.00 32.50L37.50 33.00L38.00 33.50L38.50 33.00L38.00 32.50Z M13.00 33.50L12.50 34.00L13.00 34.50L13.50 34.00L13.00 33.50Z M37.00 33.50L36.50 34.00L37.00 34.50L37.50 34.00L37.00 33.50Z M36.00 34.50L35.50 35.00L36.00 35.50L36.50 35.00L36.00 34.50Z M35.00 35.50L34.50 36.00L35.00 36.50L35.50 36.00L35.00 35.50Z M21.00 36.50L20.50 37.00L21.00 37.50L21.50 38.00L22.00 38.50L22.50 38.00L22.00 37.50L21.50 37.00L21.00 36.50Z M34.00 36.50L33.50 37.00L34.00 37.50L34.50 37.00L34.00 36.50Z M33.00 37.50L32.50 38.00L33.00 38.50L33.50 38.00L33.00 37.50Z M26.00 38.50L25.50 39.00L25.00 39.50L24.50 40.00L25.00 40.50L25.50 40.00L26.00 39.50L26.50 39.00L26.00 38.50Z M32.00 38.50L31.50 39.00L32.00 39.50L32.50 39.00L32.00 38.50Z M18.00 39.50L17.50 40.00L18.00 40.50L18.50 40.00L18.00 39.50Z M31.00 39.50L30.50 40.00L31.00 40.50L31.50 40.00L31.00 39.50Z M19.00 40.50L18.50 41.00L19.00 41.50L19.50 41.00L19.00 40.50Z M30.00 40.50L29.50 41.00L30.00 41.50L30.50 41.00L30.00 40.50Z M20.00 41.50L19.50 42.00L20.00 42.50L20.50 42.00L20.00 41.50Z M29.00 41.50L28.50 42.00L29.00 42.50L29.50 42.00L29.00 41.50Z M21.00 42.50L20.50 43.00L21.00 43.50L21.50 43.00L21.00 42.50Z M28.00 42.50L27.50 43.00L28.00 43.50L28.50 43.00L28.00 42.50Z M22.00 43.50L21.50 44.00L22.00 44.50L22.50 44.00L22.00 43.50Z M27.00 43.50L26.50 44.00L27.00 44.50L27.50 44.00L27.00 43.50Z M26.00 44.50L25.50 45.00L26.00 45.50L26.50 45.00L26.00 44.50Z" />
  <path class="tag-dark" fill-rule="evenodd" d="M24.00 2.50L23.50 3.00L23.00 3.50L22.50 4.00L22.00 4.50L21.50 5.00L21.00 5.50L20.50 6.00L20.00 6.50L19.50 7.00L19.00 7.50L18.50 8.00L18.00 8.50L17.50 9.00L17.00 9.50L16.50 10.00L16.00 10.50L15.50 11.00L15.00 11.50L14.00 11.50L13.50 12.00L13.00 12.50L12.50 13.00L12.00 13.50L11.50 14.00L11.00 14.50L10.50 15.00L10.00 15.50L9.50 16.00L9.00 16.50L8.50 17.00L8.00 17.50L7.50 18.00L7.00 18.50L6.50 19.00L6.00 19.50L5.50 20.00L5.00 20.50L4.50 21.00L4.00 21.50L3.50 22.00L3.50 23.00L4.00 23.50L4.50 24.00L5.00 24.50L5.50 25.00L6.00 25.50L6.50 26.00L7.00 26.50L7.50 27.00L7.50 28.00L8.00 28.50L8.50 29.00L8.50 30.00L9.00 30.50L9.50 31.00L10.00 31.50L10.50 32.00L11.00 32.50L11.50 33.00L12.00 33.50L12.50 34.00L13.00 34.50L13.50 35.00L13.50 36.00L14.00 36.50L14.50 37.00L15.00 37.50L15.50 38.00L16.00 38.50L16.50 39.00L17.00 39.50L17.50 40.00L18.00 40.50L18.50 41.00L19.00 41.50L19.50 42.00L20.00 42.50L20.50 43.00L21.00 43.50L21.50 44.00L22.00 44.50L22.50 45.00L23.00 45.50L23.50 46.00L24.00 46.50L25.00 46.50L25.50 46.00L26.00 45.50L26.50 45.00L27.00 44.50L27.50 44.00L28.00 43.50L28.50 43.00L29.00 42.50L29.50 42.00L30.00 41.50L30.50 41.00L31.00 40.50L31.50 40.00L32.00 39.50L32.50 39.00L33.00 38.50L33.50 38.00L34.00 37.50L34.50 37.00L35.00 36.50L35.50 36.00L36.00 35.50L36.50 35.00L37.00 34.50L37.50 34.00L38.00 33.50L38.50 33.00L39.00 32.50L39.50 32.00L40.00 31.50L40.50 31.00L41.00 30.50L41.50 31.00L42.00 31.50L42.50 32.00L43.00 32.50L43.50 33.00L44.00 33.50L45.00 33.50L45.50 33.00L46.00 32.50L46.50 32.00L46.50 31.00L46.50 30.00L46.50 29.00L46.00 28.50L45.50 28.00L45.50 27.00L45.50 26.00L46.00 25.50L46.50 25.00L46.50 24.00L46.50 23.00L46.50 22.00L46.50 21.00L46.50 20.00L46.50 19.00L46.50 18.00L46.50 17.00L46.50 16.00L46.50 15.00L46.50 14.00L46.00 13.50L45.50 13.00L45.00 12.50L44.50 12.00L44.00 11.50L43.50 11.00L43.00 10.50L42.50 10.00L42.00 9.50L41.50 9.00L41.00 8.50L40.50 8.00L40.00 7.50L39.50 7.00L39.00 6.50L38.50 6.00L38.00 5.50L37.50 5.00L37.00 4.50L36.50 4.00L36.00 3.50L35.50 3.00L35.00 2.50L34.00 2.50L33.00 2.50L32.00 2.50L31.00 2.50L30.00 2.50L29.00 2.50L28.00 2.50L27.00 2.50L26.00 2.50L25.00 2.50L24.00 2.50Z M30.00 8.50L29.50 9.00L29.00 9.50L28.50 10.00L28.00 10.50L27.50 11.00L27.00 11.50L26.00 11.50L25.50 12.00L25.00 12.50L24.50 13.00L24.00 13.50L23.50 14.00L23.00 14.50L22.50 15.00L22.00 15.50L21.50 16.00L21.00 16.50L20.50 17.00L20.00 17.50L19.50 18.00L19.00 18.50L18.50 19.00L18.00 19.50L17.50 20.00L17.00 20.50L16.50 21.00L16.00 21.50L15.50 22.00L15.00 22.50L14.50 23.00L14.00 23.50L13.50 24.00L13.00 24.50L12.50 25.00L12.00 25.50L11.50 26.00L11.00 26.50L10.50 27.00L10.00 27.50L9.50 28.00L9.50 29.00L9.50 30.00L10.00 30.50L10.50 31.00L11.00 31.50L11.50 32.00L12.00 32.50L12.50 33.00L13.00 33.50L13.50 34.00L14.00 34.50L14.50 35.00L15.00 35.50L15.50 36.00L16.00 36.50L16.50 37.00L16.50 38.00L17.00 38.50L17.50 39.00L18.00 39.50L18.50 40.00L19.00 40.50L19.50 41.00L20.00 41.50L20.50 42.00L21.00 42.50L21.50 43.00L22.00 43.50L22.50 44.00L23.00 44.50L23.50 45.00L24.00 45.50L25.00 45.50L25.50 45.00L26.00 44.50L26.50 44.00L27.00 43.50L27.50 43.00L28.00 42.50L28.50 42.00L29.00 41.50L29.50 41.00L30.00 40.50L30.50 40.00L31.00 39.50L31.50 39.00L32.00 38.50L32.50 38.00L33.00 37.50L33.50 37.00L34.00 36.50L34.50 36.00L35.00 35.50L35.50 35.00L36.00 34.50L36.50 34.00L37.00 33.50L37.50 33.00L38.00 32.50L38.50 32.00L39.00 31.50L39.50 31.00L40.00 30.50L40.50 30.00L40.50 29.00L40.00 28.50L39.50 28.00L39.50 27.00L39.50 26.00L40.00 25.50L40.50 26.00L40.50 27.00L40.50 28.00L41.00 28.50L42.00 28.50L42.50 28.00L43.00 27.50L43.50 27.00L44.00 26.50L44.50 26.00L45.00 25.50L45.50 25.00L45.50 24.00L45.50 23.00L45.50 22.00L45.50 21.00L45.50 20.00L45.50 19.00L45.50 18.00L45.50 17.00L45.50 16.00L45.50 15.00L45.50 14.00L45.00 13.50L44.50 13.00L44.00 12.50L43.50 12.00L43.00 11.50L42.50 11.00L42.00 10.50L41.50 10.00L41.00 9.50L40.00 9.50L39.50 9.00L39.00 8.50L38.00 8.50L37.00 8.50L36.00 8.50L35.00 8.50L34.00 8.50L33.00 8.50L32.00 8.50L31.00 8.50L30.00 8.50Z M38.00 12.50L37.50 13.00L37.00 13.50L36.50 14.00L36.50 15.00L36.50 16.00L37.00 16.50L37.50 17.00L38.00 17.50L38.50 18.00L38.50 19.00L38.50 20.00L38.50 21.00L38.50 22.00L38.50 23.00L38.50 24.00L39.00 24.50L39.50 24.00L39.50 23.00L39.50 22.00L39.50 21.00L39.50 20.00L39.50 19.00L39.50 18.00L40.00 17.50L40.50 17.00L41.00 16.50L41.50 16.00L41.50 15.00L41.50 14.00L41.00 13.50L40.50 13.00L40.00 12.50L39.00 12.50L38.00 12.50Z M38.00 13.50L37.50 14.00L37.50 15.00L37.50 16.00L38.00 16.50L38.50 16.00L38.50 15.00L39.00 14.50L39.50 15.00L39.50 16.00L40.00 16.50L40.50 16.00L40.50 15.00L40.50 14.00L40.00 13.50L39.00 13.50L38.00 13.50Z M26.00 17.50L25.50 18.00L25.00 18.50L24.50 19.00L24.00 19.50L23.50 20.00L23.00 20.50L22.50 21.00L22.00 21.50L21.50 22.00L21.00 22.50L20.00 22.50L19.50 23.00L19.00 23.50L18.50 24.00L18.00 24.50L17.50 25.00L17.00 25.50L16.50 26.00L16.00 26.50L15.50 27.00L15.00 27.50L14.50 28.00L14.50 29.00L15.00 29.50L15.50 30.00L16.00 30.50L16.50 31.00L17.00 31.50L17.50 32.00L18.00 32.50L18.50 33.00L18.50 34.00L19.00 34.50L19.50 35.00L20.00 35.50L20.50 36.00L21.00 36.50L21.50 37.00L22.00 37.50L22.50 38.00L23.00 38.50L23.50 39.00L24.00 39.50L25.00 39.50L25.50 39.00L26.00 38.50L27.00 38.50L27.50 38.00L28.00 37.50L28.50 37.00L29.00 36.50L29.50 36.00L30.00 35.50L30.50 35.00L31.00 34.50L31.50 34.00L32.00 33.50L32.50 33.00L33.00 32.50L33.50 32.00L34.00 31.50L34.50 31.00L35.00 30.50L35.50 30.00L36.00 29.50L36.50 29.00L37.00 28.50L37.50 28.00L37.50 27.00L37.00 26.50L36.50 26.00L36.00 25.50L35.50 25.00L35.00 24.50L34.50 24.00L34.00 23.50L33.50 23.00L33.00 22.50L32.50 22.00L32.00 21.50L31.50 21.00L31.00 20.50L30.50 20.00L30.00 19.50L29.50 19.00L29.00 18.50L28.50 18.00L28.00 17.50L27.00 17.50L26.00 17.50Z M44.00 27.50L43.50 28.00L43.00 28.50L42.50 29.00L42.00 29.50L41.50 30.00L42.00 30.50L42.50 31.00L43.00 31.50L43.50 32.00L44.00 32.50L45.00 32.50L45.50 32.00L45.50 31.00L45.50 30.00L45.50 29.00L45.00 28.50L44.50 28.00L44.00 27.50Z" />
</svg>
                      </span>
                      <span class="doc-tag-filter-trigger__label">{{ activeTagFilterLabel }}</span>
                      <span class="doc-tag-filter-trigger__suffix">
                        <span
                          v-if="showTagFilterClear"
                          class="t-input__suffix t-input__suffix-icon t-input__clear"
                          :aria-label="$t('common.clear')"
                          @click.stop="clearTagFilter"
                          @mousedown.stop
                        >
                          <t-icon name="close-circle-filled" class="t-input__suffix-clear" />
                        </span>
                        <t-icon
                          v-else
                          name="chevron-down"
                          size="16px"
                          class="doc-tag-filter-trigger__caret"
                          :class="{ open: tagFilterPanelVisible }"
                        />
                      </span>
                    </button>
                  </div>
                </t-popup>
                <div class="doc-filter-field">
                  <t-select v-model="selectedFileType" :options="fileTypeOptions"
                    :placeholder="$t('knowledgeBase.fileTypeFilter')" class="doc-type-select doc-filter-field__control"
                    clearable>
                    <template #prefixIcon>
                      <t-icon name="file" size="16px" />
                    </template>
                  </t-select>
                </div>
                <div class="doc-filter-field">
                  <t-popup v-model:visible="statusFilterPanelVisible" trigger="click" placement="bottom-left"
                    overlay-class-name="status-filter-popup" :overlay-inner-style="{ padding: 0 }">
                    <template #content>
                      <div class="status-filter-panel" @click.stop>
                        <div class="status-filter-panel__body">
                          <label v-for="key in UI_STATUS_ORDER" :key="key" class="status-filter-row">
                            <t-checkbox :checked="selectedUiStatuses.includes(key)"
                              @change="(checked: boolean) => toggleUiStatus(key, checked)">
                              {{ uiStatusChipLabel(key) }}
                            </t-checkbox>
                          </label>
                        </div>
                      </div>
                    </template>
                    <button type="button" class="doc-status-filter-trigger doc-filter-field__control"
                      :class="{ open: statusFilterPanelVisible }"
                      :aria-label="$t('knowledgeBase.parseStatusFilter')"
                      :title="activeStatusFilterLabel">
                      <span class="doc-status-filter-trigger__prefix" aria-hidden="true">
                        <svg class="doc-status-filter-trigger__icon" :class="{ 'is-active': statusFilterPanelVisible }" viewBox="0 0 50 50" aria-hidden="true">
  <path class="loading-light" fill-rule="evenodd" d="M24.00 1.50L23.50 2.00L24.00 2.50L24.50 3.00L25.00 3.50L26.00 3.50L27.00 3.50L27.50 3.00L28.00 2.50L28.50 2.00L28.00 1.50L27.00 1.50L26.50 2.00L26.00 2.50L25.50 2.00L25.00 1.50L24.00 1.50Z M22.00 2.50L21.50 3.00L21.00 3.50L20.50 4.00L21.00 4.50L21.50 5.00L22.00 5.50L22.50 5.00L23.00 4.50L23.50 4.00L23.00 3.50L22.50 3.00L22.00 2.50Z M30.00 2.50L29.50 3.00L29.00 3.50L28.50 4.00L29.00 4.50L29.50 5.00L30.00 5.50L30.50 5.00L31.00 4.50L31.50 4.00L31.00 3.50L30.50 3.00L30.00 2.50Z M22.00 3.50L21.50 4.00L22.00 4.50L22.50 4.00L22.00 3.50Z M30.00 3.50L29.50 4.00L30.00 4.50L30.50 4.00L30.00 3.50Z M20.00 5.50L19.50 6.00L19.50 7.00L19.50 8.00L19.50 9.00L19.50 10.00L20.00 10.50L20.50 10.00L20.50 9.00L21.00 8.50L21.50 8.00L21.50 7.00L21.00 6.50L20.50 6.00L20.00 5.50Z M32.00 5.50L31.50 6.00L31.50 7.00L31.50 8.00L31.50 9.00L32.00 9.50L32.50 9.00L32.50 8.00L32.50 7.00L32.50 6.00L32.00 5.50Z M10.00 9.50L9.50 10.00L10.00 10.50L10.50 11.00L11.00 11.50L11.50 12.00L12.00 12.50L12.50 13.00L12.00 13.50L11.00 13.50L10.50 14.00L11.00 14.50L12.00 14.50L12.50 14.00L13.00 13.50L13.50 13.00L13.00 12.50L12.50 12.00L12.00 11.50L11.50 11.00L12.00 10.50L12.50 10.00L12.00 9.50L11.50 10.00L11.00 10.50L10.50 10.00L10.00 9.50Z M30.00 9.50L29.50 10.00L30.00 10.50L30.50 11.00L31.00 11.50L31.50 11.00L31.00 10.50L30.50 10.00L30.00 9.50Z M38.00 9.50L37.50 10.00L37.00 10.50L36.50 11.00L36.00 11.50L35.50 12.00L36.00 12.50L36.50 13.00L36.50 14.00L36.50 15.00L36.50 16.00L36.00 16.50L35.50 17.00L36.00 17.50L36.50 18.00L37.00 18.50L37.50 19.00L38.00 19.50L38.50 19.00L39.00 18.50L40.00 18.50L41.00 18.50L42.00 18.50L42.50 19.00L43.00 19.50L43.50 19.00L44.00 18.50L44.50 18.00L45.00 17.50L45.50 17.00L45.50 16.00L45.00 15.50L44.50 15.00L44.50 14.00L45.00 13.50L45.50 13.00L45.00 12.50L44.50 13.00L44.00 13.50L43.50 14.00L43.50 15.00L43.50 16.00L43.00 16.50L42.50 17.00L42.00 17.50L41.00 17.50L40.00 17.50L39.00 17.50L38.50 18.00L38.00 18.50L37.50 18.00L37.00 17.50L36.50 17.00L37.00 16.50L37.50 16.00L37.50 15.00L37.50 14.00L37.50 13.00L38.00 12.50L38.50 12.00L38.00 11.50L37.50 11.00L38.00 10.50L39.00 10.50L39.50 11.00L40.00 11.50L41.00 11.50L41.50 11.00L42.00 10.50L42.50 10.00L42.00 9.50L41.50 10.00L41.00 10.50L40.00 10.50L39.50 10.00L39.00 9.50L38.00 9.50Z M44.00 10.50L43.50 11.00L43.00 11.50L42.50 12.00L43.00 12.50L43.50 12.00L44.00 11.50L44.50 11.00L44.00 10.50Z M9.00 11.50L8.50 12.00L9.00 12.50L9.50 12.00L9.00 11.50Z M24.00 11.50L23.50 12.00L23.00 12.50L22.50 13.00L23.00 13.50L23.50 13.00L24.00 12.50L24.50 12.00L24.00 11.50Z M28.00 11.50L27.50 12.00L28.00 12.50L28.50 13.00L29.00 13.50L29.50 13.00L29.00 12.50L28.50 12.00L28.00 11.50Z M37.00 11.50L36.50 12.00L37.00 12.50L37.50 12.00L37.00 11.50Z M25.00 13.50L24.50 14.00L25.00 14.50L26.00 14.50L27.00 14.50L27.50 14.00L27.00 13.50L26.00 13.50L25.00 13.50Z M44.00 16.50L43.50 17.00L44.00 17.50L44.50 17.00L44.00 16.50Z M43.00 17.50L42.50 18.00L43.00 18.50L43.50 18.00L43.00 17.50Z M5.00 19.50L4.50 20.00L4.00 20.50L3.50 21.00L4.00 21.50L4.50 22.00L4.50 23.00L4.00 23.50L3.50 24.00L4.00 24.50L4.50 24.00L5.00 23.50L5.50 23.00L5.50 22.00L6.00 21.50L6.50 22.00L6.50 23.00L7.00 23.50L7.50 24.00L8.00 24.50L8.50 24.00L8.00 23.50L7.50 23.00L7.50 22.00L8.00 21.50L8.50 21.00L8.00 20.50L7.50 20.00L7.00 19.50L6.00 19.50L5.00 19.50Z M5.00 20.50L4.50 21.00L5.00 21.50L5.50 21.00L5.00 20.50Z M7.00 20.50L6.50 21.00L7.00 21.50L7.50 21.00L7.00 20.50Z M40.00 26.50L39.50 27.00L40.00 27.50L40.50 28.00L41.00 28.50L42.00 28.50L43.00 28.50L43.50 29.00L44.00 29.50L44.50 29.00L45.00 28.50L45.50 29.00L45.50 30.00L45.00 30.50L44.50 31.00L45.00 31.50L45.50 32.00L46.00 32.50L46.50 32.00L46.50 31.00L46.50 30.00L46.50 29.00L46.00 28.50L45.50 28.00L45.00 27.50L44.50 27.00L44.00 26.50L43.50 27.00L43.00 27.50L42.00 27.50L41.00 27.50L40.50 27.00L40.00 26.50Z M44.00 27.50L43.50 28.00L44.00 28.50L44.50 28.00L44.00 27.50Z M38.00 28.50L37.50 29.00L38.00 29.50L38.50 30.00L38.50 31.00L38.50 32.00L38.00 32.50L37.50 33.00L38.00 33.50L38.50 34.00L39.00 34.50L39.50 34.00L40.00 33.50L40.50 33.00L40.00 32.50L39.50 32.00L39.50 31.00L39.50 30.00L39.00 29.50L38.50 29.00L38.00 28.50Z M7.00 32.50L6.50 33.00L6.00 33.50L5.50 34.00L5.50 35.00L5.50 36.00L5.50 37.00L6.00 37.50L6.50 38.00L7.00 38.50L7.50 38.00L8.00 37.50L8.50 37.00L8.00 36.50L7.50 36.00L7.50 35.00L8.00 34.50L9.00 34.50L9.50 34.00L10.00 33.50L10.50 33.00L10.00 32.50L9.50 33.00L9.00 33.50L8.00 33.50L7.50 33.00L7.00 32.50Z M39.00 32.50L38.50 33.00L39.00 33.50L39.50 33.00L39.00 32.50Z M44.00 32.50L43.50 33.00L44.00 33.50L44.50 34.00L45.00 34.50L45.50 34.00L45.00 33.50L44.50 33.00L44.00 32.50Z M7.00 33.50L6.50 34.00L7.00 34.50L7.50 34.00L7.00 33.50Z M12.00 34.50L11.50 35.00L12.00 35.50L12.50 35.00L12.00 34.50Z M41.00 34.50L40.50 35.00L41.00 35.50L42.00 35.50L43.00 35.50L43.50 35.00L43.00 34.50L42.00 34.50L41.00 34.50Z M7.00 36.50L6.50 37.00L7.00 37.50L7.50 37.00L7.00 36.50Z M10.00 36.50L9.50 37.00L10.00 37.50L10.50 38.00L11.00 38.50L11.50 38.00L11.00 37.50L10.50 37.00L10.00 36.50Z M31.00 37.50L30.50 38.00L30.00 38.50L29.50 39.00L30.00 39.50L30.50 40.00L30.50 41.00L30.50 42.00L30.00 42.50L29.50 43.00L30.00 43.50L30.50 44.00L31.00 44.50L31.50 45.00L32.00 45.50L33.00 45.50L34.00 45.50L34.50 45.00L34.00 44.50L33.50 44.00L33.00 43.50L32.50 44.00L32.00 44.50L31.50 44.00L31.00 43.50L30.50 43.00L31.00 42.50L31.50 42.00L31.50 41.00L31.50 40.00L32.00 39.50L32.50 39.00L32.00 38.50L31.50 38.00L31.00 37.50Z M18.00 38.50L17.50 39.00L18.00 39.50L18.50 40.00L19.00 40.50L19.50 40.00L20.00 39.50L20.50 39.00L20.00 38.50L19.00 38.50L18.00 38.50Z M31.00 38.50L30.50 39.00L31.00 39.50L31.50 39.00L31.00 38.50Z M35.00 38.50L34.50 39.00L35.00 39.50L35.50 39.00L35.00 38.50Z M22.00 39.50L21.50 40.00L21.00 40.50L20.50 41.00L21.00 41.50L21.50 41.00L22.00 40.50L22.50 40.00L22.00 39.50Z M37.00 39.50L36.50 40.00L36.00 40.50L35.50 41.00L36.00 41.50L36.50 42.00L36.50 43.00L36.00 43.50L35.50 43.00L35.00 42.50L34.50 43.00L35.00 43.50L35.50 44.00L36.00 44.50L36.50 44.00L37.00 43.50L37.50 43.00L37.50 42.00L37.50 41.00L37.50 40.00L37.00 39.50Z M16.00 40.50L15.50 41.00L16.00 41.50L16.50 42.00L16.00 42.50L15.50 43.00L15.50 44.00L16.00 44.50L16.50 45.00L17.00 45.50L17.50 46.00L18.00 46.50L19.00 46.50L20.00 46.50L20.50 46.00L20.00 45.50L19.00 45.50L18.00 45.50L17.50 45.00L18.00 44.50L18.50 44.00L18.00 43.50L17.50 43.00L17.50 42.00L17.00 41.50L16.50 41.00L16.00 40.50Z M21.00 42.50L20.50 43.00L21.00 43.50L21.50 44.00L22.00 44.50L22.50 44.00L22.00 43.50L21.50 43.00L21.00 42.50Z M17.00 43.50L16.50 44.00L17.00 44.50L17.50 44.00L17.00 43.50Z" />
  <path class="loading-dark" fill-rule="evenodd" d="M26.00 1.50L25.50 2.00L26.00 2.50L26.50 2.00L26.00 1.50Z M23.00 2.50L22.50 3.00L22.00 3.50L21.50 4.00L21.00 4.50L20.50 5.00L20.50 6.00L21.00 6.50L21.50 6.00L21.50 5.00L22.00 4.50L22.50 4.00L23.00 3.50L24.00 3.50L24.50 3.00L24.00 2.50L23.00 2.50Z M28.00 2.50L27.50 3.00L28.00 3.50L29.00 3.50L29.50 4.00L30.00 4.50L30.50 5.00L30.50 6.00L30.50 7.00L30.50 8.00L30.50 9.00L30.50 10.00L30.00 10.50L29.50 11.00L29.00 11.50L28.50 12.00L28.00 12.50L27.00 12.50L26.00 12.50L25.00 12.50L24.00 12.50L23.50 12.00L23.00 11.50L22.50 11.00L22.00 10.50L21.50 10.00L21.50 9.00L21.00 8.50L20.50 9.00L20.50 10.00L20.50 11.00L21.00 11.50L21.50 12.00L22.00 12.50L23.00 12.50L23.50 13.00L24.00 13.50L25.00 13.50L26.00 13.50L27.00 13.50L28.00 13.50L28.50 13.00L29.00 12.50L30.00 12.50L30.50 12.00L30.50 11.00L31.00 10.50L31.50 10.00L31.50 9.00L31.50 8.00L31.50 7.00L31.50 6.00L31.50 5.00L31.00 4.50L30.50 4.00L30.00 3.50L29.50 3.00L29.00 2.50L28.00 2.50Z M11.00 9.50L10.50 10.00L10.00 10.50L9.50 11.00L9.50 12.00L9.50 13.00L10.00 13.50L11.00 13.50L12.00 13.50L12.50 13.00L13.00 12.50L13.50 12.00L13.50 11.00L13.00 10.50L12.00 10.50L11.50 10.00L11.00 9.50Z M40.00 9.50L39.50 10.00L39.00 10.50L38.00 10.50L37.50 11.00L37.00 11.50L36.50 12.00L36.00 12.50L35.50 13.00L35.50 14.00L35.50 15.00L35.50 16.00L36.00 16.50L36.50 17.00L37.00 17.50L37.50 18.00L38.00 18.50L38.50 19.00L39.00 19.50L40.00 19.50L41.00 19.50L42.00 19.50L42.50 19.00L43.00 18.50L43.50 18.00L44.00 17.50L44.50 17.00L44.00 16.50L43.50 17.00L43.00 17.50L42.50 18.00L42.00 18.50L41.00 18.50L40.00 18.50L39.00 18.50L38.50 18.00L38.00 17.50L37.50 17.00L37.00 16.50L36.50 16.00L36.50 15.00L36.50 14.00L36.50 13.00L37.00 12.50L37.50 12.00L38.00 11.50L39.00 11.50L39.50 11.00L40.00 10.50L41.00 10.50L41.50 11.00L42.00 11.50L43.00 11.50L43.50 12.00L43.50 13.00L44.00 13.50L44.50 14.00L44.50 15.00L45.00 15.50L45.50 15.00L45.50 14.00L45.00 13.50L44.50 13.00L44.50 12.00L44.00 11.50L43.50 11.00L43.00 10.50L42.00 10.50L41.50 10.00L41.00 9.50L40.00 9.50Z M11.00 10.50L10.50 11.00L10.50 12.00L11.00 12.50L12.00 12.50L12.50 12.00L12.00 11.50L11.50 11.00L11.00 10.50Z M5.00 20.50L4.50 21.00L4.00 21.50L3.50 22.00L3.50 23.00L4.00 23.50L4.50 24.00L5.00 24.50L6.00 24.50L7.00 24.50L7.50 24.00L8.00 23.50L8.50 23.00L8.50 22.00L8.00 21.50L7.50 21.00L7.00 20.50L6.50 21.00L7.00 21.50L7.50 22.00L7.50 23.00L7.00 23.50L6.00 23.50L5.00 23.50L4.50 23.00L4.50 22.00L5.00 21.50L5.50 21.00L5.00 20.50Z M41.00 26.50L40.50 27.00L40.00 27.50L39.00 27.50L38.50 28.00L38.50 29.00L38.00 29.50L37.50 30.00L37.50 31.00L37.50 32.00L38.00 32.50L38.50 33.00L39.00 33.50L39.50 34.00L40.00 34.50L41.00 34.50L42.00 34.50L43.00 34.50L44.00 34.50L44.50 34.00L45.00 33.50L45.50 33.00L45.50 32.00L45.00 31.50L44.50 32.00L44.50 33.00L44.00 33.50L43.00 33.50L42.00 33.50L41.00 33.50L40.00 33.50L39.50 33.00L39.00 32.50L38.50 32.00L38.50 31.00L38.50 30.00L39.00 29.50L39.50 29.00L40.00 28.50L40.50 28.00L41.00 27.50L42.00 27.50L43.00 27.50L43.50 28.00L44.00 28.50L44.50 29.00L44.50 30.00L45.00 30.50L45.50 30.00L45.50 29.00L45.00 28.50L44.50 28.00L44.00 27.50L43.50 27.00L43.00 26.50L42.00 26.50L41.00 26.50Z M8.00 32.50L7.50 33.00L7.00 33.50L6.50 34.00L7.00 34.50L7.50 34.00L8.00 33.50L9.00 33.50L9.50 34.00L10.00 34.50L10.50 35.00L10.50 36.00L10.50 37.00L10.00 37.50L9.00 37.50L8.00 37.50L7.50 37.00L7.00 36.50L6.50 37.00L7.00 37.50L7.50 38.00L8.00 38.50L9.00 38.50L10.00 38.50L10.50 38.00L11.00 37.50L11.50 37.00L11.50 36.00L11.50 35.00L11.50 34.00L11.00 33.50L10.00 33.50L9.50 33.00L9.00 32.50L8.00 32.50Z M32.00 37.50L31.50 38.00L31.00 38.50L30.50 39.00L30.00 39.50L29.50 40.00L29.50 41.00L29.50 42.00L30.00 42.50L30.50 43.00L31.00 43.50L31.50 44.00L32.00 44.50L32.50 44.00L32.00 43.50L31.50 43.00L31.00 42.50L30.50 42.00L30.50 41.00L30.50 40.00L31.00 39.50L31.50 39.00L32.00 38.50L33.00 38.50L34.00 38.50L35.00 38.50L35.50 39.00L35.50 40.00L36.00 40.50L36.50 40.00L36.50 39.00L36.00 38.50L35.50 38.00L35.00 37.50L34.00 37.50L33.00 37.50L32.00 37.50Z M17.00 39.50L16.50 40.00L16.50 41.00L16.00 41.50L15.50 42.00L16.00 42.50L16.50 42.00L17.00 41.50L17.50 41.00L18.00 40.50L18.50 40.00L18.00 39.50L17.00 39.50Z M20.00 39.50L19.50 40.00L20.00 40.50L21.00 40.50L21.50 41.00L21.50 42.00L21.50 43.00L21.00 43.50L20.50 44.00L20.00 44.50L19.00 44.50L18.00 44.50L17.50 44.00L17.00 43.50L16.50 44.00L17.00 44.50L17.50 45.00L18.00 45.50L19.00 45.50L20.00 45.50L21.00 45.50L21.50 45.00L21.50 44.00L22.00 43.50L22.50 43.00L22.50 42.00L22.50 41.00L22.00 40.50L21.50 40.00L21.00 39.50L20.00 39.50Z M36.00 41.50L35.50 42.00L35.50 43.00L35.00 43.50L34.00 43.50L33.50 44.00L34.00 44.50L35.00 44.50L35.50 44.00L36.00 43.50L36.50 43.00L36.50 42.00L36.00 41.50Z" />
</svg>
                      </span>
                      <span class="doc-status-filter-trigger__label">{{ activeStatusFilterLabel }}</span>
                      <span class="doc-status-filter-trigger__suffix">
                        <t-icon name="chevron-down" size="16px"
                          class="doc-status-filter-trigger__caret" :class="{ open: statusFilterPanelVisible }" />
                      </span>
                    </button>
                  </t-popup>
                </div>
                <div class="doc-filter-field">
                  <t-select v-model="selectedSource" :options="sourceOptions"
                    :placeholder="$t('knowledgeBase.sourceFilter')" class="doc-type-select doc-filter-field__control"
                    clearable>
                    <template #prefixIcon>
                      <t-icon name="link" size="16px" />
                    </template>
                  </t-select>
                </div>
                <div class="doc-filter-field doc-filter-field--wide">
                  <t-date-range-picker v-model="updatedTimeRange"
                    :placeholder="[$t('knowledgeBase.updatedTimeFrom'), $t('knowledgeBase.updatedTimeTo')]"
                    :disable-date="disableFutureDate" class="doc-date-range doc-filter-field__control" clearable
                    allow-input>
                    <template #prefixIcon>
                      <t-icon name="time" size="16px" />
                    </template>
                  </t-date-range-picker>
                </div>
                </div>
                <div class="doc-filter-bar__trailing">
                  <div class="doc-view-toggle" role="group" :aria-label="$t('knowledgeBase.viewModeToggle')">
                    <t-tooltip :content="$t('knowledgeBase.viewModeList')" placement="top">
                      <button type="button" class="doc-view-toggle-btn" :class="{ active: viewMode === 'list' }"
                        :aria-label="$t('knowledgeBase.viewModeList')" :aria-pressed="viewMode === 'list'"
                        @click="setListMode('list')">
                        <t-icon name="view-agenda" size="16px" />
                      </button>
                    </t-tooltip>
                    <t-tooltip :content="$t('knowledgeBase.viewModeGrid')" placement="top">
                      <button type="button" class="doc-view-toggle-btn" :class="{ active: viewMode === 'grid' }"
                        :aria-label="$t('knowledgeBase.viewModeGrid')" :aria-pressed="viewMode === 'grid'"
                        @click="setListMode('grid')">
                        <t-icon name="view-module" size="16px" />
                      </button>
                    </t-tooltip>
                    <t-tooltip :content="$t('knowledgeBase.viewModeBoard')" placement="top">
                      <button type="button" class="doc-view-toggle-btn" :class="{ active: viewMode === 'board' }"
                        :aria-label="$t('knowledgeBase.viewModeBoard')" :aria-pressed="viewMode === 'board'"
                        @click="viewMode = 'board'">
                        <t-icon name="view-column" size="16px" />
                      </button>
                    </t-tooltip>
                  </div>
                  <div class="doc-filter-actions">
                    <span class="magic-beam-target">
                      <KbUploadSourceDropdown ref="uploadSourceRef" :accept-file-types="acceptFileTypes"
                        :supported-file-types="[...supportedFileTypes]" include-manual trigger-icon="file-add"
                        trigger-class="content-bar-icon-btn" data-guide="kb-detail-add-doc"
                        :tooltip="t('knowledgeBase.addDocument')" placement="bottom-right" @files="handleUploadSourceFiles"
                        @url="handleUploadSourceUrl" @manual="handleManualCreate" />
                      <MagicBorderBeam :size="30" :duration="5" :border-width="1" />
                    </span>
                  </div>
                </div>
              </div>
              <div class="doc-scroll-container"
                :class="{
                  'is-empty': viewMode !== 'board' && !cardList.length && !currentChildFolders.length && !docListLoading,
                  'is-marquee-active': docMarqueeVisible,
                  'is-board': viewMode === 'board',
                }"
                ref="knowledgeScroll" @scroll="handleScroll" @mousedown="onDocMarqueeMouseDown">
                <div v-if="docMarqueeVisible" class="doc-marquee-box"
                  :class="{ 'is-add': docMarqueeMode === 'add', 'is-subtract': docMarqueeMode === 'subtract' }"
                  :style="docMarqueeBoxStyle" aria-hidden="true" />
                <!-- 文档骨架屏 -->
                <div v-if="docListLoading && cardList.length === 0 && !currentChildFolders.length" class="doc-card-list doc-card-list-animated">
                  <div v-for="n in 8" :key="'doc-skel-' + n" class="knowledge-card knowledge-card-skeleton">
                    <div class="card-content">
                      <div class="card-content-nav">
                        <t-skeleton animation="gradient" :row-col="[{ width: '70%', height: '18px' }]" />
                      </div>
                      <t-skeleton animation="gradient"
                        :row-col="[{ width: '100%', height: '14px' }, { width: '60%', height: '14px' }]" />
                    </div>
                    <div class="card-bottom">
                      <t-skeleton animation="gradient"
                        :row-col="[[{ width: '80px', height: '14px' }, { width: '40px', height: '18px', type: 'rect' }]]" />
                    </div>
                  </div>
                </div>
                <template v-else-if="(cardList.length || currentChildFolders.length) && viewMode === 'grid'">
                  <DocumentCardView
                    :items="cardList"
                    :folders="currentChildFolders" :folder-options="folderOptions"
                    :selected-ids="selectedIds"
                    :batch-mode="batchMode"
                    :trace-available-by-id="traceAvailableById"
                    :tag-list="tagList"
                    :move-menu-mode="moveMenuMode"
                    :move-target-kbs="moveTargetKbs"
                    :move-targets-loading="moveTargetsLoading"
                    :move-selected-target-name="moveSelectedTargetName"
                    :move-mode="moveMode"
                    :move-submitting="moveSubmitting"
                    :show-folder-path="showDocumentFolderPath"
                    @open="(item: any) => openKnowledgeItem(item)"
                    @open-folder="handleFolderSelect"
                    @move-to-folder="(item: any, path: string) => moveKnowledgeIntoFolder([item.id], path)"
                    @toggle-checkbox="onCardGridCheckboxChange"
                    @menu-visible-change="(visible: boolean, item: any) => onCardMoreVisibleChange(visible, item)"
                    @action="(action: any, item: any) => handleCardAction(action, item)"
                    @tag-edit="(item: any) => openTagEditDialog(item)"
                    @move-select-target="(kb: any) => handleMoveSelectTarget(kb)"
                    @move-back="handleMoveBack"
                    @move-confirm="handleMoveConfirm"
                    @update:move-mode="(mode: any) => moveMode = mode"
                  />
                </template>
                <template v-else-if="(cardList.length || currentChildFolders.length) && viewMode === 'list'">
                  <DocumentListView :items="cardList" :folders="currentChildFolders" :folder-options="folderOptions"
                    :selected-ids="selectedIds" :tag-list="tagList"
                    :trace-visible-ids="traceAvailableById"
                    :move-menu-mode="moveMenuMode"
                    :move-target-kbs="moveTargetKbs"
                    :move-targets-loading="moveTargetsLoading"
                    :move-selected-target-name="moveSelectedTargetName"
                    :move-mode="moveMode"
                    :move-submitting="moveSubmitting"
                    :show-folder-path="showDocumentFolderPath"
                    @open-folder="handleFolderSelect"
                    @move-to-folder="(item: any, path: string) => moveKnowledgeIntoFolder([item.id], path)"
                    @open="(item: any) => openKnowledgeItem(item)" @toggle-row="toggleSelectRow"
                    @toggle-all="toggleSelectAll" @action="(action: any, item: any) => handleListAction(action, item)"
                    @probe-trace="(item: any) => probeTraceAvailable(item)"
                    @tag-edit="(item: any) => openTagEditDialog(item)"
                    @move-select-target="(kb: any) => handleMoveSelectTarget(kb)"
                    @move-back="handleMoveBack"
                    @move-confirm="handleMoveConfirm"
                    @update:move-mode="(mode: any) => moveMode = mode"
                    @reset-move-state="moveMenuMode = 'normal'" />
                </template>
                <template v-else-if="viewMode === 'board'">
                  <DocumentBoardView
                    :columns="boardVisibleBuckets"
                    :state="boardState"
                    :status-label="uiStatusChipLabel"
                    :detail-label="parseStatusDetailLabel"
                    :empty-text="$t('knowledgeBase.boardEmpty')"
                    :load-more-text="$t('knowledgeBase.boardLoadMore')"
                    :selected-ids="selectedIds"
                    :trace-visible-ids="traceAvailableById"
                    :folder-options="folderOptions"
                    :move-menu-mode="moveMenuMode"
                    :move-target-kbs="moveTargetKbs"
                    :move-targets-loading="moveTargetsLoading"
                    :move-selected-target-name="moveSelectedTargetName"
                    :move-mode="moveMode"
                    :move-submitting="moveSubmitting"
                    @open="(item: any) => openKnowledgeItem(item)"
                    @load-more="(key: any) => loadBoardMore(key)"
                    @toggle-item="toggleBoardSelect"
                    @toggle-column="toggleBoardColumn"
                    @action="(action: any, item: any) => handleBoardAction(action, item)"
                    @probe-trace="(item: any) => probeTraceAvailable(item)"
                    @tag-edit="(item: any) => openTagEditDialog(item)"
                    @open-folder="handleFolderSelect"
                    @move-to-folder="(item: any, path: string) => moveKnowledgeIntoFolder([item.id], path)"
                    @move-select-target="(kb: any) => handleMoveSelectTarget(kb)"
                    @move-back="handleMoveBack"
                    @move-confirm="handleMoveConfirm"
                    @update:move-mode="(mode: any) => moveMode = mode"
                    @reset-move-state="moveMenuMode = 'normal'"
                  />
                </template>
                <template v-else-if="!docListLoading">
                  <div class="doc-empty-state">
                    <p v-if="selectedFolderPath || isFiltering" class="doc-empty-folder">
                      {{ isFiltering
                        ? $t('knowledgeBase.folderTree.emptySearch')
                        : $t('knowledgeBase.folderTree.emptyFolder') }}
                    </p>
                    <EmptyKnowledge v-else />
                  </div>
                </template>
              </div>
              <div class="doc-batch-bar-anchor" v-show="batchMode || selectedIds.size > 0">
                <DocumentBatchBar :count="selectedIds.size" :delete-loading="batchDeleting"
                  :reparse-loading="batchReparsing" :tag-loading="batchTagging" :visible="batchMode || selectedIds.size > 0"
                  :folder-options="folderOptions"
                  @cancel="handleBatchCancel" @delete="confirmBatchDelete" @reparse="confirmBatchReparse"
                  @batch-tag="handleBatchTag"
                  @move-to-folder="(path: string) => moveKnowledgeIntoFolder(Array.from(selectedIds), path)" />
              </div>
            </div>
          </div>
        </div>
      </template>

      <!-- DocContent drawer (shared by documents tab and gaze source refs) -->
      <DocContent ref="docContentRef" :visible="isCardDetails" :details="details" :kbId="kbId" :initialTab="docInitialTab"
        :initialChunkId="pendingChunkId"
        @closeDoc="closeDoc" @getDoc="getDoc" @summaryStateChange="syncDocumentSummaryState"
        @contentCommitted="onDocContentCommitted">
      </DocContent>
    </div>
  </template>
  <template v-else>
    <div class="faq-manager-wrapper">
      <t-empty :description="$t('knowledgeBase.faqDisabled')" />
    </div>
  </template>

  <!-- 知识库编辑器（创建/编辑统一组件） -->
  <KnowledgeBaseEditorModal :visible="uiStore.showKBEditorModal" :mode="uiStore.kbEditorMode"
    :kb-id="uiStore.currentKBId || undefined" :initial-type="uiStore.kbEditorType"
    @update:visible="(val) => val ? null : uiStore.closeKBEditor()" @success="handleKBEditorSuccess" />

  <CodeSourceDialog v-model:visible="codeSourceVisible" :kb-id="kbId" @synced="handleCodeSourceSynced" />

  <t-dialog
    v-model:visible="trashVisible"
    :header="$t('knowledgeBase.trash.title')"
    width="720px"
    :footer="false"
    :attach="attachToDetail"
  >
    <div class="kb-trash-dialog">
      <p class="kb-trash-dialog__hint">{{ $t('knowledgeBase.trash.hint') }}</p>
      <p v-if="trashLoading" class="kb-trash-dialog__empty">{{ $t('knowledgeBase.trash.loading') }}</p>
      <p v-else-if="!trashItems.length" class="kb-trash-dialog__empty">{{ $t('knowledgeBase.trash.empty') }}</p>
      <div v-else class="kb-trash-list">
        <div v-for="item in trashItems" :key="item.id" class="kb-trash-row">
          <div class="kb-trash-row__main">
            <strong>{{ item.title || item.file_name || item.id }}</strong>
            <span>
              {{ $t('knowledgeBase.trash.deletedAt', { date: new Date(item.deleted_at).toLocaleString() }) }}
              · {{ $t('knowledgeBase.trash.purgeAfter', { date: new Date(item.purge_after).toLocaleDateString() }) }}
            </span>
          </div>
          <button type="button" class="kb-trash-action" @click="handleRestoreTrash(item)">
            {{ $t('knowledgeBase.trash.restore') }}
          </button>
          <button type="button" class="kb-trash-action is-danger" @click="handlePurgeTrash(item)">
            {{ $t('knowledgeBase.trash.purge') }}
          </button>
        </div>
      </div>
      <div v-if="trashTotal > TRASH_PAGE_SIZE" class="kb-trash-pager">
        <button type="button" :disabled="trashPage <= 1" @click="shiftTrashPage(-1)">‹</button>
        <span>{{ trashPage }} / {{ trashPageCount }}</span>
        <button type="button" :disabled="trashPage >= trashPageCount" @click="shiftTrashPage(1)">›</button>
      </div>
    </div>
  </t-dialog>

  <t-dialog
    v-model:visible="folderCreateVisible"
    :attach="attachToDetail"
    show-in-attached-element
    placement="center"
    :header="folderCreateParentPath
      ? $t('knowledgeBase.folderTree.createChildTitle', { folder: folderCreateParentPath })
      : $t('knowledgeBase.folderTree.createTitle')"
    :confirm-btn="{ content: $t('common.create'), theme: 'primary', loading: folderCreating }"
    :cancel-btn="{ content: $t('common.cancel') }"
    @confirm="submitFolderCreate"
  >
    <t-form label-align="top">
      <t-form-item :label="$t('knowledgeBase.folderTree.nameLabel')">
        <t-input v-model="folderCreateName" :maxlength="128" :placeholder="$t('knowledgeBase.folderTree.namePlaceholder')" />
      </t-form-item>
    </t-form>
  </t-dialog>

  <t-dialog
    v-model:visible="folderMoveVisible"
    :attach="attachToDetail"
    show-in-attached-element
    placement="center"
    :header="$t('knowledgeBase.folderTree.moveTitle', { name: folderMoveTarget?.name || '' })"
    :confirm-btn="{ content: $t('common.save'), theme: 'primary', loading: folderMoving }"
    :cancel-btn="{ content: $t('common.cancel') }"
    @confirm="submitFolderMove"
  >
    <t-form label-align="top">
      <t-form-item :label="$t('knowledgeBase.folderTree.moveToLabel')">
        <t-select v-model="folderMoveParentId" :options="folderMoveParentOptions" />
      </t-form-item>
    </t-form>
  </t-dialog>

  <ContextualGuide tour="kbDetail" :when="showKbDetailContextualGuide" />

  <!-- 标签编辑弹窗 -->
  <TagEditDialog :visible="tagEditDialogVisible"
    :knowledge-name="tagEditTarget?.display_name || tagEditTarget?.file_name || tagEditTarget?.title || ''"
    :kb-id="kbId" :tag-list="tagList" :selected-tags="tagEditTarget?.tags || []"
    @update:visible="tagEditDialogVisible = $event" @confirm="onTagEditConfirm" @tag-created="loadTags(kbId, true)"
    @open-manage="openTagManageFromEditDialog" />

  <!-- 批量打标签弹窗 -->
  <BatchTagDialog :visible="batchTagDialogVisible"
    :count="selectedIds.size" :kb-id="kbId" :tag-list="tagList"
    :pre-selected-tag-ids="batchTagPreSelectedIds"
    :confirm-loading="batchTagging"
    @update:visible="batchTagDialogVisible = $event" @confirm="onBatchTagConfirm"
    @tag-created="loadTags(kbId, true)" @open-manage="openTagManageFromBatchDialog" />

  <KbTagManageDrawer
    v-if="!isFAQ"
    v-model:visible="tagManageDrawerVisible"
    :kb-id="kbId"
    :is-faq="isFAQ"
    @changed="onTagManageChanged"
  />
  </div>
</template>
<style>
/* 下拉菜单容器样式已统一至 @/assets/dropdown-menu.less */
.tag-filter-popup {
  z-index: 5500 !important;
}

.tag-filter-popup .t-popup__content {
  padding: 0 !important;
  border-radius: 4px!important;
  background: var(--td-bg-color-container) !important;
  border: 0.5px solid var(--td-component-stroke) !important;
  box-shadow:
    0 0 0 0.5px rgba(0, 0, 0, 0.03),
    0 2px 4px rgba(0, 0, 0, 0.04),
    0 8px 24px rgba(0, 0, 0, 0.1) !important;
}

.tag-more-popup .tag-menu {
  display: flex;
  flex-direction: column;
}

.tag-more-popup .tag-menu-item {
  display: flex;
  align-items: center;
  padding: 8px 16px;
  cursor: pointer;
  transition: all 0.2s ease;
  color: var(--td-text-color-primary);
  font-family: var(--app-font-family);
  font-size: 14px;
  font-weight: 400;
}

.tag-more-popup .tag-menu-item .menu-icon {
  margin-right: 8px;
  font-size: 16px;
}

.tag-more-popup .tag-menu-item:hover {
  background: var(--td-bg-color-secondarycontainer);
  color: var(--td-text-color-primary);
}
</style>
<style scoped lang="less">
// Single route root: the shell's page transition cannot animate fragment
// roots, which left the router view empty when leaving this page.
.kb-detail-root {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  min-width: 0;
}

.knowledge-layout {
  display: flex;
  flex-direction: column;
  margin: 0;
  gap: 24px;
  height: 100%;
  flex: 1;
  width: 100%;
  min-width: 0;
  padding: 0;
  box-sizing: border-box;
  position: relative;
}

:global(.knowledge-layout > .t-dialog__ctx) {
  position: absolute;
}

:global(.knowledge-layout > .t-dialog__ctx .t-dialog__mask) {
  backdrop-filter: blur(6px);
  background: rgba(247, 245, 240, 0.45);
}

:global(html[theme-mode='dark'] .knowledge-layout > .t-dialog__ctx .t-dialog__mask) {
  background: rgba(0, 0, 0, 0.35);
}

// Breadcrumb tab switch (文档/Gaze in breadcrumb)
.breadcrumb-tab {
  cursor: pointer;
  color: var(--td-text-color-placeholder);
  font-weight: 400;
  transition: color 0.15s;
  display: inline-flex;
  align-items: center;
  gap: 4px;

  &:hover {
    color: var(--td-text-color-primary);
  }

  &.active {
    color: var(--td-brand-color);
    font-weight: 600;
  }

  &.indexing {
    color: var(--td-brand-color);
  }
}

.breadcrumb-tab-indicator {
  display: inline-flex;
  align-items: center;
  color: var(--td-brand-color);
  font-size: 12px;
  line-height: 1;
}

.breadcrumb-tab-sep {
  margin: 0 6px;
  color: var(--td-text-color-disabled);
  font-weight: 400;
}

.gaze-main-area {
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

.kb-collab-main {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding-right: 4px;
}

// 与列表页一致：浅灰底圆角区，左侧筛选为白底卡片
.knowledge-main {
  display: flex;
  flex: 1;
  min-height: 0;
  background: transparent;
  border: none;
}

// 标签筛选浮层：点击工具栏入口展开，不占文档列表横向空间
.tag-filter-panel {
  width: 320px;
  max-width: min(320px, calc(100vw - 32px));
  max-height: min(70vh, 480px);
  display: flex;
  flex-direction: column;
  padding: 12px 14px;
  box-sizing: border-box;
  font-size: 12px;
  color: var(--td-text-color-primary);

  .tag-filter-panel__header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 10px;
    padding: 0;
    color: var(--td-text-color-primary);
  }

  .tag-filter-panel__title {
    display: flex;
    align-items: baseline;
    gap: 6px;
    font-size: 14px;
    font-weight: 600;
    letter-spacing: 0.5px;
  }

  .tag-filter-panel__count {
    font-size: 12px;
    color: var(--td-text-color-placeholder);
    font-weight: 400;
  }

  .tag-search-bar {
    margin-bottom: 10px;
    padding: 0;

    :deep(.t-input) {
      font-size: 13px;
      background-color: var(--td-bg-color-secondarycontainer);
      border-color: transparent;
      border-radius: 4px;
      box-shadow: none !important;

      &:hover,
      &:focus,
      &.t-is-focused {
        border-color: var(--td-component-border);
        background-color: var(--td-bg-color-container);
        box-shadow: none !important;
      }
    }

    :deep(.t-input__inner) {
      font-size: 13px;
    }

    :deep(.t-input__prefix-icon) {
      margin-right: 0;
    }
  }

  .tag-filter-panel__body {
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
    scrollbar-width: thin;

    &::-webkit-scrollbar {
      width: 4px;
    }

    &::-webkit-scrollbar-thumb {
      border-radius: 2px;
      background: var(--td-scrollbar-color);
    }
  }

  .tag-filter-chips {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 6px;
  }

  .tag-filter-chip-skeleton {
    flex-shrink: 0;
  }

  .tag-filter-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    box-sizing: border-box;
    max-width: 100%;
    height: 24px;
    padding: 0 8px;
    border: 1px solid var(--td-component-stroke);
    border-radius: 4px;
    background: transparent;
    color: var(--td-text-color-secondary);
    font-family: var(--app-font-family);
    font-size: 11px;
    font-weight: 400;
    line-height: 24px;
    cursor: pointer;
    outline: none;
    transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
    -webkit-font-smoothing: antialiased;

    &:hover:not(.active) {
      border-color: var(--td-component-border);
      background: var(--td-bg-color-secondarycontainer);
      color: var(--td-text-color-primary);
    }

    &:focus-visible {
      box-shadow: 0 0 0 2px color-mix(in srgb, var(--td-component-stroke) 60%, transparent);
    }

    &.active {
      border-color: color-mix(in srgb, var(--td-brand-color) 35%, var(--td-component-stroke));
      color: var(--td-brand-color);
      font-weight: 500;
      background-color: color-mix(in srgb, var(--td-brand-color) 6%, transparent);

      .tag-filter-chip__count {
        color: color-mix(in srgb, var(--td-brand-color) 72%, var(--td-text-color-secondary));
      }

      &:hover {
        background-color: color-mix(in srgb, var(--td-brand-color) 10%, transparent);
      }
    }
  }

  .tag-filter-chip__label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 120px;
  }

  .tag-filter-chip__count {
    flex-shrink: 0;
    font-size: 10px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
    color: var(--td-text-color-placeholder);

    &::before {
      content: '·';
      margin-right: 2px;
      opacity: 0.65;
    }
  }

  .tag-filter-panel__footer {
    margin-top: 10px;
    padding-top: 10px;
    border-top: 1px solid var(--td-component-stroke);
    display: flex;
    justify-content: flex-start;

    :deep(.tag-manage-link.t-button) {
      padding: 0;
      height: auto;
      min-height: 0;
      font-size: 13px;
      color: var(--td-text-color-secondary);
      border: none !important;
      background: transparent !important;
      box-shadow: none !important;
      transition: color 0.15s ease;

      &:hover,
      &:focus-visible {
        color: var(--td-brand-color) !important;
        background: transparent !important;
        border-color: transparent !important;
        text-decoration: none;
      }
    }
  }

  .tag-load-more {
    display: flex;
    justify-content: center;
    padding-top: 2px;

    :deep(.t-button) {
      padding: 0;
      font-size: 12px;
      color: var(--td-text-color-placeholder);
    }
  }

  .tag-empty-state {
    text-align: center;
    padding: 6px 0;
    color: var(--td-text-color-placeholder);
    font-size: 12px;
  }
}

.tag-content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
  padding: 0;
  border: none;
  overflow: hidden;
  background: transparent;
}

.doc-card-area {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  position: relative;
  container-type: inline-size;
  container-name: doc-card-area;
  /* 作为批量工具栏悬浮的定位上下文 */
}

// 目录树选中路径的面包屑：与顶部知识库面包屑同一套视觉语言，只是更轻量。
.doc-folder-path {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px;
  padding: 0 0 8px;
  flex-shrink: 0;

  &__tree-toggle {
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    margin-right: 4px;
    padding: 0;
    border: 1px solid var(--td-component-border);
    border-radius: 4px;
    background: var(--td-bg-color-container);
    color: var(--td-text-color-secondary);
    cursor: pointer;
    transition: border-color 0.15s ease, color 0.15s ease, background 0.15s ease;

    &:hover {
      border-color: var(--td-brand-color);
      color: var(--td-brand-color);
      background: var(--td-bg-color-container-hover);
    }
  }

  &__crumb {
    max-width: 220px;
    padding: 2px 4px;
    border: 0;
    border-radius: 4px;
    background: transparent;
    color: var(--td-text-color-secondary);
    font-family: var(--app-font-family);
    font-size: 12px;
    line-height: 18px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
    transition: color 0.15s ease, background 0.15s ease;

    &:hover {
      color: var(--td-brand-color);
      background: var(--td-bg-color-container-hover);
    }

    &.is-current {
      color: var(--td-text-color-primary);
      font-weight: 500;
      cursor: default;

      &:hover {
        background: transparent;
        color: var(--td-text-color-primary);
      }
    }
  }

  &__sep {
    flex-shrink: 0;
    font-size: 12px;
    color: var(--td-text-color-placeholder);
  }
}

.doc-filter-bar {
  padding: 0 0 24px 0;
  flex-shrink: 0;
  min-width: 0;
  display: grid;
  grid-template-columns: 1fr auto;
  grid-template-areas:
    'search trailing'
    'filters filters';
  gap: 8px 12px;
  align-items: center;

  .doc-search-input {
    grid-area: search;
    min-width: 0;
    width: 100%;
  }

  // 统一 hover 交互: 筛选栏所有控件悬浮时边框变品牌绿(与 TDesign .t-input:hover 语义一致)
  :deep(.t-input:hover),
  :deep(.t-select:hover .t-input),
  :deep(.t-date-range-picker:hover .t-input) {
    border-color: var(--td-brand-color);
  }

  &__filters {
    grid-area: filters;
    display: flex;
    align-items: center;
    gap: 8px 10px;
    min-width: 0;
    overflow: visible;
    flex-wrap: wrap;
  }

  &__trailing {
    grid-area: trailing;
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
    position: relative;
    z-index: 1;
  }

  // The folder tree changes the available document width without changing the
  // viewport width. Switch to a single row only when this content area itself
  // is wide enough for TDesign's fixed-width filter controls.
  @container doc-card-area (min-width: 1240px) {
    display: flex;
    flex-direction: row;
    flex-wrap: wrap;
    gap: 8px 12px;

    &__filters {
      flex: 1 1 auto;
      overflow: visible;
      flex-wrap: wrap;
    }
  }

  .doc-filter-field {
    flex: 1 1 108px;
    width: auto;
    min-width: 108px;
    max-width: 160px;

    &--wide {
      flex: 1.4 1 230px;
      min-width: 220px;
      max-width: 320px;
    }

    &__control {
      width: 100%;
    }
  }

  .doc-tag-filter-trigger {
    display: inline-flex;
    align-items: center;
    box-sizing: border-box;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border: 1px solid transparent;
    border-radius: var(--td-radius-default);
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family);
    font-size: 14px;
    line-height: 1;
    cursor: pointer;
    transition: background 0.2s ease, border-color 0.2s ease;

    &:hover,
    &.open {
      background: var(--td-bg-color-secondarycontainer);
      border-color: var(--td-brand-color);
    }

    &.is-placeholder {
      color: var(--td-text-color-placeholder);
    }

    &__prefix {
      flex-shrink: 0;
      display: inline-flex;
      align-items: center;
      margin-right: var(--td-comp-margin-s);
      color: var(--td-text-color-placeholder);
    }

    &__icon {
      width: 16px;
      height: 16px;
      display: inline-block;
      vertical-align: middle;

      .tag-dark {
        fill: #575e66;
      }

      .tag-light {
        fill: #b3bac2;
      }

      &.is-active {
        .tag-dark {
          fill: var(--td-brand-color);
        }

        .tag-light {
          fill: var(--td-brand-color);
          opacity: 0.55;
        }
      }
    }

    &__label {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      text-align: left;
    }

    &__suffix {
      flex-shrink: 0;
      display: inline-flex;
      align-items: center;
      margin-left: var(--td-comp-margin-s);

      :deep(.t-input__suffix) {
        margin-left: 0;
      }

      :deep(.t-input__suffix-clear) {
        font-size: 16px;
      }
    }

    &__caret {
      flex-shrink: 0;
      color: var(--td-text-color-placeholder);
      transition: transform 0.2s ease, color 0.2s ease;

      &.open {
        color: var(--td-brand-color);
        transform: rotate(180deg);
      }
    }
  }

  .doc-status-filter-trigger {
    display: inline-flex;
    align-items: center;
    box-sizing: border-box;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border: 1px solid transparent;
    border-radius: var(--td-radius-default);
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family);
    font-size: 14px;
    line-height: 1;
    cursor: pointer;
    transition: background 0.2s ease, border-color 0.2s ease;

    &:hover,
    &.open {
      background: var(--td-bg-color-container);
      border-color: var(--td-brand-color);
    }

    &__prefix {
      flex-shrink: 0;
      display: inline-flex;
      align-items: center;
      margin-right: var(--td-comp-margin-s);
    }

    &__icon {
      width: 16px;
      height: 16px;
      display: inline-block;
      vertical-align: middle;

      .loading-dark {
        fill: #575e66;
      }

      .loading-light {
        fill: #b3bac2;
      }

      &.is-active {
        .loading-dark {
          fill: var(--td-brand-color);
        }

        .loading-light {
          fill: var(--td-brand-color);
          opacity: 0.55;
        }
      }
    }

    &__label {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      text-align: left;
      color: var(--td-text-color-primary);
    }

    &__suffix {
      flex-shrink: 0;
      display: inline-flex;
      align-items: center;
      margin-left: var(--td-comp-margin-s);
    }

    &__caret {
      flex-shrink: 0;
      color: var(--td-text-color-placeholder);
      transition: transform 0.2s ease, color 0.2s ease;

      &.open {
        color: var(--td-brand-color);
        transform: rotate(180deg);
      }
    }
  }

  // 看板模式下外层容器不滚动,子栏各自独立滚动
  .doc-scroll-container.is-board {
    overflow: hidden;
  }

  @media (min-width: 1280px) {
    .doc-search-input {
      flex: 1 1 220px;
      min-width: 220px;
    }
  }

  .doc-type-select {
    width: 100%;

    // TDesign select uses a readonly native input that still takes focus; hide
    // the text caret while keeping keyboard access to the dropdown.
    :deep(.t-input__inner) {
      caret-color: transparent;
      user-select: none;
    }
  }

  .doc-date-range {
    width: 100%;

    // TDesign focuses both the outer popup reference and inner inputs, which
    // visually stacks into a "double border" — drop the inner shadow.
    :deep(.t-input--focused),
    :deep(.t-is-focused) {
      box-shadow: none;
    }
  }

  .doc-view-toggle {
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    padding: 2px;
    background: var(--td-bg-color-secondarycontainer);
    border-radius: 4px;
    gap: 0;

    .doc-view-toggle-btn {
      width: 28px;
      height: 24px;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      border: 0;
      background: transparent;
      border-radius: 4px;
      color: var(--td-text-color-secondary, #888);
      cursor: pointer;
      transition: background-color 0.12s ease, color 0.12s ease;

      &:hover {
        color: var(--td-text-color-primary, #232323);
      }

      &.active {
        background: var(--td-bg-color-container, #fff);
        color: var(--td-brand-color, #0052d9);
      }
    }

    .doc-view-toggle__sep {
      width: 1px;
      height: 14px;
      margin: 0 4px;
      background: var(--td-component-border);
    }
  }

  .doc-filter-actions {
    flex-shrink: 0;

    :deep(.content-bar-icon-btn) {
      color: var(--td-text-color-secondary);
      background: transparent;
      border: none;

      &:hover {
        color: var(--td-brand-color);
        background: var(--td-bg-color-secondarycontainer);
      }
    }
  }

  :deep(.t-input) {
    font-size: 13px;
    background-color: var(--td-bg-color-secondarycontainer);
    border-color: transparent;
    border-radius: 4px;
    box-shadow: none !important;

    &:hover,
    &:focus,
    &.t-is-focused {
      border-color: var(--td-brand-color);
      background-color: var(--td-bg-color-container);
      box-shadow: none !important;
    }
  }

  :deep(.t-select) {
    .t-input {
      font-size: 13px;
      background-color: var(--td-bg-color-secondarycontainer);
      border-color: transparent;
      border-radius: 4px;
      box-shadow: none !important;

      &:hover,
      &.t-is-focused {
        border-color: var(--td-brand-color);
        background-color: var(--td-bg-color-container);
        box-shadow: none !important;
      }
    }
  }
}

.doc-scroll-container {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding-right: 4px;

  &.is-empty {
    display: flex;
    align-items: center;
    justify-content: center;
    overflow-y: hidden;
  }

  &.is-marquee-active {
    cursor: crosshair;
  }
}

.doc-marquee-box {
  position: absolute;
  z-index: 4;
  pointer-events: none;
  border: 1px solid var(--td-brand-color);
  background: color-mix(in srgb, var(--td-brand-color) 12%, transparent);
  border-radius: 2px;

  &.is-add {
    border-color: var(--td-brand-color);
    background: color-mix(in srgb, var(--td-brand-color) 14%, transparent);
  }

  &.is-subtract {
    border-color: var(--td-error-color-6);
    background: color-mix(in srgb, var(--td-error-color-6) 12%, transparent);
  }
}

/* 批量条悬浮在滚动区底部，不挤占列表高度 */
.doc-batch-bar-anchor {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 12px;
  z-index: 6;
  display: flex;
  justify-content: center;
  padding: 0 16px;
  pointer-events: none;

  &>* {
    pointer-events: auto;
  }
}

// Header 样式（无底部分割线，留更多空间给下方内容区）
.document-header {
  display: block;
  flex-shrink: 0;

  .kb-title-actions {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 1;
    min-width: 0;
    max-width: 100%;
    overflow-x: auto;
    scrollbar-width: none;
    margin-left: 4px;

    &::-webkit-scrollbar { display: none; }
  }

  .document-breadcrumb {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    overflow: hidden;
    margin: 0;
    font-size: 14px;
    line-height: 20px;
    font-weight: 600;
    color: var(--td-text-color-primary);
    white-space: nowrap;
    flex-wrap: nowrap;
  }

  .breadcrumb-link {
    min-width: 0;
    max-width: 280px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .breadcrumb-tab,
  .breadcrumb-tab-sep,
  .breadcrumb-separator {
    flex: none;
    white-space: nowrap;
  }

  .knowledge-header-notes {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 12px 0 0;
  }

  :deep(.page-topbar) {
    margin-bottom: 0;
  }

  .breadcrumb-link {
    border: none;
    background: transparent;
    padding: 4px 8px;
    margin: -4px -8px;
    font: inherit;
    color: var(--td-text-color-secondary);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    border-radius: 4px;
    transition: all 0.12s ease;

    &:hover:not(:disabled) {
      color: var(--td-brand-color);
      background: var(--td-bg-color-container);
    }

    &:disabled {
      cursor: not-allowed;
      color: var(--td-text-color-placeholder);
    }

    &.dropdown {
      padding-right: 6px;

      :deep(.t-icon) {
        font-size: 14px;
        transition: transform 0.12s ease;
      }

      &:hover:not(:disabled) {
        :deep(.t-icon) {
          transform: translateY(1px);
        }
      }
    }
  }

  .breadcrumb-separator {
    font-size: 14px;
    color: var(--td-text-color-placeholder);
  }

  .breadcrumb-current {
    color: var(--td-text-color-primary);
    font-weight: 600;
  }

  h2 {
    margin: 0;
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family);
    font-size: 24px;
    font-weight: 600;
    line-height: 32px;
  }

  .document-subtitle {
    margin: 0;
    color: var(--td-text-color-placeholder);
    font-family: var(--app-font-family);
    font-size: 14px;
    font-weight: 400;
    line-height: 20px;
  }

  .parser-hint {
    display: flex;
    align-items: center;
    gap: 4px;
    margin: 2px 0 0;
    color: var(--td-warning-color);
    font-size: 12px;
    line-height: 1.4;
    cursor: pointer;
    transition: color 0.15s ease;

    &:hover {
      color: var(--td-warning-color-active);

      .parser-hint-link {
        text-decoration: underline;
      }
    }

    .parser-hint-icon {
      font-size: 12px;
      flex-shrink: 0;
    }

    .parser-hint-link {
      color: var(--td-brand-color);
      margin-left: 2px;
      white-space: nowrap;
    }
  }

  .storage-engine-warning {
    display: flex;
    align-items: center;
    gap: 4px;
    margin: 2px 0 0;
    color: var(--td-warning-color);
    font-size: 12px;
    line-height: 1.4;
    cursor: pointer;
    transition: color 0.15s ease;

    &:hover {
      color: var(--td-warning-color-active);

      .warning-link {
        text-decoration: underline;
      }
    }

    .warning-icon {
      font-size: 12px;
      flex-shrink: 0;
    }

    .warning-link {
      color: var(--td-brand-color);
      margin-left: 2px;
      white-space: nowrap;
    }
  }
}


.document-upload-input {
  display: none;
}

.kb-settings-button {
  width: 30px;
  height: 30px;
  border: 1px solid transparent;
  border-radius: 4px;
  background: transparent;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  transition: background-color 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  padding: 0;

  &:hover:not(:disabled) {
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-primary);
  }

  &:focus-visible {
    border-color: var(--td-brand-color);
    outline: none;
  }

  &:disabled {
    cursor: not-allowed;
    opacity: 0.4;
  }

  :deep(.t-icon) {
    font-size: 16px;
  }
}

.kb-more-menu {
  min-width: 168px;
  padding: 4px;
  display: flex;
  flex-direction: column;
}

.kb-more-menu__divider {
  height: 1px;
  margin: 4px 2px;
  background: var(--td-component-stroke);
}

.kb-more-menu__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  font: inherit;
  font-size: 13px;
  color: var(--td-text-color-primary);
  cursor: pointer;
  text-align: left;

  &:hover:not(:disabled) {
    background: var(--td-bg-color-container-hover);
  }

  &--danger {
    color: var(--td-error-color);

    &:hover:not(:disabled) {
      background: var(--td-error-color-1);
    }
  }

  &:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }
}

.tag-filter-bar {
  display: flex;
  align-items: center;
  gap: 16px;

  .tag-filter-label {
    color: var(--td-text-color-placeholder);
    font-size: 14px;
  }
}

.card-tag-selector {
  display: flex;
  align-items: center;

  .card-tag-chips {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    flex-wrap: nowrap;
    cursor: pointer;
  }

  .card-tag-overflow {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    height: 18px;
    min-width: 18px;
    padding: 0 5px;
    border-radius: 4px;
    border: 1px solid var(--td-component-stroke);
    color: var(--td-text-color-placeholder);
    font-size: 10px;
    line-height: 1;
    cursor: pointer;
    transition: all 0.2s ease;

    &:hover {
      border-color: var(--td-brand-color);
      color: var(--td-brand-color);
      background: var(--td-bg-color-secondarycontainer);
    }
  }

  :deep(.t-tag) {
    cursor: pointer;
    max-width: 120px;
    height: 18px;
    line-height: 18px;
    border-radius: 4px;
    border-color: var(--td-component-stroke);
    color: var(--td-text-color-secondary);
    padding: 0 6px;
    background: transparent;
    transition: all 0.2s ease;

    &:hover {
      border-color: var(--td-brand-color);
      color: var(--td-brand-color-active);
      background: var(--td-bg-color-secondarycontainer);
    }
  }

  .tag-text {
    display: inline-block;
    max-width: 80px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    vertical-align: middle;
    font-size: 11px;
  }

  .card-tag-add {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    height: 18px;
    padding: 0 6px;
    border-radius: 4px;
    border: 1px dashed var(--td-component-stroke);
    color: var(--td-text-color-placeholder);
    font-size: 11px;
    cursor: pointer;
    transition: all 0.2s ease;

    .t-icon {
      font-size: 12px;
    }

    &:hover {
      border-color: var(--td-brand-color);
      color: var(--td-brand-color-active);
      background: var(--td-bg-color-secondarycontainer);
      border-style: solid;
    }
  }
}


.card-bottom-right {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  overflow: hidden;
}

.faq-manager-wrapper {
  flex: 1;
  min-height: 0;
  padding: 24px 32px;
  overflow-y: auto;
  margin: 0 16px 0 4px;
}

@media (max-width: 1250px) and (min-width: 1045px) {
  .answers-input {
    transform: translateX(-329px);
  }

  :deep(.t-textarea__inner) {
    width: 654px !important;
  }
}

@media (max-width: 1045px) {
  .answers-input {
    transform: translateX(-250px);
  }

  :deep(.t-textarea__inner) {
    width: 500px !important;
  }
}

@media (max-width: 750px) {
  .answers-input {
    transform: translateX(-182px);
  }

  :deep(.t-textarea__inner) {
    width: 340px !important;
  }
}

@media (max-width: 600px) {
  .answers-input {
    transform: translateX(-164px);
  }

  :deep(.t-textarea__inner) {
    width: 300px !important;
  }
}

@keyframes contentFadeIn {
  from {
    opacity: 0;
    transform: translateY(6px);
  }

  to {
    opacity: 1;
    transform: translateY(0);
  }
}

.doc-card-list {
  box-sizing: border-box;
  display: grid;
  // 文档卡片信息量较大（标题 + 摘要 + 标签/类型），保持稍宽的最小列宽，避免一行塞太多导致内容拥挤。
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 24px;
  align-content: flex-start;
  width: 100%;

  &.doc-card-list-animated {
    animation: contentFadeIn 0.32s ease-out;
  }
}

.knowledge-card-skeleton {
  cursor: default;

  .card-content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 10px 14px 8px;
  }

  .card-content-nav {
    margin-bottom: 8px;
  }

  .card-bottom {
    flex-shrink: 0;
    margin-top: auto;
    width: 100%;
    padding: 0 14px;
    box-sizing: border-box;
    height: 32px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    border-top: 1px solid var(--td-component-stroke);
  }
}

.doc-empty-state {
  flex: 1;
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 60px 20px;
  min-height: 100%;
}


.card-menu {
  display: flex;
  flex-direction: column;
  min-width: 140px;
  gap: 1px;
}

.card-menu-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  cursor: pointer;
  color: var(--td-text-color-primary);
  transition: all 0.15s cubic-bezier(0.2, 0, 0, 1);
  border-radius: 4px;
  font-size: 14px;
  line-height: 20px;

  &:hover {
    background: var(--td-bg-color-container-hover);
  }

  &:active {
    background: var(--td-bg-color-container-active);
    transform: scale(0.98);
  }

  .icon {
    font-size: 16px;
    color: var(--td-text-color-secondary);
    transition: all 0.15s cubic-bezier(0.2, 0, 0, 1);
  }

  &:hover .icon {
    color: var(--td-text-color-primary);
  }

  &.danger {
    color: var(--td-error-color-6);
    margin-top: 4px;
    position: relative;

    &::before {
      content: '';
      position: absolute;
      top: -3px;
      left: 8px;
      right: 8px;
      height: 1px;
      background: var(--td-component-stroke);
    }

    .icon {
      color: var(--td-error-color-6);
    }

    &:hover {
      background: var(--td-error-color-1);
      color: var(--td-error-color-6);

      .icon {
        color: var(--td-error-color-6);
      }
    }

    &:active {
      background: var(--td-error-color-2);
    }
  }
}

.move-menu {
  min-width: 220px;
  max-width: 280px;
  max-height: 360px;
  overflow-y: auto;

  .move-menu-header {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 8px 12px;
    font-size: 13px;
    font-weight: 500;
    color: var(--td-text-color-primary);
    border-bottom: 1px solid var(--td-component-stroke);
    cursor: pointer;

    &:hover {
      background: var(--td-bg-color-container-hover);
    }
  }

  .move-menu-loading {
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px 0;
  }

  .move-menu-empty {
    padding: 12px 16px;
    font-size: 12px;
    color: var(--td-text-color-placeholder);
    text-align: center;
    line-height: 1.5;
  }

  .move-target-name {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .move-target-count {
    font-size: 12px;
    color: var(--td-text-color-placeholder);
  }

  .move-confirm-body {
    padding: 8px;

    .move-target-info {
      display: flex;
      align-items: center;
      gap: 6px;
      padding: 6px 8px;
      background: var(--td-bg-color-container-hover);
      border-radius: 4px;
      font-size: 13px;
      color: var(--td-text-color-secondary);
      margin-bottom: 8px;
    }

    .move-mode-item {
      display: flex;
      align-items: flex-start;
      gap: 6px;
      padding: 6px 8px;
      border-radius: 4px;
      cursor: pointer;
      margin-bottom: 4px;

      &:hover {
        background: var(--td-bg-color-container-hover);
      }

      &.active {
        background: var(--td-brand-color-light);
      }

      .move-mode-text {
        display: flex;
        flex-direction: column;
        gap: 2px;

        .move-mode-label {
          font-size: 13px;
          font-weight: 500;
          color: var(--td-text-color-primary);
        }

        .move-mode-desc {
          font-size: 11px;
          color: var(--td-text-color-placeholder);
          line-height: 1.4;
        }
      }
    }

    .move-confirm-actions {
      display: flex;
      justify-content: flex-end;
      gap: 8px;
      margin-top: 8px;
    }
  }
}

.card-draft {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0;
  flex-shrink: 0;
}

.card-draft-tip {
  color: var(--td-warning-color);
  font-size: 11px;
}

.knowledge-card {
  min-width: 240px;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--td-component-border);
  height: 136px;
  border-radius: 4px;
  overflow: hidden;
  box-sizing: border-box;
  background: var(--td-bg-color-container);
  position: relative;
  cursor: pointer;
  transition: border-color 0.2s ease, background-color 0.2s ease;

  /* 仅在批量管理模式下渲染 checkbox，常态下不占位，避免标题在 hover 时右滑 */
  .card-nav-check {
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 29px;
    margin-right: 8px;
    cursor: pointer;

    .card-select-checkbox {
      margin: 0;
      line-height: 0;

      :deep(.t-checkbox) {
        align-items: center;
      }

      :deep(.t-checkbox__label) {
        display: none !important;
        width: 0 !important;
        min-width: 0 !important;
        margin: 0 !important;
        padding: 0 !important;
      }

      :deep(.t-checkbox__input) {
        margin: 0;
      }

      :deep(.t-checkbox__input-wrapper) {
        margin: 0;
      }
    }
  }

  .card-content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 10px 14px 8px;
  }

  .card-analyze {
    flex-shrink: 0;
    height: 52px;
    display: flex;
    align-items: flex-start;
  }

  .card-analyze-loading {
    display: block;
    color: var(--td-brand-color);
    font-size: 14px;
    margin-top: 2px;
  }

  .card-analyze-txt {
    color: var(--td-brand-color);
    font-family: var(--app-font-family);
    font-size: 11px;
    margin-left: 8px;
  }

  // In-flight / failed: only status text + trace icon open the drawer.
  .card-analyze-trace {
    height: auto;
    min-height: 0;
    align-items: center;
    gap: 2px;
  }

  .card-analyze-trace-link {
    cursor: pointer;

    &:hover {
      text-decoration: underline;
    }
  }

  .card-analyze-trace-btn {
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    margin: 0;
    padding: 2px;
    border: none;
    background: transparent;
    color: var(--td-brand-color);
    cursor: pointer;
    line-height: 1;
    border-radius: 4px;

    :deep(.t-icon) {
      font-size: 14px;
    }

    &:hover {
      background: var(--td-bg-color-component-hover);
    }
  }

  .card-analyze.failure .card-analyze-trace-btn {
    color: var(--td-error-color);
  }

  .failure {
    color: var(--td-error-color);
  }

  .card-content-nav {
    flex-shrink: 0;
    display: flex;
    align-items: flex-start;
    gap: 0;
    margin-bottom: 6px;
  }

  .card-content-title {
    flex: 1;
    min-width: 0;
    height: 24px;
    line-height: 24px;
    display: inline-block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--td-text-color-primary);
    font-family: var(--app-font-family);
    font-size: 14px;
    font-weight: 600;
    letter-spacing: 0.01em;
    margin-right: 8px;
  }

  .more-wrap {
    flex-shrink: 0;
    display: flex;
    width: 25px;
    height: 25px;
    justify-content: center;
    align-items: center;
    border-radius: 4px;
    cursor: pointer;
  }

  .more-wrap:hover {
    background: var(--td-component-stroke);
  }

  .more-icon {
    width: 14px;
    height: 14px;
  }

  .active-more {
    background: var(--td-component-stroke);
  }

  .card-content-txt {
    flex: 1;
    min-height: 0;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    color: var(--td-text-color-secondary);
    font-family: var(--app-font-family);
    font-size: 12px;
    font-weight: 400;
    line-height: 19px;
  }

  .card-bottom {
    flex-shrink: 0;
    margin-top: auto;
    padding: 0 14px;
    box-sizing: border-box;
    height: 32px;
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    background: var(--td-bg-color-container);
    border-top: 1px solid var(--td-component-stroke);
  }

  .card-time {
    flex-shrink: 0;
    color: var(--td-text-color-secondary);
    font-family: var(--app-font-family);
    font-size: 12px;
    font-weight: 400;
    white-space: nowrap;
  }

  .card-type {
    flex-shrink: 0;
    color: var(--td-text-color-placeholder);
    font-family: var(--app-font-family);
    font-size: 11px;
    font-weight: 500;
    padding: 0;
    background: transparent;
    letter-spacing: 0.02em;
  }
}

.card-bottom-right {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  overflow: hidden;
}

.knowledge-card:hover {
  background: var(--td-bg-color-container-hover);
}

/* 悬停知识卡片时跟随鼠标的详情气泡 */
.knowledge-card-hover-popover {
  position: fixed;
  z-index: 9999;
  pointer-events: none;
  min-width: 220px;
  max-width: 360px;
  padding: 12px 14px;
  background: var(--td-bg-color-container);
  border: 1px solid var(--td-component-stroke);
  border-radius: 4px;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.12);
  font-family: var(--app-font-family);
  transition: opacity 0.15s ease;
  will-change: transform;

  /* 防止气泡内容抖动 */
  backface-visibility: hidden;
  -webkit-backface-visibility: hidden;
  transform: translateZ(0);
  -webkit-transform: translateZ(0);

  .card-popover-title {
    font-size: 14px;
    font-weight: 600;
    color: var(--td-text-color-primary);
    margin-bottom: 8px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .card-popover-status {
    font-size: 12px;
    margin-bottom: 6px;
    display: flex;
    align-items: center;
    gap: 6px;

    &.parsing {
      color: var(--td-brand-color);
    }

    &.failure {
      color: var(--td-error-color);
    }

    &.draft {
      color: var(--td-warning-color);
    }
  }

  .card-popover-desc {
    font-size: 12px;
    color: var(--td-text-color-secondary);
    line-height: 1.5;
    margin-bottom: 8px;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 5;
    line-clamp: 5;
    overflow: hidden;
  }

  .card-popover-error-msg {
    display: block;
    margin-top: 4px;
    font-size: 11px;
    color: var(--td-error-color);
    opacity: 0.95;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 280px;
  }

  .card-popover-source {
    font-size: 11px;
    color: var(--td-brand-color);
    margin-bottom: 6px;
    display: flex;
    align-items: center;
    gap: 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 100%;
  }

  .card-popover-extra {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px;
    font-size: 11px;
    color: var(--td-text-color-secondary);
    margin-bottom: 6px;
  }

  .card-popover-created,
  .card-popover-size {
    flex-shrink: 0;
  }

  .card-popover-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    font-size: 11px;
    color: var(--td-text-color-secondary);
  }

  .card-popover-channel {
    padding: 1px 6px;
    background: var(--td-warning-color-light);
    color: var(--td-warning-color);
    border-radius: 4px;
  }

  .card-popover-tags {
    display: inline-flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px;
    max-width: 100%;
  }

  .card-popover-tag-chip {
    max-width: 120px;
    height: 18px;
    line-height: 18px;
    border-radius: 4px;
    border-color: var(--td-component-stroke);
    color: var(--td-text-color-secondary);
    padding: 0 6px;
    background: transparent;

    .tag-text {
      display: inline-block;
      max-width: 80px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      vertical-align: middle;
      font-size: 11px;
    }
  }

  .card-popover-type {
    padding: 1px 6px;
    background: var(--td-bg-color-secondarycontainer);
    color: var(--td-text-color-secondary);
    border-radius: 4px;
  }

  .card-popover-hint {
    margin-top: 8px;
    padding-top: 8px;
    border-top: 1px solid var(--td-component-stroke);
    font-size: 11px;
    color: var(--td-text-color-secondary);
  }
}

.url-import-form {
  padding: 8px 0;

  .url-input-label {
    color: var(--td-text-color-primary);
    font-size: 14px;
    font-weight: 500;
    margin-bottom: 8px;
  }

  .url-input-tip {
    color: var(--td-text-color-secondary);
    font-size: 12px;
    margin-top: 8px;
    line-height: 1.5;
  }
}

.knowledge-card-upload {
  color: var(--td-text-color-primary);
  font-family: var(--app-font-family);
  font-size: 14px;
  font-weight: 400;
  cursor: pointer;

  .btn-upload {
    margin: 33px auto 0;
    width: 112px;
    height: 32px;
    border: 1px solid var(--td-component-border);
    display: flex;
    justify-content: center;
    align-items: center;
    margin-bottom: 24px;
  }

  .svg-icon-download {
    margin-right: 8px;
  }
}

.upload-described {
  color: var(--td-text-color-disabled);
  font-family: var(--app-font-family);
  font-size: 12px;
  font-weight: 400;
  text-align: center;
  display: block;
  width: 188px;
  margin: 0 auto;
}

.del-card {
  vertical-align: middle;
}
</style>

<!-- 状态筛选弹层被 Teleport 到 body,scoped 样式不生效,这里用 overlay class 限定全局样式 -->
<style lang="less">
.status-filter-popup {
  .status-filter-panel__body {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 8px 12px;
    min-width: 140px;
  }

  .status-filter-row {
    display: flex;
    align-items: center;
    padding: 2px 0;
    cursor: pointer;
  }
}
</style>
