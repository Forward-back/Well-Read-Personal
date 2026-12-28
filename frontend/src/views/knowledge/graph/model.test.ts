import assert from 'node:assert/strict'
import test from 'node:test'

import type { KnowledgeGraphEdge, KnowledgeGraphNode } from '@/api/knowledge-base/graph'
import {
  buildAdjacency,
  deriveGraphSeed,
  edgeKey,
  edgeStrokeWidth,
  filterGraph,
  fitGraphCamera,
  folderMatches,
  graphQueryParams,
  isDefaultServerFilters,
  matchesSearch,
  nextSearchMatch,
  nodeDocumentNodeId,
  nodeRadius,
  searchMatchIds,
  sidePanelRelations,
} from './model.ts'

function node(overrides: Partial<KnowledgeGraphNode> & { id: string }): KnowledgeGraphNode {
  return {
    node_type: 'doc',
    parent_id: '',
    title: overrides.id,
    path: '',
    path_kind: 'folder',
    file_name: '',
    knowledge_id: '',
    folder_id: '',
    folder_path: '',
    size_bytes: 0,
    line_count: 0,
    degree: 1,
    in_degree: 0,
    out_degree: 1,
    ...overrides,
  }
}

function edge(
  from: string,
  to: string,
  edgeType: KnowledgeGraphEdge['edge_type'] = 'references',
  weight = 1,
): KnowledgeGraphEdge {
  return { from_node_id: from, to_node_id: to, edge_type: edgeType, weight }
}

test('folderMatches uses relative prefix semantics and root is no filter', () => {
  assert.equal(folderMatches('docs', ''), true)
  assert.equal(folderMatches('', ''), true)
  assert.equal(folderMatches('', '/'), true)
  assert.equal(folderMatches('docs', 'docs'), true)
  assert.equal(folderMatches('docs/spec', 'docs'), true)
  assert.equal(folderMatches('docs2', 'docs'), false)
  assert.equal(folderMatches('docs', 'docs/spec'), false)
  assert.equal(folderMatches('docs/spec', '/docs/'), true)
})

test('filterGraph applies type, folder and orphan filters and drops dangling edges', () => {
  const nodes = [
    node({ id: 'd1', node_type: 'doc', folder_path: 'docs' }),
    node({ id: 's1', node_type: 'doc_section', folder_path: 'docs', parent_id: 'd1' }),
    node({ id: 'c1', node_type: 'code_file', folder_path: 'src' }),
    node({ id: 'o1', node_type: 'code_file', folder_path: 'src', degree: 0 }),
  ]
  const edges = [edge('d1', 's1', 'contains'), edge('c1', 'd1', 'references'), edge('s1', 'c1', 'references')]
  const result = filterGraph(nodes, edges, { nodeTypes: ['doc', 'doc_section'], folderPath: 'docs', showOrphans: true })
  assert.deepEqual(result.nodes.map((n) => n.id), ['d1', 's1'])
  assert.deepEqual(result.edges.map((e) => e.from_node_id + '>' + e.to_node_id), ['d1>s1'])

  const noOrphans = filterGraph(nodes, edges, { nodeTypes: ['code_file'], folderPath: '', showOrphans: false })
  assert.deepEqual(noOrphans.nodes.map((n) => n.id), ['c1'])
  assert.equal(noOrphans.edges.length, 0)

  const none = filterGraph(nodes, edges, { nodeTypes: [], folderPath: '', showOrphans: true })
  assert.equal(none.nodes.length, 0)
  assert.equal(none.edges.length, 0)
})

test('buildAdjacency connects both directions and ignores self loops', () => {
  const adjacency = buildAdjacency([edge('a', 'b'), edge('a', 'a')])
  assert.deepEqual([...(adjacency.get('a') ?? [])], ['b'])
  assert.deepEqual([...(adjacency.get('b') ?? [])], ['a'])
})

test('search matches title, path, file name and folder path with AND tokens', () => {
  const item = node({ id: 'd1', title: '设计文档', path: 'docs/spec', file_name: 'design.md', folder_path: 'docs' })
  assert.equal(matchesSearch(item, '设计'), true)
  assert.equal(matchesSearch(item, 'docs design'), true)
  assert.equal(matchesSearch(item, 'docs missing'), false)
  assert.equal(matchesSearch(item, '   '), false)
})

test('searchMatchIds orders by degree then title and cycles', () => {
  const nodes = [
    node({ id: 'a', title: 'alpha', degree: 1 }),
    node({ id: 'b', title: 'beta', degree: 5 }),
    node({ id: 'c', title: 'beta beta', degree: 5 }),
  ]
  const ids = searchMatchIds(nodes, 'beta')
  assert.deepEqual(ids, ['b', 'c'])
  assert.equal(nextSearchMatch(ids, null), 'b')
  assert.equal(nextSearchMatch(ids, 'b'), 'c')
  assert.equal(nextSearchMatch(ids, 'c'), 'b')
  assert.equal(nextSearchMatch([], 'b'), null)
})

