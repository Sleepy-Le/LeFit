// Opt-in local Chromium check run by TestDailyDesktop.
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
    page.setDefaultTimeout(12000)
    let failRead = true,
      failWrite = true,
      writes = 0
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route('**/*', (route) => {
      const req = route.request(),
        path = new URL(req.url()).pathname
      if (!req.url().startsWith(origin)) return route.abort()
      if (path.endsWith('/auth/refresh'))
        return route.fulfill({
          json: {
            code: 0,
            data: { access_token: 'test', user: { id: 1, role: 'USER', username: 'fixture' } },
          },
        })
      if (path.includes('/daily-state/')) {
        if (failRead) {
          failRead = false
          return route.abort()
        }
        if (req.method() === 'PUT') {
          if (failWrite) {
            failWrite = false
            return route.abort()
          }
          writes++
        }
      }
      return route.continue()
    })
    const card = page.getByRole('region', { name: '每日状态' })
    const click = (name) => card.getByRole('button', { name, exact: true }).click()
    const see = (text) => card.getByText(text).first().waitFor()
    await createRequire(__filename)('./consent.cjs')(page, origin, ['health'])
    await page.goto(origin + 'home')
    await click('重试')
    await see('实际摄入未知')
    await click('填写状态（可跳过）')
    await click('跳过本次填写')
    assert.equal(writes, 0)
    await card.getByRole('button', { name: '填写状态（可跳过）' }).press('Enter')
    const sleep = card.getByLabel(/昨晚睡眠/)
    await sleep.fill('7.5')
    await card.getByLabel(/疲劳程度/).selectOption({ index: 3 })
    await card.getByLabel(/明显不适（/).selectOption({ index: 1 })
    await card.getByLabel(/本次可用时间/).fill('15')
    await card.getByLabel(/^局部酸痛/).selectOption('some')
    await card.getByLabel('肩', { exact: true }).check()
    await card.getByLabel('本次可用器械 / 场地').selectOption('some')
    await card
      .getByRole('checkbox', { name: /器械分类/ })
      .first()
      .check()
    await card.getByLabel(/当日饮食记录/).selectOption({ index: 2 })
    await click('保存状态')
    await see('网络异常')
    assert.equal(await sleep.inputValue(), '7.5')
    await click('保存状态')
    await see('暂停并进一步确认')
    await see('记全 1 天')
    await page.reload()
    await see('暂停并进一步确认')
    await click('修改状态')
    assert.equal(await sleep.inputValue(), '7.5')
    assert.ok(await card.getByLabel('肩', { exact: true }).isChecked())
    assert.ok(
      await card
        .getByRole('checkbox', { name: /器械分类/ })
        .first()
        .isChecked(),
    )
    await card.getByLabel(/明显不适（/).selectOption({ index: 2 })
    await click('保存状态')
    await see('信息不足')
    await see('当日状态已保存')
    await click('前一天')
    await see('每日回顾')
    await see('没有已结束记录')
    await click('填写状态（可跳过）')
    await sleep.fill('6.5')
    await click('保存状态')
    await see('当日状态已保存')
    await page.reload()
    await see('平均睡眠 6.5 小时')
    await page.goBack()
    await see('今日概览')
    await see('平均睡眠 7.5 小时')
    await click('近 7 天')
    await see('平均睡眠 7 小时')
    await click('前 7 天')
    await see('睡眠未填')
    assert.equal(writes, 3)
    assert.deepEqual(errors, [])
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    console.log('Daily desktop passed, persisted writes:', writes)
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((err) => {
  console.error(err)
  process.exit(1)
})

