/**
 * Render spike for the read-only knowledge graph canvas (ADR 0019).
 *
 * Measures the dev harness at /platform/dev/graph-spike:
 * - 5000 nodes / 10000 edges settle time (worker d3-force)
 * - pan and zoom FPS against a live Pixi canvas
 * - quadtree hit-test latency
 * - HTML label update cost and CJK label screenshots
 * - worker double-buffer allocation count and console errors
 *
 * Usage:
 *   NODE_PATH=frontend/node_modules \
 *     WELLREAD_WEB=http://localhost:5173 \
 *     node scripts/acceptance/browser/graph_spike_acceptance.js
 *
 * Env: CHROME_PATH, SPIKE_NODES, SPIKE_EDGES, SPIKE_HEADFUL=1, ACCEPT_OUT.
 */
const puppeteer = require('puppeteer-core')
const fs = require('fs')
const os = require('os')
const path = require('path')

const CHROME = process.env.CHROME_PATH || 'D:/chrome-for-test/chrome/win64-157.0.8103.38/chrome-win64/chrome.exe'
const BASE = process.env.WELLREAD_WEB || 'http://localhost:5173'
const OUT = process.env.ACCEPT_OUT || path.join(os.tmpdir(), 'wellread_graph_spike')
const NODES = Number(process.env.SPIKE_NODES || 5000)
const EDGES = Number(process.env.SPIKE_EDGES || 10000)
fs.mkdirSync(OUT, { recursive: true })

const results = { when: new Date().toISOString(), base: BASE, nodes: NODES, edges: EDGES, dpr: 2, checks: [], stats: null, consoleErrors: [], pageErrors: [] }
const failures = []

function check(step, condition, detail) {
  results.checks.push({ step, ok: !!condition, detail })
  console.log(`[${condition ? 'PASS' : 'FAIL'} ${step}] ${detail}`)
  if (!condition) failures.push({ step, detail })
}

