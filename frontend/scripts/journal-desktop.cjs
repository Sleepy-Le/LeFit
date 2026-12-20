// Local fixture. Only file transport, identity, the recognition model and unrelated widgets are substitutes.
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
    page.on('pageerror', (e) => console.error(e.message))

    const id = Number(process.argv[3])
    const day = '2026-12-07'
    const pixel =
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
    let recognition = 0,
      sticker = 0
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route('**/*', async (route) => {
      const req = route.request(),
        path = new URL(req.url()).pathname
      const ok = (data) => route.fulfill({ json: { code: 0, data } })
      if (!req.url().startsWith(origin)) return route.abort()
      if (path.endsWith('/auth/refresh'))
        return ok({ access_token: 'fixture', user: { role: 'USER', id: 1, username: 'fiction' } })
      if (path.endsWith('/src/api/files.ts'))
        return route.fulfill({
          contentType: 'application/javascript',
          body:
            'export function deleteFile(){}; export async function getFileURL(){return {url:"data:image/png;base64,' +
            pixel +
            '"}}; export async function uploadToOSS(){}; export async function presignFile(){return {file_id:window.life?' +
            Number(process.argv[4]) +
            ':' +
            id +
            '}}; export async function confirmFile(file_id){return {file_id}}',
        })
      if (path.endsWith('/workouts')) return ok({ items: [], current: null, weeks: [] })
      if (path.endsWith('/profile')) return ok({ profile: null })
      if (path.endsWith('/recognitions')) recognition++
      if (path.endsWith('/food/stickers')) sticker++
      return route.continue()
    })
    const click = (name) => page.getByRole('button', { name, exact: true }).click()
    const see = (text) => page.getByText(text).first().waitFor()
    const upload = async (idx) => {
      await page
        .locator(idx ? '.workbench input[type=file]' : '.checkin-header input[type=file]')
        .setInputFiles({
          name: 'sample.png',
          mimeType: 'image/png',
          buffer: Buffer.from(pixel, 'base64'),
        })
      await click('确认上传')
    }
    await createRequire(__filename)('./consent.cjs')(page, origin, ['photo', 'vision'])
    await page.goto(origin + 'checkin/' + day)
    await upload(0)
    await see('这是哪种食物')
    await page.getByLabel('补充描述').fill('米饭')
    await click('重新识别')
    await see('120–140 kcal')
    await page.getByLabel('份量', { exact: true }).fill('150')
    await see('180–210 kcal')
    assert.ok(await page.getByRole('button',{name:'确认打卡'}).isDisabled())
    await page.getByLabel(/我已核对食物/).check()
    await click('确认打卡')
    await see('饮食打卡 · 1 条')
    await page.evaluate(() => {
      window.life = true
    })
    await upload(1)
    await page.locator('.sheet [aria-label*="图层"]').nth(1).waitFor()
    await click('自动排版')
    await page.getByLabel('文案草稿').fill('生活照与午餐')
    await click('保存手帐')
    await see('已保存 · v1')
    await page.reload()
    await see('已保存 · v1')
    await click('← 前一天')
    await click(day + ' 有手帐')
    await see('已保存 · v1')
    await see('180–210 kcal')
    assert.equal(await page.getByLabel('文案草稿').inputValue(), '生活照与午餐')
    assert.equal(recognition, 2)
    assert.ok(sticker > 0)
    assert.deepEqual(errors, [])
    console.log('PASS journal corrected, direct sticker, save, reload, calendar and day total')
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
