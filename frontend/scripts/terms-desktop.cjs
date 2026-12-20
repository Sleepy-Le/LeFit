// TestTermsMySQL supplies a loopback Gin server with real MySQL sessions.
async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { default: assert } = await import('node:assert/strict')
  const fs = await import('node:fs')
  const { createServer } = await import('vite')
  const [api, base] = process.argv.slice(2)
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const server = await createServer({
    server: { host: '127.0.0.1', port: 0, hmr: false, proxy: { '/api': { target: api } } },
  })
  await server.listen()
  const host = server.resolvedUrls.local[0]
  const browser = await chromium.launch({
    executablePath: process.env.LEFIT_CHROMIUM,
    args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'],
  })
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 } })
  const p = await ctx.newPage()
  p.setDefaultTimeout(7500)
  const errors = []
  let uploadAttempts = 0
  let external = 0,
    failed = true,
    record = 'full',
    registers = 0
  p.on('pageerror', (e) => errors.push(e.name + ': ' + e.message.slice(0, 100)))
  const out = process.env.LEFIT_TERMS_SCREENSHOTS || '../docs/phase-20'
  fs.mkdirSync(out, { recursive: true })
  const go = (path) => p.goto(host + path)
  const button = (name) => p.getByRole('button', { name, exact: true })
  const boxes = p.locator('.confirmations input')
  const inputs = p.locator('.auth-card .el-input input')
  const password = 'test-account-only'
  const clickAll = async (n) => {
    await boxes.first().waitFor()
    assert.equal(await boxes.count(), n)
    for (let i = 0; i < n; i++) {
      const box = boxes.nth(i)
      assert.equal(await box.isChecked(), false)
      await box.focus()
      await box.press('Space')
    }
  }
  const preview = async () => {
    await p.waitForURL(host)
    await p.getByText('示例预览').waitFor()
    assert.equal(await p.locator('.auth-card').count(),0)
  }
  const login = async (suffix) => {
    if (p.url() === host) await p.locator('.sign-in').click()
    await inputs.first().fill(base + suffix)
    await inputs.nth(1).fill(password)
    await p.locator('.auth-submit').click()
    await p.waitForURL('**/home')
  }
  await ctx.route('**/*', async (r) => {
    const req = r.request()
    if (!req.url().startsWith(host)) {
      if (req.url().startsWith('blob:')) return r.continue()
      external++
      return r.abort()
    }
    const path = new URL(req.url()).pathname
    if (path.includes('/files/') && path.includes('presign')) uploadAttempts++
    if (!path.startsWith('/api/')) return r.continue()
    if (path.endsWith('/public/site')) {
      if (failed) {
        failed = false
        return r.abort()
      }
      const response = await r.fetch()
      const json = await response.json()
      assert.deepEqual(Object.keys(json.data).sort(), [
        'email',
        'icp',
        'operator',
        'public_security_record',
        'versions',
      ])
      if (record === 'hidden') delete json.data.public_security_record
      if (record === 'bad') json.data.public_security_record.url = 'javascript:alert(1)'
      return r.fulfill({ response, json })
    }
    if (path.endsWith('/auth/register') && ++registers === 1) {
      const payload = req.postDataJSON()
      payload.confirmations.terms = 'previous'
      return r.continue({ postData: JSON.stringify(payload) })
    }
    if (
      /^\/api\/v1\/(auth|users|workouts|pose|memories)\//.test(path) ||
      path.startsWith('/api/v1/privacy') ||
      path === '/api/v1/workouts' ||
      path === '/api/v1/memories'
    )
      return r.continue()
    const send = (data) => r.fulfill({ json: { code: 0, data } })
    if (req.method() === 'GET' && path.startsWith('/api/v1/food/')) {
      const { fixtures } = createRequire(__filename)('./ui-fixtures.cjs')
      if (path.includes('/food/journal/'))
        return send({ page: { version: 0, body: '', draft: '', theme: 'linen', layers: [] }, sources: [] })
      const fixture = fixtures[path.slice(7)]
      if (fixture) return send(fixture)
    }
    if (path.endsWith('/cycles')) {
      const slot = { id: 1, scheduled: '2026-12-18', targets: [], state: 'pending', version: 1 }
      return send({
        today: slot.scheduled,
        cycle: { id: 1, plan_id: 1, start_date: slot.scheduled, end_date: '2026-12-24' },
        slots: [slot],
        advice: { 1: { before: slot, after: slot, key: 'fixture', sources: [], reasons: [] } },
        history: [],
      })
    }
    if (path.endsWith('/chat/sessions'))
      return send({ items: [{ id: 1, title: '演示', archived: false }] })
    if (path.endsWith('/messages'))
      return send({
        items: [
          {
            id: 1,
            role: 'assistant',
            content: '',
            status: 'completed',
            intent: 'training_plan',
            plan_id: 1,
            structured: {
              cycle_weeks: 1,
              split_type: '演示',
              progression: '按需调整',
              cautions: [],
              days: [],
            },
            created_at: new Date().toISOString(),
          },
        ],
      })
    if (path.endsWith('/training-plans')) return send({ items: [] })
    if (path.endsWith('/food/recognitions'))
      return send({
        recognition_token: 'fixture',
        expires_in: 600,
        items: [
          {
            item_key: '0',
            name: '演示',
            category: 'food',
            portion_value: 100,
            portion_unit: 'g',
            source_type: 'model_estimate',
            calories_min: 100,
            calories_max: 120,
          },
        ],
        total_calories_min: 100,
        total_calories_max: 120,
        needs_clarification: false,
        assumptions: [],
      })
    if (path.endsWith('/profile')) return send(null)
    if (path.includes('/files/')) return send({ url: '/record.svg' })
    return r.fulfill({ status: 503, json: { code: 9000, message: '测试服务未启用' } })
  })
  async function shot(kind, target, filename = kind) {
    const notice = p.locator('[data-risk="' + kind + '"]').first()
    await notice.waitFor()
    await target.waitFor()
    const link = notice.getByRole('link')
    assert.equal(await link.getAttribute('href'), '/legal/safety')
    await link.focus()
    await p.keyboard.press('Tab')
    await p.keyboard.press('Shift+Tab')
    assert(await link.evaluate((e) => document.activeElement === e))
    await notice.evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await p.waitForTimeout(250)
    const a = await notice.boundingBox(),
      b = await target.boundingBox(),
      v = p.viewportSize()
    assert(
      a.x >= 0 && a.x + a.width <= v.width + 1 && a.y >= 0 && a.y + a.height <= v.height + 1,
      filename + ' notice ' + JSON.stringify(a),
    )
    assert(
      b.x >= 0 && b.x + b.width <= v.width + 1 && b.y + b.height <= v.height + 1,
      filename + ' action ' + JSON.stringify(b),
    )
    assert(
      await target.evaluate((e) => {
        const b = e.getBoundingClientRect()
        return e.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2))
      }),
      filename + ' covered',
    )
    const header = kind === 'photo' ? await p.locator('.checkin-header').boundingBox() : null
    const x = Math.max(0, Math.min(a.x, b.x, header?.x ?? a.x) - 6),
      y = Math.max(0, a.y - 6)
    await p.screenshot({
      scale: 'device',
      mask: [p.locator('.totals strong')],
      maskColor: '#e3e8ef',
      path: out + '/' + filename + '.png',
      clip: {
        x,
        y,
        width:
          Math.min(
            v.width,
            Math.max(a.x + a.width, b.x + b.width, header ? header.x + header.width : 0) + 6,
          ) - x,
        height: Math.min(v.height, Math.max(a.y + a.height, b.y + b.height) + 6) - y,
      },
    })
  }
  try {
    await go('')
    await button('重试加载').click()
    await p.locator('footer img').waitFor()
    await p.locator('footer img').evaluate((e) => e.decode())
    assert.equal(
      await p.locator('footer a[href*="mps"]').getAttribute('href'),
      'https://beian.mps.gov.cn/#/query/webSearch?code=00000000000000',
    )
    assert(
      !(await p.evaluate(() =>
        /access_key|jwt_secret|internal_secret|database_dsn|password_hash/i.test(
          document.body.textContent,
        ),
      )),
    )
    assert(
      await p
        .locator('footer a[href*="miit"]')
        .evaluate(
          (e) => Math.abs(e.getBoundingClientRect().x + e.offsetWidth / 2 - innerWidth / 2) < 2,
        ),
    )
    assert.equal(
      await p.locator('footer a[href*="miit"]').getAttribute('href'),
      'https://beian.miit.gov.cn/',
    )
    assert(await p.locator('footer img').evaluate((e) => e.naturalWidth > 0))
    for (const mode of ['hidden', 'bad']) {
      record = mode
      await p.reload()
      await p.locator('footer a[href*="miit"]').waitFor()
      assert.equal(await p.locator('footer img,footer a[href*="mps"]').count(), 0)
      assert(!/公网安备/.test(await p.locator('footer').innerText()))
    }
    for (const doc of ['terms', 'privacy', 'sensitive', 'ai', 'safety']) {
      await go('legal/' + doc)
      await p.locator('article h2').waitFor()
      await p.reload()
      await p.locator('article section').first().waitFor()
      await go('legal/' + doc + '/2026-12-18')
      await p.getByText(/生效日.*历史快照/).waitFor()
      assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    }
    console.log('public documents x5, snapshots, config failure/retry and safe links passed')
    await go('register')
    await p.locator('footer a[href*="miit"]').waitFor()
    await inputs.nth(0).fill(base + 'web')
    await inputs.nth(1).fill(base + '@web.invalid')
    await inputs.nth(2).fill(password)
    await inputs.nth(3).fill(password)
    await button('查看用户服务协议').click()
    await p.locator('.reading h2').waitFor()
    await p.keyboard.press('Escape')
    await p.locator('.reading').waitFor({ state: 'hidden' })
    assert(await inputs.nth(2).evaluate((e) => !!e.value))
    assert(await p.locator('.auth-submit').isDisabled())
    assert(
      await p.evaluate(
        (pw) =>
          ![
            JSON.stringify(localStorage),
            JSON.stringify(sessionStorage),
            location.href,
            JSON.stringify(history.state),
          ].some((v) => v.includes(pw)),
        password,
      ),
    )
    await go('legal/privacy')
    await p.goBack()
    await inputs.first().waitFor()
    assert.equal(await inputs.first().inputValue(), base + 'web')
    await p.reload()
    await inputs.first().waitFor()
    assert.equal(await inputs.nth(1).inputValue(), base + '@web.invalid')
    assert(!(await inputs.nth(2).inputValue()))
    await inputs.nth(2).fill(password)
    await inputs.nth(3).fill(password)
    await clickAll(3)
    await p.locator('.auth-submit').click()
    await p.getByText(/条款已更新/).waitFor()
    await p.waitForFunction(
      () => document.querySelectorAll('.confirmations input:enabled:not(:checked)').length === 3,
    )
    await clickAll(3)
    await p.locator('.auth-submit').click()
    await p.waitForURL('**/login')
    assert.equal(registers, 2)
    assert(await p.evaluate(() => !sessionStorage.getItem('lefit.register')))
    console.log('draft, close, back, refresh, stale + active keyboard reconfirmation passed')
    await login('old')
    await p.getByText('查看、关闭或删除已有长期记忆').click()
    await button('清空全部').waitFor()
    assert.equal(await button('同意并开启').count(), 0)
    await button('拒绝并退出').click()
    await preview()
    for (const suffix of ['old', 'changed']) {
      await login(suffix)
      await clickAll(suffix === 'old' ? 3 : 1)
      await button('确认并继续').click()
      await p.locator('.review').waitFor({ state: 'hidden' })
      await p.reload()
      await button('我的').click()
      await button('退出登录').click()
      await preview()
    }
    await login('web')
    await p.locator('footer a[href*="miit"]').waitFor()
    console.log('logout, legacy, privacy only and new account passed')
    await createRequire(__filename)('./consent.cjs')(p, host, ['health', 'ai', 'photo', 'vision'])
    for (const [width, height, tag] of [
      [1366, 900, 'desktop'],
      [390, 844, 'narrow'],
      [683, 600, 'zoom'],
    ]) {
      await p.setViewportSize({ width, height })
      if (tag === 'zoom') {
        const cdp = await ctx.newCDPSession(p)
        await cdp.send('Emulation.setDeviceMetricsOverride', {
          width,
          height,
          deviceScaleFactor: 2,
          mobile: false,
        })
        assert.equal(await p.evaluate(() => devicePixelRatio), 2)
      }
      const snap = (k, t, n = k) => shot(k, t, tag + '-' + n)
      await go('workout')
      await snap('training', button('无计划开始'))
      await go('chat')
      await snap('chat', p.locator('.composer textarea'))
      if (tag === 'desktop') {
        const opened = ctx.waitForEvent('page')
        await p.locator('.composer a').press('Enter')
        const article = await opened
        await article.locator('article h2').waitFor()
        assert.equal(new URL(article.url()).pathname, '/legal/safety')
        await article.close()
      }
      await snap('plan', button('采纳计划'))
      await go('cycles')
      await snap('training', button('按当前版本开始'), 'cycle')
      await button('追问 AI').click()
      await p.getByLabel('追问内容').fill('')
      await snap('chat', p.getByLabel('追问内容'), 'ask')
      await button('返回原页').click()
      await go('pose')
      await snap('training', button('开始深蹲训练'), 'pose')
      await button('开始深蹲训练').click()
      await snap('camera', button('开启相机'))
      await button('开启相机').click()
      await button('暂停并关闭相机').waitFor()
      assert.equal(await p.locator('[data-risk=camera]').count(), 0)
      await button('暂停并关闭相机').click()
      await go('checkin?section=food')
      await snap('photo', p.locator('.checkin-header').getByRole('button', { name: '相机拍照', exact: true }))
      await p.locator('.checkin-header input[type=file]').setInputFiles({
        name: 'demo.png',
        mimeType: 'image/png',
        buffer: Buffer.from(
          'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
          'base64',
        ),
      })
      await snap('upload', button('确认上传'))
      await button('取消').click()
      await go('checkin/confirm/11')
      await button('开始识别').click()
      await snap('result', button('确认打卡'))
      console.log(tag, '10 screenshots passed')
    }
    assert.equal(uploadAttempts, 0)
    assert.equal(external, 0)
    assert.deepEqual(errors, [])
    console.log('external attempts=0 page errors=0')
  } catch (e) {
    console.log('failed at', new URL(p.url()).pathname, errors)
    throw e
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e.stack)
  process.exitCode = 1
})
