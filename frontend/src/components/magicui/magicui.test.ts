import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import test from 'node:test'

const here = dirname(fileURLToPath(import.meta.url))
const read = (name: string) => readFileSync(join(here, name), 'utf8')

test('react island loader degrades when the lazy runtime fails', () => {
  const source = read('useReactIsland.ts')
  assert.match(source, /prefers-reduced-motion: reduce/)
  assert.match(source, /catch \(error\)/)
  assert.match(source, /console\.warn/)
})

test('number ticker wrapper starts from the animation start value', () => {
  const source = read('MagicNumberTicker.vue')
  assert.match(source, /reduceMotion\.value \? finalValue : initialValue/)
  assert.match(source, /v-if="!mounted"/)
})

test('shiny text renders its shimmer without a React island', () => {
  const source = read('MagicShinyText.vue')
  assert.match(source, /wr-shiny-text/)
  assert.doesNotMatch(source, /import\('react'\)/)
})

test('react islands render phrasing content so they can live inside buttons', () => {
  for (const name of ['BorderBeam.ts', 'ShineBorder.ts']) {
    assert.doesNotMatch(read(name), /h\('div'/)
  }
})
