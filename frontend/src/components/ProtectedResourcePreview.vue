<script setup lang="ts">
import { onMounted, onUnmounted, ref, shallowRef } from 'vue'
import DocumentPreview from './document-preview.vue'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { RESOURCE_PREVIEW_EVENT, type LoadedProtectedFile } from '@/utils/protectedResource'

const file = shallowRef<LoadedProtectedFile | null>(null)
const visible = ref(false)
const version = ref(0)
function open(event: Event) {
  const detail = (event as CustomEvent<LoadedProtectedFile>).detail
  if (!detail || !(detail.blob instanceof Blob) || !detail.blobURL?.startsWith('blob:')) return
  event.preventDefault()
  file.value = detail
  version.value++
  visible.value = true
}
onMounted(() => window.addEventListener(RESOURCE_PREVIEW_EVENT, open))
onUnmounted(() => window.removeEventListener(RESOURCE_PREVIEW_EVENT, open))
</script>

<template>
  <SettingDrawer v-model:visible="visible" :title="file?.fileName || ''" icon="file" width="70%"
    :min-width="640" :max-width="1400" storage-key="setting-drawer:width:protected-resource-preview"
    :z-index="2200" hide-footer destroy-on-close class="protected-resource-preview-drawer">
    <template v-if="file">
      <a :href="file.blobURL" :download="file.fileName">{{ $t('agent.artifactDrawer.download') }}</a>
      <DocumentPreview :key="version" :source-blob="file.blob" :file-name="file.fileName"
        :file-type="file.blob.type" :active="visible" />
    </template>
  </SettingDrawer>
</template>

<style>
.protected-resource-card {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 14px 18px;
  border: 1px solid var(--td-component-border, #ddd);
  border-radius: 10px;
  color: var(--td-text-color-primary, #222);
  background: var(--td-bg-color-container, #fff);
  overflow-wrap: anywhere;
  text-decoration: none;
}
.protected-resource-card::before { content: '↗'; margin-right: 12px; }
.protected-resource-card:hover { border-color: var(--td-brand-color, #07c160); }
</style>
