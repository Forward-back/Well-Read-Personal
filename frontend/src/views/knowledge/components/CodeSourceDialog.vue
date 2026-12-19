<template>
  <t-dialog
    :visible="visible"
    :header="t('knowledgeBase.codeSource.title')"
    width="620px"
    :confirm-btn="{ content: t('knowledgeBase.codeSource.confirm'), loading: submitting || syncing }"
    :close-on-overlay-click="!syncing"
    @confirm="handleSync"
    @update:visible="(value: boolean) => emit('update:visible', value)"
  >
    <div class="code-source-form">
      <t-form label-width="88px">
        <t-form-item :label="t('knowledgeBase.codeSource.source')">
          <t-radio-group v-model="form.kind">
            <t-radio value="git">{{ t('knowledgeBase.codeSource.git') }}</t-radio>
            <t-radio value="local">{{ t('knowledgeBase.codeSource.local') }}</t-radio>
          </t-radio-group>
        </t-form-item>
        <t-form-item v-if="form.kind === 'git'" :label="t('knowledgeBase.codeSource.repoUrl')">
          <t-input v-model="form.url" placeholder="https://github.com/Forward-back/Forward-Blog" />
        </t-form-item>
        <t-form-item v-if="form.kind === 'git'" :label="t('knowledgeBase.codeSource.branch')">
          <t-input v-model="form.branch" placeholder="main" />
        </t-form-item>
        <t-form-item v-else :label="t('knowledgeBase.codeSource.localPath')">
          <t-input v-model="form.path" :placeholder="t('knowledgeBase.codeSource.localPathPlaceholder')" />
        </t-form-item>
        <t-form-item :label="t('knowledgeBase.codeSource.ignoreRules')">
          <t-textarea
            v-model="ignoreText"
            :autosize="{ minRows: 2, maxRows: 4 }"
            :placeholder="t('knowledgeBase.codeSource.ignorePlaceholder')"
          />
        </t-form-item>
      </t-form>
      <p class="hint">{{ t('knowledgeBase.codeSource.hint') }}</p>

      <div v-if="activeTask" class="progress-card" :class="`progress-card--${activeTask.status}`">
        <div class="progress-head">
          <span class="progress-status">{{ statusLabel }}</span>
          <span v-if="stageLabel" class="progress-stage">{{ stageLabel }}</span>
          <span v-if="fileProgressLabel" class="progress-files">{{ fileProgressLabel }}</span>
        </div>
        <t-progress
          v-if="progressPercent !== null"
          theme="line"
          :percentage="progressPercent"
          :label="false"
          size="small"
        />
        <p v-if="errorText" class="progress-error">{{ errorText }}</p>
      </div>

      <div v-if="result" class="result">
        {{ resultSummary }}
        <span v-if="result.commit"> commit {{ result.commit.slice(0, 12) }}</span>
        <p v-if="result.failed_files && result.failed_files.length" class="result-extra">
          {{ t('knowledgeBase.codeSource.failedFiles', { files: result.failed_files.join(', ') }) }}
        </p>
        <p v-if="result.graph_error" class="result-extra">
          {{ t('knowledgeBase.codeSource.graphError', { error: result.graph_error }) }}
        </p>
        <p v-if="result.card_failed" class="result-extra">
          {{ t('knowledgeBase.codeSource.cardFailed', { count: result.card_failed }) }}
        </p>
        <p v-if="result.warnings && result.warnings.length" class="result-extra">
          {{ t('knowledgeBase.codeSource.warnings', { warnings: result.warnings.join('; ') }) }}
        </p>
      </div>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  getCodeSourceSyncTask,
  getLatestCodeSourceSyncTask,
  syncCodeSource,
  type CodeSourceSyncResult,
  type CodeSourceSyncTask,
} from '@/api/knowledge-base'

const props = defineProps<{ visible: boolean; kbId: string }>()
const emit = defineEmits<{
  (event: 'update:visible', value: boolean): void
  (event: 'synced'): void
}>()

const { t } = useI18n()

const submitting = ref(false)
const ignoreText = ref('')
const activeTask = ref<CodeSourceSyncTask | null>(null)
const result = ref<CodeSourceSyncResult | null>(null)
const errorText = ref('')
const form = reactive({
  kind: 'git' as 'git' | 'local',
  url: '',
  branch: 'main',
  path: '',
})

const POLL_INTERVAL_MS = 1000
const POLL_MAX_BACKOFF_MS = 10000

let pollTimer: ReturnType<typeof setTimeout> | null = null
let pollToken = 0

const syncing = computed(
  () => activeTask.value?.status === 'pending' || activeTask.value?.status === 'running',
)

const statusLabel = computed(() => {
  const status = activeTask.value?.status
  if (status === 'pending') return t('knowledgeBase.codeSource.status.pending')
  if (status === 'running') return t('knowledgeBase.codeSource.status.running')
  if (status === 'failed') return t('knowledgeBase.codeSource.status.failed')
  if (status === 'succeeded') return t('knowledgeBase.codeSource.status.succeeded')
  return ''
})

