<script setup lang="ts">
// 看板视图:顶部状态摘要 + 无边框列 + 发丝线分隔行。
// 数据由父组件(KnowledgeBase.vue)按桶独立分页拉取,本组件纯展示与交互。
import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { getFileIcon } from '@/utils/files';
import DocumentActionMenu from './DocumentActionMenu.vue';
import FolderPickerMenu, { type FolderOption } from './FolderPickerMenu.vue';

interface BoardItem {
  id: string;
  knowledge_base_id?: string;
  parse_status: string;
  summary_status?: string;
  title?: string;
  file_name?: string;
  display_name?: string;
  original_file_name?: string;
  type?: string;
  file_type?: string;
  folder_path?: string;
  updated_at?: string;
  error_message?: string;
  lifecycle_status?: string;
  metadata?: any;
  isMore?: boolean;
}

type BoardAction = 'download' | 'edit' | 'reparse' | 'cancel-parse' | 'move' | 'move-folder' | 'delete' | 'view-trace' | 'batch-manage' | 'lifecycle';

interface BoardColumnState {
  items: BoardItem[];
  page: number;
  total: number;
  loading: boolean;
  loadingMore: boolean;
}

const props = defineProps<{
  columns: string[];
  state: Record<string, BoardColumnState>;
  statusLabel: (key: string) => string;
  detailLabel: (status: string) => string;
  emptyText: string;
  loadMoreText: string;
  selectedIds: Set<string>;
  canEdit: boolean;
  canDownload: boolean;
  canMutateKnowledge: boolean;
  traceVisibleIds: Record<string, boolean>;
  folderOptions?: FolderOption[];
  moveMenuMode: 'normal' | 'targets' | 'confirm';
  moveTargetKbs: any[];
  moveTargetsLoading: boolean;
  moveSelectedTargetName: string;
  moveMode: 'reuse_vectors' | 'reparse';
  moveSubmitting: boolean;
}>();

const emit = defineEmits<{
  (e: 'open', item: BoardItem): void;
  (e: 'load-more', key: string): void;
  (e: 'toggle-item', id: string, checked: boolean): void;
  (e: 'toggle-column', key: string, checked: boolean): void;
  (e: 'action', action: BoardAction, item: BoardItem): void;
  (e: 'probe-trace', item: BoardItem): void;
  (e: 'tag-edit', item: BoardItem): void;
  (e: 'open-folder', path: string): void;
  (e: 'move-to-folder', item: BoardItem, folderPath: string): void;
  (e: 'move-select-target', kb: any): void;
  (e: 'move-back'): void;
  (e: 'move-confirm'): void;
  (e: 'update:moveMode', mode: 'reuse_vectors' | 'reparse'): void;
  (e: 'reset-move-state'): void;
}>();

const { t } = useI18n();

const col = (key: string): BoardColumnState =>
  props.state[key] || { items: [], page: 1, total: 0, loading: false, loadingMore: false };

const itemTitle = (item: BoardItem) =>
  item.title || item.file_name || item.display_name || item.original_file_name || '';

const formatTime = (iso?: string): string => {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso.slice(5, 16).replace('T', ' ');
  const MM = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  return `${MM}-${dd} ${hh}:${mm}`;
};

const folderLeaf = (path?: string): string => {
  const value = String(path || '').trim().replace(/\/+$/, '');
  if (!value || value === '/') return '';
  const parts = value.split('/').filter(Boolean);
  return parts[parts.length - 1] || '';
};

const isParseInFlight = (status?: string): boolean =>
  ['pending', 'processing', 'finalizing'].includes(String(status || ''));

const statusDetail = (item: BoardItem): string => {
  if (!['pending', 'processing', 'finalizing', 'draft'].includes(String(item.parse_status || ''))) {
    return '';
  }
  return props.detailLabel(item.parse_status) || '';
};

const isTraceVisible = (item: BoardItem): boolean =>
  !!props.traceVisibleIds[item.id] || isParseInFlight(item.parse_status);

