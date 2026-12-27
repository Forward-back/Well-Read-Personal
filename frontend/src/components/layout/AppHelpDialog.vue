<template>
  <t-dialog
    v-model:visible="visible"
    :header="$t('settingsPages.help.header')"
    :footer="false"
    width="min(760px, calc(100vw - 32px))"
    placement="center"
  >
    <div class="help-body">
      <div class="help-columns">
        <div class="help-col">
          <section>
            <h3>{{ $t('settingsPages.help.groupGlobal') }}</h3>
            <div class="help-shortcut-list">
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Ctrl / ⌘ + K</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSearchPanel') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>/</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSlash') }}</span>
              </div>
            </div>
          </section>

          <section>
            <h3>{{ $t('settingsPages.help.groupPalette') }}</h3>
            <div class="help-shortcut-list">
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>↑</kbd><kbd>↓</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSelectMove') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Enter</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutEnter') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Ctrl / ⌘ + 1…9</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutCmdNumber') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Ctrl / ⌘ + Enter</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutCmdEnter') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Esc</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutClose') }}</span>
              </div>
            </div>
          </section>
        </div>

        <div class="help-col">
          <section>
            <h3>{{ $t('settingsPages.help.groupReview') }}</h3>
            <div class="help-shortcut-list">
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Space</kbd><kbd>Enter</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutFlip') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>1</kbd><kbd>2</kbd><kbd>3</kbd><kbd>4</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutRating') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Esc</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSuspendExit') }}</span>
              </div>
            </div>
          </section>

          <section>
            <h3>{{ $t('settingsPages.help.groupAgent') }}</h3>
            <div class="help-shortcut-list">
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Shift + Tab</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutAgentMode') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>/</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSkillMenu') }}</span>
              </div>
              <div class="help-shortcut-row">
                <span class="help-keys"><kbd>Enter</kbd><kbd>Shift + Enter</kbd></span>
                <span>{{ $t('settingsPages.help.shortcutSend') }}</span>
              </div>
            </div>
          </section>
        </div>
      </div>

      <p class="help-credits">
        {{ $t('settingsPages.help.assetsBefore') }}
        <a href="https://icons8.com" target="_blank" rel="noopener noreferrer">Icons8</a>{{ $t('settingsPages.help.assetsAfter') }}
      </p>
    </div>
  </t-dialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'update:visible', value: boolean): void }>()
const visible = computed({
  get: () => props.visible,
  set: value => emit('update:visible', value),
})
</script>

<style scoped>
.help-body {
  display: flex;
  flex-direction: column;
  height: 344px;
  font-size: 13px;
  line-height: 20px;
  color: var(--td-text-color-secondary);
}

.help-columns {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 24px;
  overflow: auto;
}

.help-col {
  display: flex;
  flex-direction: column;
  gap: 18px;
  min-width: 0;
}

h3 {
  margin: 0 0 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--td-text-color-primary);
}

.help-shortcut-list {
  display: flex;
  flex-direction: column;
}

.help-shortcut-row {
  display: grid;
  grid-template-columns: minmax(124px, auto) 1fr;
  align-items: baseline;
  gap: 12px;
  padding: 4px 0;
}

.help-keys {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

kbd {
  padding: 1px 6px;
  border: 1px solid var(--td-component-stroke);
  border-radius: 4px;
  background: var(--td-bg-color-secondarycontainer);
  font-family: inherit;
  font-size: 12px;
  line-height: 18px;
  color: var(--td-text-color-primary);
  white-space: nowrap;
}

p { margin: 0; }

.help-credits {
  flex-shrink: 0;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--td-component-stroke);
  font-size: 12px;
  line-height: 18px;
  color: var(--td-text-color-secondary);
}

a { color: var(--td-brand-color); }
</style>
