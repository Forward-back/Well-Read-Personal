<script setup lang="ts">
import { computed } from 'vue'
import DocumentPreview from '@/components/document-preview.vue'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { useChatAttachmentPreviewDrawer } from '@/composables/useChatAttachmentPreviewDrawer'

const drawer = useChatAttachmentPreviewDrawer()

const visible = computed(() => drawer?.visible.value ?? false)
const target = computed(() => drawer?.target.value ?? null)

const drawerVisible = computed({
  get: () => visible.value,
  set: (value: boolean) => {
    if (!value) drawer?.close()
  },
})
</script>

<template>
  <SettingDrawer
    v-model:visible="drawerVisible"
    :title="target?.fileName || ''"
    icon="file"
    width="654px"
    :min-width="480"
    :max-width="1600"
    storage-key="setting-drawer:width:chat-attachment-preview"
    hide-footer
    destroy-on-close
    class="chat-attachment-preview-drawer"
  >
    <section v-if="target" class="chat-attachment-drawer-body">
      <DocumentPreview
        :session-id="target.sessionId"
        :attachment-id="target.attachmentId"
        :file-type="target.fileType"
        :file-name="target.fileName"
        :active="visible"
        fill-height
      />
    </section>
  </SettingDrawer>
</template>

<style scoped lang="less">
.chat-attachment-drawer-body {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}

:deep(.t-drawer__body) {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

:deep(.setting-drawer__body) {
  height: 100%;
  gap: 0;
  animation: none;
}
</style>
