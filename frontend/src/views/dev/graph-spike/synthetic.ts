export interface SpikeNode {
  id: string
  label: string
  kind: 0 | 1 | 2
  degree: number
}

export interface SpikeEdge {
  source: number
  target: number
  kind: 0 | 1 | 2
  weight: number
}

export interface SpikeGraph {
  nodes: SpikeNode[]
  edges: SpikeEdge[]
}

function mulberry32(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

// Synthetic graph shaped like a knowledge base: docs own sections, code
// files import each other, and a few hubs pull many references so degree
// sizes and label selection get exercised.
export function generateGraph(nodeCount: number, edgeCount: number, seed = 20261213): SpikeGraph {
  const rand = mulberry32(seed)
  const nodes: SpikeNode[] = []
  const docCount = Math.max(1, Math.floor(nodeCount * 0.12))
  const codeCount = Math.max(1, Math.floor(nodeCount * 0.28))
  const sectionCount = Math.max(0, nodeCount - docCount - codeCount)

  for (let i = 0; i < docCount; i++) {
    nodes.push({ id: `d:${i}`, label: `知识文档 ${i} · 设计说明`, kind: 1, degree: 0 })
  }
  for (let i = 0; i < codeCount; i++) {
    const mod = Math.floor(i / 12)
    nodes.push({
      id: `k:${i}`,
      label: `src/module_${mod}/file_${i % 12}.ts`,
      kind: 0,
      degree: 0,
    })
  }
  for (let i = 0; i < sectionCount; i++) {
    const doc = i % docCount
    const part = Math.floor(i / docCount)
    nodes.push({
      id: `s:${doc}:${part}`,
      label: `第 ${part + 1} 章 · 架构与数据流 ${i}`,
      kind: 2,
      degree: 0,
    })
  }

  const edges: SpikeEdge[] = []
  const seen = new Set<string>()
  const addEdge = (source: number, target: number, kind: 0 | 1 | 2, weight = 1) => {
    if (source === target || edges.length >= edgeCount) return false
    const key = source < target ? `${source}:${target}` : `${target}:${source}`
    if (seen.has(key)) return false
    seen.add(key)
    edges.push({ source, target, kind, weight })
    return true
  }

  // contains: every section to its doc, plus doc-chain references.
  for (let i = docCount + codeCount; i < nodes.length; i++) {
    const doc = Number(nodes[i].id.split(':')[1])
    addEdge(doc, i, 0)
    if (edges.length >= edgeCount) break
  }
  // imports: code files preferentially target low indexes (entry modules).
  for (let i = 0; i < codeCount * 2 && edges.length < edgeCount; i++) {
    const source = docCount + (i % codeCount)
    const target = docCount + Math.floor(Math.pow(rand(), 1.6) * codeCount)
    addEdge(source, target, 1, 1 + Math.floor(rand() * 4))
  }
  // references: hubs and random docs/sections.
  const hubTargets = Array.from({ length: Math.min(32, nodes.length) }, (_, i) => i)
  while (edges.length < edgeCount) {
    const source = Math.floor(rand() * nodes.length)
    let target: number
    if (rand() < 0.35) {
      target = hubTargets[Math.floor(rand() * hubTargets.length)]
    } else {
      target = Math.floor(rand() * nodes.length)
    }
    addEdge(source, target, 2, 1)
    if (seen.size > edgeCount * 24) break
  }
  // Fill any shortfall with sequential links; deterministic and cheap.
  let cursor = 0
  while (edges.length < edgeCount && cursor < nodes.length * 4) {
    const source = cursor % nodes.length
    const target = (cursor * 7 + 3) % nodes.length
    addEdge(source, target, 2, 1)
    cursor++
  }

  const degree = new Uint32Array(nodes.length)
  for (const e of edges) {
    degree[e.source]++
    degree[e.target]++
  }
  nodes.forEach((n, i) => { n.degree = degree[i] })

  return { nodes, edges }
}

export const SPIKE_TITLE_ZH = '知识图谱可视化压力测试'
