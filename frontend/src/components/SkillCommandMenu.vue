<template>
  <div ref="rootRef" class="skill-command-menu" role="dialog" :aria-label="$t('skillCatalog.slashTitle')">
    <div class="skill-command-menu__head">
      <span class="skill-command-menu__title">{{ $t('skillCatalog.slashTitle') }}</span>
      <label class="skill-command-menu__search">
        <span class="skill-command-menu__sigil">/</span>
        <input
          ref="searchRef"
          v-model="keyword"
          :placeholder="$t('skillCatalog.slashSearch')"
          @keydown="onSearchKeydown"
        />
      </label>
    </div>
    <div ref="listRef" class="skill-command-menu__list">
      <button
        v-for="(option, index) in options"
        :key="option.id || '__none'"
        type="button"
        class="skill-command-menu__opt"
        :class="{ 'is-active': active === index, 'is-current': currentId === option.id }"
        @mousemove="active = index"
        @click="choose(option.id)"
      >
        <span class="skill-command-menu__row">
          <span class="skill-command-menu__name">{{ option.name }}</span>
          <span v-if="option.version" class="skill-command-menu__tag">{{ option.version }}</span>
          <span v-if="currentId === option.id" class="skill-command-menu__current">
            {{ $t('skillCatalog.slashCurrent') }}
          </span>
        </span>
        <span class="skill-command-menu__desc">{{ option.description || '—' }}</span>
      </button>
      <button
        v-for="skill in disabledSkills"
        :key="skill.id"
        type="button"
        class="skill-command-menu__opt is-disabled"
        disabled
      >
        <span class="skill-command-menu__row">
          <span class="skill-command-menu__name">{{ skill.name }}</span>
          <span class="skill-command-menu__tag">{{ $t('skillCatalog.disabled') }}</span>
        </span>
        <span class="skill-command-menu__desc">{{ $t('skillCatalog.pickerDisabledHint') }}</span>
      </button>
      <div v-if="loading" class="skill-command-menu__empty">
        {{ $t('skillCatalog.slashLoading') }}
      </div>
      <div v-else-if="empty" class="skill-command-menu__empty">
        {{ keyword.trim() ? $t('skillCatalog.pickerEmpty') : $t('skillCatalog.slashEmpty') }}
      </div>
    </div>
    <div class="skill-command-menu__foot">
      <span>{{ $t('skillCatalog.slashHint') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  listSelectableSkills,
  listSkillCatalog,
  type SelectableSkill,
  type SkillCatalogItem,
} from '@/api/skill'

defineProps<{ currentId: string }>()
const emit = defineEmits<{
  (e: 'select', id: string): void
  (e: 'dismiss'): void
}>()

const { t } = useI18n()
const rootRef = ref<HTMLElement | null>(null)
const searchRef = ref<HTMLInputElement | null>(null)
const listRef = ref<HTMLElement | null>(null)
const keyword = ref('')
const active = ref(0)
const loading = ref(false)
const loaded = ref(false)
const enabled = ref<SelectableSkill[]>([])
const catalog = ref<SkillCatalogItem[]>([])

type SkillOption = {
  id: string
  name: string
  description: string
  version?: string
}

const query = computed(() => keyword.value.trim().toLowerCase())
const options = computed<SkillOption[]>(() => {
  const q = query.value
  const rows: SkillOption[] = [{
    id: '',
    name: t('skillCatalog.noSkill'),
    description: t('skillCatalog.noSkillDesc'),
  }]
  for (const skill of enabled.value) {
    if (q && !`${skill.name} ${skill.description || ''}`.toLowerCase().includes(q)) continue
    rows.push({
      id: skill.id,
      name: skill.name,
      description: skill.description || '',
      ...(skill.version ? { version: skill.version } : {}),
    })
  }
  return rows
})
const disabledSkills = computed(() => {
  const q = query.value
  return catalog.value
    .filter((skill) => skill.enabled === false)
    .filter((skill) => !q || `${skill.name} ${skill.description || ''}`.toLowerCase().includes(q))
})
const empty = computed(() => {
  return loaded.value && !loading.value && options.value.length <= 1 && !disabledSkills.value.length
})

watch(keyword, () => {
  active.value = 0
})

watch(active, () => {
  void nextTick(() => {
    const option = listRef.value?.querySelectorAll<HTMLElement>('.skill-command-menu__opt')[active.value]
    option?.scrollIntoView({ block: 'nearest' })
  })
})

function choose(id: string) {
  emit('select', id)
}

function onSearchKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Escape') {
    event.preventDefault()
    emit('dismiss')
    return
  }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    const count = options.value.length
    if (!count) return
    const delta = event.key === 'ArrowDown' ? 1 : -1
    active.value = (active.value + delta + count) % count
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    const option = options.value[active.value]
    if (option) choose(option.id)
  }
}

