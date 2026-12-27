/**
 * Shared terminal-login helper for browser acceptance scripts.
 * Skips the opening sequence, runs `/login`, fills email + password, waits for token and redirect.
 */
async function loginViaTerminal(page, env, opts = {}) {
  const timeout = opts.timeout || 20000
  await page.waitForSelector('.wr-login', { timeout })
  const settled = await page.evaluate(() => {
    const root = document.querySelector('.wr-login')
    return Boolean(root && root.classList.contains('wr-login--settled'))
  })
  if (!settled) {
    await page.evaluate(() => {
      const el = document.querySelector('.wr-prompt-line') || document.querySelector('.wr-login')
      if (el) el.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))
    })
    await page.waitForFunction(
      () => Boolean(document.querySelector('.wr-login')?.classList.contains('wr-login--settled')),
      { timeout },
    )
  }
  const cmd = await page.waitForSelector('.wr-prompt-line input[type="text"]', { visible: true, timeout })
  await cmd.click({ clickCount: 3 })
  await cmd.type('/login')
  await page.keyboard.press('Enter')
  const email = await page.waitForSelector('input[type="email"]', { visible: true, timeout })
  await email.click({ clickCount: 3 })
  await email.type(env.OWNER_EMAIL)
  await page.keyboard.press('Enter')
  const pwd = await page.waitForSelector('input[type="password"]', { visible: true, timeout })
  await pwd.click({ clickCount: 3 })
  await pwd.type(env.OWNER_PASSWORD)
  await page.keyboard.press('Enter')
  if (!opts.skipTokenWait) {
    await page.waitForFunction(() => Boolean(localStorage.getItem('gaze_token')), { timeout })
    await page.waitForFunction(() => location.pathname !== '/login', { timeout })
  }
}

module.exports = { loginViaTerminal }
