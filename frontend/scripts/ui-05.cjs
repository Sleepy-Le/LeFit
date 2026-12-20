const load = process.getBuiltinModule('node:module').createRequire(__filename)
const assert = load('node:assert/strict')
const path = load('node:path')
const { chromium } = load('playwright')
const { fixtures } = load('./ui-fixtures.cjs')
const out = path.resolve(__dirname, '../../docs/ui-acceptance/05')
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
  let allowed = true,
    mode = 'ok',
    creates = 0,
    adopts = 0
  const posts = []
  const date = '2026-12-19',
    created_at = date + 'T09:20:00+08:00'
  const list = ['本周训练回顾', '全身训练计划', '动作资料', '长篇记录'].map((title, i) => ({
    id: i + 1,
    title,
    updated_at: created_at,
    archived: false,
    last_message_preview: [
      '还缺哪些训练记录？',
      '先核对计划里的动作和负荷',
      '查看公共知识库引用',
      '查看先前的对话',
    ][i],
  }))
  const answer = {
    id: 10,
    message_id: 'review-10',
    origin: 'ai_generated',
    role: 'assistant',
    content: '已记录两次训练。**周五的组数还需核对**，暂时无法判断本周总量。',
    created_at,
    status: 'completed',
    evidence: {
      kind: 'review',
      items: [{ record: 'training', from: '2026-12-14', to: date, summary: '已完成 2 次训练' }],
      missing: ['周五的实际组数'],
    },
  }
  const sources = [
    { title: '训练记录指南', source_id: 'ref-03', snippet: '按实际完成的组数记录。' },
  ]
  const plan = {
    ...answer,
    evidence: null,
    intent: 'training_plan',
    content: '请先核对这份安排。',
    structured: {
      cycle_weeks: 2,
      split_type: '全身训练',
      days: [
        {
          day_index: 1,
          focus: '基础练习',
          exercises: [{ name: '徒手深蹲', sets: 2, reps: '8', rest_seconds: 60, rpe: 5 }],
        },
      ],
      progression: '完成后再评估',
      cautions: [],
    },
    plan_id: 8,
  }
  const rows = [
    [
      {
        id: 9,
        message_id: 'q9',
        content: '帮我看看本周训练记录。',
        role: 'user',
        created_at,
        status: 'completed',
      },
      answer,
    ],
    [plan],
    [{ ...answer, content: '', sources, evidence: null }],
    [
      {
        ...answer,
        evidence: null,
        content:
          '|记录|说明|备注|进度|时间|范围|分组|来源|\n|---|---|---|---|---|---|---|---|\n|一|二|三|四|五|六|七|八|\n\n~~~\n' +
          'code'.repeat(90) +
          '\n~~~\nhttps://example.invalid/' +
          'x'.repeat(1600) +
          '\n\n' +
          Array.from({ length: 32 }, (_, i) => '第 ' + (i + 1) + ' 条训练记录待核对。').join('\n'),
      },
    ],
  ]
  ctx.on('weberror', (e) => errors.push(e.error().name))
  ctx.on('console', (m) => {
    if (['error', 'warning'].includes(m.type()) && !/429|ERR_ABORTED/.test(m.text()))
      errors.push(m.text().slice(0, 70))
  })
  await ctx.route('**/*', async (r) => {
    const req = r.request(),
      u = new URL(req.url()),
      k = u.pathname.slice(7),
      ok = (data) => r.fulfill({ json: { code: 0, data } })
    if (u.origin !== host) {
      errors.push('external')
      return r.abort()
    }
    if (!u.pathname.startsWith('/api/')) return r.continue()
    if (k === '/auth/refresh')
      return ok({ access_token: 'fixture', user: { id: 5, username: '测试', role: 'USER' } })
    if (k === '/privacy')
      return ok({
        allowed: { health: allowed, ai: allowed },
        version: '2026-12-18.22',
        revision: 2,
      })
    if (k === '/cycles') {
      const slot = { id: 1, scheduled: date, targets: [], state: 'pending', version: 1 }
      return ok({
        today: date,
        cycle: { id: 1, plan_id: 1, start_date: date, end_date: '2026-12-25' },
        slots: [slot],
        advice: { 1: { before: slot, after: slot, key: 'test', sources: [], reasons: [] } },
        history: [],
      })
    }
    if (k === '/training-plans/8/adopt') {
      adopts++
      return ok({})
    }
    if (k === '/chat/sessions') {
      if (req.method() === 'POST') {
        creates++
        return ok({ session: { id: 7, title: '测试' } })
      }
      return ok({
        items:
          mode === 'empty'
            ? []
            : list.filter((x) => String(x.archived) === u.searchParams.get('archived')),
      })
    }
    if (k === '/chat/sessions/1') {
      if (req.method() === 'DELETE') {
        list.shift()
        return ok({})
      }
      if (req.method() === 'PATCH') Object.assign(list[0], req.postDataJSON())
      return ok({ session: list[0] })
    }
    if (k.endsWith('/messages')) {
      const id = Number(k.split('/')[3])
      if (req.method() === 'GET') {
        if (u.searchParams.has('before_id'))
          return ok({ items: [{ ...answer, message_id: 'older', id: 2, content: '先前的记录' }] })
        return ok({ items: rows[id - 1] || [], has_more: id === 1, next_before_id: 9 })
      }
      posts.push(req.postDataJSON().message_id)
      const action = mode
      if (action === 'rate')
        return r.fulfill({
          status: 429,
          headers: { 'Retry-After': '1' },
          json: { code: 2045, error_key: 'CHAT_RATE_LIMITED' },
        })
      if (action === 'slow') await new Promise((resolve) => setTimeout(resolve, 900))
      const ev = (name, x) => 'event: ' + name + '\ndata: ' + JSON.stringify(x) + '\n\n'
      const message_id = 'test-' + posts.length
      return r.fulfill({
        contentType: 'text/event-stream',
        body:
          ev('meta', { message_id }) +
          ev('delta', { content: '不可见片段' }) +
          ev('result', action === 'cut' ? plan : answer) +
          (action === 'cut' ? '' : ev('done', { message_id, finish_reason: 'completed' })),
      })
    }
    if (k in fixtures) return ok(fixtures[k])
    errors.push(k)
    return r.abort()
  })
  const p = await ctx.newPage()
  p.setDefaultTimeout(5000)
  const button = (name) => p.getByRole('button', { name, exact: true }).first(),
    find = (s) => p.locator(s).first(),
    box = find('.composer textarea')
  const shot = async (name) => {
    await p.waitForTimeout(350)
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.screenshot({ path: path.join(out, width + '-' + name + '.png') })
  }
  const choose = async (id) => {
    if (mobile) await button('☰ 会话').tap()
    await button(list[id - 1].title).click()
    await p.waitForURL('**/chat/' + id)
    await p.waitForTimeout(400)
  }
  await p.goto(host + '/chat/1')
  await find('.missing').waitFor()
  await box.fill('哪些记录需要补充？')
  await box.dispatchEvent('keydown', { key: 'Enter', isComposing: true })
  assert.equal(posts.length, 0)
  await shot('chat')
  if (mobile) {
    await button('☰ 会话').tap()
    await shot('drawer')
    await p.keyboard.press('Escape')
    await p.waitForTimeout(400)
  }
  const reader = find('.message-list')
  await reader.evaluate((el) => (el.scrollTop = 0))
  await button('加载更早消息').click()
  await p.getByText('先前的记录').waitFor()
  if (mobile) await button('☰ 会话').tap()
  await button('会话操作').click()
  await p.getByRole('menuitem', { name: '归档', exact: true }).click()
  await button('查看归档').click()
  await button('本周训练回顾').click()
  await p.getByText('该会话已归档').waitFor()
  assert.ok(await box.isDisabled())
  await p.reload()
  await p.getByText('该会话已归档').waitFor()
  if (mobile) await button('☰ 会话').tap()
  await button('会话操作').click()
  await p.getByRole('menuitem', { name: '取消归档' }).click()
  await button('返回会话').click()
  if (mobile) {
    await p.keyboard.press('Escape')
    await p.waitForTimeout(400)
  }
  await choose(2)
  await find('.plan-card').waitFor()
  await reader.evaluate((el) => (el.scrollTop = 0))
  await shot('plan')
  await button('采纳计划').click()
  await shot('confirm')
  assert.equal(adopts, 0)
  await button('确认采纳').click()
  await p.getByText('已采纳', { exact: true }).waitFor()
  assert.equal(adopts, 1)
  await find('.el-message').waitFor({ state: 'hidden' })
  await choose(3)
  await find('.sources').waitFor()
  await shot('sources')
  await choose(4)
  assert.ok(await find('pre').evaluate((el) => el.scrollWidth > el.clientWidth))
  await reader.evaluate((el) => (el.scrollTop = 0))
  assert.ok(await find('.plain-url').evaluate((el) => el.scrollWidth > el.clientWidth))
  await shot('long')
  assert.ok(await find('table').evaluate((el) => el.scrollWidth > el.clientWidth))
  if (mobile) {
    await p.setViewportSize({ width: height, height: width })
    await p.waitForTimeout(200)
    assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.setViewportSize({ width, height: 460 })
    await box.focus()
    await p.waitForTimeout(200)
    assert.ok(await box.evaluate((el) => el.getBoundingClientRect().bottom <= innerHeight))
    await p.setViewportSize({ width, height })
  }
  mode = 'slow'
  await box.fill('停止测试')
  await box.press('Enter')
  await button('停止生成').click()
  await p.getByText('已停止').waitFor()
  await box.fill('阅读测试')
  await box.press('Enter')
  await button('停止生成').waitFor()
  await reader.evaluate((el) => (el.scrollTop = 20))
  await button('↓ 回到底部').waitFor()
  await p.waitForTimeout(1100)
  assert.ok(await reader.evaluate((el) => el.scrollTop < 50))
  await button('↓ 回到底部').click()
  mode = 'rate'
  await box.fill('等待测试')
  await box.press('Enter')
  await p.getByText(/秒后再发送/).waitFor()
  await p.getByText(/秒后再发送/).waitFor({ state: 'hidden' })
  assert.equal(await box.inputValue(), '等待测试')
  assert.equal(posts.length, 3)
  mode = 'cut'
  await box.press('Enter')
  await button('重新加载').waitFor()
  assert.equal(posts[2], posts[3])
  assert.equal(await p.locator('.plan-card').count(), 0)
  assert.equal(await p.getByText('不可见片段').count(), 0)
  await button('重新加载').click()
  await p.waitForTimeout(450)
  await find('pre').waitFor()
  mode = 'slow'
  await box.fill('授权测试')
  await box.press('Enter')
  await button('停止生成').waitFor()
  allowed = false
  await p.evaluate(() =>
    window.dispatchEvent(new StorageEvent('storage', { key: 'lefit-privacy-change' })),
  )
  await p.getByText(/查看历史或删除/).waitFor()
  await p.waitForTimeout(1100)
  assert.equal(await p.locator('.missing').count(), 0)
  await choose(1)
  await shot('denied')
  if (mobile) await button('☰ 会话').tap()
  await button('会话操作').click()
  await p.getByRole('menuitem', { name: '删除' }).click()
  await button('删除').click()
  await p.waitForFunction(
    () => !document.querySelector('.conversation--active')?.innerText.includes('本周训练回顾'),
  )
  assert.equal(list.length, 3)
  allowed = true
  mode = 'empty'
  await p.goto(host + '/chat')
  await button('新建会话').waitFor()
  await shot('empty')
  await button('新建会话').evaluate((el) => {
    el.click()
    el.click()
  })
  await p.waitForURL('**/chat/7')
  assert.equal(creates, 1)
  await box.waitFor()
  await p.evaluate(() => (document.documentElement.style.fontSize = '125%'))
  assert.ok(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  await p.goto(host + '/cycles')
  const dateBox = find('.detail input[type=date]')
  await dateBox.fill('2026-12-21')
  const ask = button('追问 AI')
  // A fixed dock can cover the button even when it intersects the viewport.
  await ask.evaluate((el) => el.scrollIntoView({ block: 'center' }))
  assert.ok(await ask.evaluate((el) => {
    const rect = el.getBoundingClientRect()
    return el.contains(document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2))
  }))
  const before = await p.evaluate(() => scrollY)
  mode = 'rate'
  await ask.click()
  const q = p.getByLabel('追问内容')
  await q.fill('帮我核对安排')
  await q.press('Control+Enter')
  await p.getByText(/秒后再发送/).waitFor()
  await p.getByText(/秒后再发送/).waitFor({ state: 'hidden' })
  mode = 'ok'
  await q.press('Control+Enter')
  await find('.answer').waitFor()
  assert.equal(creates, 2)
  assert.equal(posts.at(-1), posts.at(-2))
  assert.equal(posts.length, 7)
  await shot('ask')
  mode = 'slow'
  await q.fill('停止核对')
  await q.press('Control+Enter')
  await button('停止').click()
  await p.getByText(/已停止，可修改/).waitFor()
  assert.equal(creates, 2)
  await button('返回原页').click()
  await p.waitForTimeout(450)
  assert.equal(await dateBox.inputValue(), '2026-12-21')
  assert.equal(await p.evaluate(() => scrollY), before)
  assert.deepEqual(errors, [])
  console.log(width, 'PASS')
  await ctx.close()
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
  console.error(e.stack)
  process.exitCode = 1
})
