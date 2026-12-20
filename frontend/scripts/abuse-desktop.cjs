// TestAbuseMySQL supplies isolated accounts, Redis and the API.
async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { default: assert } = await import('node:assert/strict')
  const { createServer } = await import('vite')
  const [api, base] = process.argv.slice(2)
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const server = await createServer({
    server: { host: '127.0.0.1', port: 34942, strictPort: true, hmr: false, proxy: { '/api': { target: api } } },
  })
  await server.listen()
  const host = server.resolvedUrls.local[0]
  const browser = await chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
  try {
    for (const [i, width] of [1366, 390].entries()) {
      const page = await browser.newPage({ viewport: { width, height: 844 } })
      page.setDefaultTimeout(10000)
      let registrations = 0, messages = 0, created = 0, external = 0, errors = 0
      page.on('pageerror', () => errors++)
      await page.route('**/*', async (r) => {
        const req = r.request()
        if (!req.url().startsWith(host)) {
          external++
          return r.abort()
        }
        const path = new URL(req.url()).pathname
        if (path.endsWith('/auth/register')) registrations++
        if (path.startsWith('/api/v1/privacy')) return r.continue()
        if (!path.startsWith('/api/') || /\/(auth|public|users)\//.test(path)) return r.continue()
        if (path.endsWith('/messages') && req.method() === 'POST') {
          messages++
          return r.fulfill({ status: 429, headers: { 'Retry-After': '2' }, json: { code: 2045, error_key: 'CHAT_RATE_LIMITED' } })
        }
        const send = (data) => r.fulfill({ json: { code: 0, data } })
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
        if (path.endsWith('/chat/sessions') && req.method() === 'POST') {
          created++
          return send({ session: { id: 2, title: '测试', archived: false } })
        }
        if (!path.endsWith('/chat/sessions') && !path.endsWith('/messages') && !path.endsWith('/training-plans'))
          return r.fulfill({ status: 503, json: { code: 4002, message: '测试接口未启用' } })
        const items = path.endsWith('/chat/sessions') ? [{ id: 1, title: '演示', archived: false }] : []
        return r.fulfill({ json: { code: 0, data: { items } } })
      })
      const inputs = page.locator('.auth-card .el-input input')
      const boxes = page.locator('.confirmations input')
      const submit = page.locator('.auth-submit')
      const status = page.locator('p[role=status]')
      const user = base + 'web' + i
      const pass = 'test-fixture-only'
      const confirm = async () => {
        await inputs.nth(2).fill(pass)
        await inputs.nth(3).fill(pass)
        for (let j = 0; j < 3; j++) await boxes.nth(j).press('Space')
      }
      await page.goto(host)
      await page.locator('.sign-in').click()
      await page.locator('a[href="/register"]').click()
      await page.locator('.auth-switch a[href="/login"]').click()
      await page.waitForURL('**/login')
      await page.goBack()
      await page.getByText('示例预览').waitFor()
      await page.locator('.auth-card').waitFor({ state: 'hidden' })
      await page.goto(host + 'register')
      await inputs.first().fill(user)
      await inputs.nth(1).fill(user + '@example.invalid')
      await confirm()
      assert.equal(await page.evaluate(async () => (await fetch('/api/v1/auth/register', { method: 'POST', body: '{}' })).status), 400)
      await submit.evaluate((b) => { b.click(); b.click() })
      await status.waitFor()
      assert.match(await status.textContent(), /\d+ 秒/)
      assert.ok(await submit.isDisabled())
      assert.equal(registrations, 2)
      await page.reload()
      await status.waitFor()
      assert.equal(await inputs.nth(2).inputValue(), '')
      await confirm()
      await status.waitFor({ state: 'hidden' })
      assert.equal(registrations, 2)
      await submit.press('Enter')
      await page.waitForURL('**/login')
      assert.equal(registrations, 3)
      await inputs.first().fill(user)
      await inputs.nth(1).fill('wrong')
      const failed = page.waitForResponse((res) => res.url().endsWith('/auth/login') && res.status() === 401)
      await submit.press('Enter')
      await failed
      await inputs.nth(1).fill(pass)
      await submit.click()
      await status.waitFor()
      await status.waitFor({ state: 'hidden' })
      await submit.click()
      await page.waitForURL('**/home')
      await createRequire(__filename)('./consent.cjs')(page, host, ['health', 'ai'])
      await page.goto(host + 'chat/1')
      const box = page.locator('.composer textarea')
      await box.fill('合成测试')
      await box.press('Enter')
      await status.waitFor()
      assert.ok(await page.locator('.composer button.el-button--primary').isDisabled())
      await status.waitFor({ state: 'hidden' })
      assert.equal(await box.inputValue(), '合成测试')
      assert.equal(messages, 1)
      await page.goto(host + 'cycles')
      await page.getByRole('button', { name: '追问 AI' }).click()
      const ask = page.getByRole('button', { name: '发送追问' })
      await ask.evaluate((b) => { b.click(); b.click() })
      const waiting = page.locator('.el-dialog p[role=status]').filter({ hasText: '秒后再发送' })
      await waiting.waitFor()
      assert.ok(await ask.isDisabled())
      await waiting.waitFor({ state: 'hidden' })
      assert.equal(created, 1)
      assert.equal(messages, 2)
      assert.equal(external, 0)
      assert.equal(errors, 0)
      assert.ok(await page.evaluate(() => !/eyJ[a-zA-Z0-9_-]+\./.test(JSON.stringify([localStorage,sessionStorage]))))
      console.log(width, 'register=400/429/200 login=401/429/200 sse429=1 followup429=1 created=1 external=0 errors=0')
      await page.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((err) => { console.error(err); process.exitCode = 1 })
