<template>
  <div class="skills-page">
    <div class="skills-page__inner">
      <SkillCatalogView
        v-if="view === 'catalog'"
        :catalog="catalog"
        :loading="loading"
        @create="openCreate"
        @detail="openDetail"
        @edit="openEdit"
      />
      <SkillEditorView
        v-else-if="view === 'editor'"
        :item="editing"
        @cancel="cancelEditor"
        @saved="onSaved"
      />
      <SkillDetailView
        v-else-if="active"
        :item="active"
        @back="view = 'catalog'"
        @edit="openEdit"
        @toggle="toggleSkill"
        @delete="removeSkill"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { DialogPlugin, MessagePlugin } from 'tdesign-vue-next'
import {
  deleteSkillCatalog,
  listSkillCatalog,
  setSkillCatalogEnabled,
  type SkillCatalogItem,
} from '@/api/skill'
import SkillCatalogView from './SkillCatalogView.vue'
import SkillEditorView from './SkillEditorView.vue'
import SkillDetailView from './SkillDetailView.vue'

const { t } = useI18n()
const catalog = ref<SkillCatalogItem[]>([])
const loading = ref(false)
const view = ref<'catalog' | 'editor' | 'detail'>('catalog')
const active = ref<SkillCatalogItem | null>(null)
const editing = ref<SkillCatalogItem | null>(null)
const returnView = ref<'catalog' | 'detail'>('catalog')

const load = async () => {
  loading.value = true
  try {
    const response = await listSkillCatalog()
    catalog.value = Array.isArray(response.data) ? response.data : []
    if (active.value) {
      active.value = catalog.value.find((item) => item.id === active.value?.id) || active.value
    }
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('skillCatalog.loadFailed'))
  } finally {
    loading.value = false
  }
}

const openCreate = () => {
  editing.value = null
  returnView.value = 'catalog'
  view.value = 'editor'
}

const openDetail = (item: SkillCatalogItem) => {
  active.value = item
  view.value = 'detail'
}

const openEdit = (item: SkillCatalogItem) => {
  editing.value = item
  returnView.value = view.value === 'detail' ? 'detail' : 'catalog'
  active.value = item
  view.value = 'editor'
}

const cancelEditor = () => {
  view.value = returnView.value === 'detail' && active.value ? 'detail' : 'catalog'
  editing.value = null
}

const onSaved = async (id: string) => {
  await load()
  const saved = catalog.value.find((item) => item.id === id)
  editing.value = null
  if (saved) {
    active.value = saved
    view.value = 'detail'
  } else {
    view.value = 'catalog'
  }
}

const toggleSkill = async (item: SkillCatalogItem) => {
  try {
    await setSkillCatalogEnabled(item.id, item.enabled === false)
    await load()
    if (active.value?.id === item.id) {
      active.value = catalog.value.find((entry) => entry.id === item.id) || active.value
    }
  } catch (err: any) {
    MessagePlugin.error(err?.message || t('skillCatalog.updateFailed'))
  }
}

const removeSkill = (item: SkillCatalogItem) => {
  const dialog = DialogPlugin.confirm({
    header: t('skillCatalog.deleteConfirmTitle'),
    body: t('skillCatalog.deleteConfirmBody', { name: item.name }),
    theme: 'danger',
    confirmBtn: t('common.delete'),
    cancelBtn: t('common.cancel'),
    onConfirm: async () => {
      try {
        await deleteSkillCatalog(item.id)
        MessagePlugin.success(t('skillCatalog.deleteSuccess'))
        if (active.value?.id === item.id) {
          active.value = null
          view.value = 'catalog'
        }
        await load()
      } catch (err: any) {
        MessagePlugin.error(err?.message || t('skillCatalog.deleteFailed'))
      } finally {
        dialog.destroy()
      }
    },
  })
}

onMounted(load)
</script>

