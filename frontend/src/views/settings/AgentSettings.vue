<template>
  <div class="agent-settings">
    <section class="block">
      <header class="block__header">
        <div>
          <h3>{{ $t('settingsPages.agentSettings.identity.title') }}</h3>
          <p>{{ $t('settingsPages.agentSettings.identity.desc') }}</p>
        </div>
      </header>
      <t-loading :loading="loading" size="small">
        <div class="field">
          <label class="field__label">{{ $t('settingsPages.agentSettings.identity.nickname') }}</label>
          <t-input
            v-model="form.nickname"
            :maxlength="20"
            :placeholder="$t('settingsPages.agentSettings.identity.nicknamePlaceholder')"
            :disabled="saving"
            @blur="saveIdentity"
            @enter="saveIdentity"
          />
          <p class="hint">{{ nicknameHint }}</p>
        </div>
        <div class="field">
          <label class="field__label">{{ $t('settingsPages.agentSettings.identity.agentName') }}</label>
          <t-input
            v-model="form.agent_name"
            :maxlength="20"
            placeholder="Gaze"
            :disabled="saving"
            @blur="saveIdentity"
            @enter="saveIdentity"
          />
          <p class="hint">{{ $t('settingsPages.agentSettings.identity.agentNameHint') }}</p>
        </div>
      </t-loading>
    </section>

    <section class="block">
      <header class="block__header">
        <div>
          <h3>{{ $t('settingsPages.agentSettings.writeMode.title') }}</h3>
          <p>{{ $t('settingsPages.agentSettings.writeMode.desc') }}</p>
        </div>
      </header>
      <div class="field">
        <t-radio-group v-model="form.write_mode" :disabled="loading || saving" @change="saveIdentity">
          <t-radio value="plan">{{ $t('settingsPages.agentSettings.writeMode.plan') }}</t-radio>
          <t-radio value="approve">{{ $t('settingsPages.agentSettings.writeMode.approve') }}</t-radio>
          <t-radio value="full">{{ $t('settingsPages.agentSettings.writeMode.full') }}</t-radio>
        </t-radio-group>
        <p class="hint">{{ $t('settingsPages.agentSettings.writeMode.hint') }}</p>
      </div>
    </section>

    <section class="block">
      <header class="block__header">
        <div>
          <h3>{{ $t('settingsPages.agentSettings.style.title') }}</h3>
          <p>{{ $t('settingsPages.agentSettings.style.desc') }}</p>
        </div>
      </header>
      <div class="field">
        <label class="field__label">{{ $t('settingsPages.agentSettings.style.selectLabel') }}</label>
        <t-select
          v-model="form.reply_style"
          :disabled="loading || saving"
          class="style-select"
          @change="saveIdentity"
        >
          <t-option v-for="style in styles" :key="style.key" :value="style.key" :label="styleLabel(style.key)" />
        </t-select>
      </div>
      <div class="style-prompt">
        <div class="style-prompt__head">
          <span class="style-prompt__title">
            {{ $t('settingsPages.agentSettings.style.previewLabel') }}
            <span v-if="currentStyle?.customized" class="badge">{{ $t('settingsPages.agentSettings.style.customized') }}</span>
          </span>
          <div v-if="canEditStyle" class="style-prompt__actions">
            <t-button size="small" variant="outline" :disabled="loading" @click="openDrawer">
              {{ $t('settingsPages.agentSettings.style.edit') }}
            </t-button>
            <t-button
              v-if="currentStyle?.customized"
              size="small"
              variant="text"
              theme="danger"
              :disabled="loading || saving"
              @click="resetStyle"
            >
              {{ $t('settingsPages.agentSettings.style.reset') }}
            </t-button>
          </div>
        </div>
        <p class="style-prompt__text">{{ currentStylePrompt }}</p>
      </div>
    </section>

    <section class="block">
      <header class="block__header">
        <div>
          <h3>{{ $t('settingsPages.agentSettings.globalInstruction.title') }}</h3>
          <p>{{ $t('settingsPages.agentSettings.globalInstruction.desc') }}</p>
        </div>
        <t-button theme="primary" :loading="saving" :disabled="loading" @click="saveInstruction">
          {{ $t('settingsPages.agentSettings.globalInstruction.save') }}
        </t-button>
      </header>
      <t-textarea
        v-model="form.global_instruction"
        :maxlength="2000"
        :autosize="{ minRows: 4, maxRows: 10 }"
        :placeholder="$t('settingsPages.agentSettings.globalInstruction.placeholder')"
      />
    </section>

    <section class="block">
      <header class="block__header">
        <div>
          <h3>{{ $t('settingsPages.agentSettings.persona.title') }}</h3>
          <p>{{ $t('settingsPages.agentSettings.persona.desc') }}</p>
        </div>
        <t-button theme="primary" :loading="saving" :disabled="loading" @click="savePersona">
          {{ $t('settingsPages.agentSettings.persona.save') }}
        </t-button>
      </header>
      <t-textarea
        v-model="form.persona"
        :maxlength="2000"
        :autosize="{ minRows: 4, maxRows: 10 }"
        :placeholder="$t('settingsPages.agentSettings.persona.placeholder')"
      />
      <div class="block__footer">
        <t-button variant="outline" theme="danger" :disabled="loading || saving" @click="resetAll">
          {{ $t('settingsPages.agentSettings.resetAll') }}
        </t-button>
      </div>
    </section>

    <SettingDrawer
      v-model:visible="drawerVisible"
      :title="$t('settingsPages.agentSettings.style.drawerTitle', { name: styleLabel(form.reply_style) })"
      :description="$t('settingsPages.agentSettings.style.drawerHint')"
      icon="edit"
      width="520px"
      :min-width="480"
      :max-width="760"
      storage-key="setting-drawer:width:agent-style-prompt"
      :confirm-text="$t('settingsPages.agentSettings.style.save')"
      :cancel-text="$t('common.cancel')"
      :confirm-loading="drawerSaving"
      @confirm="saveStylePrompt"
    >
      <template #footer-left>
        <t-button
          variant="outline"
          :disabled="drawerSaving || !currentStyle?.customized"
          @click="resetStyle"
        >
          {{ $t('settingsPages.agentSettings.style.reset') }}
        </t-button>
      </template>
      <section class="setting-drawer__section">
        <h4 class="setting-drawer__section-title">
          {{ $t('settingsPages.agentSettings.style.previewLabel') }}
        </h4>
        <t-textarea
          v-model="drawerPrompt"
          :maxlength="1000"
          :autosize="{ minRows: 10, maxRows: 20 }"
        />
      </section>
    </SettingDrawer>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { DialogPlugin, MessagePlugin } from 'tdesign-vue-next'