// 空列默认折叠，已取消列默认折叠；用户点击顶部状态摘要展开/收起。
const manualCollapsed = reactive<Record<string, boolean>>({});
const isCollapsed = (key: string): boolean => {
  const manual = manualCollapsed[key];
  if (manual !== undefined) {
    return manual;
  }
  if (key === 'cancelled') return true;
  const c = col(key);
  return !c.loading && c.total === 0;
};
const toggleColumn = (key: string) => {
  manualCollapsed[key] = !isCollapsed(key);
};
const expandedColumns = computed(() => props.columns.filter((key) => !isCollapsed(key)));

const moreOpen = ref<string | null>(null);
const folderPickerItemId = ref<string | null>(null);

const columnAllSelected = (key: string): boolean => {
  const items = col(key).items;
  return items.length > 0 && items.every((item) => props.selectedIds.has(item.id));
};
const columnSomeSelected = (key: string): boolean => {
  const items = col(key).items;
  return items.some((item) => props.selectedIds.has(item.id)) && !columnAllSelected(key);
};

const onMoreVisibleChange = (item: BoardItem, visible: boolean) => {
  moreOpen.value = visible ? item.id : null;
  if (visible) {
    emit('probe-trace', item);
  } else {
    folderPickerItemId.value = null;
    emit('reset-move-state');
  }
};

const onFolderPicked = (item: BoardItem, path: string) => {
  folderPickerItemId.value = null;
  moreOpen.value = null;
  emit('move-to-folder', item, path);
};

const handleAction = (action: BoardAction, item: BoardItem) => {
  if (action === 'move-folder') {
    folderPickerItemId.value = item.id;
    return;
  }
  if (action !== 'move') {
    moreOpen.value = null;
  }
  emit('action', action, item);
};

const onColumnScroll = (key: string, event: Event) => {
  const el = event.currentTarget as HTMLElement;
  const c = col(key);
  if (c.loading || c.loadingMore || c.items.length >= c.total) return;
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 10) {
    emit('load-more', key);
  }
};
</script>