<style lang="less">
.skills-page {
  --skp-line: var(--w-hairline, #e6e1d7);
  --skp-line-soft: color-mix(in srgb, var(--skp-line) 55%, var(--skp-surface));
  --skp-ink: var(--w-detail-text-primary, var(--w-ink, #111827));
  --skp-ink-2: var(--w-detail-text-secondary, var(--w-body, #374151));
  --skp-ink-3: var(--w-detail-text-placeholder, var(--w-muted, #5f6b5f));
  --skp-accent: var(--w-page-accent, #07c05f);
  --skp-accent-deep: var(--w-page-accent-active, color-mix(in srgb, var(--w-page-accent, #07c05f) 78%, black));
  --skp-accent-hover: var(--w-page-accent-hover, color-mix(in srgb, var(--w-page-accent, #07c05f) 82%, white));
  --skp-accent-bg: var(--w-page-accent-soft, color-mix(in srgb, var(--w-page-accent, #07c05f) 13%, white));
  --skp-accent-line: var(--w-page-accent-line, color-mix(in srgb, var(--w-page-accent, #07c05f) 36%, white));
  --skp-accent-focus: var(--w-page-accent-focus, color-mix(in srgb, var(--w-page-accent, #07c05f) 24%, transparent));
  --skp-accent-ink: var(--w-page-accent-ink, #ffffff);
  --skp-danger: var(--td-error-color-7, #c9353f);
  --skp-surface: var(--w-surface, #ffffff);
  --skp-surface-tint: var(--w-surface-raised, #f8f6f1);
  --skp-surface-hover: var(--w-surface-hover, #f1efea);
  --skp-input: var(--skp-surface);
  --skp-preview: var(--skp-surface);
  --skp-hover: var(--skp-surface-hover);
  --skp-radius-card: 4px;
  --skp-radius-control: 4px;
  --skp-mono: "JetBrains Mono", "SFMono-Regular", Consolas, "Liberation Mono", "PingFang SC", monospace;
  --skp-serif: "Noto Serif SC", "Source Han Serif SC", Georgia, "Songti SC", serif;
  height: 100%;
  overflow-y: auto;
  background: transparent;
  color: var(--skp-ink);
  font-size: 14px;
  line-height: 1.6;
}

.skills-page__inner {
  min-height: 100%;
  width: 100%;
  background: transparent;
  padding: 0;
}

.skp-view { max-width: none; margin: 0; }

.skp-page-head { display: flex; align-items: flex-start; gap: 16px; margin-bottom: 20px; flex-wrap: wrap; }
.skp-page-head h1 { margin: 0; font-size: 22px; font-weight: 700; letter-spacing: 0.5px; }
.skp-sub { margin-top: 4px; color: var(--skp-ink-2); font-size: 13px; }
.skp-spacer { flex: 1; }
.skp-faint { color: var(--skp-ink-3); font-size: 12px; }
.skp-muted { color: var(--skp-ink-2); }

.skp-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  border: 1px solid var(--skp-line);
  background: var(--skp-surface);
  color: var(--skp-ink-2);
  padding: 0 12px;
  font-size: 14px;
  border-radius: var(--skp-radius-card);
  cursor: pointer;
  font-family: inherit;
  transition: background-color .15s ease, border-color .15s ease, color .15s ease, transform .12s ease;

  &.sm { padding: 0 10px; font-size: 12px; }
  &.pri { background: var(--skp-accent); border-color: var(--skp-accent); color: var(--skp-accent-ink); }
  &.danger { color: var(--skp-danger); }
  &:disabled { opacity: 0.5; cursor: not-allowed; }
  &:not(:disabled):active { transform: scale(0.98); }

  @media (hover: hover) and (pointer: fine) {
    &:hover { background: var(--skp-surface-tint); color: var(--skp-ink); border-color: var(--skp-line); }
    &.pri:hover { background: var(--skp-accent-hover); border-color: var(--skp-accent-hover); color: var(--skp-accent-ink); }
    &.danger:hover { background: color-mix(in srgb, var(--skp-danger) 10%, var(--skp-surface)); border-color: var(--skp-danger); color: var(--skp-danger); }
  }
}

.skp-toolbar { display: flex; gap: 12px; align-items: center; margin-bottom: 16px; flex-wrap: wrap; }
.skp-search {
  display: flex; align-items: center; gap: 8px;
  border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card);
  padding: 7px 14px; flex: 1; max-width: 340px; background: var(--skp-surface); color: var(--skp-ink-3);
  input { border: 0; outline: 0; background: none; color: var(--skp-ink); font-size: 13px; width: 100%; font-family: inherit; }
  input::placeholder { color: var(--skp-ink-3); }
}
.skp-filters {
  display: flex; overflow: hidden; border: 1px solid var(--skp-line);
  border-radius: var(--skp-radius-card); background: var(--skp-surface);
  button { border: 0; border-right: 1px solid var(--skp-line-soft); background: none; color: var(--skp-ink-2); padding: 7px 14px; font-size: 13px; cursor: pointer; font-family: inherit; }
  button:last-child { border-right: 0; }
  button.active { background: var(--skp-accent-bg); color: var(--skp-accent-deep); font-weight: 600; }
}
.skp-viewtoggle { display: flex; gap: 6px; }
.skp-viewtoggle button {
  width: 34px; height: 32px; border: 1px solid var(--skp-line); background: var(--skp-surface);
  border-radius: var(--skp-radius-card); color: var(--skp-ink-3); cursor: pointer;
  &.active { color: var(--skp-accent-deep); border-color: var(--skp-accent); background: var(--skp-accent-bg); }
}

.skp-state { padding: 28px 0; color: var(--skp-ink-3); font-size: 13px; }
.skp-skill-row {
  display: flex; align-items: flex-start; gap: 14px; padding: 14px 16px;
  background: var(--skp-surface); border: 1px solid var(--skp-line);
  border-radius: var(--skp-radius-card); margin-bottom: 12px; cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease;
  @media (hover: hover) and (pointer: fine) {
    &:hover { background: var(--skp-hover); border-color: var(--skp-line); }
  }
  &.is-off { opacity: 0.66; }
}
.skp-monogram {
  width: 40px; height: 40px; flex-shrink: 0; border: 1px solid var(--skp-line);
  border-radius: var(--skp-radius-card); background: var(--skp-surface-tint);
  display: flex; align-items: center; justify-content: center; font-family: var(--skp-mono);
  font-size: 13px; color: var(--skp-accent-deep); letter-spacing: -0.5px; border-color: var(--skp-line);
}
.skp-skill-main { flex: 1; min-width: 0; }
.skp-skill-name { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.skp-name { font-weight: 700; font-size: 15px; font-family: var(--skp-mono); }
.skp-skill-desc {
  margin: 4px 0 0; color: var(--skp-ink-2); font-size: 14px;
  display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
}
.skp-skill-meta { margin-top: 8px; display: flex; gap: 14px; flex-wrap: wrap; color: var(--skp-ink-3); font-size: 12px; }
.skp-skill-actions { display: flex; gap: 12px; flex-shrink: 0; flex-wrap: wrap; justify-content: flex-end; }
.skp-tag {
  display: inline-flex; align-items: center; gap: 4px; font-size: 12px; padding: 2px 10px;
  border-radius: var(--skp-radius-card); border: 1px solid transparent; line-height: 1.6; white-space: nowrap;
  &.on { background: var(--skp-accent-bg); color: var(--skp-accent-deep); border-color: var(--skp-accent-line); }
  &.off { background: var(--skp-surface-tint); color: var(--skp-ink-2); border-color: var(--skp-line); }
  &.ver { background: var(--skp-surface-tint); color: var(--skp-ink-2); border-color: var(--skp-line); }
}
.skp-dot { width: 7px; height: 7px; border-radius: 50%; display: inline-block; background: var(--skp-accent); }
.skp-dot.gray { background: var(--skp-ink-3); }
.skp-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(300px, 1fr)); gap: 16px; }
.skp-skill-cell {
  background: var(--skp-surface); border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card);
  padding: 16px 18px; display: flex; flex-direction: column; gap: 10px; cursor: pointer;
  transition: background-color .15s ease, border-color .15s ease;
  @media (hover: hover) and (pointer: fine) {
    &:hover { background: var(--skp-hover); border-color: var(--skp-line); }
  }
  &.is-off { opacity: 0.66; }
  .skp-skill-desc { -webkit-line-clamp: 3; flex: 1; }
  .skp-skill-actions { justify-content: flex-start; margin-top: 4px; }
}
.skp-cell-top { display: flex; justify-content: space-between; align-items: flex-start; gap: 8px; }
.skp-cell-badges { display: flex; gap: 6px; flex-wrap: wrap; justify-content: flex-end; }

.skp-editor-card {
  background: var(--skp-surface); border: 1px solid var(--skp-line);
  border-radius: var(--skp-radius-card); padding: 18px 20px 20px;
}
.skp-editor-card:has(.skp-editor-layout) { padding-bottom: 0; }
.skp-editor-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; padding-bottom: 12px; border-bottom: 1px solid var(--skp-line-soft); flex-wrap: wrap; }
.skp-tabs { display: flex; overflow: hidden; border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card); }
.skp-tabs button { border: 0; border-right: 1px solid var(--skp-line-soft); background: var(--skp-surface); padding: 7px 18px; font-size: 13px; color: var(--skp-ink-2); cursor: pointer; font-family: inherit; }
.skp-tabs button:last-child { border-right: 0; }
.skp-tabs button.active { background: var(--skp-accent-bg); color: var(--skp-accent-deep); font-weight: 600; }
.skp-tabs button:disabled { opacity: 0.45; cursor: not-allowed; }
.skp-upload-panel { padding: 18px; border: 1px dashed var(--skp-line); border-radius: var(--skp-radius-card); background: var(--skp-surface-tint); }
.skp-upload-panel > .skp-muted { margin: 0; }
.skp-file-input { display: none; }
.skp-upload-row { display: flex; align-items: center; gap: 12px; margin-top: 12px; }
.skp-editor-layout { display: grid; grid-template-columns: minmax(300px, 340px) minmax(0, 1fr); gap: 20px; margin-top: 14px; align-items: stretch; }
.skp-form { display: flex; flex-direction: column; gap: 14px; }
.skp-form-card { background: transparent; border: 0; border-radius: 0; padding: 0 0 8px; display: flex; flex-direction: column; gap: 14px; }
.skp-form-row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 132px); gap: 12px; align-items: start; }
.skp-field-label {
  display: flex;
  align-items: center;
  gap: 4px;
  font-size: 13px;
  font-weight: 600;
  color: var(--skp-ink);
  letter-spacing: 0.3px;
}

.skp-field-inline-count {
  margin-left: auto;
  color: var(--skp-ink-3);
  font-size: 12px;
  font-weight: 400;
}

.skp-field-help {
  margin: 0 0 6px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--skp-ink-3);
}

.skp-field-meta {
  display: flex;
  justify-content: flex-end;
  margin-top: 4px;
}

.skp-required {
  display: inline;
  color: var(--skp-danger);
  font-weight: 700;
}

.skp-optional {
  color: var(--skp-ink-3);
  font-size: 12px;
  font-weight: 400;
}

.skp-field-error {
  margin: 6px 0 0;
  color: var(--skp-danger);
  font-size: 12px;
  line-height: 1.6;
}

.skp-field.has-error input,
.skp-field.has-error textarea {
  border-color: var(--skp-danger);
  background: color-mix(in srgb, var(--skp-danger) 10%, var(--skp-surface));
}

.skp-field {
  display: block;
  input, textarea {
    width: 100%; border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card);
    background: var(--skp-input); padding: 10px 13px; font-size: 14px; line-height: 1.7; color: var(--skp-ink); outline: none; font-family: var(--skp-mono);
    &:focus { border-color: var(--skp-accent); background: var(--skp-surface); box-shadow: 0 0 0 3px var(--skp-accent-focus); }
  }
  textarea { resize: vertical; min-height: 96px; line-height: 1.8; font-family: inherit; }
  small { display: block; margin-top: 3px; text-align: right; font-size: 12px; color: var(--skp-ink-3); font-family: var(--skp-mono); }
}
.skp-quality { background: var(--skp-surface-tint); border: 1px solid var(--skp-line); border-left: 3px solid var(--skp-accent); border-radius: var(--skp-radius-card); padding: 16px 18px; }
.skp-quality-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  margin: 0 0 8px;
  padding: 0;
  border: 0;
  background: none;
  color: var(--skp-accent-deep);
  font-family: inherit;
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.5px;
  text-align: left;
  cursor: pointer;

  span { display: inline-flex; align-items: center; gap: 6px; }
}
.skp-qa-list { list-style: none; margin: 0; padding: 0; font-size: 14px; color: var(--skp-ink-2); }
.skp-qa-list li { display: flex; gap: 8px; padding: 3px 0; align-items: flex-start; line-height: 1.7; }
.skp-qa-list .skp-dot { margin-top: 7px; flex-shrink: 0; }
.skp-ok { color: var(--skp-accent-deep); font-family: var(--skp-mono); font-weight: 700; }
.skp-todo { color: var(--skp-ink-2); font-family: var(--skp-mono); font-weight: 700; }
.skp-quality-tip { margin-top: 9px; padding-top: 8px; border-top: 1px dashed var(--skp-line); font-size: 12px; color: var(--skp-ink-2); line-height: 1.7; }
.skp-link-btn { border: 0; background: none; color: var(--skp-accent-deep); font-size: 12px; text-decoration: underline; text-underline-offset: 3px; padding: 0; cursor: pointer; font-family: inherit; }
.skp-markdown { display: flex; flex-direction: column; height: 100%; min-height: 0; border: 0; border-radius: 0; background: transparent; overflow: visible; }
.skp-markdown-head { display: flex; align-items: center; gap: 10px; padding: 12px 0; background: transparent; border-bottom: 1px solid var(--skp-line-soft); flex-wrap: wrap; }
.skp-markdown-title { font-size: 12px; font-weight: 700; color: var(--skp-ink-2); letter-spacing: 0.5px; }
.skp-markdown-editor { flex: 1; height: auto; min-height: 0; }
.skp-markdown > .skp-field-error { flex: none; margin: 0; padding: 8px 0 12px; }
.skp-fullscreen-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 24px;
  margin-left: auto;
  padding: 0;
  border: 1px solid var(--skp-line);
  border-radius: var(--skp-radius-card);
  background: var(--skp-surface);
  color: var(--skp-ink-2);
  cursor: pointer;
  transition: background-color .15s ease, color .15s ease;

  @media (hover: hover) and (pointer: fine) {
    &:hover { background: var(--skp-surface-tint); color: var(--skp-ink); }
  }
}

.skp-markdown.is-fullscreen {
  position: absolute;
  inset: 0;
  z-index: 60;
  display: flex;
  flex-direction: column;
  margin: 0;
  border: 0;
  border-radius: 0;
  background: var(--skp-surface);
}

.skp-markdown.is-fullscreen .skp-markdown-head { flex: none; padding: 12px 16px; }

.skp-markdown.is-fullscreen .skp-markdown-editor {
  flex: 1;
  height: auto;
  min-height: 0;
}

.skp-markdown.is-fullscreen .skp-markdown-body {
  flex: 1;
  height: auto;
  min-height: 0;
}

.skp-markdown-body { position: relative; flex: 1; display: grid; grid-template-columns: 1fr 1fr; height: 100%; min-height: 0; overflow: hidden; }
.skp-markdown-body.is-edit { grid-template-columns: 1fr; .skp-pv-pane { display: none; } }
.skp-markdown-body.is-preview { grid-template-columns: 1fr; .skp-ed-pane { display: none; } .skp-pv-pane { left: 0; width: 100%; border-left: 0; } }
.skp-ed-pane { display: flex; flex-direction: column; min-height: 0; overflow: hidden; }
.skp-ed-pane textarea {
  flex: 1; width: 100%; min-height: 0; height: auto; border: 0; outline: 0; resize: none; background: var(--skp-surface);
  color: var(--skp-ink); font-family: var(--skp-mono); font-size: 14px; line-height: 1.95; padding: 22px 24px;
  overflow-y: auto; scrollbar-width: none; -ms-overflow-style: none;
}
.skp-ed-pane textarea::-webkit-scrollbar { display: none; width: 0; height: 0; }
.skp-ed-pane .skp-field-error { flex: none; margin: 0; padding: 8px 24px 12px; background: var(--skp-surface); }
.skp-pv-pane {
  position: absolute; top: 0; right: 0; bottom: 0; width: 50%; height: auto; min-height: 0; box-sizing: border-box; border-left: 1px dashed var(--skp-line); padding: 24px 28px;
  background: var(--skp-preview); overflow-y: auto; scrollbar-width: none; -ms-overflow-style: none;
  font-family: var(--skp-serif); font-size: 15px; line-height: 2.05; color: var(--skp-ink); word-break: break-word;
}
.skp-pv-pane::-webkit-scrollbar { display: none; width: 0; height: 0; }
.skp-pv-pane h1, .skp-pv-pane h2, .skp-pv-pane h3, .skp-pv-pane h4, .skp-pv-pane h5, .skp-pv-pane h6 {
  font-family: var(--skp-serif); margin: 18px 0 10px; color: var(--skp-ink); line-height: 1.5;
}
.skp-pv-pane h1 { font-size: 24px; border-bottom: 1px solid var(--skp-line); padding-bottom: 8px; }
.skp-pv-pane h2 { font-size: 20px; border-bottom: 1px solid var(--skp-line); padding-bottom: 6px; }
.skp-pv-pane h3 { font-size: 18px; }
.skp-pv-pane h4 { font-size: 16px; }
.skp-pv-pane p { margin: 8px 0; }
.skp-pv-pane ol, .skp-pv-pane ul { padding-left: 24px; margin: 8px 0; }
.skp-pv-pane li { margin: 4px 0; }
.skp-pv-pane blockquote { margin: 12px 0; padding: 8px 16px; border-left: 4px solid var(--skp-accent); background: var(--skp-surface-tint); color: var(--skp-ink-2); }
.skp-pv-pane table { width: 100%; border-collapse: collapse; margin: 12px 0; font-family: var(--skp-serif); font-size: 14px; }
.skp-pv-pane th, .skp-pv-pane td { border: 1px solid var(--skp-line); padding: 6px 12px; text-align: left; }
.skp-pv-pane th { background: var(--skp-surface-tint); font-weight: 600; }
.skp-pv-pane pre { margin: 12px 0; padding: 14px; background: var(--skp-surface-tint); border-radius: 4px; overflow: auto; scrollbar-width: none; }
.skp-pv-pane pre::-webkit-scrollbar { display: none; }
.skp-pv-pane pre code { background: transparent; padding: 0; font-family: var(--skp-mono); font-size: 13px; line-height: 1.6; }
.skp-pv-pane code { background: var(--skp-surface-tint); padding: 2px 6px; border-radius: 3px; font-family: var(--skp-mono); font-size: 0.9em; }
.skp-pv-pane img { max-width: 100%; border-radius: 4px; }
.skp-pv-pane hr { border: 0; border-top: 1px solid var(--skp-line); margin: 20px 0; }
.skp-pv-pane a { color: var(--skp-accent-deep); text-decoration: none; }
.skp-pv-pane a:hover { text-decoration: underline; }
.skp-pv-pane strong { font-weight: 600; }
.skp-pv-pane .katex-display { overflow-x: auto; scrollbar-width: none; }
.skp-pv-pane .katex-display::-webkit-scrollbar { display: none; }
.skp-editor-footer { margin-top: 10px; }
.skp-autosave { display: inline-flex; align-items: center; gap: 4px; color: var(--skp-accent-deep); font-size: 12px; white-space: nowrap; }
.skp-draft-note { margin: 4px 0 0; color: var(--skp-accent-deep); font-size: 12px; }

.skp-detail-head { background: var(--skp-surface); border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card); padding: 18px 20px; margin-bottom: 16px; }
.skp-detail-title-row { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.skp-detail-scope-note { margin: 8px 0 0; color: var(--skp-ink-3); font-size: 12px; }
.skp-switch { display: inline-flex; align-items: center; gap: 8px; border: 0; background: none; cursor: pointer; font-family: inherit; padding: 0; }
.skp-switch-track { width: 36px; height: 20px; background: var(--skp-surface-tint); border: 1px solid var(--skp-line); border-radius: 10px; position: relative; transition: background-color .2s ease, border-color .2s ease; }
.skp-switch-track::after { content: ""; position: absolute; top: 2px; left: 2px; width: 13px; height: 13px; background: var(--skp-ink-3); border-radius: 50%; transform: translateX(0); transition: transform .2s ease, background-color .2s ease; }
.skp-switch.on .skp-switch-track { background: var(--skp-accent-bg); border-color: var(--skp-accent); }
.skp-switch.on .skp-switch-track::after { transform: translateX(15px); background: var(--skp-accent-deep); }
.skp-switch-label { color: var(--skp-ink-2); font-size: 12px; }
.skp-detail-desc { margin: 12px 0 0; max-width: 760px; color: var(--skp-ink-2); font-size: 14px; line-height: 1.7; }
.skp-chip { display: inline-flex; align-items: center; font-size: 12px; color: var(--skp-ink-2); border: 1px solid var(--skp-line); padding: 2px 10px; border-radius: var(--skp-radius-card); background: var(--skp-surface); }
.skp-chip.on { color: var(--skp-accent-deep); border-color: var(--skp-accent-line); background: var(--skp-accent-bg); }
.skp-detail-grid { display: grid; grid-template-columns: 1fr; gap: 16px; }
.skp-detail-col { min-width: 0; }
.skp-panel { background: var(--skp-surface); border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card); padding: 18px 20px; margin-bottom: 16px; }
.skp-sec-title { font-size: 13px; font-weight: 700; color: var(--skp-ink-2); letter-spacing: 0.8px; margin-bottom: 12px; }
.skp-sec-title::before { content: ""; display: inline-block; width: 3px; height: 12px; margin-right: 8px; vertical-align: -1px; border-radius: 2px; background: var(--skp-accent); }
.skp-stat-row { display: flex; gap: 12px; margin-bottom: 14px; flex-wrap: wrap; }
.skp-stat-box { flex: 1; min-width: 110px; background: var(--skp-surface-tint); border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card); padding: 14px 16px; }
.skp-stat-n { font-size: 22px; font-weight: 700; font-family: var(--skp-mono); color: var(--skp-accent-deep); }
.skp-stat-n.small { font-size: 14px; line-height: 1.5; }
.skp-stat-l { margin-top: 2px; font-size: 12px; color: var(--skp-ink-3); }
.skp-bars { display: flex; align-items: flex-end; gap: 7px; height: 90px; padding: 4px 2px 0; }
.skp-bar { flex: 1; background: var(--skp-line); border-radius: 3px 3px 1px 1px; }
.skp-bar:last-child { background: var(--skp-accent); }
.skp-xlabels { display: flex; gap: 7px; margin-top: 6px; }
.skp-xlabels span { flex: 1; text-align: center; font-size: 12px; color: var(--skp-ink-3); font-family: var(--skp-mono); }
.skp-note { margin-top: 8px; }
.skp-try { background: var(--skp-surface-tint); border: 1px dashed var(--skp-line); border-radius: var(--skp-radius-card); padding: 18px 20px; }
.skp-try textarea { width: 100%; min-height: 72px; border: 1px solid var(--skp-line); border-radius: var(--skp-radius-card); background: var(--skp-input); padding: 12px 14px; font-size: 14px; color: var(--skp-ink); outline: none; resize: vertical; font-family: inherit; }
.skp-try-actions { margin-top: 10px; }
.skp-try-result { margin-top: 12px; background: var(--td-bg-color-secondarycontainer, #faf9f6); border: 1px solid var(--skp-line-soft); border-radius: var(--skp-radius-card); padding: 12px 16px; font-size: 12.5px; color: var(--skp-ink-2); line-height: 1.8; }
.skp-vlist { list-style: none; margin: 0; padding: 0; }
.skp-vlist li { position: relative; padding: 0 0 16px 22px; }
.skp-vlist li::before { content: ""; position: absolute; left: 5px; top: 7px; width: 8px; height: 8px; background: var(--skp-ink-3); border-radius: 50%; }
.skp-vlist li::after { content: ""; position: absolute; left: 8.5px; top: 18px; bottom: 0; width: 1px; background: var(--skp-line); }
.skp-vlist li:last-child::after { display: none; }
.skp-vlist li.cur::before { background: var(--skp-accent-deep); }
.skp-vhead { display: flex; gap: 10px; align-items: baseline; flex-wrap: wrap; }
.skp-v { font-family: var(--skp-mono); font-weight: 700; font-size: 13px; }
.skp-vdate { font-size: 12px; color: var(--skp-ink-3); }
.skp-vnote { margin-top: 4px; font-size: 13px; color: var(--skp-ink-2); line-height: 1.8; }
.skp-scope-row { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; margin-top: 12px; }

html[theme-mode="dark"] .skills-page {
  --skp-line: var(--w-hairline, #3a342c);
  --skp-line-soft: color-mix(in srgb, var(--w-hairline, #3a342c) 60%, var(--w-window, #191714));
  --skp-ink: var(--w-ink, #f3efe8);
  --skp-ink-2: var(--w-body, #c8c1b5);
  --skp-ink-3: var(--w-muted, #978e80);
  --skp-surface: var(--w-surface, #211e1a);
  --skp-surface-tint: var(--w-surface-raised, #2a2621);
  --skp-surface-hover: var(--w-surface-hover, #2e2923);
  --skp-input: var(--w-surface-raised, #2a2621);
  --skp-preview: var(--skp-surface);
  --skp-hover: var(--skp-surface-hover);
  --skp-accent-deep: var(--w-page-accent-active, var(--w-page-accent));
}

/* Unified control radius and target height. */
.skp-btn,
.skp-search,
.skp-filters,
.skp-tabs,
.skp-viewtoggle button,
.skp-fullscreen-btn,
.skp-chip,
.skp-tag,
.skp-field input,
.skp-field textarea,
.skp-try textarea,
.skp-try-result {
  border-radius: var(--skp-radius-control);
}

.skp-btn {
  min-height: 32px;
}

@media (min-width: 901px) {
  .skills-page {
    overflow: hidden;
  }

  .skills-page__inner {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
    box-sizing: border-box;
  }

  .skp-view {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
  }

  .skp-view > .page-topbar {
    flex: none;
  }

  .skp-catalog-body,
  .skp-detail-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: none;
    -ms-overflow-style: none;
    padding-bottom: 8px;
  }

  .skp-catalog-body::-webkit-scrollbar,
  .skp-detail-scroll::-webkit-scrollbar {
    display: none;
    width: 0;
    height: 0;
  }

  .skp-editor-card {
    flex: none;
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) .skp-editor-bar,
  .skp-view > .skp-editor-card:has(.skp-editor-layout) > .skp-draft-note {
    flex: none;
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) .skp-editor-layout {
    flex: 1;
    min-height: 0;
    grid-template-rows: minmax(0, 1fr);
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) .skp-form {
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: none;
    -ms-overflow-style: none;
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) .skp-form::-webkit-scrollbar {
    display: none;
    width: 0;
    height: 0;
  }

  .skp-view > .skp-editor-card:has(.skp-editor-layout) .skp-markdown {
    height: 100%;
    min-height: 0;
    overflow: hidden;
  }
}

@media (max-width: 900px) {
  .skp-editor-layout, .skp-detail-grid { grid-template-columns: 1fr; }
  .skp-markdown-body { grid-template-columns: 1fr; min-height: 0; }
  .skp-pv-pane { position: static; width: auto; height: 100%; border-left: 0; }
  .skp-markdown-body.is-split { grid-template-rows: 1fr 1fr; }
  .skp-pv-pane { border-left: 0; border-top: 1px dashed var(--skp-line); }
}

@media (prefers-reduced-motion: reduce) {
  .skp-btn,
  .skp-skill-row,
  .skp-skill-cell,
  .skp-fullscreen-btn,
  .skp-switch-track,
  .skp-switch-track::after {
    transition: none;
  }

  .skp-btn:not(:disabled):active {
    transform: none;
  }
}
</style>