function onPointerDown(event: PointerEvent) {
  const target = event.target as Node | null
  if (target && rootRef.value?.contains(target)) return
  emit('dismiss')
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    const [selectableResult, catalogResult] = await Promise.allSettled([
      listSelectableSkills(),
      listSkillCatalog(),
    ])
    if (selectableResult.status === 'fulfilled') {
      enabled.value = Array.isArray(selectableResult.value.data) ? selectableResult.value.data : []
    }
    if (catalogResult.status === 'fulfilled') {
      catalog.value = Array.isArray(catalogResult.value.data) ? catalogResult.value.data : []
    }
    loaded.value = true
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
  void nextTick(() => searchRef.value?.focus())
  window.addEventListener('pointerdown', onPointerDown)
})

onUnmounted(() => {
  window.removeEventListener('pointerdown', onPointerDown)
})
</script>

<style lang="less" scoped>
.skill-command-menu {
  --sc-bg: var(--skill-command-bg, var(--td-bg-color-container, #fff));
  --sc-ink: var(--skill-command-ink, var(--td-text-color-primary, #292929));
  --sc-body: var(--skill-command-body, var(--td-text-color-secondary, #666));
  --sc-muted: var(--skill-command-muted, var(--td-text-color-placeholder, #8b8b8b));
  --sc-border: var(--skill-command-border, var(--td-component-stroke, #dcdcdc));
  --sc-border-soft: color-mix(in srgb, var(--sc-border) 40%, var(--sc-bg));
  --sc-accent: var(--skill-command-accent, var(--w-page-accent, #07c05f));
  --sc-focus: var(--skill-command-focus, var(--td-brand-color, #07c05f));
  --sc-selection: var(--skill-command-selection, color-mix(in srgb, var(--sc-accent) 10%, var(--sc-bg)));
  --sc-input-bg: var(--skill-command-input-bg, var(--td-bg-color-secondarycontainer, #f5f5f5));
  --sc-radius: var(--skill-command-radius, 8px);
  --sc-shadow: var(--skill-command-shadow, var(--td-shadow-2, 0 8px 24px rgb(0 0 0 / 12%)));

  display: flex;
  flex-direction: column;
  max-height: 360px;
  overflow: hidden;
  border: 1px solid var(--sc-border);
  border-radius: var(--sc-radius);
  background: var(--sc-bg);
  color: var(--sc-ink);
  box-shadow: var(--sc-shadow);
}

.skill-command-menu__head {
  flex: none;
  padding: 10px 12px;
  border-bottom: 1px solid var(--sc-border-soft);
}

.skill-command-menu__title {
  display: block;
  margin-bottom: 8px;
  color: var(--sc-muted);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.skill-command-menu__search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--sc-border);
  border-radius: 3px;
  background: var(--sc-input-bg);

  &:focus-within {
    border-color: var(--sc-focus);
    box-shadow: 0 0 0 1px var(--sc-focus);
  }

  input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    color: var(--sc-ink);
    font-family: inherit;
    font-size: 13px;

    &::placeholder { color: var(--sc-muted); }
  }
}

.skill-command-menu__sigil {
  color: var(--sc-accent);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 13px;
  font-weight: 700;
}

.skill-command-menu__list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px;
}

.skill-command-menu__opt {
  display: block;
  width: 100%;
  padding: 8px 10px;
  border: 1px solid transparent;
  border-radius: 3px;
  background: none;
  color: var(--sc-ink);
  text-align: left;
  cursor: pointer;
  font-family: inherit;

  & + & { margin-top: 2px; }
  &.is-active {
    border-color: var(--sc-accent);
    background: var(--sc-selection);
  }
  &.is-disabled {
    opacity: 0.55;
    cursor: default;
  }
}

.skill-command-menu__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.skill-command-menu__name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-command-menu__tag {
  flex: none;
  padding: 0 5px;
  border: 1px solid var(--sc-border-soft);
  border-radius: 2px;
  color: var(--sc-muted);
  font-size: 11px;
  line-height: 16px;
}

.skill-command-menu__current {
  flex: none;
  margin-left: auto;
  color: var(--sc-accent);
  font-size: 11px;
  font-weight: 600;
}

.skill-command-menu__desc {
  display: block;
  margin-top: 3px;
  overflow: hidden;
  color: var(--sc-body);
  font-size: 12px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.skill-command-menu__empty {
  padding: 14px 10px;
  color: var(--sc-muted);
  font-size: 12px;
  text-align: center;
}

.skill-command-menu__foot {
  flex: none;
  padding: 7px 12px;
  border-top: 1px solid var(--sc-border-soft);
  color: var(--sc-muted);
  font-size: 11px;
}
</style>
