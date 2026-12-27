import assert from 'node:assert/strict'
import test from 'node:test'

import {
  CANONICAL_TRACE_STAGES,
  describeTraceNode,
  summarizePostprocessTasks,
  traceKindLabelKey,
  type KnowledgeTraceNode,
} from './knowledgeTrace.ts'

test('summarizes asynchronous postprocess leaf tasks', () => {
  const trace: KnowledgeTraceNode = {
    name: 'root',
    kind: 'root',
    status: 'done',
    children: [
      {
        name: 'postprocess',
        kind: 'stage',
        status: 'done',
        children: [
          { name: 'postprocess.summary', kind: 'subspan', status: 'done' },
          {
            name: 'postprocess.question',
            kind: 'subspan',
            status: 'running',
            children: [
              { name: 'postprocess.question.batch[0]', kind: 'subspan', status: 'done' },
              { name: 'postprocess.question.batch[1]', kind: 'subspan', status: 'running' },
            ],
          },
        ],
      },
    ],
  }

  assert.deepEqual(summarizePostprocessTasks(trace), {
    running: 1,
    failed: 0,
    completed: 2,
    other: 0,
    total: 3,
  })
})

test('returns an empty postprocess summary when no trace is available', () => {
  assert.deepEqual(summarizePostprocessTasks(undefined), {
    running: 0,
    failed: 0,
    completed: 0,
    other: 0,
    total: 0,
  })
})

test('describes the root and every canonical stage', () => {
  assert.deepEqual(describeTraceNode({ name: 'knowledge_processing', isRoot: true }), {
    labelKey: 'knowledgeStages.root',
    kind: 'root',
  })
  for (const stage of CANONICAL_TRACE_STAGES) {
    assert.deepEqual(describeTraceNode({ name: stage, isStage: true }), {
      labelKey: `knowledgeStages.stage.${stage}`,
      kind: 'stage',
    })
  }
  assert.deepEqual(describeTraceNode({ name: 'future_stage', isStage: true }), {
    labelKey: null,
    kind: 'stage',
  })
})

test('maps current pipeline subspan names and 1-based ordinals', () => {
  assert.deepEqual(describeTraceNode({ name: 'multimodal.image[0]', kind: 'generation' }), {
    labelKey: 'knowledgeStages.span.image',
    labelParams: { n: 1 },
    kind: 'generation',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.summary', kind: 'subspan' }), {
    labelKey: 'knowledgeStages.span.summary',
    kind: 'subspan',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.auto_tag', kind: 'subspan' }), {
    labelKey: 'knowledgeStages.span.autoTag',
    kind: 'subspan',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.question.batch[2]', kind: 'subspan' }), {
    labelKey: 'knowledgeStages.span.questionBatch',
    labelParams: { n: 3 },
    kind: 'subspan',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.gaze', kind: 'subspan' }), {
    labelKey: 'knowledgeStages.span.gaze',
    kind: 'subspan',
  })
})

test('renders structured grouping spans as groups only when they have children', () => {
  assert.deepEqual(describeTraceNode({ name: 'postprocess.question', kind: 'subspan', hasChildren: true }), {
    labelKey: 'knowledgeStages.span.question',
    kind: 'group',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.question', kind: 'subspan', hasChildren: false }), {
    labelKey: 'knowledgeStages.span.question',
    kind: 'subspan',
  })
})

test('falls back to the raw name and kind for unknown spans', () => {
  assert.deepEqual(describeTraceNode({ name: 'postprocess.future_task', kind: 'subspan' }), {
    labelKey: null,
    kind: 'subspan',
  })
  assert.deepEqual(describeTraceNode({ name: 'postprocess.future_task' }), {
    labelKey: null,
    kind: 'subspan',
  })
})

test('maps known rendering kinds to localized kind keys', () => {
  assert.equal(traceKindLabelKey('root'), 'knowledgeStages.kind.root')
  assert.equal(traceKindLabelKey('stage'), 'knowledgeStages.kind.stage')
  assert.equal(traceKindLabelKey('subspan'), 'knowledgeStages.kind.subspan')
  assert.equal(traceKindLabelKey('generation'), 'knowledgeStages.kind.generation')
  assert.equal(traceKindLabelKey('group'), 'knowledgeStages.kind.group')
  assert.equal(traceKindLabelKey('custom'), null)
})
