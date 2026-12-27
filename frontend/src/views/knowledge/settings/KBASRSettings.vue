<template>
  <div class="kb-asr-settings">
    <div class="section-header">
      <h2>{{ $t('knowledgeEditor.asr.title') }}</h2>
      <p class="section-description">{{ $t('knowledgeEditor.asr.description') }}</p>
    </div>

    <div class="settings-group">
      <div class="setting-row">
        <div class="setting-info">
          <label>{{ $t('knowledgeEditor.asr.label') }}</label>
          <p class="desc">{{ $t('knowledgeEditor.asr.desc') }}</p>
        </div>
        <div class="setting-control">
          <t-switch v-model="local.enabled" size="medium" @change="handleEnabledChange" />
        </div>
      </div>

      <div v-if="local.enabled" class="setting-row">
        <div class="setting-info">
          <label>{{ $t('knowledgeEditor.asr.modelLabel') }} <span class="required">*</span></label>
          <p class="desc">{{ $t('knowledgeEditor.asr.modelDescription') }}</p>
        </div>
        <div class="setting-control">
          <ModelSelector
            model-type="ASR"
            :selected-model-id="local.modelId"
            :all-models="allModels"
            @update:selected-model-id="handleModelChange"
            @add-model="handleAddASRModel"
            :placeholder="$t('knowledgeEditor.asr.modelPlaceholder')"
          />
        </div>
      </div>

      <div v-if="local.enabled" class="setting-row">
        <div class="setting-info">
          <label>{{ $t('knowledgeEditor.asr.languageLabel') }}</label>
          <p class="desc">{{ $t('knowledgeEditor.asr.languageDescription') }}</p>
        </div>
        <div class="setting-control">
          <t-input
            v-model="local.language"
            clearable
            :placeholder="$t('knowledgeEditor.asr.languagePlaceholder')"
            class="asr-language-input"
            @change="emitUpdate"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, watch } from 'vue'
import ModelSelector from '@/components/ModelSelector.vue'
import { useUIStore } from '@/stores/ui'

interface ASRConfig {
  enabled: boolean
  modelId: string
  language: string
}

interface Props {
  config: ASRConfig
  allModels?: any[]
}

const props = defineProps<Props>()

const emit = defineEmits<{
  'update:config': [value: ASRConfig]
}>()

const uiStore = useUIStore()

const local = reactive<ASRConfig>({
  enabled: !!props.config?.enabled,
  modelId: props.config?.modelId || '',
  language: props.config?.language || '',
})

watch(() => props.config, (next) => {
  if (!next) return
  local.enabled = !!next.enabled
  local.modelId = next.modelId || ''
  local.language = next.language || ''
}, { deep: true })

function emitUpdate() {
  emit('update:config', {
    enabled: local.enabled,
    modelId: local.enabled ? local.modelId : '',
    language: local.language || '',
  })
}

function handleEnabledChange() {
  if (!local.enabled) {
    local.modelId = ''
  }
  emitUpdate()
}

function handleModelChange(modelId: string) {
  local.modelId = modelId
  emitUpdate()
}

function handleAddASRModel() {
  uiStore.openSettings('models', 'asr')
}
</script>

<style lang="less" scoped>
.kb-asr-settings {
  width: 100%;
}

.section-header {
  margin-bottom: 20px;

  h2 {
    font-size: 20px;
    font-weight: 600;
    color: var(--td-text-color-primary);
    margin: 0 0 6px 0;
  }

  .section-description {
    font-size: 14px;
    color: var(--td-text-color-secondary);
    margin: 0;
    line-height: 1.5;
  }
}

.settings-group {
  display: flex;
  flex-direction: column;
  gap: 0;
}

.setting-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  padding: 16px 0;
  border-bottom: 1px solid var(--td-component-stroke);

  &:last-child {
    border-bottom: none;
  }
}

.setting-info {
  flex: 0 0 40%;
  max-width: 40%;
  padding-right: 24px;

  label {
    font-size: 15px;
    font-weight: 500;
    color: var(--td-text-color-primary);
    display: block;
    margin-bottom: 4px;

    .required {
      color: var(--td-error-color);
      margin-left: 2px;
    }
  }

  .desc {
    font-size: 13px;
    color: var(--td-text-color-secondary);
    margin: 0;
    line-height: 1.5;
  }
}

.setting-control {
  flex: 0 0 55%;
  max-width: 55%;
  display: flex;
  justify-content: flex-end;
  align-items: flex-start;

  .asr-language-input {
    width: 280px;
  }
}
</style>
