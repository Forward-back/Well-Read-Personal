export interface LayoutNodeInput {
  id: string
  degree: number
}

export interface LayoutEdgeInput {
  source: number
  target: number
  weight: number
}

export interface LayoutInitMessage {
  type: 'init'
  nodes: LayoutNodeInput[]
  edges: LayoutEdgeInput[]
  width: number
  height: number
  seed: number
  instant: boolean
  collide: boolean
}

export interface LayoutRestartMessage {
  type: 'restart'
  seed: number
  instant: boolean
}

export interface LayoutPinMessage {
  type: 'pin'
  id: string
  x: number
  y: number
}

export interface LayoutReleaseMessage {
  type: 'release'
  id: string
}

export interface LayoutResizeMessage {
  type: 'resize'
  width: number
  height: number
}

export interface LayoutRecycleMessage {
  type: 'recycle'
  slot: number
  buffer: ArrayBuffer
}

export interface LayoutStopMessage {
  type: 'stop'
}

export type LayoutWorkerMessage =
  | LayoutInitMessage
  | LayoutRestartMessage
  | LayoutPinMessage
  | LayoutReleaseMessage
  | LayoutResizeMessage
  | LayoutRecycleMessage
  | LayoutStopMessage

export interface LayoutTickMessage {
  type: 'tick'
  slot: number
  positions: Float32Array
  alpha: number
  tick: number
  settled: boolean
  settleMs: number
}

export interface LayoutReadyMessage {
  type: 'ready'
  allocationCount: number
}

export interface LayoutErrorMessage {
  type: 'error'
  message: string
}

export type LayoutWorkerEvent = LayoutTickMessage | LayoutReadyMessage | LayoutErrorMessage

export interface LayoutTick {
  positions: Float32Array
  alpha: number
  tick: number
  settled: boolean
  settleMs: number
}

export function mulberry32(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}
