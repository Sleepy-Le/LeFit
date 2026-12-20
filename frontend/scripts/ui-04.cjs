const load = process.getBuiltinModule('node:module').createRequire(__filename)
const assert = load('node:assert/strict')
const path = load('node:path')
const { chromium } = load('playwright')
const { fixtures, today } = load('./ui-fixtures.cjs')
const out = path.resolve(__dirname, '../../docs/ui-acceptance/04')
async function check(browser, host, width, height) {
  const mobile = width < 768
  const ctx = await browser.newContext({
    viewport: { width, height },
    isMobile: mobile,
    hasTouch: mobile,
    locale: 'zh-CN',
    reducedMotion: width === 360 ? 'reduce' : 'no-preference',
  })
  const errors = []
  let signed = false,
    health = false,
    reads = 0,
    writes = 0,
    w,
    scenario = '',
    fail = 0
  const set = (id) => ({
    id,
    status: 'pending',
    reps: null,
    duration_seconds: null,
    weight_kg: null,
    rpe: null,
    warmup: false,
    bodyweight: false,
  })
  const exercises = [
    {
      id: 1,
      name: '哑铃深蹲',
      steps: '双手握住哑铃，双脚自然分开。\n屈髋下蹲，保持躯干稳定。\n脚掌踩稳地面，平稳起身。',
      source: '本地测试动作库',
    },
    {
      id: 2,
      name: '平板支撑',
      pose_code: 'plank',
      steps: '前臂支撑，保持身体稳定。',
      source: '本地测试动作库',
    },
  ]
  const moves = exercises.map((x, i) => ({
    name: x.name,
    id: x.id,
    workout_id: 77,
    exercise_id: x.id,
    rest_seconds: 45,
    target: {
      name: x.name,
      sets: i ? 1 : 3,
      reps: i ? null : '8–10',
      duration_seconds: i ? 25 : null,
    },
    sets: i ? [set(4)] : [set(1), set(2), set(3)],
  }))
  const time = (offset = 0) => new Date(Date.now() + offset).toISOString()
  ctx.on('weberror', (e) => errors.push(e.error().name))
  ctx.on('console', (m) => {
    if (['error', 'warning'].includes(m.type()) && !/401|ERR_FAILED/.test(m.text()))
      errors.push(m.text().slice(0, 90))
  })
  await ctx.route('**/*', async (r) => {
    const q = r.request(),
      u = new URL(q.url())
    if (u.origin !== host) {
      errors.push('external')
      return r.abort()
    }
    if (!u.pathname.startsWith('/api/')) return r.continue()
    const k = u.pathname.slice(7),
      ok = (data) => r.fulfill({ json: { code: 0, data } })
    if (k === '/public/site') return ok(fixtures[k])
    if (k === '/auth/logout') {
      signed = false
      return ok({})
    }
    if (k === '/auth/login') signed = true
    if (k === '/auth/login' || k === '/auth/refresh')
      return signed
        ? ok({ access_token: 'fixture', user: { id: 2, username: '测试', role: 'USER' } })
        : r.fulfill({ status: 401, json: { code: 401 } })
    if (k === '/privacy') return ok({ version: '2026-12-18.22', revision: 1, allowed: { health } })
    if (k.startsWith('/workouts')) {
      reads++
      if (!health || !signed) errors.push('unauthorized')
    }
    if (k === '/training-plans/8')
      return ok({
        id: 8,
        status: 'adopted',
        split_type: '下肢与核心',
        cycle_weeks: 3,
        plan_json: {
          days: [{ day_index: 1, focus: '力量', exercises: moves.map((x) => x.target) }],
        },
      })
    if (scenario && k === '/profile') return ok({ profile: {} })
    if (scenario && k === '/cycles')
      return ok({
        ...fixtures[k],
        cycle: { start_date: today, end_date: today, minutes: 40 },
        slots: scenario === 'rest' ? [] : [{ id: 1, scheduled: today, targets: [], state: 'pending' }],
        advice: scenario === 'adjust' ? { 1: { key: 'preview' } } : {},
      })
    if (scenario && k === '/workouts' && q.method() === 'GET')
      return ok({ ...fixtures[k], items: scenario === 'done' ? [w] : [] })
    if (k === '/exercises') return ok({ items: exercises, muscles: [] })
    if (k.endsWith('/history')) return ok([])
    if (k === '/workouts/77') return ok(w)
    if (k === '/workouts' && q.method() === 'GET')
      return ok({
        current: w && ['active', 'paused'].includes(w.status) ? w : null,
        items: [],
        weeks: [],
        latest_plan_id: 8,
      })
    if (k === '/workouts' || k === '/workouts/77/actions') {
      const a = q.postDataJSON()
      writes++
      if (fail === 1) {
        fail = 0
        return r.abort()
      }
      if (k === '/workouts') {
        w = {
          id: 77,
          title: a.plan_id ? '下肢与核心训练' : '自由训练',
          plan_id: a.plan_id,
          planned_sets: a.plan_id ? 4 : 0,
          status: 'active',
          version: 1,
          training_date: today,
          started_at: time(-183000),
          paused_ms: 0,
          completed_sets: 0,
          effective_sets: 0,
          skipped_sets: 0,
          volume_kg: null,
          moves: a.plan_id ? structuredClone(moves) : [],
        }
      } else {
        assert.equal(w.version, a.version)
        w.version++
        switch (a.action) {
          case 'save': {
            const row = w.moves.flatMap((m) => m.sets).find((x) => x.id === a.set_id)
            assert.equal(row.status, 'pending')
            Object.assign(row, a.actual)
            if (row.status === 'completed') {
              w.completed_sets++
              w.effective_sets++
              w.rest_until = time(45000)
            } else w.skipped_sets++
            break
          }
          case 'pause':
            w.status = 'paused'
            w.paused_at = time()
            break
          case 'resume': {
            const delta = Date.now() - Date.parse(w.paused_at)
            w.paused_ms += delta
            if (w.rest_until)
              w.rest_until = new Date(Date.parse(w.rest_until) + delta).toISOString()
            w.paused_at = null
            w.status = 'active'
            break
          }
          case 'abandon':
            w.status = 'abandoned'
            break
          case 'finish':
            w.status = 'finished'
            w.elapsed_seconds = 250
            break
          case 'add_move':
            w.moves.push({
              id: 9,
              workout_id: 77,
              name: a.name,
              sets: [set(10)],
              rest_seconds: a.rest_seconds,
            })
            break
          default:
            throw Error(a.action)
        }
      }
      if (fail === 2) {
        fail = 0
        return r.abort()
      }
      return ok(w)
    }
    if (k === '/food/journal/' + today)
      return ok({ page: { version: 0, body: '', draft: '', theme: 'linen', mood: '', layers: [] }, sources: [] })
    if (k in fixtures) return ok(fixtures[k])
    errors.push(k)
    return r.abort()
  })
  const p = await ctx.newPage()
  p.setDefaultTimeout(5500)
  const el = (s) => p.locator(s),
    see = (t) => p.getByText(t).first().waitFor(),
    button = (name) => p.getByRole('button', { name, exact: true })
  const hit = (l) => (mobile ? l.tap() : l.click())
  const shot = async (name) => {
    await p.evaluate(() => scrollTo(0, 0))
    await p.waitForTimeout(180)
    assert(
      await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      name + ' overflow',
    )
    await p.screenshot({
      path: path.join(out, name + '-' + width + '.png'),
      animations: 'disabled',
    })
  }
  try {
    await p.goto(host)
    await hit(el('.summaries a:first-child'))
    await el('.auth-card').waitFor()
    assert.equal(await el('.lf-layout.training').count(), 0)
    const fields = el('.auth-card input:not([type=checkbox])')
    await fields.first().fill('fixture')
    await fields.nth(1).fill('fixture-only')
    await hit(el('.auth-submit'))
    await see('健康与训练记录尚未开启')
    assert.equal(reads, 0)
    const sync = () =>
      p.evaluate(() => dispatchEvent(new StorageEvent('storage', { key: 'lefit-privacy-change' })))
    health = true
    await sync()
    await button('按计划开始').waitFor()
    assert.equal(writes, 0)
    await shot('start')
    await button('按计划开始').press('Enter')
    const reps = el('.featured [aria-label="次数"]'),
      kg = el('.featured [aria-label="重量"]'),
      done = el('.complete')
    await reps.fill('8')
    await kg.fill('9')
    fail = 1
    await hit(done)
    await see('已核对训练记录')
    assert.equal(await kg.inputValue(), '9')
    await hit(button('知道了'))
    await done.evaluate((b) => {
      b.click()
      b.click()
    })
    await see('剩余')
    assert.equal(writes, 3)
    await p.reload()
    await see('剩余')
    await kg.fill('9')
    await hit(button('增加重量'))
    await reps.fill('9')
    await shot('active')
    assert(await done.evaluate((e) => e.getBoundingClientRect().bottom <= innerHeight))
    await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
    assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    await el('.guide a').click()
    await el('.move .current').click()
    assert.equal(await kg.inputValue(), '10')
    const refreshed = p.waitForResponse((r) => r.url().endsWith('/workouts/77'))
    await p.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await refreshed
    await hit(button('暂停'))
    await see('已暂停')
    await shot('paused')
    assert(await done.evaluate((e) => e.getBoundingClientRect().bottom <= innerHeight))
    assert(await done.isDisabled())
    const timeText = await el('.top strong').innerText()
    await p.waitForTimeout(1100)
    assert.equal(await el('.top strong').innerText(), timeText)
    await hit(button('恢复训练'))
    await button('暂停').waitFor()
    assert.equal(await kg.inputValue(), '10')
    await el('.move .set input[type=number]').nth(1).fill('7')
    fail = 2
    await hit(done)
    await see('训练状态已更新')
    assert.equal(w.completed_sets, 2)
    assert.equal(await reps.inputValue(), '7')
    await hit(button('知道了'))
    await hit(button('跳过本组'))
    await el('.featured [inputmode=numeric]').waitFor()
    await el('.featured [aria-label="时长（秒）"]').fill('25')
    await hit(done)
    await see('所有组已处理')
    assert.equal(w.completed_sets, 3)
    await el('.meta a').last().click()
    await hit(button('结束训练'))
    await see('训练已完成')
    await shot('finished')
    assert.equal(await el('.lf-layout.training').count(), 0)
    const finishedWrites = writes
    for (const [mode, label, href] of [
      ['adjust', '今天的训练有调整建议', '/cycles'],
      ['rest', '今天是休息日', '/checkin'],
      ['done', '今天已完成训练', '/workout/77'],
    ]) {
      scenario = mode
      await p.goto(host + '/home')
      await see(label)
      assert.equal(await el('.training-link').getAttribute('href'), href)
      assert.equal(await el('.lf-layout.training').count(), 0)
      await shot(mode)
    }
    scenario = ''
    await hit(el('.training-link'))
    await see('训练已完成')
    assert.equal(writes, finishedWrites)
    await p.getByText('← 返回今日训练').click()
    await hit(button('无计划开始'))
    await el('[placeholder="或输入自定义动作名"]').fill('自定练习')
    await hit(button('添加动作'))
    await see('暂无匹配')
    if (mobile) {
      await p.setViewportSize({ width: height, height: width })
      await shot('landscape')
      await p.setViewportSize({ width, height: 390 })
      await reps.fill('5')
      await reps.scrollIntoViewIfNeeded()
      assert(
        await reps.evaluate((e) => {
          const b = e.getBoundingClientRect()
          return document.elementFromPoint(b.x + 8, b.y + 10) === e
        }),
      )
      await p.setViewportSize({ width, height })
    }
    await reps.fill('5')
    p.once('dialog', (d) => d.dismiss())
    await el('.top a').first().click()
    assert(await done.isVisible())
    await hit(done)
    await see('所有组已处理')
    await el('.top a').first().click()
    await hit(button('返回训练'))
    await see('所有组已处理')
    const before = writes
    health = false
    await sync()
    await see('训练记录已停止读取')
    assert.equal(writes, before)
    assert.equal(await el('.lf-layout.training').count(), 0)
    health = true
    await sync()
    await hit(button('放弃'))
    await hit(button('取消'))
    assert.equal(writes, before)
    await hit(button('放弃'))
    await hit(button('确认放弃'))
    await see('训练已放弃')
    assert.equal(await el('.lf-layout.training').count(), 0)
    await p.goto(host + '/home')
    await el('.home-layout').waitFor()
    assert.equal(await el('.lf-layout.training').count(), 0)
    await hit(el('[aria-controls=account-links]:visible').first())
    await hit(button('退出登录'))
    await el('.sample').waitFor()
    assert.equal(await el('.session').count(), 0)
    assert.deepEqual(errors, [])
    console.log(width, 'passed', writes)
  } catch (e) {
    console.error(width, errors, (await el('body').innerText()).slice(0, 240))
    throw e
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
