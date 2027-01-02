<template>
  <section class="skp-view">
    <PageTopbar :title="item.name" :meta="item.version || ''">
      <template #actions>
        <button type="button" class="skp-btn sm" @click="$emit('back')">
          <t-icon name="chevron-left" />
          {{ $t('skillCatalog.back') }}
        </button>
        <button type="button" class="skp-btn sm" @click="$emit('edit', item)">{{ $t('common.edit') }}</button>
        <button type="button" class="skp-btn sm danger" @click="$emit('delete', item)">{{ $t('common.delete') }}</button>
      </template>
    </PageTopbar>

    <div class="skp-detail-scroll">
      <header class="skp-detail-head">
        <div class="skp-detail-title-row">
          <button
            type="button"
            class="skp-switch"
            :class="{ on: item.enabled !== false }"
            role="switch"
            :aria-checked="item.enabled !== false"
            @click="$emit('toggle', item)"
          >
            <span class="skp-switch-track" data-accept-circle />
            <span class="skp-switch-label">{{ item.enabled === false ? $t('skillCatalog.disabled') : $t('skillCatalog.enabled') }}</span>
          </button>
          <div class="skp-spacer" />
          <span class="skp-chip on">{{ $t('skillCatalog.scopeAgent') }}</span>
        </div>
        <p class="skp-detail-desc">{{ item.description || '—' }}</p>
        <p class="skp-detail-scope-note">{{ $t('skillCatalog.scopeHint') }}</p>
      </header>

      <section class="skp-panel">
        <div class="skp-sec-title" :title="$t('skillCatalog.usageNote')">{{ $t('skillCatalog.usageTitle') }}</div>
        <div class="skp-stat-row">
          <div class="skp-stat-box">
            <div class="skp-stat-n">
              <template v-if="stats">
                <MagicNumberTicker :value="stats.calls_30_days" color="var(--skp-accent-deep)" />
              </template>
              <template v-else>—</template>
            </div>
            <div class="skp-stat-l">{{ $t('skillCatalog.calls30') }}</div>
          </div>
          <div class="skp-stat-box">
            <div class="skp-stat-n small">{{ formatDateTime(stats?.last_used_at) }}</div>
            <div class="skp-stat-l">{{ $t('skillCatalog.lastUsed') }}</div>
          </div>
        </div>
        <div class="skp-faint">{{ $t('skillCatalog.trendHint') }}</div>
        <template v-if="hasUsage">
          <div class="skp-bars" role="img" :aria-label="$t('skillCatalog.trendHint')">
            <div
              v-for="(week, index) in weeks"
              :key="index"
              class="skp-bar"
              :title="`${week.week_start} · ${week.count}`"
              :style="{ height: barHeight(week.count) }"
            />
          </div>
          <div class="skp-xlabels" aria-hidden="true">
            <span v-for="(week, index) in weeks" :key="index">{{ week.week_start.slice(5) }}</span>
          </div>
        </template>
        <p v-else-if="stats" class="skp-faint skp-note">{{ $t('skillCatalog.trendEmpty') }}</p>
        <div v-if="statsFailed" class="skp-faint skp-note">{{ $t('skillCatalog.statsFailed') }}</div>
      </section>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getSkillCatalogUsage, type SkillCatalogItem, type SkillUsageStats } from '@/api/skill'
import PageTopbar from '@/components/layout/PageTopbar.vue'
import MagicNumberTicker from '@/components/magicui/MagicNumberTicker.vue'

const props = defineProps<{ item: SkillCatalogItem }>()
defineEmits<{
  (e: 'back'): void
  (e: 'edit', item: SkillCatalogItem): void
  (e: 'toggle', item: SkillCatalogItem): void
  (e: 'delete', item: SkillCatalogItem): void
}>()

const { t, locale } = useI18n()
const stats = ref<SkillUsageStats | null>(null)
const statsFailed = ref(false)

const weeks = computed(() => {
  const rows = stats.value?.weeks ?? []
  return Array.from({ length: 12 }, (_, index) => rows[index] ?? { week_start: '', count: 0 })
})
const maxWeekCount = computed(() => Math.max(1, ...weeks.value.map((week) => week.count)))
const hasUsage = computed(() => weeks.value.some((week) => week.count > 0))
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
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(locale.value)
}
</script>
