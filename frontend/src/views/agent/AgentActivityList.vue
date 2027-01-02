<template>
  <template v-for="(item, index) in items" :key="`${idPrefix}-${index}`">
    <details v-if="item.type === 'thinking'" class="agent-thinking">
      <summary>{{ thinkingLabel(item) }}</summary>
      <pre>{{ item.content }}</pre>
    </details>
    <details
      v-else-if="item.type === 'tool_group'"
      class="agent-tool-line"
      :class="toolGroupStateClass(item)"
    >
      <summary class="agent-tool-row">
        <component :is="toolIcon(item.tool_name)" class="agent-tool-row__icon" aria-hidden="true" />
        <span class="agent-tool-row__text">{{ toolRowText(item) }}</span>
        <span v-if="toolRowStat(item)" class="agent-tool-row__stat">{{ toolRowStat(item) }}</span>
        <span class="agent-state" :class="toolGroupStateClass(item)">{{ toolGroupStateLabel(item) }}</span>
      </summary>
      <div class="agent-tool-detail">
        <template v-for="(event, eventIndex) in item.events" :key="`${idPrefix}-${index}-ev-${eventIndex}`">
          <p v-if="event.error" class="agent-tool-error">{{ humanizeToolError(event.error) }}</p>
          <template v-else>
            <template v-if="structuredLines(event).length">
              <p
                v-for="(line, lineIndex) in structuredLines(event)"
                :key="lineIndex"
                class="agent-tool-detail__line"
              >
                {{ line }}
              </p>
              <details v-if="event.output" class="agent-tool-raw">
                <summary>{{ t('agentWorkspace.toolRawOutput') }}</summary>
                <pre class="agent-tool-output">{{ event.output }}</pre>
              </details>
            </template>
            <pre v-else-if="event.output" class="agent-tool-output">{{ event.output }}</pre>
          </template>
        </template>
      </div>
    </details>
  </template>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import {
  EditIcon,
  FileIcon,
  FolderIcon,
  SearchIcon,
  StarIcon,
  TaskIcon,
  ViewListIcon,
} from 'tdesign-icons-vue-next'
import {
  AGENT_TOOL_LABEL_KEYS,
  diffStatFromText,
  docTitleFromDiff,
  humanizeToolError,
  plainSnippet,
} from '@/utils/agentActivityDisplay'
import type {
  WorkspaceDisplayItem,
  WorkspaceThinkingEvent,
  WorkspaceToolEvent,
  WorkspaceToolGroup,
} from '@/utils/agentWorkspaceStream'

withDefaults(defineProps<{
  items: WorkspaceDisplayItem[]
  idPrefix?: string
}>(), {
  idPrefix: 'ev',
})

const { t } = useI18n()

function thinkingLabel(item: WorkspaceThinkingEvent): string {
  const duration = Number(item.duration_ms || 0)
  if (Number.isFinite(duration) && duration > 0) {
    return t('agentWorkspace.thinkingFor', { duration: formatDuration(duration) })
  }
  return t('agentWorkspace.thinking')
}

function formatDuration(ms: number): string {
  const seconds = Math.max(1, Math.round(ms / 1000))
  if (seconds < 60) return t('agentWorkspace.durationSeconds', { count: seconds })
  return t('agentWorkspace.durationMinutes', { minutes: Math.floor(seconds / 60), seconds: seconds % 60 })
}

function toolGroupStateLabel(group: WorkspaceToolGroup): string {
  if (group.events.some((event) => event.pending)) return t('agentWorkspace.toolPending')
  if (group.events.some((event) => event.success === false)) return t('agentWorkspace.toolFailed')
  return t('agentWorkspace.toolDone')
}

function toolGroupStateClass(group: WorkspaceToolGroup): string {
  if (group.events.some((event) => event.pending)) return ''
  if (group.events.some((event) => event.success === false)) return 'is-danger'
  return 'is-done'
}

function toolLabel(name: string): string {
  const key = AGENT_TOOL_LABEL_KEYS[name]
  return key ? t(key) : name
}

function toolIcon(name: string) {
  if (name === 'list_folders') return FolderIcon
  if (name === 'list_documents') return ViewListIcon
  if (name === 'search_documents' || name === 'web_search') return SearchIcon
  if (name === 'submit_plan' || name === 'update_plan_progress') return TaskIcon
  if (name === 'use_skill') return StarIcon
  if (
    name === 'edit_document_section'
    || name === 'create_document'
    || name === 'overwrite_document'
    || name === 'split_document'
    || name === 'merge_documents'
    || name === 'delete_document'
    || name === 'restore_document'
    || name === 'revert_document'
  ) return EditIcon
  return FileIcon
}

