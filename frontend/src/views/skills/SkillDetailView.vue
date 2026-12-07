<template>
  <section class="skp-view">
    <div class="skp-detail-actions">
      <button type="button" class="skp-btn sm" @click="$emit('back')">{{ $t('skillCatalog.back') }}</button>
      <div class="skp-spacer" />
      <button type="button" class="skp-btn sm" @click="$emit('edit', item)">{{ $t('common.edit') }}</button>
      <button type="button" class="skp-btn sm" @click="$emit('toggle', item)">
        {{ item.enabled === false ? $t('skillCatalog.enable') : $t('skillCatalog.disable') }}
      </button>
      <button type="button" class="skp-btn sm danger" @click="$emit('delete', item)">{{ $t('common.delete') }}</button>
    </div>

    <header class="skp-detail-head">
      <div class="skp-detail-title-row">
        <h1>{{ item.name }}</h1>
        <span v-if="item.version" class="skp-tag ver">{{ item.version }}</span>
        <button type="button" class="skp-switch" :class="{ on: item.enabled !== false }" @click="$emit('toggle', item)">
          <span class="skp-switch-track" />
          <span class="skp-switch-label">{{ item.enabled === false ? $t('skillCatalog.disabled') : $t('skillCatalog.enabled') }}</span>
        </button>
        <div class="skp-spacer" />
        <span class="skp-faint">{{ $t('skillCatalog.scope', { scope: '' }) }}</span>
        <span class="skp-chip on">{{ $t('skillCatalog.scopeAgent') }}</span>
      </div>
      <p class="skp-detail-desc">{{ item.description || '—' }}</p>
    </header>

    <div class="skp-detail-grid">
      <div class="skp-detail-col">
        <section class="skp-panel">
          <div class="skp-sec-title">{{ $t('skillCatalog.usageTitle') }}</div>
          <div class="skp-stat-row">
            <div class="skp-stat-box">
              <div class="skp-stat-n">{{ stats ? stats.calls_30_days : '—' }}</div>
              <div class="skp-stat-l">{{ $t('skillCatalog.calls30') }}</div>
            </div>
            <div class="skp-stat-box">
              <div class="skp-stat-n small">{{ formatDateTime(stats?.last_used_at) }}</div>
              <div class="skp-stat-l">{{ $t('skillCatalog.lastUsed') }}</div>
            </div>
          </div>
          <div class="skp-faint">{{ $t('skillCatalog.trendHint') }}</div>
          <div class="skp-bars">
            <div
              v-for="(week, index) in weeks"
              :key="index"
              class="skp-bar"
              :title="`${week.week_start} · ${week.count}`"
              :style="{ height: barHeight(week.count) }"
            />
          </div>
          <div class="skp-xlabels">
            <span v-for="(week, index) in weeks" :key="index">{{ week.week_start.slice(5) }}</span>
          </div>
          <div v-if="statsFailed" class="skp-faint skp-note">{{ $t('skillCatalog.statsFailed') }}</div>
          <div class="skp-faint skp-note">{{ $t('skillCatalog.usageNote') }}</div>
        </section>
      </div>

      <div class="skp-detail-col">
        <section class="skp-panel">
          <div class="skp-sec-title">{{ $t('skillCatalog.enableTitle') }}</div>
          <ul class="skp-qa-list">
            <li><span class="skp-dot" />{{ $t('skillCatalog.enabledLine') }}</li>
            <li><span class="skp-dot gray" />{{ $t('skillCatalog.disabledLine') }}</li>
          </ul>
          <div class="skp-scope-row">
            <span class="skp-chip on">{{ $t('skillCatalog.scopeAgent') }}</span>
            <span class="skp-faint">{{ $t('skillCatalog.scopeHint') }}</span>
          </div>
        </section>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { getSkillCatalogUsage, type SkillCatalogItem, type SkillUsageStats } from '@/api/skill'

const props = defineProps<{ item: SkillCatalogItem }>()
defineEmits<{
  (e: 'back'): void
  (e: 'edit', item: SkillCatalogItem): void
  (e: 'toggle', item: SkillCatalogItem): void
  (e: 'delete', item: SkillCatalogItem): void
}>()

const stats = ref<SkillUsageStats | null>(null)
const statsFailed = ref(false)

const weeks = computed(() => {
  const rows = stats.value?.weeks ?? []
  return Array.from({ length: 12 }, (_, index) => rows[index] ?? { week_start: '', count: 0 })
})
const maxWeekCount = computed(() => Math.max(1, ...weeks.value.map((week) => week.count)))
const barHeight = (count: number) => (count <= 0 ? '0%' : `${Math.max(6, Math.round((count / maxWeekCount.value) * 100))}%`)

async function loadStats() {
  statsFailed.value = false
  try {
    const response = await getSkillCatalogUsage(props.item.id)
    stats.value = response.data
  } catch {
    stats.value = null
    statsFailed.value = true
  }
}

watch(() => props.item.id, loadStats, { immediate: true })

const formatDateTime = (value?: string) => {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString()
}
</script>
