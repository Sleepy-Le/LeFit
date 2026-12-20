// Run after npm run build. Loopback only, no upstream proxy or real accounts.

async function check(browser, host, width, height) {
  const { versions, fixtures } = await import('./ui-fixtures.cjs')
  const { default: assert } = await import('node:assert/strict')
  const path = await import('node:path')
  const output = process.env.LEFIT_UI01_SCREENSHOTS || path.resolve(__dirname, '../../docs/ui-acceptance/01')
  const touch = width < 768
  const context = await browser.newContext({
    viewport: { width, height },
    hasTouch: touch,
    isMobile: touch,
    locale: 'zh-CN',
    reducedMotion: width === 360 ? 'reduce' : 'no-preference',
  })
  const p = await context.newPage()
  p.setDefaultTimeout(5500)
  const calls = [],
    errors = []
  let account = 1, delayHome = false
  let role = '',
    pending = false,
    expire = false,
    login = 'success',
    register = 'success',
    failSite = false
  context.on('weberror', (e) => errors.push(e.error().message))
  context.on('console', (m) => {
    if (
      ['warning', 'error'].includes(m.type()) &&
      !/Failed to load resource.*(401|409|429|503)/.test(m.text())
    )
      errors.push(m.text().slice(0, 120))
  })
  context.on('requestfailed', (r) => {
    if (r.failure().errorText !== 'net::ERR_ABORTED') errors.push(new URL(r.url()).pathname)
  })
  await context.route('**/*', async (r) => {
    const url = new URL(r.request().url())
    if (url.origin !== host) {
      errors.push('external')
      return r.abort()
    }
    if (!url.pathname.startsWith('/api/')) return r.continue()
    const key = url.pathname.slice('/api/v1'.length)
    calls.push(key)
    const ok = (data) => r.fulfill({ json: { code: 0, data } })
    const fail = (status, error_key, message) =>
      r.fulfill({
        status,
        headers: { 'Retry-After': '3' },
        json: { code: status, error_key, message },
      })
    const user = () => ({
      id: account,
      role,
      username: account === 1 ? '演示账号' : '第二账号',
      pending_confirmations: pending ? { privacy: versions.privacy } : undefined,
    })
    const session = () => ok({ access_token: 'fixture', user: user() })
    if (key === '/public/site') return failSite ? fail(503) : ok(fixtures[key])
    if (key === '/auth/refresh') return role ? session() : fail(401)
    if (key === '/auth/logout') {
      role = ''
      return ok({})
    }
    if (key === '/auth/login') {
      if (login === 'bad') return fail(401, 'AUTH_INVALID_CREDENTIALS', '用户名或密码错误')
      if (login === 'wait') return fail(429)
      role = login === 'admin' ? 'ADMIN' : 'USER'
      return session()
    }
    if (key === '/auth/register') {
      assert.deepEqual(r.request().postDataJSON().confirmations, versions)
      if (register === 'wait') return fail(429)
      if (register === 'stale') return fail(409, 'AUTH_TERMS_CHANGED', '条款已更新')
      return ok({ user: user() })
    }
    if (key === '/users/me/confirmations') {
      pending = false
      return ok({})
    }
    if (!role && expire && r.request().method() === 'GET') return fail(401, 'AUTH_TOKEN_EXPIRED')
    if (!role || r.request().method() !== 'GET') {
      errors.push('unexpected ' + key)
      return fail(403)
    }
    if (expire) {
      role = ''
      return fail(401, 'AUTH_TOKEN_EXPIRED')
    }
    if (key === '/privacy')
      return ok({ version: '2026-12-18.22', revision: 1, allowed: { health: true } })
    if (delayHome && key.startsWith('/food/journal/')) {
      await new Promise((resolve) => setTimeout(resolve, 900))
      return ok({
        page: { version: 2, body: '上一账号延迟内容', draft: '', theme: 'linen', layers: [], mood: '' },
        sources: [],
      })
    }
    if (key.startsWith('/food/journal/'))
      return ok({
        page: { version: 0, body: '', draft: '', theme: 'linen', layers: [], mood: '' },
        sources: [],
      })
    if (key in fixtures) return ok(fixtures[key])
    errors.push('missing ' + key)
    return fail(404)
  })
  const el = (s) => p.locator(s)
  const wait = (s) => el(s).first().waitFor()
  const hit = async (s) => (touch ? el(s).tap() : el(s).click())
  const shot = async (name) => {
    await p.waitForTimeout(420)
    await p.screenshot({ path: path.join(output, name + '-' + width + '.png') })
    assert(
      await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      name + ' overflow',
    )
  }
  const close = async () => {
    await p.keyboard.press('Escape')
    await el('.auth-card').waitFor({ state: 'hidden' })
    await p.waitForTimeout(250)
  }
  const inputs = el('.auth-card input:not([type=checkbox])')
  const fill = async (signup) => {
    const fields = signup
      ? ['fixture', 'test@example.invalid', 'fixture-only', 'fixture-only']
      : ['fixture', 'fixture-only']
    for (const [i, value] of fields.entries()) await inputs.nth(i).fill(value)
    if (signup) for (const box of await el('.confirmations input').all()) await box.check()
  }
  const submit = () => hit('.auth-submit')
  const go = async (url) => p.goto(host + url)
  try {
    await go('/')
    await wait('.sample')
    assert.equal(await el('.auth-card').count(), 0)
    assert.equal(await el('footer').count(), 1)
    assert.deepEqual(calls.splice(0).sort(), ['/auth/refresh', '/public/site'])
    await p.reload()
    await wait('.sample')
    assert.equal(await el('.auth-card').count(), 0)
    await shot('guest')
    for (const sel of ['.place', '.meal', '.exercise']) {
      const bounds = await el(sel).boundingBox()
      assert(bounds && bounds.height > 40, sel + ' missing')
    }
    await hit('.sign-in')
    await wait('.auth-card')
    await shot('login')
    await hit('.auth-switch a')
    await wait('.confirmations')
    await shot('register')
    await close()
    await hit('.actions button')
    await wait('.evening')
    await shot('evening')
    await p.evaluate(() => scrollTo(0, 90))
    const y = await p.evaluate(() => scrollY)
    assert(y > 0)
    await hit('.actions a')
    await wait('.auth-card')
    await hit('.auth-switch a')
    await wait('.confirmations')
    const read = el('.line button').first()
    await read.click()
    await wait('.reading')
    await p.keyboard.press('Escape')
    await el('.reading').waitFor({ state: 'hidden' })
    await p.waitForTimeout(200)
    assert(await read.evaluate((e) => document.activeElement === e), 'reading focus')
    await close()
    assert(await el('.actions a').evaluate((e) => document.activeElement === e), 'trigger focus')
    assert.equal(await p.evaluate(() => scrollY), y)
    await wait('.evening')
    assert.deepEqual(calls.sort(), ['/auth/refresh', '/public/site'])
    console.log(width, 'guest calls', calls.join(', '), 'dialog focus and scroll', y)
    for (const [selector, path] of [
      ['.summaries a:first-child', '/workout'],
      ['.summaries .food', '/checkin?section=food'],
      ['.masthead nav button[aria-controls=training-links]', '/workout'],
      [touch ? '[aria-label=我的]' : '.masthead nav .assistant', touch ? '/profile' : '/chat'],
    ]) {
      await hit(selector)
      await wait('.auth-card')
      assert.equal(new URL(p.url()).searchParams.get('redirect'), path)
      await hit('.dismiss')
      await el('.auth-card').waitFor({ state: 'hidden' })
      await p.waitForTimeout(240)
      assert.equal(p.url(), host + '/')
    }
    assert.equal(calls.length, 2)
    await hit('.sign-in')
    await wait('.auth-card')
    await p.goBack()
    await el('.auth-card').waitFor({ state: 'hidden' })
    await p.goForward()
    await wait('.auth-card')
    await wait('.auth-submit')
    assert.equal(new URL(p.url()).search, '')
    await hit('.auth-card [aria-label="显示密码"]')
    assert.equal(await inputs.nth(1).getAttribute('type'), 'text')
    await hit('.auth-card [aria-label="隐藏密码"]')
    assert.equal(await inputs.nth(1).getAttribute('type'), 'password')
    await inputs.first().focus()
    for (const key of ['Shift+Tab', 'Shift+Tab', 'Tab', 'Tab']) {
      await p.keyboard.press(key)
      assert(await p.evaluate(() => !!document.activeElement.closest('.auth-card')), 'focus trap')
    }
    await p.setViewportSize({ width, height: 390 })
    await inputs.nth(1).focus()
    await p.waitForTimeout(300)
    for (const sel of ['.dismiss', '.auth-submit']) {
      await el(sel).scrollIntoViewIfNeeded()
      assert(
        await el(sel).evaluate((e) => {
          const b = e.getBoundingClientRect()
          return e.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2))
        }),
        'keyboard ' + sel,
      )
    }
    await p.setViewportSize({ width, height })
    await close()
    await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
    assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    await hit('.actions a')
    await wait('.auth-submit')
    login = 'bad'
    await fill(false)
    await inputs.nth(1).press('Enter')
    await wait('.auth-card [role=alert]')
    assert((await el('.auth-card [role=alert]').innerText()).includes('密码错误'))
    await hit('.auth-switch a')
    await wait('.confirmations')
    await fill(true)
    await submit()
    await wait('[autocomplete=current-password]')
    assert.equal(await inputs.nth(1).inputValue(), '')
    await fill(false)
    pending = true
    login = 'success'
    const at = calls.length
    await submit()
    await wait('.review')
    assert.deepEqual(calls.slice(at), ['/auth/login'])
    await hit('.review input')
    await hit('.review .el-button--primary')
    await wait('#journal-editor')
    await p.waitForTimeout(600)
    assert.equal(new URL(p.url()).search, '?section=journal')
    const rect = await el('#journal-editor').boundingBox()
    assert(rect.y >= 0 && rect.y < height - 75, 'journal ' + rect.y)
    await hit('[aria-label=我的]')
    await hit('#account-links button')
    await wait('.guest')
    assert.equal(await el('.auth-card').count(), 0)
    for (const invalid of ['https://example.invalid/', '/admin', '/login']) {
      await go('/login?redirect=' + encodeURIComponent(invalid))
      await fill(false)
      await submit()
      await wait('.home .facts')
      assert.equal(p.url(), host + '/home')
      await hit('[aria-label=我的]')
      await hit('#account-links button')
      await wait('.guest')
    }
    delayHome = true
    role = 'USER'
    const slow = p.waitForRequest((r) => r.url().includes('/food/journal/'))
    await go('/home')
    await slow
    await hit('[aria-label=我的]')
    await hit('#account-links button')
    await wait('.guest')
    delayHome = false
    account = 2
    await hit('.sign-in')
    await fill(false)
    await submit()
    await wait('.home .facts')
    await p.waitForTimeout(1000)
    const isolated = async () => assert.doesNotMatch(
      await p.locator('body').textContent(), /上一账号延迟内容|演示账号/,
    )
    await isolated()
    await p.reload()
    await wait('.home .facts')
    await isolated()
    await p.goBack()
    await p.waitForTimeout(400)
    await isolated()
    await go('/home')
    await wait('.home .facts')
    await hit('[aria-label=我的]')
    await hit('#account-links button')
    await wait('.guest')
    if (width === 1440) {
      const deep = '/checkin?section=journal&from=guest#journal-editor'
      await go(deep)
      await wait('.auth-card')
      assert.equal(new URL(p.url()).searchParams.get('redirect'), deep)
      await hit('.auth-switch a')
      await fill(true)
      register = 'wait'
      await submit()
      await wait('.auth-card [role=status]')
      await hit('.auth-switch a')
      assert.equal(await inputs.nth(1).inputValue(), '')
      assert(!(await el('.auth-submit').isDisabled()))
      await hit('.auth-switch a')
      await wait('.auth-card [role=status]')
      await el('.auth-card [role=status]').waitFor({ state: 'hidden' })
      assert.equal(calls.slice(at).filter((k) => k === '/auth/register').length, 1)
      await fill(true)
      register = 'success'
      await submit()
      await wait('[autocomplete=current-password]')
      assert.equal(await inputs.nth(1).inputValue(), '')
      assert.equal(new URL(p.url()).searchParams.get('redirect'), deep)
      login = 'wait'
      await fill(false)
      await submit()
      await wait('.auth-card [role=status]')
      await hit('.auth-switch a')
      await hit('.auth-switch a')
      await wait('.auth-card [role=status]')
      const count = calls.length
      await el('.auth-card [role=status]').waitFor({ state: 'hidden' })
      assert.equal(calls.length, count)
      login = 'success'
      await fill(false)
      await submit()
      await wait('#journal-editor')
      assert.equal(p.url(), host + deep)
      await go('/')
      await wait('.home .facts')
      await p.reload()
      await wait('.home .facts')
      const other = await context.newPage()
      await other.goto(host + '/')
      await other.locator('.home .facts').waitFor()
      await hit('[aria-label=我的]')
      await hit('#account-links button')
      await wait('.guest')
      await other.locator('.guest').waitFor()
      assert.equal(await other.locator('.auth-card,.facts').count(), 0)
      await other.close()
      role = 'USER'
      await go('/')
      await wait('.home .facts')
      expire = true
      await hit('.masthead nav .tab[href="/chat"]')
      await wait('.auth-card')
      assert.equal(await p.getByText('登录已失效，请重新登录').count(), 1)
      assert.equal(await el('.facts,.composer').count(), 0)
      assert.equal(new URL(p.url()).searchParams.get('redirect'), '/chat')
      await close()
      expire = false
      await go('/login?redirect=%2Fhome')
      login = 'admin'
      await fill(false)
      await submit()
      await wait('.admin-layout')
      assert.equal(p.url(), host + '/admin')
      await go('/')
      await wait('.admin-layout')
      await hit('.admin-layout__header button')
      await wait('.guest')
      const start = calls.length
      await go('/legal/terms/2026-12-18')
      await wait('article h2')
      assert.deepEqual(calls.slice(start), ['/public/site'])
      failSite = true
      await go('/register')
      await wait('.confirmations [role=alert]')
      assert(await el('.auth-submit').isDisabled())
      failSite = false
      await hit('.confirmations [role=alert] button')
      await wait('.confirmations input:enabled')
      await fill(true)
      await hit('.draft button')
      assert.equal(await inputs.first().inputValue(), '')
      assert.equal(await el('.confirmations input:checked').count(), 0)
      await close()
      for (const w of [768, 801, 844, 1024]) {
        await p.setViewportSize({ width: w, height: 390 })
        assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        await hit('.sign-in')
        await wait('.auth-submit')
        await close()
      }
    }
    assert.deepEqual(errors, [])
    console.log(width, 'passed')
    return 0
  } catch (e) {
    console.error(width, new URL(p.url()).pathname, errors, e.stack.slice(0, 650))
    return 1
  } finally {
    await context.close()
  }
}
async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, preview: { host: '127.0.0.1', port: 0 } })
  try {
    const browser = await chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
    console.log('Chromium', browser.version())
    try {
      const host = new URL(server.resolvedUrls.local[0]).origin
      const results = await Promise.all(
        [
          [1440, 900],
          [390, 844],
          [360, 800],
        ].map(([w, h]) => check(browser, host, w, h)),
      )
      if (results.some(Boolean)) process.exitCode = 1
    } finally {
      await browser.close()
    }
  } finally {
    server.httpServer.close()
  }
}
run().catch((e) => {
  console.error(e.message)
  process.exitCode = 1
})