import {
  resetAgentSettings,
  resetAgentStylePrompt,
  setAgentStylePrompt,
  updateAgentSettings,
  type AgentSettingsPayload,
  type AgentSettingsView,
} from '@/api/settings'
import SettingDrawer from '@/components/settings/SettingDrawer.vue'
import { useAgentIdentityStore } from '@/stores/agentIdentity'

const { t } = useI18n()
const store = useAgentIdentityStore()

const loading = ref(false)
const saving = ref(false)
const drawerVisible = ref(false)
const drawerSaving = ref(false)
const drawerPrompt = ref('')

const form = reactive<AgentSettingsPayload>({
  nickname: '',
  agent_name: '',
  reply_style: 'default',
  write_mode: 'approve',
  global_instruction: '',
  persona: '',
})

const styles = computed(() => store.settings?.styles ?? [])
const currentStyle = computed(() => styles.value.find((style) => style.key === form.reply_style))
const canEditStyle = computed(() => form.reply_style !== 'default')
const currentStylePrompt = computed(
  () => currentStyle.value?.effective_prompt || t('settingsPages.agentSettings.style.defaultNoPrompt'),
)
const nicknameHint = computed(() =>
  t('settingsPages.agentSettings.identity.nicknameHint', {
    username: store.settings?.username || '-',
  }),
)

function fill(view: AgentSettingsView) {
  form.nickname = view.nickname
  form.agent_name = view.agent_name
  form.reply_style = view.reply_style || 'default'
  form.write_mode = view.write_mode || 'approve'
  form.global_instruction = view.global_instruction
  form.persona = view.persona
}

function payload(): AgentSettingsPayload {
  return {
    nickname: form.nickname,
    agent_name: form.agent_name,
    reply_style: form.reply_style,
    write_mode: form.write_mode,
    global_instruction: form.global_instruction,
    persona: form.persona,
  }
}

function styleLabel(key: string): string {
  return t(`settingsPages.agentSettings.styleNames.${key}`)
}

