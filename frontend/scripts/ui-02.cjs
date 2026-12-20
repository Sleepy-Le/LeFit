// Run against the production build. No upstream API, external requests or real identities.
async function check(browser, host, width, height) {
  const { today, fixtures } = await import('./ui-fixtures.cjs')
  const { default: assert } = await import('node:assert/strict')
  const path = await import('node:path')
  const output = process.env.LEFIT_UI02_SCREENSHOTS || path.resolve(__dirname, '../../docs/ui-acceptance/02')
  const touch = width < 768
  const context = await browser.newContext({
    viewport: { width, height },
    isMobile: touch,
    hasTouch: touch,
    locale: 'zh-CN',
    reducedMotion: width === 360 ? 'reduce' : 'no-preference',
  })
  const p = await context.newPage()
  p.setDefaultTimeout(6000)
  const calls = [],
    errors = []
  const prior = (n) => new Date(Date.parse(today) - n * 86400000).toISOString().slice(0, 10)
  const empty = { version: 0, body: '', draft: '', theme: 'linen', mood: '', layers: [] }
  const pages = {
    [today]: empty,
    [prior(1)]: empty,
    [prior(2)]: {
      ...empty,
      version: 2,
      body: '周末把步子放慢了些。走到山坡上，才发现远处有一条小径。'.repeat(18),
    },
  }
  const body = '风吹过树梢，光落在脚边。\n回家做了一盘蔬果沙拉。'
  const images = [41, 42].map((file_id, i) => ({
    file_id,
    id: 'life' + i,
    style: 'original',
    z_index: i,
    x: 0.5,
    y: 0.5,
    scale: 1,
    rotation: 0,
    content: '',
    checkin_id: null,
  }))
  const pauseMessage = '先暂停，核对身体状态和训练限制。'
  let logged = false,
    health = false,
    photo = false,
    rev = 1,
    mode = '',
    fail = '',
    slow = '',
    writes = 0,
    unavailable = false
  let release
  const held = () =>
    new Promise((r) => {
      release = r
    })
  const restricted = /^\/(profile|daily-state|cycles|workouts|training-plans|pose)/
  context.on('weberror', (e) => errors.push(e.error().message))
  context.on('console', (m) => {
    if (
      ['warning', 'error'].includes(m.type()) &&
      !/Failed to load resource.*(401|503)/.test(m.text())
    )
      errors.push(m.text().slice(0, 100))
  })
  context.on('requestfailed', (r) => {
    if (r.failure().errorText !== 'net::ERR_ABORTED')
      errors.push('network ' + r.failure().errorText)
  })
  await context.route('**/*', async (r) => {
    const req = r.request(),
      url = new URL(req.url())
    if (url.origin !== host) {
      errors.push('external')
      return r.abort()
    }
    if (url.pathname.startsWith('/test-images/'))
      return r.fulfill({
        path: path.join(
          __dirname,
          'fixtures',
          url.pathname.endsWith('41') ? 'woods.jpg' : 'meal.jpg',
        ),
        contentType: 'image/jpeg',
      })
    if (!url.pathname.startsWith('/api/')) return r.continue()
    const key = url.pathname.slice('/api/v1'.length)
    const ok = (data) => r.fulfill({ json: { code: 0, data } })
    const fault = (status) =>
      r.fulfill({ status, json: { code: status, message: '暂时无法读取，请重试' } })
    calls.push(key)
    if (key === '/public/site') return ok(fixtures[key])
    if (key === '/auth/login') logged = true
    if (key === '/auth/login' || key === '/auth/refresh')
      return logged
        ? ok({ user: { id: 7, role: 'USER', username: '小禾' }, access_token: 'fixture' })
        : fault(401)
    if (key === '/auth/logout') {
      logged = false
      return ok({})
    }
    if (!logged || ((!health || unavailable) && restricted.test(key))) errors.push('denied ' + key)
    if (key === fail) {
      fail = ''
      return fault(503)
    }
    if (key === '/privacy') {
      if (req.method() === 'POST') {
        const { purpose, action } = req.postDataJSON()
        assert.equal(purpose, 'health')
        health = action === 'grant'
        rev++
      }
      return ok({
        version: '2026-12-18.22',
        revision: rev,
        allowed: { health, photo, vision: false, ai: false, memory: false },
        unavailable: unavailable ? ['health'] : [],
      })
    }
    if (key.startsWith('/food/journal/')) {
      const date = key.split('/').pop()
      if (req.method() === 'PUT') {
        assert.equal(date, today)
        assert.equal(req.postDataJSON().body, '试写一行')
        writes++
        pages[date] = { ...req.postDataJSON(), version: 1 }
        return ok({ version: 1, page_id: 88 })
      }
      const page = pages[date]
      if (slow === date) {
        slow = ''
        await held()
      }
      return ok({ page, page_id: page.version ? 88 : undefined, sources: [] })
    }
    if (req.method() !== 'GET') errors.push('unexpected write ' + key)
    if (key.startsWith('/files/')) return ok({ url: host + '/test-images/' + key.split('/')[2] })
    if (key.startsWith('/daily-state/')) {
      const state = structuredClone(fixtures['/daily-state/' + today])
      state.date = key.split('/').pop()
      Object.assign(state.survey, { soreness: null, fatigue: null, sleep_hours: null })
      if (mode === 'safety')
        Object.assign(state.decision, {
          state: 'pause',
          reasons: [pauseMessage],
          allowed_actions: ['confirm_limits'],
        })
      if (state.date === today && photo)
        Object.assign(state.day.nutrition, { entries: 2, kcal_min: 1260, kcal_max: 1260 })
      return ok(state)
    }
    if (key === '/food/summary') {
      const date = url.searchParams.get('date')
      return ok({
        ...fixtures[key],
        date,
        ...(photo && date === today
          ? {
              nutrition_status: 'complete',
              calories_known: true,
              checkin_count: 2,
              total_calories_min: 1260,
              total_calories_max: mode === 'range' ? 1480 : 1260,
              calorie_target_kcal: health ? 1950 : null,
            }
          : {}),
      })
    }
    if (key === '/profile' && photo) {
      if (slow === key) {
        slow = ''
        await held()
      }
      return ok({ profile: {} })
    }
    if (key === '/cycles' && photo)
      return ok({
        ...fixtures[key],
        cycle: { minutes: 40, start_date: today },
        slots: [
          {
            scheduled: today,
            id: 4,
            focus: '全身力量训练',
            state: 'pending',
            targets: [{}, {}, {}, {}, {}],
          },
        ],
      })
    if (key === '/workouts' && ['paused', 'safety'].includes(mode))
      return ok({
        ...fixtures[key],
        current: { id: 8, title: '全身力量训练', status: 'paused', completed_sets: 3 },
      })
    if (key in fixtures) return ok(fixtures[key])
    errors.push('missing ' + key)
    return fault(503)
  })
  const el = (s) => p.locator(s)
  const wait = (s) => el(s).first().waitFor()
  const hit = async (s) => (touch ? el(s).tap() : el(s).click())
  const byText = (t) => p.getByText(t, { exact: true }).first()
  const focus = () => p.evaluate(() => window.dispatchEvent(new Event('focus')))
  const layout = async () =>
    assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'overflow')
  const shot = async (name) => {
    await p.evaluate(() => window.scrollTo(0, 0))
    await p.waitForTimeout(240)
    await layout()
    assert.equal(await el('.sample,.guest,.auth-card').count(), 0)
    assert(!(await p.locator('body').innerText()).includes('隐藏的草稿'))
    const box = await el('.write').boundingBox()
    assert(box.height >= 44 && box.y + box.height < height - (touch ? 66 : 0))
    await p.screenshot({
      path: path.join(output, name + '-' + width + '.png'),
      animations: 'disabled',
    })
  }
  const select = async (date) => {
    await el('.dates input').fill(date)
    await p.waitForURL('**/home?date=' + date)
    await el('.dates input').blur()
    if (touch) await hit('.welcome h1')
  }
  const waitForHeld = async () => {
    for (let i = 0; slow && i < 100; i++) await p.waitForTimeout(20)
    assert(!slow, 'expected delayed journal read')
  }
  const mark = () => calls.length
  const log = (name, i) =>
    console.log(
      width,
      name,
      [
        ...new Set(
          calls
            .slice(i)
            .map((x) =>
              x.replace(/\/\d{4}-\d\d-\d\d$/, '/:date').replace(/\/\d+\/url$/, '/:id/url'),
            ),
        ),
      ].join(' '),
    )
  try {
    await p.goto(host + '/')
    await hit('.sample button')
    await wait('.evening')
    await hit('.sign-in')
    const inputs = el('.auth-card .el-input input')
    await inputs.first().fill('synthetic')
    await inputs.nth(1).fill('test-only')
    const initial = mark()
    fail = '/privacy'
    await hit('.auth-submit')
    await wait('.permission [role=alert]')
    assert.equal(await el('.sample,.guest,.home').count(), 0)
    assert.deepEqual(calls.slice(initial), ['/auth/login', '/privacy'])
    await hit('.permission button')
    await wait('.locked')
    await wait('.excerpt')
    await shot('new')
    log('new', initial)
    await hit('.write')
    const editor = p.getByLabel('手帐正文')
    await editor.fill('试写一行')
    await byText('保存手帐').click()
    await byText('已保存 · v1').waitFor()
    await p.goBack()
    await byText('试写一行').waitFor()
    await hit('.intake .add')
    await wait('h2.records')
    await byText('手动录入').click()
    await wait('.el-dialog:visible input')
    await p.keyboard.press('Escape')
    await p.goBack()
    await wait('.locked')
    assert(!calls.slice(initial).some((k) => restricted.test(k)))
    const second = await context.newPage()
    await second.goto(host + '/privacy')
    const decide = async (text) => {
      await second.locator('[data-purpose=health]').getByText(text, { exact: true }).click()
      await second.locator('.choices > button:enabled').waitFor()
    }
    const granted = mark()
    await decide('单独同意并开启')
    await wait('.training-link')
    await shot('allowed')
    log('granted', granted)
    assert(calls.slice(granted).some((k) => restricted.test(k)))
    photo = true
    pages[today] = { ...empty, version: 2, body, draft: '隐藏的草稿', layers: images }
    await p.reload()
    await wait('.training-link')
    await wait('.ring')
    await p.waitForFunction(
      () =>
        document.querySelectorAll('.paper img').length === 2 &&
        [...document.querySelectorAll('.paper img')].every((img) => img.naturalWidth > 0),
    )
    await shot('home')
    await select(prior(1))
    await byText('写第一笔').waitFor()
    await shot('empty')
    await select(prior(2))
    await wait('.excerpt')
    await shot('long')
    assert(await el('.excerpt').evaluate((e) => e.scrollHeight > e.clientHeight))
    await hit('.actions a:last-child')
    await wait('#journal-calendar')
    const cal = await el('#journal-calendar').boundingBox()
    assert(cal.y >= 60 && cal.y < height - 80, 'calendar ' + cal.y)
    await p.goBack()
    await wait('.excerpt')
    slow = prior(1)
    await select(prior(1))
    await waitForHeld()
    await hit('.dates a')
    await wait('.training-link')
    release()
    await p.waitForTimeout(180)
    assert.equal((await el('.excerpt').textContent()).trim(), body)
    mode = 'paused'
    await focus()
    await wait('.training-link[href="/workout/8"]')
    await shot('paused')
    mode = 'safety'
    await focus()
    await wait('.caution')
    await shot('safety')
    assert.equal(await el('.training-link').count(), 0)
    await el('.caution').press('Enter')
    assert(await el('#status').evaluate((e) => e === document.activeElement))
    await byText('填写状态（可跳过）').click()
    const sleep = p.getByLabel(/昨晚睡眠/)
    await sleep.fill('7.5')
    const beforeFocus = mark()
    await focus()
    assert.equal(await sleep.inputValue(), '7.5')
    assert(!calls.slice(beforeFocus).some((k) => k.startsWith('/daily-state')))
    await byText('跳过本次填写').click()
    mode = 'range'
    for (const [key, retry, ok] of [
      ['/daily-state/' + today, '重试每日状态', '.training-link'],
      ['/food/journal/' + today, '重试手帐', '.excerpt'],
      ['/food/summary', '重试饮食', '.intake strong'],
      ['/profile', '重新核对', '.training-link'],
      ['/files/41/url', '重新加载照片', '.paper img'],
    ]) {
      fail = key
      await focus()
      await byText(retry).waitFor()
      if (!key.includes('journal')) await wait('.excerpt')
      await byText(retry).click()
      await wait(ok)
    }
    await p.getByText('1,260–1,480').waitFor()
    assert.equal(await el('.ring').count(), 0)
    pages[today] = { ...pages[today], layers: images.slice(0, 1) }
    await focus()
    await wait('.paper img')
    assert.equal(await el('.breakfast').count(), 0)
    await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
    await layout()
    await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    if (width === 1440) {
      for (const w of [768, 801, 844, 1024]) {
        await p.setViewportSize({ width: w, height: 390 })
        await layout()
      }
      await p.setViewportSize({ width, height })
    }
    slow = '/profile'
    await focus()
    await waitForHeld()
    const revoked = mark()
    await decide('撤回')
    await wait('.locked')
    release()
    await wait('.paper img')
    await shot('withdrawn')
    log('withdrawn', revoked)
    assert(!calls.slice(revoked).some((k) => restricted.test(k)))
    assert.equal(await el('.daily,.ring,.training-link').count(), 0)
    await hit('.write')
    await editor.waitFor()
    assert.equal(await editor.inputValue(), body)
    await byText('手动录入').click()
    await wait('.el-dialog:visible input')
    await p.keyboard.press('Escape')
    assert(!calls.slice(revoked).some((k) => restricted.test(k)))
    await p.goBack()
    await wait('.locked')
    await second.close()
    health = unavailable = true
    await p.reload()
    await wait('.locked')
    await byText('健康与训练记录暂不可用').waitFor()
    await wait('.paper img')
    slow = today
    await focus()
    await waitForHeld()
    await hit('[aria-label="我的"]')
    await byText('退出登录').click()
    await wait('.guest')
    release()
    await p.waitForTimeout(220)
    assert.equal(await el('.home,.file-image,.facts').count(), 0)
    assert(!(await el('body').innerText()).includes('风吹过树梢'))
    assert.equal(writes, 1)
    assert.deepEqual(errors, [])
    console.log(width, 'passed, unexpected errors:', errors.length)
  } catch (e) {
    console.error(width, new URL(p.url()).pathname, errors, e.stack.slice(0, 580))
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
