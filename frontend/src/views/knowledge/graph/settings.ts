import type { GraphNodeType } from '@/api/knowledge-base/graph'
import {
  GRAPH_NODE_SIZE_MODES,
  GRAPH_NODE_TYPES,
  normalizeFolderFilter,
  normalizeNodeTypes,
  type GraphFilters,
  type GraphNodeSizeMode,
} from './model'

export interface GraphNodeColors {
  code_file: string
  doc: string
  doc_section: string
}

export interface GraphEdgeColors {
  contains: string
  imports: string
  references: string
}

export interface GraphDisplaySettings {
  arrows: boolean
  labelFade: boolean
  nodeSizeMode: GraphNodeSizeMode
  edgeThicknessByWeight: boolean
  hideUnmatched: boolean
  nodeColors: GraphNodeColors
  edgeColors: GraphEdgeColors
}

export const DEFAULT_GRAPH_NODE_COLORS: GraphNodeColors = {
  code_file: '',
  doc: '',
  doc_section: '',
}

export const DEFAULT_GRAPH_EDGE_COLORS: GraphEdgeColors = {
  contains: '',
  imports: '',
  references: '',
}

export const GRAPH_DEFAULT_NODE_COLORS: Record<'light' | 'dark', GraphNodeColors> = {
  light: { code_file: '#0f4a85', doc: '#07c05f', doc_section: '#8f9a94' },
  dark: { code_file: '#74b9ff', doc: '#5edb95', doc_section: '#9aa39c' },
}

export const GRAPH_DEFAULT_EDGE_COLORS: Record<'light' | 'dark', GraphEdgeColors> = {
  light: { contains: '#a9a397', imports: '#5f8792', references: '#b08966' },
  dark: { contains: '#7a7266', imports: '#8fb3bd', references: '#c2a184' },
}

export function graphDefaultColors(dark: boolean): { node: GraphNodeColors; edge: GraphEdgeColors } {
  const mode = dark ? 'dark' : 'light'
  return {
    node: { ...GRAPH_DEFAULT_NODE_COLORS[mode] },
    edge: { ...GRAPH_DEFAULT_EDGE_COLORS[mode] },
  }
}

export interface GraphViewSettingsState {
  display: GraphDisplaySettings
  filters: GraphFilters
}

export const DEFAULT_GRAPH_DISPLAY_SETTINGS: GraphDisplaySettings = {
  arrows: false,
  labelFade: true,
  nodeSizeMode: 'degree',
  edgeThicknessByWeight: true,
  hideUnmatched: false,
  nodeColors: { ...DEFAULT_GRAPH_NODE_COLORS },
  edgeColors: { ...DEFAULT_GRAPH_EDGE_COLORS },
}

export function defaultGraphViewSettings(): GraphViewSettingsState {
  return {
    display: {
      ...DEFAULT_GRAPH_DISPLAY_SETTINGS,
      nodeColors: { ...DEFAULT_GRAPH_NODE_COLORS },
      edgeColors: { ...DEFAULT_GRAPH_EDGE_COLORS },
    },
    filters: { nodeTypes: [...GRAPH_NODE_TYPES], folderPath: '', showOrphans: true },
  }
}

export function graphSettingsStorageKey(userId: string, kbId: string): string {
  return `wellread:graph:${userId || 'anon'}:${kbId}`
}

type StorageLike = Pick<Storage, 'getItem' | 'setItem'>

function asBoolean(value: unknown, fallback: boolean): boolean {
  return typeof value === 'boolean' ? value : fallback
}

function normalizeNodeColors(raw: unknown): GraphNodeColors {
  const source = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const pick = (key: keyof GraphNodeColors): string => {
    const value = source[key]
    if (typeof value !== 'string') return ''
    const trimmed = value.trim()
    return /^#[0-9a-fA-F]{6}$/.test(trimmed) ? trimmed : ''
  }
  return { code_file: pick('code_file'), doc: pick('doc'), doc_section: pick('doc_section') }
}

function normalizeEdgeColors(raw: unknown): GraphEdgeColors {
  const source = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const pick = (key: keyof GraphEdgeColors): string => {
    const value = source[key]
    if (typeof value !== 'string') return ''
    const trimmed = value.trim()
    return /^#[0-9a-fA-F]{6}$/.test(trimmed) ? trimmed.toLowerCase() : ''
  }
  return { contains: pick('contains'), imports: pick('imports'), references: pick('references') }
}

function normalizeDisplay(raw: unknown): GraphDisplaySettings {
  const source = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const defaults = DEFAULT_GRAPH_DISPLAY_SETTINGS
  const mode = GRAPH_NODE_SIZE_MODES.includes(source.nodeSizeMode as GraphNodeSizeMode)
    ? (source.nodeSizeMode as GraphNodeSizeMode)
    : defaults.nodeSizeMode
  return {
    arrows: asBoolean(source.arrows, defaults.arrows),
    labelFade: asBoolean(source.labelFade, defaults.labelFade),
    nodeSizeMode: mode,
    edgeThicknessByWeight: asBoolean(source.edgeThicknessByWeight, defaults.edgeThicknessByWeight),
    hideUnmatched: asBoolean(source.hideUnmatched, defaults.hideUnmatched),
    nodeColors: normalizeNodeColors(source.nodeColors),
    edgeColors: normalizeEdgeColors(source.edgeColors),
  }
}

function normalizeFilters(raw: unknown): GraphFilters {
  const source = (raw && typeof raw === 'object' ? raw : {}) as Record<string, unknown>
  const rawTypes = Array.isArray(source.nodeTypes) ? source.nodeTypes.map(String) : []
  const nodeTypes = normalizeNodeTypes(rawTypes)
  return {
    nodeTypes: nodeTypes.length ? nodeTypes : [...GRAPH_NODE_TYPES],
    folderPath: normalizeFolderFilter(typeof source.folderPath === 'string' ? source.folderPath : ''),
    showOrphans: asBoolean(source.showOrphans, true),
  }
}

export function loadGraphSettings(
  storage: StorageLike | null | undefined,
  userId: string,
  kbId: string,
): GraphViewSettingsState {
  if (!storage || !kbId) return defaultGraphViewSettings()
  try {
    const raw = storage.getItem(graphSettingsStorageKey(userId, kbId))
    if (!raw) return defaultGraphViewSettings()
    const parsed = JSON.parse(raw) as Record<string, unknown>
    return {
      display: normalizeDisplay(parsed?.display),
      filters: normalizeFilters(parsed?.filters),
    }
  } catch {
    return defaultGraphViewSettings()
  }
}

export function saveGraphSettings(
  storage: StorageLike | null | undefined,
  userId: string,
  kbId: string,
  state: GraphViewSettingsState,
): void {
  if (!storage || !kbId) return
  try {
    storage.setItem(
      graphSettingsStorageKey(userId, kbId),
      JSON.stringify({ display: state.display, filters: state.filters }),
    )
  } catch {
    // Storage can be unavailable (private mode / quota); settings are best effort.
  }
}

export type { GraphNodeType }
