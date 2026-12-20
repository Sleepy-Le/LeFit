// Started only by the loopback Go fixture.
async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { default: assert } = await import('node:assert/strict')
  const { readFileSync } = await import('node:fs')
  const { createServer } = await import('vite')
  const [api, user, width, staff] = process.argv.slice(2)
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const server = await createServer({
    server: {
      host: '127.0.0.1',
      port: 34942,
      strictPort: true,
      hmr: false,
      proxy: { '/api': { target: api } },
    },
  })
  await server.listen()
  const host = server.resolvedUrls.local[0]
  const browser = await chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
  try {
    const context = await browser.newContext({ viewport: { width: Number(width), height: 860 } })
    let external = 0
    await context.route('**/*', (route) => {
      if (!route.request().url().startsWith(host)) {
        external++
        return route.abort()
      }
      return route.continue()
    })
    const page = await context.newPage()
    page.setDefaultTimeout(12000)
    let received=false
    page.on('dialog', (d) => {
      if(d.type()==='alert' && /请保存回执 [a-zA-Z0-9-]{20,}/.test(d.message())) received=true
      return d.accept()
    })
    page.on('response', (r) => {
      if (r.status() >= 400) console.log(r.status(), new URL(r.url()).pathname)
    })
    const pass = 'synthetic-only-24'
    await page.goto(host + 'login')
    const inputs = page.locator('.auth-card .el-input input')
    await inputs.first().fill(user)
    await inputs.nth(1).fill(pass)
    await page.locator('.auth-submit').press('Enter')
    await page.waitForURL('**/home')
    await page.getByRole('button', { name: '我的', exact: true }).press('Enter')
    await page.locator('nav a[href="/privacy"]').press('Enter')
    const panel = page.locator('#rights')
    await panel.waitFor()
    await panel.getByLabel('申请类别').selectOption('appeal')
    await panel.getByLabel('申请说明').fill('case' + user)
    await panel.getByText('提交工单').press('Enter')
    await panel.locator('article').waitFor()
    const desk = await browser.newContext({ viewport: { width: Number(width), height: 860 } })
    await desk.route('**/*', (route) => {
      if (!route.request().url().startsWith(host)) {
        external++
        return route.abort()
      }
      return route.continue()
    })
    const admin = await desk.newPage()
    admin.setDefaultTimeout(10000)
    await admin.goto(host + 'login')
    const fields = admin.locator('.auth-card .el-input input')
    await fields.first().fill(staff)
    await fields.nth(1).fill(pass)
    await admin.locator('.auth-submit').press('Enter')
    const ticket = admin.locator('#rights article').filter({ hasText: 'case' + user })
    await ticket.getByText('受理', { exact: true }).press('Enter')
    await ticket.getByLabel('答复').fill('verified24')
    await ticket.getByText('答复并办结').press('Enter')
    await ticket.waitFor({ state: 'hidden' })
    assert(await admin.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await desk.close()
    await page.reload()
    await panel.getByText(/verified24/).waitFor()
    await panel.locator('article').waitFor()
    await page.goBack()
    await page.goForward()
    await panel.locator('article').waitFor()
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    const password = panel.getByLabel('当前密码')
    await password.fill('incorrect')
    await password.press('Enter')
    await panel.locator('[role=status]').filter({hasText:/请刷新进度后再操作/}).waitFor()
    await password.fill(pass)
    await password.press('Enter')
    const file = page.waitForEvent('download')
    await panel.getByText('下载 JSON').press('Enter')
    const result = await file
    const json = JSON.parse(readFileSync(await result.path(), 'utf8'))
    assert(json.complete && json.records.users[0].username === user)
    await result.delete()
    await panel.getByText('撤销下载').press('Enter')
    await panel.getByText('下载 JSON').waitFor({ state: 'hidden' })
    const old = await context.newPage()
    await old.goto(host + 'privacy')
    await old.locator('#rights article').waitFor()
    await panel.getByLabel('操作', { exact: true }).selectOption('close')
    await password.fill(pass)
    await password.press('Enter')
    await page.waitForURL('**/legal/privacy#contact')
    assert(received, 'missing closure receipt')
    await old.waitForURL(host)
    await old.reload()
    await old.getByText('示例预览').waitFor()
    assert.equal(await old.locator('.auth-card').count(),0)
    assert.equal(await old.locator('#rights').count(), 0)
    assert.equal(external, 0)
    console.log(
      width,
      'keyboard, refresh, back/forward, retry, download, revocation and old tab passed; external=0',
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