function eventData(event: WorkspaceToolEvent): Record<string, any> {
  const data = event.tool_data
  return data && typeof data === 'object' ? (data as Record<string, any>) : {}
}

function eventArgs(event: WorkspaceToolEvent): Record<string, any> {
  const args = event.arguments
  return args && typeof args === 'object' ? (args as Record<string, any>) : {}
}

function firstData(group: WorkspaceToolGroup): Record<string, any> {
  for (const event of group.events) {
    const data = eventData(event)
    if (Object.keys(data).length) return data
  }
  return {}
}

function textArg(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

function shorten(text: string, limit: number): string {
  return text.length > limit ? `${text.slice(0, limit)}…` : text
}

function editStat(group: WorkspaceToolGroup): { add: number; remove: number; has: boolean; titles: string[] } {
  let add = 0
  let remove = 0
  let has = false
  const titles = new Set<string>()
  for (const event of group.events) {
    const data = eventData(event)
    const title = docTitleFromDiff(data.diff)
    if (title) titles.add(title)
    const stat = diffStatFromText(data.diff)
    if (stat) {
      add += stat.add
      remove += stat.remove
      has = true
    }
  }
  return { add, remove, has, titles: [...titles] }
}

function toolRowText(group: WorkspaceToolGroup): string {
  const name = group.tool_name
  const first = group.events[0]
  const data = firstData(group)
  const args = eventArgs(first)
  switch (name) {
    case 'get_document': {
      const title = textArg(data.title) || textArg(args.title)
      return title ? `${toolLabel(name)}《${title}》` : toolLabel(name)
    }
    case 'search_documents':
    case 'web_search': {
      const query = shorten(textArg(args.query), 20)
      return query ? `${toolLabel(name)}「${query}」` : toolLabel(name)
    }
    case 'web_fetch': {
      const url = shorten(textArg(args.url), 36)
      return url ? `${toolLabel(name)} ${url}` : toolLabel(name)
    }
    case 'edit_document_section': {
      const { titles } = editStat(group)
      if (titles.length === 1) return `${toolLabel(name)}《${titles[0]}》`
      if (titles.length > 1) return `${toolLabel(name)} ${t('agentWorkspace.toolStatDocs', { count: titles.length })}`
      return toolLabel(name)
    }
    case 'overwrite_document': {
      const title = docTitleFromDiff(data.diff)
      return title ? `${toolLabel(name)}《${title}》` : toolLabel(name)
    }
    case 'create_document': {
      const title = textArg(data.title) || textArg(args.title) || docTitleFromDiff(data.diff)
      return title ? `${toolLabel(name)}《${title}》` : toolLabel(name)
    }
    default:
      return toolLabel(name)
  }
}

function toolRowStat(group: WorkspaceToolGroup): string {
  const name = group.tool_name
  const data = firstData(group)
  if (name === 'list_documents') {
    const count = Number(data.count ?? (Array.isArray(data.documents) ? data.documents.length : NaN))
    return Number.isFinite(count) ? t('agentWorkspace.toolStatDocs', { count }) : ''
  }
  if (name === 'list_folders') {
    const count = Number(data.count ?? (Array.isArray(data.folders) ? data.folders.length : NaN))
    return Number.isFinite(count) ? t('agentWorkspace.toolStatFolders', { count }) : ''
  }
  if (name === 'search_documents') {
    const count = Number(data.count ?? (Array.isArray(data.results) ? data.results.length : NaN))
    return Number.isFinite(count) ? t('agentWorkspace.toolStatHits', { count }) : ''
  }
  if (name === 'edit_document_section' || name === 'overwrite_document') {
    const stat = editStat(group)
    return stat.has ? `+${stat.add} −${stat.remove}` : ''
  }
  return group.events.length > 1 ? `×${group.events.length}` : ''
}

function structuredLines(event: WorkspaceToolEvent): string[] {
  const data = eventData(event)
  switch (event.tool_name) {
    case 'list_documents': {
      const docs = Array.isArray(data.documents) ? data.documents : []
      if (!docs.length) return []
      const lines = docs.slice(0, 24).map((doc: any) => `· ${String(doc.title || doc.file_name || doc.document_id || '')}`)
      if (docs.length > 24) lines.push(t('agentWorkspace.toolMore', { count: docs.length - 24 }))
      return lines
    }
    case 'list_folders': {
      const folders = Array.isArray(data.folders) ? data.folders : []
      if (!folders.length) return []
      return folders.slice(0, 24).map((folder: any) => {
        const parts = [String(folder.knowledge_base_name || ''), String(folder.path || '')].filter(Boolean)
        const label = parts.join(' / ') || String(folder.folder_id || '')
        const count = Number(folder.document_count)
        return Number.isFinite(count)
          ? `· ${label} · ${t('agentWorkspace.toolStatDocs', { count })}`
          : `· ${label}`
      })
    }
    case 'search_documents': {
      const results = Array.isArray(data.results) ? data.results : []
      if (!results.length) return []
      return results.slice(0, 10).map((result: any) => {
        const title = String(result.document_title || result.document_id || '')
        const snippet = plainSnippet(result.excerpt, 80)
        return snippet ? `· 《${title}》 ${snippet}` : `· 《${title}》`
      })
    }
    case 'get_document': {
      if (!data.title) return []
      return [t('agentWorkspace.toolDocMeta', {
        title: String(data.title),
        version: String(data.version_label || ''),
        chars: Number(data.char_count || 0),
        chunks: Number(data.chunk_count || 0),
      })]
    }
    case 'use_skill': {
      const skills = Array.isArray(data.skills) ? data.skills : []
      if (!skills.length) return []
      return skills.map((skill: any) => `· ${String(skill.name || skill.id || '')}`)
    }
    case 'edit_document_section':
    case 'overwrite_document': {
      const diff = String(data.diff || '')
      return diff ? [diff] : []
    }
    default:
      return []
  }
}
</script>

<style lang="less" scoped>
.agent-thinking {
  margin: 0 0 10px;
  color: var(--ag-body);
  font-size: 13px;
}

.agent-thinking summary {
  color: var(--ag-muted);
  cursor: pointer;
}

.agent-thinking pre {
  max-height: 200px;
  margin: 6px 0 0;
  padding: 0 0 0 10px;
  overflow: auto;
  color: inherit;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  background: transparent;
  border: 0;
  border-left: 2px solid currentColor;
  border-radius: 0;
}

.agent-tool-line {
  margin: 0 0 6px;
  background: var(--ag-paper);
  border: 1px solid var(--ag-border-soft);
  border-radius: 3px;
}

.agent-tool-line.is-danger {
  border-color: var(--ag-danger);
}

.agent-tool-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 9px;
  font-size: 13px;
  line-height: 1.5;
  cursor: pointer;
  list-style: none;
}

