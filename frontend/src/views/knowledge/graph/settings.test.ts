import assert from 'node:assert/strict'
import test from 'node:test'

import {
  DEFAULT_GRAPH_DISPLAY_SETTINGS,
  defaultGraphViewSettings,
  graphDefaultColors,
  graphSettingsStorageKey,
  loadGraphSettings,
  saveGraphSettings,
} from './settings.ts'
import { GRAPH_NODE_TYPES } from './model.ts'

function memoryStorage() {
  const map = new Map<string, string>()
  return {
    getItem: (key: string) => map.get(key) ?? null,
    setItem: (key: string, value: string) => {
      map.set(key, value)
    },
  }
}

test('default settings keep all types, root folder and orphans visible', () => {
  const state = defaultGraphViewSettings()
  assert.deepEqual(state.display, DEFAULT_GRAPH_DISPLAY_SETTINGS)
  assert.deepEqual(state.filters.nodeTypes, GRAPH_NODE_TYPES)
  assert.equal(state.filters.folderPath, '')
  assert.equal(state.filters.showOrphans, true)
})

test('settings round-trip through storage keyed by user and knowledge base', () => {
  const storage = memoryStorage()
  const state = defaultGraphViewSettings()
  state.display.arrows = false
  state.display.nodeSizeMode = 'uniform'
  state.filters.nodeTypes = ['doc']
  state.filters.folderPath = '/docs/'
  state.filters.showOrphans = false
  saveGraphSettings(storage, 'u1', 'kb-1', state)
  assert.equal(graphSettingsStorageKey('u1', 'kb-1'), 'wellread:graph:u1:kb-1')
  state.display.nodeColors = { code_file: '#112233', doc: '', doc_section: '' }
  state.display.edgeColors = { contains: '#abcdef', imports: '', references: '#123456' }
  saveGraphSettings(storage, 'u1', 'kb-1', state)
  const loaded = loadGraphSettings(storage, 'u1', 'kb-1')
  assert.deepEqual(loaded.display.nodeColors, { code_file: '#112233', doc: '', doc_section: '' })
  assert.deepEqual(loaded.display.edgeColors, { contains: '#abcdef', imports: '', references: '#123456' })
  assert.equal(loaded.display.arrows, false)
  assert.equal(loaded.display.nodeSizeMode, 'uniform')
  assert.deepEqual(loaded.filters.nodeTypes, ['doc'])
  assert.equal(loaded.filters.folderPath, 'docs')
  assert.equal(loaded.filters.showOrphans, false)
  // Another user/kb starts from defaults.
  assert.deepEqual(loadGraphSettings(storage, 'u2', 'kb-1'), defaultGraphViewSettings())
})

test('invalid stored payload falls back safely', () => {
  const storage = memoryStorage()
  storage.setItem(graphSettingsStorageKey('u1', 'kb-1'), '{not json')
  assert.deepEqual(loadGraphSettings(storage, 'u1', 'kb-1'), defaultGraphViewSettings())

  storage.setItem(
    graphSettingsStorageKey('u1', 'kb-1'),
    JSON.stringify({
      display: {
        arrows: 'yes',
        nodeSizeMode: 'bogus',
        edgeColors: { contains: 'red', imports: '#zzzzzz', references: '#00AA00' },
      },
      filters: { nodeTypes: ['nope'], folderPath: 42, showOrphans: 'no' },
    }),
  )
  const loaded = loadGraphSettings(storage, 'u1', 'kb-1')
  assert.equal(loaded.display.arrows, DEFAULT_GRAPH_DISPLAY_SETTINGS.arrows)
  assert.equal(loaded.display.nodeSizeMode, DEFAULT_GRAPH_DISPLAY_SETTINGS.nodeSizeMode)
  assert.deepEqual(loaded.display.edgeColors, { contains: '', imports: '', references: '#00aa00' })
  assert.deepEqual(loaded.filters.nodeTypes, GRAPH_NODE_TYPES)
  assert.equal(loaded.filters.folderPath, '')
  assert.equal(loaded.filters.showOrphans, true)
})

test('missing storage or kb id returns defaults without throwing', () => {
  assert.deepEqual(loadGraphSettings(null, 'u1', 'kb-1'), defaultGraphViewSettings())
  assert.deepEqual(loadGraphSettings(memoryStorage(), 'u1', ''), defaultGraphViewSettings())
  saveGraphSettings(null, 'u1', 'kb-1', defaultGraphViewSettings())
})

test('graphDefaultColors exposes light and dark defaults as copies', () => {
  const light = graphDefaultColors(false)
  assert.deepEqual(light.node, { code_file: '#0f4a85', doc: '#5e6ad2', doc_section: '#8f9a94' })
  assert.deepEqual(light.edge, { contains: '#a9a397', imports: '#5f8792', references: '#b08966' })
  const dark = graphDefaultColors(true)
  assert.deepEqual(dark.node, { code_file: '#74b9ff', doc: '#828fff', doc_section: '#9aa39c' })
  assert.deepEqual(dark.edge, { contains: '#7a7266', imports: '#8fb3bd', references: '#c2a184' })
  light.node.doc = '#000000'
  assert.equal(graphDefaultColors(false).node.doc, '#5e6ad2')
})
