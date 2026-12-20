// Run after npm run build. All API traffic is intercepted, including session bootstrap.

async function check(browser, host, width, height) {
  const { versions, fixtures } = await import('./ui-fixtures.cjs')
  const { default: assert } = await import('node:assert/strict')
  const path = await import('node:path')
  const output = process.env.LEFIT_UI00_SCREENSHOTS || path.resolve(__dirname, '../../docs/ui-acceptance/00')
  const touch = width < 768
  const context = await browser.newContext({
    viewport: { width, height },
    hasTouch: touch,
    isMobile: touch,
    locale: 'zh-CN',
    reducedMotion: 'reduce',
  })
  const p = await context.newPage()
  p.setDefaultTimeout(4500)
  let role = 'USER',
    pending = false,
    health = true,
    photos = false,
    unavailable = [],
    version = '2026-12-18.22'
  const errors = [],
    calls = []
  const problem = (msg) => {
    console.error(width, msg)
    errors.push(msg)
  }
  p.on('pageerror', (e) => problem(e.message))
  p.on('response', (r) => {
    const pathname = new URL(r.url()).pathname
    if (r.status() >= 400 && !(pathname === '/api/v1/auth/refresh' && r.status() === 401 && !role))
      problem(r.status() + ' ' + pathname)
  })
  p.on('console', (msg) => {
    if (['warning', 'error'].includes(msg.type()) && !msg.text().includes('401'))
      problem(msg.text().slice(0, 120))
  })
  p.on('requestfailed', (r) => {
    if (r.failure().errorText !== 'net::ERR_ABORTED') problem(new URL(r.url()).pathname)
  })
  await context.route('**/*', async (r) => {
    const url = new URL(r.request().url())
    if (url.origin !== host) {
      problem('external')
      return r.abort()
    }
    if (!url.pathname.startsWith('/api/')) return r.continue()
    const key = url.pathname.slice('/api/v1'.length)
    calls.push(key)
    let data = fixtures[key]
    if (key === '/auth/refresh') {
      if (!role) return r.fulfill({ status: 401, json: { code: 401 } })
      data = {
        access_token: 'local',
        user: {
          id: 1,
          username: '林川',
          role,
          pending_confirmations: pending ? { privacy: versions.privacy } : undefined,
        },
      }
    } else if (key === '/auth/logout') {
      role = ''
      data = {}
    } else if (r.request().method() !== 'GET') {
      problem('unexpected write ' + key)
      return r.abort()
    } else if (key === '/privacy')
      data = {
        version,
        revision: 1,
        unavailable,
        allowed: { health, photo: photos, vision: photos, ai: false, memory: false },
      }
    else if (key.startsWith('/food/journal/')) {
      await new Promise((resolve) => setTimeout(resolve, 75))
      data = {
        page: { version: 0, body: '', draft: '', theme: 'linen', layers: [], mood: '' },
        sources: [],
      }
    }
    if (!data) {
      problem('unhandled ' + key)
      return r.abort()
    }
    return r.fulfill({ json: { code: 0, data } })
  })
  const shot = async (name) =>
    p.screenshot({ path: path.join(output, name + '.png'), animations: 'disabled' })
  const wait = async (selector) => {
    await p.locator(selector).first().waitFor()
    await p.waitForTimeout(170)
  }
  const layout = async (label) => {
    const overflow = await p.evaluate(() =>
      document.documentElement.scrollWidth > innerWidth
        ? [...document.querySelectorAll('body *')]
            .filter((x) => x.getBoundingClientRect().right > innerWidth + 1)
            .map((x) => x.tagName + '.' + x.className)
            .slice(0, 7)
        : null,
    )
    if (overflow) problem(label + ' overflow ' + overflow)
  }
  const open = async (route, selector) => {
    await p.goto(host + route)
    await wait(selector)
    await layout(route)
  }
  const press = async (l) => {
    if (touch) await l.tap()
    else await l.press('Enter')
  }
  const tab = (name) =>
    p.locator('.masthead').getByText(name, { exact: true }).filter({ visible: true })
  const group = (name) => p.locator('.masthead').getByRole('button', { name, exact: true })
  const home = async () => {
    await press(tab('今日'))
    await wait('.home .facts')
  }
  const checkSection = async (key) => {
    const target = key === 'food' ? 'h2.records' : '.workbench'
    await wait(target)
    assert.equal(
      await p.locator('.tab[aria-current=page]').innerText(),
      key === 'food' ? '饮食' : '手帐',
    )
    const y = (await p.locator(target).boundingBox()).y
    assert.ok(y >= 60 && y < height - 80, key + ' position ' + y)
  }
  try {
    await open('/home', '.home .facts')
    await shot('home-' + width)
    const navSize = await p.locator('.masthead .tab:visible').evaluateAll((elements) =>
      elements.every((el) => {
        const rect = el.getBoundingClientRect()
        return rect.width >= 44 && rect.height >= 44
      }),
    )
    assert.ok(navSize)
    assert.ok((await p.locator('.home input[type=date]').boundingBox()).width >= 140)
    await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
    await layout('125% text')
    await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    if (!touch) {
      await group('训练').focus()
      await p.keyboard.press('Space')
      await p.keyboard.press('Tab')
      assert.ok(
        await p
          .locator('#training-links a')
          .first()
          .evaluate((el) => el === document.activeElement),
      )
      await p.keyboard.press('Escape')
    }
    if (width === 1440) {
      for (const w of [767, 768, 769, 1023, 1024, 1025, 844]) {
        await p.setViewportSize({ width: w, height: w === 844 ? 390 : 900 })
        await layout(w)
        const box = await group('训练').boundingBox()
        assert.equal(box.y < 100, w >= 1024)
        assert.ok(box.height >= 44 && box.width >= 44)
        await press(group('训练'))
        await wait('#training-links')
        await shot('menu-' + w)
        await p.keyboard.press('Escape')
        assert.ok(await group('训练').evaluate((el) => el === document.activeElement))
      }
      await p.setViewportSize({ width, height })
    }
    await p.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
    const end = await p.locator('footer a').last().boundingBox()
    assert.ok(end.y + end.height <= height - (touch ? 65 : 0))
    await shot('footer-' + width)
    await p.evaluate(() => window.scrollTo(0, 0))
    for (const [label, selector] of [
      ['今日训练', '.workout'],
      ['训练周历', '.cycle'],
      ['姿态教练', '.pose-home'],
      ['器械库', '.equipment-page'],
      ['隐私与安全 · 分项授权', '.choices'],
      ['训练档案', '.profile-page'],
      ['长期记忆', '.memory'],
    ]) {
      await press(
        group(['.choices', '.profile-page', '.memory'].includes(selector) ? '我的' : '训练'),
      )
      if (label === '今日训练' || selector === '.choices')
        await shot((label === '今日训练' ? 'training-' : 'account-') + width)
      await press(p.locator('.popover').getByText(label, { exact: true }))
      await wait(selector)
      await layout(label)
      await home()
    }
    await press(tab('AI 助手'))
    await wait('.chat-shell')
    await layout('chat')
    await home()
    await press(tab('饮食'))
    await checkSection('food')
    await layout('food')
    await shot('food-' + width)
    await p.evaluate(() => scrollTo(0, 0))
    await press(tab('饮食'))
    await checkSection('food')
    await open('/checkin/2026-12-01?section=journal', '.workbench')
    await checkSection('journal')
    const field = p.locator('textarea[aria-label="手帐正文"]')
    await shot('journal-' + width)
    await field.fill('本地草稿')
    const count = calls.length
    await press(tab('饮食'))
    await checkSection('food')
    await p.goBack()
    await checkSection('journal')
    await p.goForward()
    await checkSection('food')
    assert.equal(await field.inputValue(), '本地草稿')
    assert.equal(calls.length, count)
    assert.ok(p.url().includes('/checkin/2026-12-01?section=food'))
    const dialog = p.waitForEvent('dialog').then((d) => d.dismiss())
    await p.getByText('← 前一天', { exact: true }).click()
    await dialog
    assert.equal(await field.inputValue(), '本地草稿')
    p.once('dialog', (d) => d.accept())
    await p.reload()
    await checkSection('food')
    assert.equal(await field.inputValue(), '')
    await press(tab('手帐'))
    await checkSection('journal')
    await p.reload()
    await checkSection('journal')
    await open('/checkin', '.workbench')
    assert.equal(await p.evaluate(() => scrollY), 0)
    await p.getByText('手动录入', { exact: true }).click()
    await wait('.el-dialog:visible')
    if (await p.locator('.el-dialog:visible').evaluate((el) => el.scrollWidth > el.clientWidth))
      problem('dialog overflow')
    if (touch) {
      await p.setViewportSize({ width, height: 415 })
      const input = p.locator('.el-dialog:visible input').last()
      await input.focus()
      await input.evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await layout('reduced height')
      assert.ok(
        await input.evaluate((el) => {
          const b = el.getBoundingClientRect()
          return el.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2))
        }),
      )
      await p.setViewportSize({ width, height })
    }
    await p.keyboard.press('Escape')
    await home()
    health = false
    const offset = calls.length
    const other = await context.newPage()
    await other.goto(host + '/legal')
    await other.evaluate(() => localStorage.setItem('lefit-privacy-change', '1'))
    await wait('.home .locked')
    assert.equal(await p.locator('.daily').count(), 0)
    assert.ok(!calls.slice(offset).some((k) => /^\/(daily-state|profile|cycles|workouts|training-plans)/.test(k)))
    await other.close()
    await shot('permissions-' + width)
    await open('/checkin?section=food', '.workbench')
    await open('/checkin/confirm/42', '.permission h1')
    await open('/chat', '.chat-shell')
    assert.ok(!calls.slice(offset).includes('/training-plans'))
    photos = true
    unavailable = ['vision']
    await open('/checkin/confirm/42', '.permission h1')
    unavailable = []
    await open('/checkin/confirm/42', '.confirm-page')
    await p.getByText('开始识别', { exact: true }).waitFor()
    assert.ok(!calls.slice(offset).some((k) => /^\/(workouts|profile|food\/recognitions)/.test(k)))
    photos = false
    health = true
    version = 'old'
    await open('/home', '.permission [role=alert]')
    version = '2026-12-18.22'
    pending = true
    const start = calls.length
    await open('/home', '.review')
    assert.ok(!calls.slice(start).some((k) => k.startsWith('/daily') || k === '/privacy'))
    assert.ok(await p.locator('.review button.el-button--primary').isDisabled())
    await shot('review-' + width)
    await p.locator('.review .line button').click()
    await wait('.reading')
    await layout('terms')
    await p.keyboard.press('Escape')
    await p.locator('.reading').waitFor({ state: 'hidden' })
    await press(group('我的'))
    await press(p.locator('#account-links a[href="/privacy"]'))
    await wait('.choices [data-purpose="health"]')
    assert.ok(await p.locator('.review').isVisible())
    assert.ok(await p.locator('[data-purpose="ai"]').getByText('单独同意并开启').isDisabled())
    pending = false
    await open('/admin', '.lf-error')
    assert.ok(p.url().endsWith('/403'))
    await open('/missing', '.lf-error')
    await open('/home', '.facts')
    await press(group('我的'))
    await press(p.getByText('退出登录', { exact: true }))
    await wait('.guest')
    assert.equal(await p.locator('.auth-card').count(), 0)
    await open('/home', '.auth-card')
    assert.ok(p.url().includes('/login?redirect='))
    await p.getByText('立即注册', { exact: true }).click()
    await wait('.confirmations')
    await layout('register')
    await open('/legal/privacy', 'main')
    role = 'ADMIN'
    await open('/admin', '.admin-layout #rights')
    assert.equal(await p.locator('.lf-theme').count(), 0)
    await shot('admin-' + width)
    await open('/home', '.lf-error')
    assert.ok(p.url().endsWith('/403'))
    console.log(width, 'checks finished', errors.length, 'problems')
    return errors.length
  } catch (e) {
    console.error(
      width,
      new URL(p.url()).pathname,
      e.message.slice(0, 500),
      e.stack.split('\n').find((l) => l.includes('ui-00.cjs')),
    )
    // Avoid capturing failures that may contain a draft.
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