async function main() {
  const headless = process.env.SPIKE_HEADFUL === '1' ? false : 'new'
  const browser = await puppeteer.launch({
    executablePath: CHROME,
    headless,
    args: [
      '--no-sandbox',
      '--disable-dev-shm-usage',
      '--window-size=1440,960',
      '--lang=zh-CN',
      '--ignore-gpu-blocklist',
      '--enable-gpu',
      '--use-gl=angle',
      '--use-angle=d3d11',
    ],
    defaultViewport: { width: 1440, height: 960, deviceScaleFactor: 2 },
  })
  const page = await browser.newPage()
  page.on('console', (m) => { if (m.type() === 'error') results.consoleErrors.push(m.text()) })
  page.on('pageerror', (e) => results.pageErrors.push(String(e)))

  try {
    await page.goto(`${BASE}/platform/dev/graph-spike`, { waitUntil: 'domcontentloaded', timeout: 60000 })
    await page.waitForFunction(() => !!window.__graphSpike && !!document.querySelector('.spike-canvas canvas'), { timeout: 60000 })
    await page.waitForFunction(() => {
      const stats = window.__graphSpike.stats()
      return stats && stats.settleMs > 0
    }, { timeout: 120000 })

    // Load the target pressure graph three times; the worker settles from a
    // fresh deterministic seed each run, so the max is the P95 proxy here.
    const settleRuns = []
    let settle = null
    for (let run = 0; run < 3; run++) {
      settle = await page.evaluate(async (nodes, edges) => {
        const stats = await window.__graphSpike.load(nodes, edges)
        return stats
      }, NODES, EDGES)
      settleRuns.push(settle.settleMs)
    }
    results.settleRuns = settleRuns
    results.stats = settle
    const worstSettle = Math.max(...settleRuns)
    console.log(`[load] nodes=${settle.nodeCount} edges=${settle.edgeCount} settle runs=${settleRuns.map((ms) => ms.toFixed(0)).join('/')}ms wall=${settle.wallMs.toFixed(0)}ms ticks=${settle.ticks}`)
    console.log(`[gpu] renderer=${settle.gpu.renderer} vendor=${settle.gpu.vendor}`)

    check('settle', worstSettle > 0 && worstSettle <= 2000, `settle max ${worstSettle.toFixed(0)}ms <= 2000ms (runs ${settleRuns.map((ms) => ms.toFixed(0)).join('/')})`)
    check('nodes', settle.nodeCount === NODES && settle.edgeCount === EDGES, `${settle.nodeCount}/${settle.edgeCount}`)
    check('double-buffer', settle.allocations === 2, `allocations=${settle.allocations}`)
    check('gpu-webgl', !/swiftshader|software/i.test(settle.gpu.renderer), `renderer=${settle.gpu.renderer}`)

    await page.screenshot({ path: path.join(OUT, 'graph_spike_5000.png') })
    const labels = await page.evaluate(() => window.__graphSpike.labelBenchmark())
    check('label-update', labels < 16, `label update ${labels.toFixed(2)}ms < 16ms`)

    const visible = await page.evaluate(() => window.__graphSpike.stats().labels.visible)
    check('labels-visible', visible > 0, `visible labels=${visible}`)

    const labelOverlap = await page.evaluate(() => {
      const els = [...document.querySelectorAll('.graph-spike-label')].filter((el) => el.style.display !== 'none')
      const rects = els.map((el) => el.getBoundingClientRect())
      let overlaps = 0
      for (let i = 0; i < rects.length; i++) {
        for (let j = i + 1; j < rects.length; j++) {
          const a = rects[i]
          const b = rects[j]
          if (a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top) overlaps++
        }
      }
      return { labels: rects.length, overlaps }
    })
    check('label-no-overlap', labelOverlap.overlaps === 0, `visible=${labelOverlap.labels} overlapping pairs=${labelOverlap.overlaps}`)

    const hit = await page.evaluate(() => window.__graphSpike.hitBenchmark(2000))
    results.stats.hit = hit
    check('hit-p95', hit.p95Ms < 5, `hit p95 ${hit.p95Ms.toFixed(3)}ms < 5ms (avg ${hit.avgMs.toFixed(3)}ms, max ${hit.maxMs.toFixed(3)}ms)`)

    const pan = await page.evaluate(() => window.__graphSpike.panBenchmark(3000))
    results.stats.pan = pan
    check('pan-fps', pan && pan.fps >= 45, `pan ${pan ? pan.fps.toFixed(1) : 0}fps >= 45 target (min 30)`)
    check('pan-min', pan && pan.fps >= 30, `pan above hard minimum 30fps`)

    const zoom = await page.evaluate(() => window.__graphSpike.zoomBenchmark(2000))
    results.stats.zoom = zoom
    check('zoom-fps', zoom && zoom.fps >= 45, `zoom ${zoom ? zoom.fps.toFixed(1) : 0}fps >= 45 target (min 30)`)
    check('zoom-min', zoom && zoom.fps >= 30, `zoom above hard minimum 30fps`)

    // Zoomed screenshot for CJK label clarity review.
    await page.evaluate(() => {
      window.__graphSpike.fit()
    })
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    await page.screenshot({ path: path.join(OUT, 'graph_spike_fit.png') })
    await page.evaluate(() => {
      const canvas = document.querySelector('.spike-canvas')
      const rect = canvas.getBoundingClientRect()
      // zoomAt is not exposed; dispatch a wheel event at the center.
      canvas.dispatchEvent(new WheelEvent('wheel', {
        deltaY: -600,
        clientX: rect.left + rect.width / 2,
        clientY: rect.top + rect.height / 2,
        bubbles: true,
        cancelable: true,
      }))
    })
    await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    await page.screenshot({ path: path.join(OUT, 'graph_spike_zoom2x.png') })

    check('console-errors', results.consoleErrors.length === 0, `console errors=${results.consoleErrors.length}`)
    check('page-errors', results.pageErrors.length === 0, `page errors=${results.pageErrors.length}`)
  } catch (error) {
    results.error = String(error && error.stack ? error.stack : error)
    console.error('[spike error]', results.error)
    failures.push({ step: 'run', detail: results.error })
  } finally {
    await browser.close()
    results.passed = failures.length === 0
    results.failures = failures
    const file = path.join(OUT, 'graph_spike_results.json')
    fs.writeFileSync(file, JSON.stringify(results, null, 2))
    console.log(`\nResult: ${results.passed ? 'PASS' : 'FAIL'} (${failures.length} failures)`)
    console.log(`Artifacts: ${OUT}`)
    if (!results.passed) process.exitCode = 1
  }
}

main().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
