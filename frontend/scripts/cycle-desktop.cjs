// Opt-in local Chromium check run by TestCycleDesktop.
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
    const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, hasTouch: true })
    const capture = createRequire(__filename)('./ui-06.cjs')(page)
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
      if (path.endsWith('/public/site'))
        return route.fulfill({
          json: {
            code: 0,
            data: createRequire(__filename)('./ui-fixtures.cjs').fixtures['/public/site'],
          },
        })
      if (path.endsWith('/auth/refresh'))
        return route.fulfill({
          json: {
            code: 0,
            data: { access_token: 'test', user: { id: 1, role: 'USER', username: 'fixture' } },
          },
        })
      if (path.endsWith('/api/v1/cycles') && req.method() === 'GET' && failRead) {
        failRead = false
        return route.abort()
      }
      if (path.endsWith('/cycles/actions')) {
        if (failWrite) {
          failWrite = false
          return route.abort()
        }
        writes++
      }
      return route.continue()
    })
    const button = (name) => page.getByRole('button', { name, exact: true })
    const see = (text) => page.getByText(text).first().waitFor()
    await createRequire(__filename)('./consent.cjs')(page, origin, ['health'])
    await page.goto(origin + 'cycles')
    await button('重新加载').click()
    await page.locator('select').selectOption({ index: 1 })
    const d = Number(process.argv[3])
    const days = page.getByRole('checkbox')
    await days.nth(d - 1).check()
    await days.nth(d % 7).check()
    await button('确认排期').press('Enter')
    await see('今天可用 15 分钟')
    await capture('cycle')
    await button('下一周').click()
    await see('第 2 周')
    await button('今天').click()
    await button('接受调整').click()
    await see('网络异常')
    await button('重新加载').click()
    await button('接受调整').click()
    await see('旧版动作 · 2 组')
    await page.reload()
    await button('撤销接受建议').click()
    await see('旧版动作 · 4 组')
    await button('按当前版本开始').waitFor()
    await page.reload()
    await see('今天可用 15 分钟')
    await button('接受调整').click()
    await button('撤销接受建议').waitFor()
    await button('按当前版本开始').click()
    await see('目标 2 组')
    await page.reload()
    await see('目标 2 组')
    await page.goBack()
    await see('进行中 · 查看训练')
    assert.equal(writes, 4)
    assert.deepEqual(errors, [])
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    console.log('Cycle desktop passed, persisted writes:', writes)
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((err) => {
  console.error(err)
  process.exit(1)
})