.agent-tool-row::-webkit-details-marker {
  display: none;
}

.agent-tool-row::before {
  content: '▸';
  flex: none;
  color: var(--ag-muted);
  font-size: 10px;
}

.agent-tool-line[open] > .agent-tool-row::before {
  content: '▾';
}

.agent-tool-row__icon {
  flex: none;
  color: var(--ag-muted);
  font-size: 14px;
}

.agent-tool-row__text {
  min-width: 0;
  overflow: hidden;
  color: var(--ag-ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-tool-row__stat {
  flex: none;
  color: var(--ag-muted);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.agent-tool-row .agent-state {
  flex: none;
  margin-left: auto;
}

.agent-tool-detail {
  padding: 0 9px 8px 29px;
  font-size: 13px;
  line-height: 1.6;
  color: var(--ag-body);
}

.agent-tool-detail__line {
  margin: 0 0 2px;
  overflow-wrap: anywhere;
}

.agent-tool-output {
  max-height: 200px;
  margin: 4px 0 0;
  overflow: auto;
  color: var(--ag-body);
  font-family: var(--app-font-family-mono, monospace);
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.agent-tool-raw {
  margin-top: 4px;
}

.agent-tool-raw summary {
  color: var(--ag-muted);
  font-size: 12px;
  cursor: pointer;
}

.agent-tool-error {
  margin: 0 0 2px;
  color: var(--ag-danger);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.agent-state {
  padding: 1px 6px;
  border: 1px solid currentColor;
  border-radius: 2px;
  font-size: 12px;
  line-height: 1.5;
  white-space: nowrap;
}

.agent-state.is-done {
  background: var(--ag-add-soft);
  color: var(--ag-add);
}

.agent-state.is-warn {
  background: var(--ag-warning-soft);
  color: var(--ag-warning);
}

.agent-state.is-danger {
  background: var(--ag-danger-soft);
  color: var(--ag-danger);
}
</style>