async function load() {
  loading.value = true
  try {
    const view = await store.load(true)
    if (view) fill(view)
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('settingsPages.agentSettings.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function persist(successMessage?: string) {
  if (saving.value) return
  saving.value = true
  try {
    const response = await updateAgentSettings(payload())
    if (response?.data) {
      store.apply(response.data)
      fill(response.data)
    }
    if (successMessage) MessagePlugin.success(successMessage)
  } catch (error: any) {
    // Roll the optimistic form back to the last saved settings so controls
    // like write mode do not claim a value the server rejected.
    if (store.settings) fill(store.settings)
    MessagePlugin.error(error?.message || t('settingsPages.agentSettings.saveFailed'))
  } finally {
    saving.value = false
  }
}

function unchanged(): boolean {
  const view = store.settings
  if (!view) return false
  return view.nickname === form.nickname
    && view.agent_name === form.agent_name
    && view.reply_style === form.reply_style
    && view.write_mode === form.write_mode
    && view.global_instruction === form.global_instruction
    && view.persona === form.persona
}

function saveIdentity() {
  if (loading.value || saving.value || unchanged()) return
  void persist()
}

function saveInstruction() {
  void persist(t('settingsPages.agentSettings.saved'))
}

function savePersona() {
  void persist(t('settingsPages.agentSettings.saved'))
}

function openDrawer() {
  if (!currentStyle.value || form.reply_style === 'default') return
  drawerPrompt.value = currentStyle.value.effective_prompt
  drawerVisible.value = true
}

async function saveStylePrompt() {
  if (!canEditStyle.value || drawerSaving.value) return
  drawerSaving.value = true
  try {
    const response = await setAgentStylePrompt(form.reply_style, drawerPrompt.value)
    store.apply(response?.data)
    MessagePlugin.success(t('settingsPages.agentSettings.saved'))
    drawerVisible.value = false
  } catch (error: any) {
    MessagePlugin.error(error?.message || t('settingsPages.agentSettings.saveFailed'))
  } finally {
    drawerSaving.value = false
  }
}

function resetStyle() {
  if (!canEditStyle.value) return
  const dialog = DialogPlugin.confirm({
    header: t('settingsPages.agentSettings.style.resetConfirmTitle'),
    body: t('settingsPages.agentSettings.style.resetConfirmBody', { name: styleLabel(form.reply_style) }),
    onConfirm: async () => {
      dialog.destroy()
      try {
        const response = await resetAgentStylePrompt(form.reply_style)
        store.apply(response?.data)
        if (drawerVisible.value && response?.data) {
          const style = response.data.styles.find((item) => item.key === form.reply_style)
          drawerPrompt.value = style?.effective_prompt || ''
        }
        MessagePlugin.success(t('settingsPages.agentSettings.style.resetDone'))
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('settingsPages.agentSettings.saveFailed'))
      }
    },
    onCancel: () => dialog.destroy(),
  })
}

function resetAll() {
  const dialog = DialogPlugin.confirm({
    header: t('settingsPages.agentSettings.resetAllConfirmTitle'),
    body: t('settingsPages.agentSettings.resetAllConfirmBody'),
    theme: 'danger',
    onConfirm: async () => {
      dialog.destroy()
      try {
        const response = await resetAgentSettings()
        store.apply(response?.data)
        if (response?.data) fill(response.data)
        MessagePlugin.success(t('settingsPages.agentSettings.resetAllDone'))
      } catch (error: any) {
        MessagePlugin.error(error?.message || t('settingsPages.agentSettings.saveFailed'))
      }
    },
    onCancel: () => dialog.destroy(),
  })
}

onMounted(load)
</script>

<style scoped>
.agent-settings {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.block {
  padding: 0;
  border: none;
  border-radius: 0;
  background: transparent;
}

.block + .block {
  margin-top: 24px;
  padding-top: 24px;
  border-top: 1px solid var(--td-component-stroke);
}

.block__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}

.block__header h3 {
  margin: 0 0 6px;
  font-size: 16px;
}

.block__header p {
  margin: 0;
  color: var(--td-text-color-secondary);
  font-size: 13px;
  line-height: 1.6;
}

.field + .field {
  margin-top: 14px;
}

.field__label {
  display: block;
  margin-bottom: 6px;
  font-size: 13px;
  color: var(--td-text-color-primary);
}

.style-select {
  max-width: 320px;
}

.style-prompt {
  margin-top: 14px;
  padding: 12px 14px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 6px;
  background: var(--td-bg-color-container-hover);
}

.style-prompt__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.style-prompt__title {
  font-size: 13px;
  color: var(--td-text-color-primary);
}

.style-prompt__actions {
  display: flex;
  gap: 4px;
  flex-shrink: 0;
}

.style-prompt__text {
  margin: 0;
  color: var(--td-text-color-secondary);
  font-size: 13px;
  line-height: 1.7;
  white-space: pre-wrap;
}

.badge {
  margin-left: 8px;
  font-size: 12px;
  color: var(--td-brand-color);
}

.hint {
  margin: 6px 0 0;
  color: var(--td-text-color-placeholder);
  font-size: 12px;
  line-height: 1.6;
}

.block__footer {
  display: flex;
  justify-content: flex-end;
  margin-top: 14px;
}
</style>
