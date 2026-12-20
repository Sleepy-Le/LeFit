// Built app with isolated fixtures. Intercept even the SDK object PUT before network access.
const load = process.getBuiltinModule('node:module').createRequire(__filename)
const assert = load('node:assert/strict')
const path = load('node:path')
const { chromium } = load('playwright')
const { fixtures, today, versions } = load('./ui-fixtures.cjs')
const out = path.resolve(__dirname, '../../docs/ui-acceptance/03')
const fixture = (name) => path.join(__dirname, 'fixtures', name + '.jpg')
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

async function check(browser, host, width, height) {
  const mobile = width < 768
  const ctx = await browser.newContext({
    viewport: { width, height },
    isMobile: mobile,
    hasTouch: mobile,
    locale: 'zh-CN',
    reducedMotion: width === 360 ? 'reduce' : 'no-preference',
  })
  const errors = [],
    uploads = [],
    records = [],
    calls = []
  let signed = false,
    pending = true,
    conflict = false,
    vision = 0,
    writes = 0,
    puts = 0,
    manual = 0,
    confirmed = 0,
    complete = false
  const allowed = { photo: false, ai: false, health: false, vision: false, memory: false }
  const empty = { version: 0, theme: 'linen', mood: '', body: '', layers: [], draft: '' }
  let page = empty
  const sample = (n) => ({
    item_key: 'a',
    name: '蔬菜沙拉',
    category: 'food',
    portion_unit: 'g',
    portion_value: n,
    confidence: null,
    basis: '按照片中的配菜和分量估算',
    calories_min: n,
    calories_max: n * 1.2,
    protein_g_min: 3,
    protein_g_max: 5,
    carbs_g_min: 15,
    carbs_g_max: 20,
    fat_g_min: 6,
    fat_g_max: 8,
  })
  ctx.on('weberror', (e) => errors.push(e.error().name))
  ctx.on('console', (m) => {
    if (
      ['error', 'warning'].includes(m.type()) &&
      !m.text().includes('refreshSTSToken') &&
      !/Failed to load resource.*(401|409|503)/.test(m.text())
    )
      errors.push(m.text().slice(0, 70))
  })
  ctx.on('requestfailed', (r) => {
    if (r.failure().errorText !== 'net::ERR_ABORTED') errors.push(r.failure().errorText)
  })
  await ctx.route('**/*', async (r) => {
    const q = r.request(),
      u = new URL(q.url()),
      method = q.method()
    if (u.hostname === 'lefit-test.oss-ui03.aliyuncs.com') {
      if (method === 'PUT') puts++
      else if (method !== 'POST') errors.push('unexpected object method')
      return r.fulfill({
        status: 200,
        headers: {
          'Access-Control-Allow-Origin': host,
          'Access-Control-Expose-Headers': 'ETag',
          ETag: '"local"',
        },
        contentType: 'application/xml',
        body:
          method === 'PUT'
            ? ''
            : u.searchParams.has('uploads')
              ? '<InitiateMultipartUploadResult><UploadId>local</UploadId></InitiateMultipartUploadResult>'
              : '<CompleteMultipartUploadResult><ETag>local</ETag></CompleteMultipartUploadResult>',
      })
    }
    if (u.origin !== host) {
      errors.push('external')
      return r.abort()
    }
    if (u.pathname.startsWith('/test-images/'))
      return r.fulfill({
        path: fixture(u.pathname.endsWith('41') ? 'woods' : 'meal'),
        contentType: 'image/jpeg',
      })
    if (!u.pathname.startsWith('/api/')) return r.continue()
    const key = u.pathname.slice('/api/v1'.length)
    calls.push(key)
    const ok = (data) => r.fulfill({ json: { code: 0, data } })
    const fail = (status, error_key, message = '识别服务暂时不可用') =>
      r.fulfill({ status, json: { code: status, error_key, message } })
    if (key === '/public/site') return ok(fixtures[key])
    if (key === '/auth/login') signed = true
    if (key === '/auth/login' || key === '/auth/refresh')
      return signed
        ? ok({
            access_token: 'fixture',
            user: {
              id: 1,
              username: '小禾',
              role: 'USER',
              pending_confirmations: pending ? { privacy: versions.privacy } : undefined,
            },
          })
        : fail(401)
    if (key === '/users/me/confirmations') {
      pending = false
      return ok({})
    }
    if (!signed || pending) errors.push('premature data')
    if (key === '/privacy') return ok({ version: '2026-12-18.22', revision: 1, allowed })
    if (key === '/food/journal')
      return ok({
        items: page.version ? [{ date: today, cover_file_id: 41, mood: page.mood }] : [],
      })
    if (key.endsWith('/polish')) {
      if (!allowed.ai) errors.push('AI denied')
      await sleep(400)
      return ok({ draft: '林间小路，有风和阳光。', reference: 'journal-sample', reused: false })
    }
    if (key.startsWith('/food/journal/')) {
      if (method === 'PUT') {
        writes++
        if (conflict) return fail(409, 'JOURNAL_CONFLICT', '该日手帐已更新')
        const sent = q.postDataJSON()
        if (sent.version !== page.version || !key.endsWith(today)) errors.push('version/date')
        await sleep(160)
        page = { ...sent, version: sent.version + 1 }
        return ok({ page_id: 15, version: page.version })
      }
      return ok({
        page_id: page.version && key.endsWith(today) ? 15 : 0,
        page: key.endsWith(today) ? page : empty,
        sources: [],
      })
    }
    if (key === '/files/presign') {
      const { purpose, filename } = q.postDataJSON()
      if (
        !allowed.photo ||
        filename !== 'photo.jpg' ||
        (purpose === 'food_image' && !allowed.vision)
      )
        errors.push('upload gate')
      uploads.push(purpose)
      const id = 40 + uploads.length
      return ok({
        file_id: id,
        object_key: 'image' + id,
        endpoint: 'https://oss-ui03.aliyuncs.com',
        bucket: 'lefit-test',
        access_key_id: 'test',
        access_key_secret: 'test',
        security_token: 'test',
      })
    }
    if (key.endsWith('/confirm')) return ok({ file_id: Number(key.split('/')[2]) })
    if (key.startsWith('/files/')) return ok({ url: host + '/test-images/' + key.split('/')[2] })
    if (key === '/food/stickers') {
      if (!allowed.photo) errors.push('sticker denied')
      return ok({ sticker: { file_id: q.postDataJSON().original_file_id, status: 'ready' } })
    }
    if (key.startsWith('/food/recognitions')) {
      const data = q.postDataJSON()
      if (!allowed.photo || !allowed.vision || data.file_id === 41) errors.push('vision denied')
      if (++vision === 1) return fail(503, 'UNAVAILABLE')
      const item = sample(data.items?.[0]?.portion_value ?? 100)
      return ok({
        ...item,
        items: [item],
        recognition_token: 'sample',
        reference: 'sample',
        expires_in: 600,
        needs_clarification: false,
        assumptions: [],
        total_calories_min: item.calories_min,
        total_calories_max: item.calories_max,
      })
    }
    if (key === '/food/checkins' && method === 'GET') return ok({ items: records })
    if (key === '/food/checkins/manual' || key === '/food/checkins') {
      const body = q.postDataJSON(),
        isManual = key.endsWith('manual')
      if (isManual) manual++
      else {
        confirmed++
        if (!body.reviewed) errors.push('unchecked')
      }
      const row = isManual ? body.items[0] : sample(body.items[0].portion_value)
      const record = {
        id: records.length + 1,
        checkin_date: today,
        meal: body.meal,
        occurred_at: body.occurred_at,
        items: [{ ...row, id: 1, source: isManual ? 'manual' : 'recognition' }],
        original_file_id: isManual ? null : 42,
        total_calories_min: row.calories_min,
        total_calories_max: row.calories_max,
      }
      await sleep(170)
      records.push(record)
      return ok({ checkin: record })
    }
    if (key === '/food/summary' && records.length) {
      const total = (k) => records.reduce((n, r) => n + r[k], 0)
      return ok({
        ...fixtures[key],
        checkin_count: records.length,
        calories_known: true,
        total_calories_min: total('total_calories_min'),
        total_calories_max: total('total_calories_max'),
        nutrition_status: 'partial',
        streak_days: 1,
      })
    }
    if (key.startsWith('/daily-state/')) {
      if (!allowed.health) errors.push('daily denied')
      const result = structuredClone(fixtures[key])
      Object.assign(result.day.nutrition, { available: true, entries: records.length })
      if (method === 'PUT') complete = q.postDataJSON().diet_complete
      Object.assign(result.survey, {
        soreness: null,
        fatigue: null,
        sleep_hours: null,
        diet_complete: complete,
      })
      return ok(result)
    }
    if (method === 'GET' && key in fixtures) return ok(fixtures[key])
    errors.push('unmatched ' + key)
    return fail(404)
  })
  const p = await ctx.newPage()
  p.setDefaultTimeout(6500)
  const el = (s) => p.locator(s),
    field = (name) => p.getByLabel(name, { exact: true }),
    button = (name) => p.getByRole('button', { name, exact: true })
  const hit = (l) => (mobile ? l.tap() : l.click())
  const click = (name) => hit(button(name))
  const visible = async (l) =>
    assert(
      await l.evaluate((e) => {
        const b = e.getBoundingClientRect()
        return e.contains(document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2))
      }),
      'covered ' + l,
    )
  const fit = async () =>
    assert(
      await p.evaluate(
        () =>
          document.documentElement.scrollWidth <= innerWidth &&
          [...document.querySelectorAll('.day-dialog,.day-dialog .el-dialog__body')].every(
            (e) => e.scrollWidth <= e.clientWidth + 1,
          ),
      ),
      'horizontal overflow',
    )
  const shot = async (name) => {
    await p.waitForTimeout(430)
    await fit()
    await p.screenshot({
      path: path.join(out, name + '-' + width + '.png'),
      animations: 'disabled',
    })
  }
  const save = async (n) => {
    await button('保存手帐').evaluate((b) => {
      b.click()
      b.click()
    })
    await p.getByText('已保存 · v' + n, { exact: true }).waitFor()
    assert.equal(writes, n)
  }
  const update = async (change) => {
    Object.assign(allowed, change)
    const response = p.waitForResponse((r) => r.url().endsWith('/privacy'))
    const tab = await ctx.newPage()
    await tab.goto(host + '/test-images/41')
    await tab.evaluate(() => localStorage.setItem('lefit-privacy-change', String(Date.now())))
    await response
    await tab.close()
  }
  const login = async (selector) => {
    await hit(el(selector))
    const inputs = el('.auth-card input')
    await inputs.first().fill('synthetic')
    await inputs.nth(1).fill('test-only')
    await hit(el('.auth-submit'))
    if (pending) {
      await hit(el('.review input'))
      await hit(el('.review .el-button--primary'))
    }
  }
  const upload = async (selector, name) => {
    await el(selector + ' input[type=file]').setInputFiles(fixture(name))
    await button('确认上传').waitFor()
    await shot(name === 'woods' ? 'photo' : 'meal')
    await visible(button('确认上传'))
    await click('确认上传')
  }
  try {
    await p.goto(host)
    await hit(el('.sample button'))
    await el('.evening').waitFor()
    await hit(el('.actions a'))
    await hit(el('.dismiss'))
    await el('.evening').waitFor()
    await login('.actions a')
    const body = field('手帐正文')
    await body.waitFor()
    await visible(body)
    assert.equal(await body.inputValue(), '')
    assert.equal(await el('.layer').count(), 0)
    assert.equal(writes, 0)
    assert.equal(await el('.checkin-header input[type=file],details summary').count(), 0)
    const before = await el('.summary').innerText()
    await body.fill('沿着小路走进树林，阳光落在树梢。\n今天走得慢，也看得更仔细。')
    await field('心情').selectOption('平静')
    await field('纸张').selectOption('mint')
    await field('纸张').selectOption('linen')
    p.once('dialog', (d) => d.dismiss())
    await click('← 前一天')
    await p.setViewportSize({ width: 844, height: 390 })
    await fit()
    await p.setViewportSize({ width, height })
    assert((await body.inputValue()).startsWith('沿着小路'))
    assert.equal(await el('.workbench input[type=file]').count(), 0)
    await update({ photo: true })
    await upload('.workbench', 'woods')
    const layer = el('.layer').first()
    await layer.waitFor()
    await field('贴纸风格').selectOption('original')
    await el('.sheet .paper').evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await sleep(430)
    const box = await layer.boundingBox(),
      rect = await el('.sheet .paper').boundingBox()
    const x = box.x + box.width * 0.37,
      y = box.y + box.height * 0.4,
      dx = rect.width * 0.18,
      dy = rect.height * 0.19
    if (mobile) {
      const session = await ctx.newCDPSession(p)
      for (const [type, touchPoints] of [
        ['touchStart', [{ x, y }]],
        ['touchMove', [{ x: x + dx, y: y + dy }]],
        ['touchEnd', []],
      ])
        await session.send('Input.dispatchTouchEvent', { type, touchPoints })
    } else {
      await p.mouse.move(x, y)
      await p.mouse.down()
      await p.mouse.move(x + dx, y + dy)
      await p.mouse.up()
    }
    await sleep(180)
    await button('向右移动').press('Enter')
    await sleep(160)
    await layer.press('ArrowLeft')
    await sleep(120)
    for (const [key, n] of [
      ['缩放', 2.35],
      ['旋转', -5],
    ])
      await field(key).evaluate((e, n) => {
        e.value = n
        e.dispatchEvent(new Event('input'))
        e.dispatchEvent(new Event('change'))
      }, n)
    await click('＋ 文字')
    await field('图层文字').fill('林间散步')
    await click('置底')
    assert.equal(await el('.layer.words').evaluate((e) => e.style.zIndex), '0')
    await click('置顶')
    await click('移出画布')
    await click('撤销')
    assert.equal(await el('.layer').count(), 2)
    await click('重做')
    await save(1)
    const original = structuredClone(page.layers)
    assert(Math.abs(original[0].x - 0.43) < 0.005 && Math.abs(original[0].y - 0.49) < 0.005, 'drag')
    assert.equal(original[0].rotation, -5)
    assert.equal(original[0].scale, 2.35)
    assert.equal(vision, 0)
    assert.deepEqual(uploads, ['life_image'])
    assert.equal(await el('.summary').innerText(), before)
    await p.setViewportSize({ width: 1440, height: 900 })
    await p.reload()
    await body.waitFor()
    await el('.print img').waitFor()
    assert.equal(await el('.summary').innerText(), before)
    await field('心情').selectOption('开心')
    await save(2)
    assert.deepEqual(page.layers, original)
    await p.setViewportSize({ width, height })
    await p.reload()
    await body.waitFor()
    await field('心情').selectOption('平静')
    await save(3)
    assert.deepEqual(page.layers, original)
    await p.evaluate(() => {
      document.activeElement.blur()
      scrollTo(0, 0)
    })
    await shot('journal')
    await click('← 前一天')
    await p.getByText('新的一页', { exact: true }).waitFor()
    if (mobile) await hit(el('.toggle'))
    if (today.endsWith('-01')) await click('下个月')
    await click(today + ' 有手帐')
    await p.getByText('已保存 · v3').waitFor()
    assert((await body.inputValue()).startsWith('沿着小路'))
    if (mobile) await hit(el('.toggle'))
    await shot('calendar')
    if (mobile) await hit(el('.toggle'))
    await body.fill('保留本地修改')
    conflict = true
    await click('保存手帐')
    await button('重新加载').waitFor()
    assert.equal(await body.inputValue(), '保留本地修改')
    await shot('conflict')
    p.once('dialog', (d) => d.accept())
    await click('重新加载')
    await p.getByText('已保存 · v3').waitFor()
    await update({ ai: true })
    await hit(el('.workbench summary'))
    await field('润色短句').fill('林间')
    await click('润色草稿')
    await el('[data-ai-ref="journal-sample"]').waitFor()
    await field('文案草稿').fill('林间有风')
    await el('[data-origin="revised_ai"]').waitFor()
    await click('撤销')
    assert.equal(await field('文案草稿').inputValue(), '林间小路，有风和阳光。')
    await click('撤销')
    await click('润色草稿')
    await update({ ai: false })
    await sleep(500)
    assert.equal(await el('[data-ai-ref="journal-sample"]').count(), 0)
    assert.equal(await field('文案草稿').inputValue(), page.draft)
    signed = false
    await p.goto(host)
    await login('.summaries .food')
    await button('手动录入').waitFor()
    await visible(button('手动录入'))
    await click('手动录入')
    await p.getByLabel('名称').fill('燕麦片')
    await field('份量').fill('50')
    await field('热量 (kcal)下限').fill('180')
    await field('热量 (kcal)上限').fill('190')
    await field('热量 (kcal)上限').blur()
    await shot('manual')
    if (mobile) {
      await p.setViewportSize({ width, height: 405 })
      await field('脂肪 (g)上限').focus()
      await visible(button('确认保存'))
      await fit()
      await p.setViewportSize({ width, height })
    }
    await button('确认保存').evaluate((b) => {
      b.click()
      b.click()
    })
    await el('.checkin-card').waitFor()
    assert.equal(manual, 1)
    assert.equal(vision, 0)
    await update({ vision: true })
    await p.evaluate(() => scrollTo(0, 0))
    await p.locator('.el-message').waitFor({ state: 'hidden' })
    await shot('food')
    await upload('.checkin-header', 'meal')
    await button('重试识别').waitFor()
    await shot('retry')
    await click('重试识别')
    await el('.review input').check()
    await field('份量').fill('150')
    await p
      .getByText(/150–180 kcal/)
      .first()
      .waitFor()
    assert(await button('确认打卡').isDisabled())
    assert(!(await el('.review input').isChecked()))
    await field('份量').blur()
    await button('确认打卡').evaluate((e) => e.scrollIntoView({ block: 'end' }))
    await visible(button('确认打卡'))
    await shot('review')
    await el('.review input').check()
    await button('确认打卡').evaluate((b) => {
      b.click()
      b.click()
    })
    await p.getByText('饮食打卡 · 2 条').waitFor()
    assert.equal(confirmed, 1)
    assert.equal(vision, 3)
    assert.equal(puts, 2)
    assert.deepEqual(uploads, ['life_image', 'food_image'])
    await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
    await fit()
    await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    const totals = await el('.summary').innerText()
    conflict = false
    await body.fill('今天又走了一条小路。')
    await click('保存手帐')
    await p.getByText('已保存 · v4', { exact: true }).waitFor()
    assert.equal(await el('.summary').innerText(), totals)
    assert.equal(records.length, 2)
    assert.equal(vision, 3)
    await p.goto(host + '/home')
    await el('.intake strong').waitFor()
    assert.equal(await el('.intake strong').innerText(), '330–370')
    await shot('recheck')
    await p.goto(host + '/checkin?section=food')
    await p.getByText('饮食打卡 · 2 条').waitFor()
    assert.equal(await el('.summary').innerText(), totals)
    await update({ health: true })
    await hit(el('.overview a[href*="/home"]'))
    await click('填写状态（可跳过）')
    await p.getByLabel(/当日饮食记录/).selectOption({ label: '我已记全当天饮食' })
    await click('保存状态')
    await p.getByText('当日状态已保存。').waitFor()
    assert(complete)
    assert.deepEqual(errors, [])
    console.log(
      width,
      'PASS journal, cross-screen, calendar, conflict, privacy, manual, recognition, review, daily',
      calls.length,
      'API requests',
    )
  } catch (e) {
    console.error(width, e.message.slice(0, 450), errors)
    await p.screenshot({
      path: path.join(load('node:os').tmpdir(), 'ui03-debug-' + width + '.png'),
    })
    process.exitCode = 1
  } finally {
    await ctx.close()
  }
}
async function run() {
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, preview: { host: '127.0.0.1', port: 0 } })
  const browser = await chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
  try {
    console.log('Chromium', browser.version())
    const host = new URL(server.resolvedUrls.local[0]).origin
    await Promise.all(
      [
        [1440, 900],
        [390, 844],
        [360, 800],
      ].map(([w, h]) => check(browser, host, w, h)),
    )
  } finally {
    await browser.close()
    server.httpServer.close()
  }
}
run().catch((e) => {
  console.error(e.message)
  process.exitCode = 1
})
