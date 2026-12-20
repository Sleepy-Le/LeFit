// Opt-in isolated TestCatalogMySQL, synthetic identity and no remote media.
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
    page.setDefaultTimeout(8000)
    const errors = []

    const name = process.argv[3],
      id = process.argv[4]
    const admin = await browser.newPage({ viewport: { width: 1366, height: 768 } })
    for (const target of [page, admin]) {
      target.setDefaultTimeout(12000)
      target.on('pageerror', (e) => errors.push(e.message))
      await target.route('**/*', (route) => {
        const url = route.request().url()
        if (!url.startsWith(origin)) return route.abort()
        if (url.endsWith('/public/site'))
          return route.fulfill({
            json: {
              code: 0,
              data: createRequire(__filename)('./ui-fixtures.cjs').fixtures['/public/site'],
            },
          })
        if (url.endsWith('/auth/refresh'))
          return route.fulfill({
            json: {
              code: 0,
              data: {
                access_token: target === admin ? 'fixture-admin' : 'fixture',
                user: { id: 1, role: target === admin ? 'ADMIN' : 'USER', username: 'fixture' },
              },
            },
          })
        if (url.endsWith('/privacy'))
          return route.fulfill({
            json: {
              code: 0,
              data: {
                version: '2026-12-18.22',
                revision: 1,
                allowed: { health: false, ai: false },
              },
            },
          })
        if (url.endsWith('/url')) return route.abort()
        return route.continue()
      })
    }
    await admin.goto(origin + 'admin/equipment')
    await admin.locator('.filter-category').click()
    await admin.getByRole('option', { name, exact: true }).click()
    const row = admin
      .getByRole('row')
      .filter({ hasText: '机器' + name })
      .filter({ has: admin.getByText(id, { exact: true }) })
    const publish = row.getByRole('button', { name: '发布', exact: true })
    const hide = row.getByRole('button', { name: '下架', exact: true })
    await publish.click()
    await hide.waitFor()
    await page.goto(origin + 'equipment')
    await page.getByPlaceholder('输入名称、别名或肌群').fill('设备' + name)
    await page.getByRole('button', { name: '搜索', exact: true }).click()
    await page.getByText('共 3 件器械').waitFor()
    await page.getByRole('button', { name: '胸肌', exact: true }).click()
    await page.waitForURL(/muscle=chest/)
    const card = page.locator('.equipment-card[href*="/equipment/' + id + '?"]')
    await page.setViewportSize({ width: 390, height: 844 })
    await card.waitFor()
    await page.locator('.toggle').tap()
    await page.locator('.toggle').tap()
    await card.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await page.waitForFunction(() => !document.querySelector('.el-skeleton'))
    const position = await page.evaluate(() => scrollY)
    await card.tap()
    await page.locator('.detail-section li').filter({ hasText: '第一步' }).first().waitFor()
    await page.getByRole('link', { name: '追问前查看授权' }).waitFor()
    assert.equal(await page.getByRole('button', { name: '追问 AI' }).count(), 0)
    await capture('equipment')
    await page.getByRole('button', { name: '查找替代动作' }).first().click()
    await page.locator('article form button[type=submit]').click()
    await page
      .getByText('丁' + name)
      .first()
      .waitFor()
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goBack()
    await card.waitFor()
    await page.waitForFunction((y) => Math.abs(scrollY - y) < 4, position)
    if (process.env.LEFIT_UI06_DIR)
      await page.screenshot({ path: process.env.LEFIT_UI06_DIR + '/return-390.png' })
    assert.match(await page.locator('.toggle').innerText(), /胸肌/)
    await page.setViewportSize({ width: 1440, height: 900 })
    await hide.click()
    await admin.locator('.el-message-box__btns .el-button--primary').click()
    await publish.waitFor()
    await page.reload()
    await page.getByText('共 2 件器械').waitFor()
    assert.equal(await card.count(), 0)
    assert.deepEqual(errors, [])
    console.log('PASS publish, muscle search, steps, bodyweight alternative, back and unpublish')
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
