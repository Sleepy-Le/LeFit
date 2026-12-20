// TestMemoryDesktop uses the real protected handlers with synthetic login identities.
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
    let user = 'a',
      read = true,
      write = true
    const errors = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('dialog', (d) => d.accept())
    await page.route('**/*', (route) => {
      const req = route.request(),
        path = new URL(req.url()).pathname
      if (!req.url().startsWith(origin)) return route.abort()
      if (path.endsWith('/auth/refresh'))
        return route.fulfill({
          json: {
            code: 0,
            data: {
              access_token: user,
              user: { id: user === 'a' ? 1 : 2, role: 'USER', username: user },
            },
          },
        })
      if (path === '/api/v1/memories') {
        if (read && req.method() === 'GET') {
          read = false
          return route.abort()
        }
        if (write && req.method() === 'POST') {
          write = false
          return route.abort()
        }
      }
      return route.continue()
    })
    const button = (name) => page.getByRole('button', { name, exact: true })
    const see = (text) => page.getByText(text).first().waitFor()
    await page.goto(origin + 'memories')
    await button('重新加载').click()
    const enable = async () => {
      await createRequire(__filename)('./consent.cjs')(page, origin, ['health', 'ai', 'memory'])
      await page.goto(origin + 'memories')
    }
    await enable()
    await page.getByLabel('本人陈述').fill('测试')
    await button('保存记忆').click()
    await see('网络异常')
    await button('重新加载').click()
    await button('重新加载').waitFor({state:'hidden'})
    await page.getByLabel('本人陈述').fill('没空，因为加班')
    await page.locator('button[type=submit]:enabled').first().waitFor()
    await button('保存记忆').press('Enter')
    await see('没空，因为加班')
    await page.reload()
    await page.locator('summary').press('Enter')
    await see('来源编号')
    await button('纠正').click()
    await page.getByLabel('纠正内容').fill('没空，因为开会')
    await button('确认纠正').click()
    await see('没空，因为开会')
    await button('重新生成').click()
    await see('v3')
    await page.locator('select').selectOption('week')
    await button('保存记忆').click()
    await see('有效3组')
    await page.locator('article').filter({ hasText: '有效3组' }).getByText('删除').click()
    await page.locator('article').filter({ hasText: '有效3组' }).waitFor({ state: 'detached' })
    await createRequire(__filename)('./consent.cjs')(page, origin, ['memory'], '撤回')
    await page.goto(origin + 'memories')
    await see('已关闭')
    await page.reload()
    await see('没空，因为开会')
    user = 'b'
    await page.reload()
    await see('暂无记忆')
    assert.equal(await page.locator('article').count(), 0)
    await enable()
    await page.getByLabel('本人陈述').fill('没空，因为上课')
    await button('保存记忆').click()
    await see('没空，因为上课')
    await button('删除').click()
    await see('暂无记忆')
    user = 'a'
    await page.goto(origin + 'memories?test=back')
    await see('没空，因为开会')
    await page.goBack()
    await see('没空，因为开会')
    assert.equal(await page.locator('article').count(), 1)
    await button('清空全部').click()
    await page.waitForURL('**/privacy#clear')
    await page.locator('#clear input[type=password]').waitFor()
    await page.goto(origin + 'memories')
    await see('没空，因为开会')
    assert.deepEqual(errors, [])
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    console.log(
      'Memory desktop passed: recovery, keyboard, edit, sources, accounts, delete, password required before clearing',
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