const stageLabel = computed(() => {
  const stage = activeTask.value?.stage
  if (!stage) return ''
  return t(`knowledgeBase.codeSource.stage.${stage}`)
})

const fileProgressLabel = computed(() => {
  const task = activeTask.value
  if (!task || !task.files_total) return ''
  return t('knowledgeBase.codeSource.fileProgress', { done: task.files_done, total: task.files_total })
})

const progressPercent = computed(() => {
  const task = activeTask.value
  if (!task || !task.files_total || !syncing.value) return null
  return Math.min(100, Math.round((task.files_done / task.files_total) * 100))
})

const resultSummary = computed(() => {
  const value = result.value
  if (!value) return ''
  return t('knowledgeBase.codeSource.summary', {
    files: value.files,
    chunks: value.chunks,
    skipped: value.skipped,
    deleted: value.deleted,
  })
})

function stopPolling() {
  pollToken += 1
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
}

function resetTaskState() {
  stopPolling()
  activeTask.value = null
  result.value = null
  errorText.value = ''
}

function finishTask(task: CodeSourceSyncTask) {
  activeTask.value = task
  if (task.result) result.value = task.result
  if (task.status === 'succeeded') {
    errorText.value = ''
    MessagePlugin.success(t('knowledgeBase.codeSource.synced'))
    emit('synced')
    return
  }
  errorText.value = task.error || t('knowledgeBase.codeSource.failed')
  MessagePlugin.error(t('knowledgeBase.codeSource.failed'))
}

function startPolling(taskId: string) {
  stopPolling()
  const token = pollToken
  let delay = POLL_INTERVAL_MS
  const tick = async () => {
    if (token !== pollToken) return
    try {
      const response = await getCodeSourceSyncTask(props.kbId, taskId)
      if (token !== pollToken) return
      const task = response?.data
      if (!task) throw new Error('task not found')
      delay = POLL_INTERVAL_MS
      activeTask.value = task
      if (task.error) errorText.value = task.status === 'pending' ? task.error : ''
      if (task.status === 'succeeded' || task.status === 'failed') {
        finishTask(task)
        return
      }
      pollTimer = setTimeout(tick, POLL_INTERVAL_MS)
    } catch {
      if (token !== pollToken) return
      delay = Math.min(delay * 2, POLL_MAX_BACKOFF_MS)
      pollTimer = setTimeout(tick, delay)
    }
  }
  void tick()
}

async function attachLatest() {
  resetTaskState()
  if (!props.kbId) return
  try {
    const response = await getLatestCodeSourceSyncTask(props.kbId)
    const task = response?.data
    if (task && (task.status === 'pending' || task.status === 'running')) {
      activeTask.value = task
      startPolling(task.task_id || task.id)
    }
  } catch {
    // Re-attaching is best-effort; the user can still start a new sync.
  }
}

watch(
  () => props.visible,
  (visible) => {
    if (visible) void attachLatest()
    else stopPolling()
  },
)

onBeforeUnmount(stopPolling)

async function handleSync() {
  if (!props.kbId) return
  if (form.kind === 'git' && !form.url.trim()) {
    MessagePlugin.warning(t('knowledgeBase.codeSource.requiredUrl'))
    return
  }
  if (form.kind === 'local' && !form.path.trim()) {
    MessagePlugin.warning(t('knowledgeBase.codeSource.requiredPath'))
    return
  }
  stopPolling()
  result.value = null
  errorText.value = ''
  submitting.value = true
  try {
    const response = await syncCodeSource(props.kbId, {
      kind: form.kind,
      url: form.url.trim(),
      branch: form.branch.trim() || 'main',
      path: form.path.trim(),
      ignore: ignoreText.value.split('\n').map((line) => line.trim()).filter(Boolean),
    })
    if (!response.success || !response.data) throw new Error('sync task was not admitted')
    activeTask.value = response.data
    startPolling(response.data.task_id || response.data.id)
  } catch (error: any) {
    const existing = error?.status === 409 ? error?.data : null
    if (existing && (existing.task_id || existing.id)) {
      activeTask.value = existing
      startPolling(existing.task_id || existing.id)
      return
    }
    MessagePlugin.error(error?.message || t('knowledgeBase.codeSource.submitFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<style scoped>
.code-source-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.hint {
  margin: 0;
  color: var(--td-text-color-secondary);
  font-size: 12px;
  line-height: 1.6;
}
.progress-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: 6px;
  border: 1px solid var(--td-component-stroke);
  background: var(--td-bg-color-container);
  font-size: 13px;
}
.progress-card--failed {
  border-color: var(--td-error-color);
}
.progress-head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.progress-status {
  font-weight: 600;
}
.progress-stage,
.progress-files {
  color: var(--td-text-color-secondary);
}
.progress-error {
  margin: 0;
  color: var(--td-error-color);
  word-break: break-word;
}
.result {
  padding: 10px 12px;
  border-radius: 6px;
  background: var(--td-success-color-light);
  color: var(--td-text-color-primary);
  font-size: 13px;
}
.result-extra {
  margin: 4px 0 0;
  color: var(--td-text-color-secondary);
  word-break: break-word;
}
</style>