<template>
  <div class="doc-board">
    <div class="doc-board-summary" role="group">
      <button
        v-for="key in columns"
        :key="`summary-${key}`"
        type="button"
        class="doc-board-summary__item"
        :class="[`is-${key}`, { 'is-expanded': !isCollapsed(key) }]"
        :aria-pressed="!isCollapsed(key)"
        :title="`${statusLabel(key)} · ${col(key).total}`"
        @click="toggleColumn(key)"
      >
        <span class="doc-board-status-dot" :class="`is-${key}`" />
        <span class="doc-board-summary__label">{{ statusLabel(key) }}</span>
        <span class="doc-board-summary__count">{{ col(key).total }}</span>
        <t-icon :name="isCollapsed(key) ? 'chevron-down' : 'chevron-up'" size="12px" class="doc-board-summary__caret" />
      </button>
    </div>

    <div v-if="expandedColumns.length" class="doc-board-columns">
      <div v-for="key in expandedColumns" :key="key" class="doc-board-column" :class="`is-${key}`">
        <div class="doc-board-column__header">
          <t-checkbox
            v-if="canEdit"
            size="small"
            :checked="columnAllSelected(key)"
            :indeterminate="columnSomeSelected(key)"
            :disabled="!col(key).items.length"
            :title="t('knowledgeBase.selectAll')"
            @change="(checked: boolean) => emit('toggle-column', key, checked)"
          />
          <span class="doc-board-column__title">{{ statusLabel(key) }}</span>
          <span class="doc-board-column__count">{{ col(key).total }}</span>
          <button
            type="button"
            class="doc-board-column__collapse"
            :aria-label="`${statusLabel(key)} · ${t('common.collapse')}`"
            :title="t('common.collapse')"
            @click="toggleColumn(key)"
          >
            <t-icon name="chevron-up" size="14px" />
          </button>
        </div>
        <div class="doc-board-column__body" @scroll="onColumnScroll(key, $event)">
          <div v-if="col(key).loading" class="doc-board-skeleton">
            <div v-for="n in 5" :key="'skel-' + n" class="doc-board-row doc-board-row--skeleton">
              <t-skeleton animation="gradient" :row-col="[{ width: '70%', height: '16px' }]" />
            </div>
          </div>
          <template v-else>
            <div
              v-for="item in col(key).items"
              :key="item.id"
              class="doc-board-row"
              :class="{ selected: selectedIds.has(item.id), 'menu-open': moreOpen === item.id }"
              :data-select-id="item.id"
              role="button"
              tabindex="0"
              :title="itemTitle(item)"
              @click="emit('open', item)"
              @keydown.enter.prevent="emit('open', item)"
              @keydown.space.prevent="emit('open', item)"
            >
              <div v-if="canEdit" class="doc-board-row__check" @click.stop>
                <t-checkbox
                  size="small"
                  :checked="selectedIds.has(item.id)"
                  :title="t('knowledgeBase.selectAll')"
                  @change="(checked: boolean) => emit('toggle-item', item.id, checked)"
                />
              </div>
              <span class="doc-board-row__icon"><t-icon :name="getFileIcon(item)" size="16px" /></span>
              <div class="doc-board-row__content">
                <div class="doc-board-row__title-row">
                  <span class="doc-board-row__title-line">
                    <span class="doc-board-row__title">{{ itemTitle(item) }}</span>
                    <span v-if="statusDetail(item)" class="doc-board-row__status">{{ statusDetail(item) }}</span>
                    <t-icon v-if="isParseInFlight(item.parse_status)" name="loading" size="14px" class="doc-board-row__spinner" />
                  </span>
                  <span class="doc-board-row__meta">
                    <button
                      v-if="folderLeaf(item.folder_path)"
                      type="button"
                      class="doc-board-row__folder"
                      :title="item.folder_path"
                      @click.stop="emit('open-folder', item.folder_path || '')"
                    >
                      <t-icon name="folder" size="12px" />{{ folderLeaf(item.folder_path) }}
                    </button>
                    <span>{{ formatTime(item.updated_at) }}</span>
                  </span>
                </div>
                <span
                  v-if="item.parse_status === 'failed' && item.error_message"
                  class="doc-board-row__error"
                  :title="item.error_message"
                >{{ item.error_message }}</span>
              </div>
              <span v-if="canEdit" class="doc-board-row__actions" @click.stop>
                <t-popup
                  placement="bottom-right"
                  trigger="click"
                  destroy-on-close
                  overlay-class-name="card-more"
                  :on-visible-change="(visible: boolean) => onMoreVisibleChange(item, visible)"
                >
                  <button
                    type="button"
                    class="doc-board-row__more"
                    :class="{ active: moreOpen === item.id }"
                    :aria-label="t('knowledgeBase.columnActions')"
                    @click.stop
                  >
                    <t-icon name="more" size="16px" />
                  </button>
                  <template #content>
                    <div v-if="folderPickerItemId === item.id" class="card-menu move-menu">
                      <FolderPickerMenu
                        :options="folderOptions || []"
                        :current-path="item.folder_path || ''"
                        show-back
                        @back="folderPickerItemId = null"
                        @confirm="(path: string) => onFolderPicked(item, path)"
                      />
                    </div>
                    <div v-else-if="moveMenuMode === 'normal'" class="card-menu">
                      <DocumentActionMenu
                        :item="item"
                        :can-download="canDownload"
                        :can-mutate-knowledge="canMutateKnowledge"
                        :trace-visible="isTraceVisible(item)"
                        @download="handleAction('download', item)"
                        @edit="handleAction('edit', item)"
                        @view-trace="handleAction('view-trace', item)"
                        @reparse="handleAction('reparse', item)"
                        @cancel-parse="handleAction('cancel-parse', item)"
                        @move="handleAction('move', item)"
                        @move-folder="handleAction('move-folder', item)"
                        @batch-manage="handleAction('batch-manage', item)"
                        @lifecycle="handleAction('lifecycle', item)"
                        @delete="handleAction('delete', item)"
                      />
                    </div>
                    <div v-else-if="moveMenuMode === 'targets'" class="card-menu move-menu">
                      <div class="move-menu-header" @click.stop="emit('move-back')">
                        <t-icon name="chevron-left" size="16px" />
                        <span>{{ t('knowledgeBase.moveToKnowledgeBase') }}</span>
                      </div>
                      <div v-if="moveTargetsLoading" class="move-menu-loading">
                        <t-loading size="small" />
                      </div>
                      <div v-else-if="moveTargetKbs.length === 0" class="move-menu-empty">
                        {{ t('knowledgeBase.moveNoTargets') }}
                      </div>
                      <template v-else>
                        <div v-for="kb in moveTargetKbs" :key="kb.id" class="card-menu-item"
                          @click.stop="emit('move-select-target', kb)">
                          <t-icon class="icon" name="root-list" />
                          <span class="move-target-name">{{ kb.name }}</span>
                          <span v-if="kb.knowledge_count !== undefined" class="move-target-count">{{ kb.knowledge_count }}</span>
                        </div>
                      </template>
                    </div>
                    <div v-else-if="moveMenuMode === 'confirm'" class="card-menu move-menu">
                      <div class="move-menu-header" @click.stop="emit('move-back')">
                        <t-icon name="chevron-left" size="16px" />
                        <span>{{ t('knowledgeBase.moveConfirmTitle') }}</span>
                      </div>
                      <div class="move-confirm-body">
                        <div class="move-target-info">
                          <t-icon name="arrow-right" size="14px" />
                          <span>{{ moveSelectedTargetName }}</span>
                        </div>
                        <div class="move-mode-item" :class="{ active: moveMode === 'reuse_vectors' }"
                          @click.stop="emit('update:moveMode', 'reuse_vectors')">
                          <t-radio :checked="moveMode === 'reuse_vectors'" />
                          <div class="move-mode-text">
                            <span class="move-mode-label">{{ t('knowledgeBase.moveModeReuseVectors') }}</span>
                            <span class="move-mode-desc">{{ t('knowledgeBase.moveModeReuseVectorsDesc') }}</span>
                          </div>
                        </div>
                        <div class="move-mode-item" :class="{ active: moveMode === 'reparse' }"
                          @click.stop="emit('update:moveMode', 'reparse')">
                          <t-radio :checked="moveMode === 'reparse'" />
                          <div class="move-mode-text">
                            <span class="move-mode-label">{{ t('knowledgeBase.moveModeReparse') }}</span>
                            <span class="move-mode-desc">{{ t('knowledgeBase.moveModeReparseDesc') }}</span>
                          </div>
                        </div>
                        <div class="move-confirm-actions">
                          <t-button size="small" variant="outline" @click.stop="emit('move-back')">{{ t('common.cancel') }}</t-button>
                          <t-button size="small" theme="primary" :loading="moveSubmitting" @click.stop="emit('move-confirm')">
                            {{ t('knowledgeBase.moveConfirm') }}
                          </t-button>
                        </div>
                      </div>
                    </div>
                  </template>
                </t-popup>
              </span>
            </div>
            <div v-if="!col(key).items.length" class="doc-board-empty">{{ emptyText }}</div>
            <div v-if="col(key).items.length < col(key).total" class="doc-board-loadmore">
              <t-button
                variant="text"
                size="small"
                :loading="col(key).loadingMore"
                @click="emit('load-more', key)"
              >
                {{ loadMoreText }}
              </t-button>
            </div>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.doc-board {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.doc-board-processing, .is-processing { --board-status-color: var(--td-brand-color); }
.doc-board-completed, .is-completed { --board-status-color: var(--td-success-color); }
.doc-board-failed, .is-failed { --board-status-color: var(--td-error-color); }
.doc-board-cancelled, .is-cancelled { --board-status-color: var(--td-text-color-placeholder); }
.doc-board-status-dot {
  width: 6px;
  height: 6px;
  flex: none;
  border-radius: 50%;
  background: var(--board-status-color, var(--td-text-color-placeholder));
}
.doc-board-summary {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 18px;
  padding: 0 2px;
  border-bottom: 1px solid var(--td-component-stroke);
}
.doc-board-summary__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 7px 0 6px;
  border: 0;
  border-bottom: 2px solid transparent;
  margin-bottom: -1px;
  background: transparent;
  color: var(--td-text-color-secondary);
  font-family: inherit;
  font-size: 13px;
  cursor: pointer;
  opacity: 0.72;
  transition: color 0.15s, opacity 0.15s, border-color 0.15s;
}
.doc-board-summary__item:hover {
  color: var(--td-text-color-primary);
  opacity: 1;
}
.doc-board-summary__item.is-expanded {
  color: var(--td-text-color-primary);
  font-weight: 600;
  opacity: 1;
  border-bottom-color: var(--board-status-color, var(--td-text-color-primary));
}
.doc-board-summary__count {
  font-size: 12px;
  font-weight: 400;
  color: var(--td-text-color-placeholder);
}
.doc-board-summary__caret {
  color: var(--td-text-color-placeholder);
}
.doc-board-columns {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow-x: auto;
}
.doc-board-column {
  flex: 1 1 0;
  min-width: 260px;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-right: 1px solid var(--td-component-stroke);
}
.doc-board-column:last-child {
  border-right: 0;
}
.doc-board-column__header {
  flex: none;
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 8px 6px;
  border-bottom: 1px solid var(--td-component-stroke);
}
.doc-board-column__title {
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
}
.doc-board-column__count {
  font-size: 12px;
  color: var(--td-text-color-placeholder);
  white-space: nowrap;
}
.doc-board-column__collapse {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
}
.doc-board-column__collapse:hover {
  background: var(--td-bg-color-container-hover);
  color: var(--td-text-color-primary);
}
.doc-board-column__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
}
.doc-board-row {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: 100%;
  padding: 8px 6px;
  border: 0;
  border-bottom: 1px solid var(--td-component-stroke);
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: background 0.15s;
}
.doc-board-row:hover {
  background: var(--td-bg-color-container-hover);
}
.doc-board-row.selected {
  background: color-mix(in srgb, var(--td-brand-color) 6%, transparent);
  box-shadow: inset 2px 0 0 var(--td-brand-color);
}
.doc-board-row:focus-visible {
  outline: 1px solid var(--td-brand-color);
  outline-offset: -1px;
}
.doc-board-row__check,
.doc-board-row__icon,
.doc-board-row__actions {
  flex: none;
  display: inline-flex;
  align-items: center;
  min-height: 20px;
}
.doc-board-row__icon {
  color: var(--td-text-color-placeholder);
}
.doc-board-row__content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.doc-board-row__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 2px 10px;
  min-width: 0;
}
.doc-board-row__title-line {
  flex: 1 1 160px;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 20px;
}
.doc-board-row__title {
  min-width: 0;
  font-size: 13px;
  line-height: 20px;
  color: var(--td-text-color-primary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.doc-board-row__status {
  flex: none;
  font-size: 11px;
  line-height: 18px;
  color: var(--td-brand-color);
  white-space: nowrap;
}
.doc-board-row__spinner {
  flex: none;
  color: var(--td-brand-color);
  animation: doc-board-spin 1.1s linear infinite;
}
@keyframes doc-board-spin {
  to { transform: rotate(360deg); }
}
.doc-board-row__meta {
  flex: 0 1 auto;
  display: flex;
  align-items: center;
  justify-content: flex-start;
  flex-wrap: wrap;
  gap: 2px 10px;
  min-width: 0;
  min-height: 20px;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.doc-board-row__meta > span {
  white-space: nowrap;
}
.doc-board-row__folder {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  max-width: 130px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--td-text-color-secondary);
  font-family: inherit;
  font-size: 12px;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.doc-board-row__folder:hover {
  color: var(--td-brand-color);
}
.doc-board-row__actions {
  align-self: flex-start;
}
.doc-board-row__more {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--td-text-color-secondary);
  cursor: pointer;
  opacity: 0.6;
  transition: opacity 0.12s, background 0.12s;
}
.doc-board-row:hover .doc-board-row__more,
.doc-board-row__more.active,
.doc-board-row__more:focus-visible {
  opacity: 1;
}
.doc-board-row__more:hover {
  background: var(--td-bg-color-container-active);
  color: var(--td-text-color-primary);
}
.doc-board-row__error {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  font-size: 12px;
  line-height: 1.5;
  color: var(--td-error-color-6);
  word-break: break-word;
}
.doc-board-row--skeleton {
  cursor: default;
  padding: 12px 8px;
}
.doc-board-empty {
  padding: 24px 8px;
  text-align: center;
  font-size: 12px;
  color: var(--td-text-color-placeholder);
}
.doc-board-loadmore {
  display: flex;
  justify-content: center;
  padding: 4px 0;
  border-bottom: 1px solid var(--td-component-stroke);
}
</style>
