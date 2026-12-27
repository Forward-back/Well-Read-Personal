/** Whether GET /knowledge/:id/spans returned a real trace (not legacy placeholder-only). */
export function knowledgeSpansPayloadHasTrace(
  data: { trace?: { span_id?: string }; current_attempt?: number } | null | undefined,
): boolean {
  if (!data?.trace) return false
  return !!(data.trace.span_id || (data.current_attempt ?? 0) > 0)
}

export interface KnowledgeTraceNode {
  span_id?: string
  parent_span_id?: string
  name: string
  kind: string
  status: string
  started_at?: string | null
  finished_at?: string | null
  duration_ms?: number
  error_code?: string
  error_message?: string
  input?: unknown
  output?: unknown
  metadata?: unknown
  children?: KnowledgeTraceNode[]
}

export interface PostprocessTaskSummary {
  running: number
  failed: number
  completed: number
  other: number
  total: number
}

export const CANONICAL_TRACE_STAGES = ['docreader', 'chunking', 'embedding', 'multimodal', 'postprocess'] as const

export type TraceKindToken = 'root' | 'stage' | 'subspan' | 'generation' | 'group'

export interface TraceNodePresentation {
  /** i18n key under knowledgeStages; null renders the raw span name. */
  labelKey: string | null
  /** 1-based ordinal for indexed spans, rendered as {n}. */
  labelParams?: Record<string, number>
  /** Normalized kind token, or the raw backend kind when unmapped. */
  kind: TraceKindToken | string
}

interface TraceNameRule {
  pattern: RegExp
  labelKey: string
  kind: TraceKindToken
  /** Capture group 1 is a 0-based ordinal rendered as 1-based {n}. */
  indexed?: boolean
  /** Structural grouping span: shown as `group` only when it has children. */
  groupOnlyWithChildren?: boolean
}

// Backend span names are stable persisted identifiers shared with the span
// tracker and Langfuse stitching. Keep that raw vocabulary out of the UI by
// mapping every known name to a product label + rendering kind here.
const traceNameRules: TraceNameRule[] = [
  { pattern: /^multimodal\.image\[(\d+)\]$/, labelKey: 'knowledgeStages.span.image', kind: 'generation', indexed: true },
  { pattern: /^embedding\.batch\[(\d+)\]$/, labelKey: 'knowledgeStages.span.embeddingBatch', kind: 'generation', indexed: true },
  { pattern: /^postprocess\.summary$/, labelKey: 'knowledgeStages.span.summary', kind: 'subspan' },
  { pattern: /^postprocess\.auto_tag$/, labelKey: 'knowledgeStages.span.autoTag', kind: 'subspan' },
  { pattern: /^postprocess\.question$/, labelKey: 'knowledgeStages.span.question', kind: 'group', groupOnlyWithChildren: true },
  { pattern: /^postprocess\.question\.batch\[(\d+)\]$/, labelKey: 'knowledgeStages.span.questionBatch', kind: 'subspan', indexed: true },
  { pattern: /^postprocess\.gaze$/, labelKey: 'knowledgeStages.span.gaze', kind: 'subspan' },
]

export function describeTraceNode(node: {
  name?: string
  kind?: string
  isRoot?: boolean
  isStage?: boolean
  hasChildren?: boolean
}): TraceNodePresentation {
  if (node.isRoot) {
    return { labelKey: 'knowledgeStages.root', kind: 'root' }
  }
  const name = node.name || ''
  if (node.isStage) {
    const canonical = (CANONICAL_TRACE_STAGES as readonly string[]).includes(name)
    return { labelKey: canonical ? `knowledgeStages.stage.${name}` : null, kind: 'stage' }
  }
  for (const rule of traceNameRules) {
    const match = rule.pattern.exec(name)
    if (!match) continue
    const kind = rule.groupOnlyWithChildren && !node.hasChildren ? 'subspan' : rule.kind
    if (rule.indexed) {
      return { labelKey: rule.labelKey, labelParams: { n: Number(match[1]) + 1 }, kind }
    }
    return { labelKey: rule.labelKey, kind }
  }
  return { labelKey: null, kind: node.kind || 'subspan' }
}

export function traceKindLabelKey(kind: string): string | null {
  switch (kind) {
    case 'root':
    case 'stage':
    case 'subspan':
    case 'generation':
    case 'group':
      return `knowledgeStages.kind.${kind}`
    default:
      return null
  }
}

/**
 * Counts leaf postprocess spans so the UI can distinguish the five main
 * pipeline stages from asynchronous enrichment work.
 */
export function summarizePostprocessTasks(
  trace?: KnowledgeTraceNode,
): PostprocessTaskSummary {
  const summary: PostprocessTaskSummary = {
    running: 0,
    failed: 0,
    completed: 0,
    other: 0,
    total: 0,
  }
  if (!trace) return summary

  const postprocess = trace.name === 'postprocess'
    ? trace
    : (trace.children || []).find(child => child.name === 'postprocess')
  if (!postprocess) return summary

  const countLeaves = (node: KnowledgeTraceNode) => {
    const children = node.children || []
    if (children.length > 0) {
      children.forEach(countLeaves)
      return
    }

    summary.total++
    switch (node.status) {
      case 'running':
      case 'pending':
      case 'processing':
      case 'finalizing':
        summary.running++
        break
      case 'failed':
        summary.failed++
        break
      case 'done':
      case 'completed':
        summary.completed++
        break
      default:
        summary.other++
    }
  }

  ;(postprocess.children || []).forEach(countLeaves)
  return summary
}