test('nodeRadius follows degree or uniform mode and shrinks isolated nodes', () => {
  assert.ok(nodeRadius(50, { mode: 'degree' }) > nodeRadius(1, { mode: 'degree' }))
  assert.equal(nodeRadius(50, { mode: 'uniform' }), 6)
  assert.ok(nodeRadius(0, { mode: 'degree', isolated: true }) < nodeRadius(0, { mode: 'degree' }))
  assert.ok(nodeRadius(0, { mode: 'degree', isolated: true }) > 0)
})

test('nodeRadius keeps document containers larger than sections', () => {
  assert.ok(
    nodeRadius(3, { mode: 'degree', nodeType: 'doc' }) >
      nodeRadius(3, { mode: 'degree', nodeType: 'doc_section' }),
  )
  assert.ok(
    nodeRadius(3, { mode: 'degree', nodeType: 'code_file' }) >
      nodeRadius(3, { mode: 'degree', nodeType: 'doc_section' }),
  )
})

test('edgeStrokeWidth grows with weight only when enabled', () => {
  assert.equal(edgeStrokeWidth(10, false), 1)
  assert.ok(edgeStrokeWidth(10, true) > edgeStrokeWidth(1, true))
  assert.ok(edgeStrokeWidth(1, true) >= 1)
})

test('deriveGraphSeed is stable, non-zero and differs by kb id', () => {
  const a = deriveGraphSeed('kb-1')
  assert.equal(a, deriveGraphSeed('kb-1'))
  assert.notEqual(a, 0)
  assert.notEqual(a, deriveGraphSeed('kb-2'))
})

test('edgeKey separates edges by endpoints and type', () => {
  assert.notEqual(edgeKey(edge('a', 'b', 'imports')), edgeKey(edge('a', 'b', 'references')))
  assert.notEqual(edgeKey(edge('a', 'b')), edgeKey(edge('b', 'a')))
})

test('server query params are emitted only for non-default filters', () => {
  const defaults = { nodeTypes: ['code_file', 'doc', 'doc_section'] as const, folderPath: '', showOrphans: true }
  assert.equal(isDefaultServerFilters({ nodeTypes: [...defaults.nodeTypes], folderPath: '', showOrphans: true }), true)
  assert.deepEqual(graphQueryParams({ nodeTypes: [...defaults.nodeTypes], folderPath: '', showOrphans: true }), {})
  assert.deepEqual(
    graphQueryParams({ nodeTypes: ['doc', 'doc_section'], folderPath: '/docs/', showOrphans: false }),
    { node_types: 'doc,doc_section', folder_path: 'docs' },
  )
  assert.equal(isDefaultServerFilters({ nodeTypes: ['doc'], folderPath: '', showOrphans: true }), false)
})

test('sidePanelRelations orders by type and weight and caps at limit', () => {
  const nodes = new Map<string, KnowledgeGraphNode>([
    ['center', node({ id: 'center' })],
    ['parent', node({ id: 'parent', title: 'Parent' })],
    ['child', node({ id: 'child', title: 'Child' })],
    ['ref1', node({ id: 'ref1', title: 'Ref1' })],
    ['ref2', node({ id: 'ref2', title: 'Ref2' })],
  ])
  const edges = [
    edge('center', 'ref1', 'references', 1),
    edge('center', 'ref2', 'references', 3),
    edge('parent', 'center', 'contains', 1),
    edge('center', 'child', 'contains', 1),
    edge('center', 'missing', 'imports', 9),
  ]
  const items = sidePanelRelations('center', nodes, edges)
  assert.deepEqual(
    items.map((item) => `${item.edge.edge_type}:${item.direction}:${item.other.id}`),
    ['contains:out:child', 'contains:in:parent', 'references:out:ref2', 'references:out:ref1'],
  )
  assert.equal(sidePanelRelations('center', nodes, edges, 2).length, 2)
})

test('nodeDocumentNodeId maps doc vs code node ids', () => {
  assert.equal(nodeDocumentNodeId(node({ id: 'd1', knowledge_id: 'k1', node_type: 'doc' })), 'd:k1')
  assert.equal(nodeDocumentNodeId(node({ id: 'c1', knowledge_id: 'k2', node_type: 'code_file' })), 'k:k2')
  assert.equal(nodeDocumentNodeId(node({ id: 'o1', knowledge_id: '', node_type: 'doc' })), '')
})

test('fitGraphCamera clamps scale before centering small graphs', () => {
  const small = fitGraphCamera({ minX: 700, minY: 400, maxX: 760, maxY: 440 }, 1210, 691)
  assert.equal(small.scale, 4)
  assert.ok(Math.abs(730 * small.scale + small.tx - 605) < 1e-6)
  assert.ok(Math.abs(420 * small.scale + small.ty - 345.5) < 1e-6)

  const large = fitGraphCamera({ minX: 0, minY: 0, maxX: 2000, maxY: 1000 }, 1000, 500)
  assert.ok(large.scale > 0 && large.scale <= 4)
  assert.ok(2000 * large.scale + large.tx <= 1000)
})
