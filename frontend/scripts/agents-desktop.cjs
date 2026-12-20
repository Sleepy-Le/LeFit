// Real Vue, Gin, Python and SQL. Synthetic login only.
async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { default: assert } = await import('node:assert/strict')
  const { createServer } = await import('vite')
  const api = process.argv[2]
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const server = await createServer({
    server: { host: '127.0.0.1', port: 0, hmr: false, proxy: { '/api': { target: api } } },
  })
  await server.listen()
  const origin = server.resolvedUrls.local[0]
  const browser = await chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
  try {
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 } })
    page.setDefaultTimeout(8000)
    const errors = []
    let second = false,
      fail = true,
      expire = true,
      homeRead = true
    const refs = []
    await page.addInitScript(() => {
      window.cameraCalls = 0
      navigator.mediaDevices.getUserMedia = async () => {
        window.cameraCalls++
        throw Error('unexpected camera')
      }
    })
    const path = '/api/v1/chat/sessions/' + process.argv[3] + '/messages'
    await page.route('**/*', (route) => {
      const req = route.request()
      if (!req.url().startsWith(origin)) return route.abort()
      const url = new URL(req.url())
      if (url.pathname.endsWith('/auth/refresh'))
        return route.fulfill({
          json: {
            code: 0,
            data: {
              access_token: second ? 'second' : 'a',
              user: { id: second ? 2 : 1, role: 'USER', username: second ? 'b' : 'a' },
            },
          },
        })
      if (url.pathname === path && fail) {
        fail = false
        return route.abort()
      }
      if (url.pathname.endsWith('/profile') && homeRead) {
        homeRead = false
        return route.abort()
      }
      if (url.pathname.endsWith('/messages') && req.method() === 'POST') {
        const json = req.postDataJSON()
        if (json.resource) {
          assert.equal(url.search, '')
          if (expire) {
            expire = false
            return route.fulfill({
              status: 401,
              json: { code: 1001, error_key: 'AUTH_TOKEN_EXPIRED' },
            })
          }
          refs.push(json.resource.kind)
        }
      }
      return route.continue()
    })
    page.on('pageerror', (e) => errors.push(e.message))
    const see = (text) => page.getByText(text).first().waitFor()
    const input = page.locator('.composer textarea')
    const send = async (text) => {
      await input.fill(text)
      await input.press('Enter')
      await page.locator('.chat-panel__status').waitFor({ state: 'hidden' })
    }
    await page.goto(origin + 'chat/' + process.argv[3])
    await page.getByRole('button', { name: '重新加载' }).press('Enter')
    await input.waitFor()
    await page.getByRole('button', { name: '我上周实际完成了几组？' }).press('Enter')
    await page.waitForFunction(() =>
      document.querySelector('.composer textarea')?.value.includes('实际完成'),
    )
    await input.press('Enter')
    await see('3 个有效组')
    await send('今天只记了早餐，能判断我全天吃少了吗？')
    await see('不能据此判断全天')
    await see('300–350 千卡')
    await send('上次深蹲有哪些问题？')
    await see('膝内扣')
    assert.equal(await page.getByText('脚跟抬起').count(), 0)
    assert.match(
      await page.locator('.record a[href*="/pose/reports"]').first().getAttribute('href'),
      /reports\/\d+/,
    )
    await send('只有半小时，原器械有人用，结合上次姿态帮我改一下')
    await see('测试替代')
    await see('计划未更改')
    await page.reload()
    const link = page.getByRole('link', { name: '去周历核对差异' })
    await link.press('Enter')
    await page.locator('.diff').first().waitFor()
    await see('测试替代')
    await page.goBack()
    await link.waitFor()
    assert.equal(await page.locator('aside[aria-label="本轮依据"]').count(), 4)
    assert.equal(
      await page.evaluate(() => document.documentElement.scrollWidth > innerWidth),
      false,
    )
    const ask = async (expected) => {
      await page.getByRole('button', { name: '追问 AI', exact: true }).waitFor()
      const original = page.url()
      await page.getByRole('button', { name: '追问 AI', exact: true }).press('Enter')
      const expectExpired = expire
      await page.getByRole('button', { name: '发送追问' }).press('Enter')
      if (expectExpired) {
        const retry = page.getByRole('button', { name: '重试发送' })
        await retry.waitFor()
        assert.equal(refs.length, 0)
        await retry.press('Enter')
      }
      await page.locator('.answer').filter({ hasText: expected }).waitFor()
      await page.getByRole('button', { name: '返回原页' }).click()
      await page.getByRole('dialog').waitFor({ state: 'hidden' })
      assert.equal(page.url(), original)
    }
    await page.locator('.record a[href*="/pose/reports"]').first().click()
    await ask('膝内扣')
    await page.goto(origin + 'equipment/' + process.argv[4])
    await ask('test')
    await page.goto(origin + 'home')
    await page.getByRole('button', { name: '重新核对' }).press('Enter')
    for (const [width, height] of [
      [1366, 768],
      [1920, 1080],
      [1093, 614],
    ]) {
      await page.setViewportSize({ width, height })
      await page.locator('.training-link').waitFor()
      await see('待核对周历调整')
      assert.equal(await page.locator('.decision').getByText('按原计划').count(),0)
      await page.locator('.intake').getByText(/300–350\s*kcal/).first().waitFor()
      assert.ok(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth && !window.cameraCalls,
        ),
      )
    }
    await page.setViewportSize({ width: 1366, height: 768 })
    if (process.env.LEFIT_SCREENSHOT) await page.screenshot({ path: process.env.LEFIT_SCREENSHOT })
    await page.locator('.training-link').press('Enter')
    await ask('测试替代')
    await page.goBack()
    await page.locator('.actions .write').click()
    const body = page.getByLabel('手帐正文')
    await body.fill('桌面回看')
    await page.getByLabel('文案草稿').fill('编辑过的文案')
    await page.getByRole('button', { name: '＋ 文字' }).click()
    await page.getByRole('button', { name: '自动排版' }).click()
    await page.getByRole('button', { name: '保存手帐' }).click()
    await see('已保存 · v1')
    await body.fill('未保存文字')
    await ask('300–350')
    assert.equal(await body.inputValue(), '未保存文字')
    page.once('dialog', (d) => d.dismiss())
    await page.getByRole('button', { name: '训练', exact: true }).click()
    await page.getByRole('link', { name: '器械库', exact: true }).click()
    assert.equal(await body.inputValue(), '未保存文字')
    await body.fill('桌面回看')
    await page.reload()
    await page
      .getByRole('button', { name: /有手帐/ })
      .first()
      .waitFor()
    await body.waitFor()
    assert.equal(await body.inputValue(), '桌面回看')
    assert.equal(await page.getByLabel('文案草稿').inputValue(), '编辑过的文案')
    await page.goto(origin + 'home')
    await see('桌面回看')
    assert.deepEqual(refs, ['pose', 'equipment', 'cycle', 'journal'])
    second = true
    await page.reload()
    await page.getByRole('link', { name: /填写必要资料/ }).waitFor()
    await see('写第一笔')
    assert.equal(await page.getByText('桌面回看').count(), 0)
    assert.equal(await page.getByText(/300–350\s*(千卡|kcal)/).count(), 0)
    await page.locator('.training-link').click()
    const form = page.locator('.profile-form')
    const numbers = form.locator('.el-input-number input')
    const selects = form.locator('.el-select')
    for (const [idx, value] of ['2000', '170', '60', '3', '45'].entries()) {
      assert.equal(await numbers.nth(idx).inputValue(), '')
      await numbers.nth(idx).fill(value)
    }
    for (const [idx, name] of ['其他', '新手', '维持'].entries()) {
      await selects.nth(idx).click()
      await page.getByRole('option', { name, exact: true }).click()
    }
    await page.getByRole('button', { name: '保存档案' }).click()
    await see('单次 45 分钟')
    await page.getByRole('link', { name: '今日', exact: true }).click()
    await page.getByRole('link', { name: /向 AI 咨询计划/ }).waitFor()
    assert.deepEqual(errors, [])
    console.log('PASS account switch and eight-field onboarding')
    console.log(
      'PASS stage19 dashboard, camera idle, retries, refresh, four references and draft retention',
    )
    console.log(
      'desktop: history retry, keyboard, four answers, report link, reload, diff and back passed',
    )
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
