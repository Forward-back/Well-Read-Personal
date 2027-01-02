import assert from 'node:assert/strict'
import test from 'node:test'
import { readFileSync } from 'node:fs'

const component = readFileSync(new URL('./ChatQuestionMinimap.vue', import.meta.url), 'utf8')
const composable = readFileSync(new URL('../../composables/useChatQuestionMinimap.ts', import.meta.url), 'utf8')

test('does not render the rail until the thread overflows', () => {
  assert.match(component, /v-if="visible"/)
})

test('draws a vertical toolbar rail with one button per sampled tick', () => {
  assert.match(component, /role="toolbar"/)
  assert.match(component, /aria-orientation="vertical"/)
  assert.match(component, /v-for="\(tick, slot\) in ticks"/)
  assert.match(component, /class="question-minimap__tick"/)
})

test('lists only user prompts and samples long threads to the tick capacity', () => {
  assert.match(composable, /collectPromptOutline/)
  assert.doesNotMatch(composable, /collectOutlineMessages/)
  assert.match(component, /railTickCapacity\(/)
  assert.match(component, /selectRailTicks\(/)
})

test('docks the rail in the right padding gutter and floats the panel left of it', () => {
  assert.match(component, /right: -30px/)
  assert.match(component, /\.question-minimap__panel\s*\{[^}]*position:\s*absolute/)
  assert.match(component, /\.question-minimap__panel\s*\{[^}]*right:\s*100%/)
  assert.match(component, /placement === 'inside'/)
})

test('grows ticks on a cylinder so the open rail reads like a lens', () => {
  assert.match(component, /railWheelDepth\(/)
  assert.match(component, /railWheelY\(/)
  assert.match(component, /scaleX\(/)
  assert.match(component, /is-expanded/)
  assert.match(component, /width: 20px/)
})

test('shows counts above and below the rail plus a search button', () => {
  assert.match(component, /Math\.max\(0, previewIndex\)/)
  assert.match(component, /results\.length - previewIndex - 1/)
  assert.match(component, /chat\.questionMinimapSearch/)
})

test('opens the preview as soon as the pointer reaches a tick and closes on pointer leave', () => {
  assert.doesNotMatch(component, /HOVER_OPEN_DELAY_MS|scheduleHoverOpen/)
  assert.match(component, /handleRailPointerMove/)
  assert.match(component, /railPointerScale\(/)
  assert.match(component, /handlePointerLeave/)
  assert.match(component, /relatedTarget/)
})

test('paints the rail in the feature page accent and keeps the search button reachable', () => {
  assert.match(component, /--w-page-accent/)
  assert.match(component, /\.question-minimap__controls-top\s*\{[^}]*pointer-events:\s*auto/)
  assert.match(component, /right: -30px/)
})

test('steps through prompts with the wheel and arrow keys', () => {
  assert.match(component, /railWheelSteps\(/)
  assert.match(component, /const browse = /)
  assert.match(component, /stepPreview\(/)
  assert.match(component, /event\.altKey && event\.key === 'ArrowDown'/)
  assert.match(component, /event\.key === 'Escape'/)
})

test('reel preview shows the question, its reply and neighbours on both sides', () => {
  assert.match(component, /question-minimap__question/)
  assert.match(component, /question-minimap__answer/)
  assert.match(component, /RAIL_NEIGHBORS/)
  assert.match(component, /aboveNeighbors/)
  assert.match(component, /belowNeighbors/)
  assert.match(component, /question-minimap__neighbor/)
})

test('search filters prompts, marks matches and keeps the active result in view', () => {
  assert.match(component, /filterPromptOutline\(/)
  assert.match(component, /searchRowDisplay\(/)
  assert.match(component, /highlightSegments\(/)
  assert.match(component, /RAIL_SEARCH_NEIGHBORS/)
  assert.match(component, /role="listbox"/)
  assert.match(component, /role="option"/)
  assert.match(component, /role="combobox"/)
})

test('preview position follows the previewed tick and stays inside the pane', () => {
  assert.match(component, /panelTopPx/)
  assert.match(component, /cardCenterOffset/)
  assert.match(component, /railWheelHeight\(count\)/)
  assert.match(component, /PANEL_MARGIN_PX/)
})

test('jumps through data-message-id via the jump event', () => {
  assert.match(component, /emit\('jump'/)
  assert.match(component, /anchoredIds/)
})

test('uses chat question minimap i18n keys', () => {
  assert.match(component, /chat\.questionMinimapTitle/)
  assert.match(component, /chat\.questionMinimapAriaLabel/)
  assert.match(component, /chat\.questionMinimapAttachmentPlaceholder/)
  assert.match(component, /chat\.questionMinimapTickLabel/)
  assert.match(component, /chat\.questionMinimapSearch/)
  assert.match(component, /chat\.questionMinimapPrevMatch/)
  assert.match(component, /chat\.questionMinimapNextMatch/)
  assert.match(component, /chat\.questionMinimapCloseSearch/)
  assert.match(component, /chat\.questionMinimapNoMatches/)
  assert.match(component, /chat\.questionMinimapMatchCount/)
})

test('keeps scroll-driven active prompt changes from clobbering keyboard navigation', () => {
  assert.doesNotMatch(component, /watch\(activeId/)
  assert.match(composable, /activeQuestionId\(/)
})

test('does not paint a second scrollbar thumb next to the native scrollbar', () => {
  assert.doesNotMatch(component, /question-minimap__viewport/)
  assert.match(component, /scrollbar-width: none|overflow: hidden/)
})

test('keeps the preview card at 13px instead of inheriting the chat 20px type', () => {
  assert.match(component, /font-size: 13px/)
  assert.doesNotMatch(component, /font: inherit/)
  assert.match(component, /--td-text-color-primary/)
})

test('uses only approved TDesign tokens in minimap styles', () => {
  assert.doesNotMatch(component, /--td-brand-color-light/)
  assert.doesNotMatch(component, /--td-border-level-2-color/)
  assert.doesNotMatch(component, /--td-shadow-2/)
})

test('keeps hover styles behind pointer media queries and honours reduced motion', () => {
  assert.match(component, /@media \(hover: hover\) and \(pointer: fine\)/)
  assert.match(component, /@media \(prefers-reduced-motion: reduce\)/)
})

test('never renders sub-12px text in the minimap', () => {
  assert.doesNotMatch(component, /font-size:\s*(?:9|10|11)px/)
})
