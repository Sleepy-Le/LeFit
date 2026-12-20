async function check(browser, host, width, height) {
  const { default: assert } = await import('node:assert/strict')
  const path = await import('node:path')
  const { fixtures, versions } = await import('./ui-fixtures.cjs')
  const ctx = await browser.newContext({
    viewport: { width, height },
    hasTouch: width < 768,
    isMobile: width < 768,
    locale: 'zh-CN',
    reducedMotion: 'reduce',
  })
  const p = await ctx.newPage()
  p.setDefaultTimeout(4800)
  let pending = false,
    actions = 0,
    saves = 0,
    accept = false,
    restricted = 0
  const issues = []
  const allowed = { health: true, ai: false, memory: false, vision: false, photo: false }
  const profile = {
    gender: 'female',
    birth_year: 2000,
    height_cm: 165,
    current_weight_kg: 58,
    experience_level: 'beginner',
    goal: 'maintain',
    weekly_training_days: 3,
    session_duration_min: 45,
    available_equipment: [],
    sticker_style: 'pixel',
    injury_status: 'unconfirmed',
  }
  ctx.on('weberror', () => issues.push('pageerror'))
  ctx.on('console', (m) => {
    if (['warning', 'error'].includes(m.type()) && !/Failed to load resource.*429/.test(m.text()))
      issues.push(m.type() + m.text().slice(0, 35))
  })
  ctx.on('requestfailed', (r) => {
    if (!r.failure().errorText.includes('ABORTED')) issues.push('network')
  })
  await ctx.route('**/*', (r) => {
    const req = r.request(),
      url = new URL(req.url())
    if (url.origin !== host) {
      issues.push('external')
      return r.abort()
    }
    if (!url.pathname.startsWith('/api/')) return r.continue()
    const key = url.pathname.slice(7)
    const ok = (data) => r.fulfill({ json: { code: 0, data } })
    if (key === '/auth/refresh')
      return ok({
        user: {
          id: 7,
          username: '测试用户',
          role: 'USER',
          pending_confirmations: pending ? { privacy: versions.privacy } : undefined,
        },
        access_token: 'fixture',
      })
    if (key === '/privacy')
      return ok({ version: '2026-12-18.22', revision: 3, allowed, unavailable: ['vision'] })
    if (key === '/privacy/history')
      return ok([
        {
          id: 3,
          version: '2026-12-18.22',
          action: 'deny',
          purpose: 'ai',
          decided_at: '2026-12-19T12:00:00Z',
        },
      ])
    if (key === '/rights/actions') {
      actions++
      return r.fulfill({ status: 429, headers: { 'Retry-After': '2' }, json: { code: 4008 } })
    }
    if ((pending || !allowed.health) && /^\/(profile|pose|workouts|training-plans)/.test(key))
      restricted++
    if (key === '/profile') {
      if (req.method() === 'PUT') {
        saves++
        Object.assign(profile, req.postDataJSON())
      }
      return ok({ profile })
    }
    if (!(key in fixtures)) issues.push('unexpected ' + key)
    return ok(fixtures[key])
  })
  p.on('dialog', (d) => (accept ? d.accept() : d.dismiss()))
  async function shot(name) {
    await p.waitForTimeout(250)
    assert(
      await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      'overflow ' + name,
    )
    await p.screenshot({
      path: path.resolve(__dirname, '../../docs/ui-acceptance/07/' + name + '-' + width + '.png'),
      animations: 'disabled',
    })
  }
  const btn = (name) => p.getByRole('button', { name, exact: true })
  try {
    await p.goto(host + '/profile')
    await p.locator('.summary-grid').waitFor()
    await shot('profile')
    await btn('编辑档案').click()
    await p.locator('.profile-form').waitFor()
    await shot('edit')
    const year = p.locator('.profile-form input[type=number]').first()
    await year.fill('1999')
    await year.blur()
    const warning = p.waitForEvent('dialog')
    await btn('取消').click()
    assert.equal((await warning).type(), 'confirm')
    await p.waitForURL('**/profile/edit')
    assert(p.url().endsWith('/profile/edit'))
    await btn('保存档案').click()
    await p.locator('.summary-grid').waitFor()
    assert.equal(saves, 1)
    assert.equal(profile.birth_year, 1999)
    const second = await ctx.newPage()
    await second.goto(host + '/privacy')
    await second.locator('[data-purpose=health]').waitFor()
    allowed.health = false
    await second.evaluate(() => localStorage.setItem('lefit-privacy-change', 'test'))
    await p.locator('.permission h1').waitFor()
    await second.close()
    if (width < 768) await btn('我的').tap()
    else await btn('我的').press('Enter')
    await p.locator('#account-links a[href="/privacy"]').click()
    await p.getByText('已拒绝', { exact: true }).waitFor()
    await p.getByText('服务不可用', { exact: true }).waitFor()
    assert(await p.locator('[data-purpose=memory] .grant').isDisabled())
    await p.locator('.el-message').waitFor({ state: 'hidden' })
    await shot('privacy')
    await p.getByRole('link', { name: '数据管理', exact: true }).click()
    await shot('rights')
    await p.getByRole('link', { name: '投诉与申请', exact: true }).click()
    await shot('tickets')
    if (width === 360) {
      await p.setViewportSize({ width: 844, height: 390 })
      assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      await p.setViewportSize({ width, height: 430 })
      await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
      assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    }
    await p.goto(host + '/privacy?ref=demo-07#tickets')
    await btn('填入编号').waitFor()
    const body = p.getByLabel('申请说明')
    assert.equal(await body.inputValue(), '')
    await btn('填入编号').click()
    assert.match(await body.inputValue(), /demo-07/)
    await p.getByLabel('操作', { exact: true }).selectOption('close')
    await p.locator('.danger').waitFor()
    const password = p.getByLabel('当前密码')
    await password.fill('fixture')
    await password.press('Enter')
    assert.equal(actions, 0)
    assert.equal(await password.inputValue(), '')
    await btn('取消').click()
    accept = true
    await password.fill('fixture')
    await password.press('Enter')
    await p.locator('#rights [role=status]').waitFor()
    assert(await btn('申请导出').isDisabled())
    await p.locator('#rights [role=status]').waitFor({ state: 'hidden' })
    assert.equal(actions, 1)
    assert(await btn('申请导出').isEnabled())
    await p.setViewportSize({ width, height })
    await p.goto(host + '/memories')
    await p.locator('.memory .list').waitFor()
    await shot('memory')
    pending = true
    await p.goto(host + '/privacy')
    await p.locator('.review').waitFor()
    assert(await p.locator('[data-purpose=health] .grant').isDisabled())
    await p.goto(host + '/memories')
    await p.locator('.memory .list').waitFor()
    assert.equal(await p.locator('.memory form').count(), 0)
    await p.goto(host + '/profile')
    await p.locator('.review').waitFor()
    assert.equal(restricted, 0)
    assert.deepEqual(issues, [])
    console.log('PASS', width)
  } catch (e) {
    console.error(
      width,
      e.message.split('\n')[0],
      e.stack.split('\n').find((line) => line.includes('ui-07.cjs')),
      issues,
    )
    return 1
  } finally {
    await ctx.close()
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
