// Run via TestPoseDesktop. Only the Vite test page receives synthetic points.

const vision = `
  import { squatFrame, plankFrame, pushup } from '/src/pose/poseFixtures.ts'
  export const FilesetResolver = { forVisionTasks: async () => ({}) }
  export const PoseLandmarker = {
    createFromOptions: async () => ({
      close() { window.closedModels++ },
      detectForVideo(_, t) {
        const f = window.pushup ? pushup(t, window.down ? 95 : 178) : window.plank ? plankFrame(t) : squatFrame(window.down ? 'down' : 'up', t)
        return { landmarks: [f.landmarks], worldLandmarks: [f.worldLandmarks] }
      }
    })
  }`

async function run() {
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { default: assert } = await import('node:assert/strict')
  const api = process.argv[2]
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const { createServer } = await import('vite')
  const server = await createServer({
    server: { host: '127.0.0.1', port: 0, hmr: false, proxy: { '/api': { target: api } } },
  })
  await server.listen()
  const host = server.resolvedUrls.local[0]
  const browser = await chromium.launch({
    executablePath: process.env.LEFIT_CHROMIUM,
    args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'],
  })
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, hasTouch: true })
  const capture = createRequire(__filename)('./ui-06.cjs')(page)
  page.setDefaultTimeout(18000)
  const errors = []
  const batches = []
  let offline = false
  let stub = false
  let failModel = false
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('request', (req) => {
    if (!req.url().startsWith(host) && !req.url().startsWith('blob:'))
      errors.push('external request ' + new URL(req.url()).origin + ' ' + req.resourceType())
    const body = req.postDataBuffer()
    if (!body) return
    if (
      body.length > 8192 ||
      !req.headers()['content-type']?.includes('application/json') ||
      /data:|base64|landmark|video|image|screenshot/i.test(body.toString())
    )
      errors.push(
        'unexpected payload ' +
          new URL(req.url()).origin +
          ' ' +
          body.length +
          ' ' +
          req.headers()['content-type'],
      )
    if (req.url().endsWith('/events')) batches.push(JSON.parse(body.toString()))
  })
  await page.route('**/*', async (route) => {
    if (!route.request().url().startsWith(host)) return route.abort()
    const path = new URL(route.request().url()).pathname
    if (stub && path.includes('mediapipe') && path.endsWith('.js'))
      return route.fulfill({ contentType: 'application/javascript', body: vision })
    if (failModel && path.endsWith('.task')) return route.abort()
    if (path.endsWith('/privacy'))
      return route.fulfill({
        json: {
          code: 0,
          data: { version: '2026-12-18.22', revision: 1, allowed: { health: true } },
        },
      })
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
    if (path.startsWith('/api/')) {
      if (offline && path.endsWith('/events')) return route.abort()
      return route.fulfill({
        response: await route.fetch({
          url: route
            .request()
            .url()
            .replace(host, api + '/'),
        }),
      })
    }
    return route.continue()
  })
  await page.addInitScript(() => {
    window.spoken = []
    Object.defineProperty(window, 'speechSynthesis', {
      value: {
        cancel() {},
        speak(v) {
          window.spoken.push(v.text)
        },
      },
    })
    window.blocked = []
    document.addEventListener('securitypolicyviolation', (e) => window.blocked.push(e.blockedURI))
    window.tracks = []
    window.closedModels = 0
    const open = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices)
    navigator.mediaDevices.getUserMedia = async (opts) => {
      if (window.noDevice) throw new DOMException('missing', 'NotFoundError')
      if (window.deny) throw new DOMException('denied', 'NotAllowedError')
      if (window.delayCamera)
        await new Promise((resolve) => {
          window.allowCamera = resolve
        })
      const stream = await open(opts)
      window.tracks.push(...stream.getTracks())
      return stream
    }
  })
  const text = (value) => page.getByText(value, { exact: false }).first().waitFor()
  const button = (name) => page.getByRole('button', { name, exact: true }).click()
  const released = async () =>
    assert.ok(
      await page.evaluate(
        () => window.tracks.length > 0 && window.tracks.every((t) => t.readyState === 'ended'),
      ),
    )
  try {
    await page.goto(host + 'pose')
    await page
      .getByRole('button', { name: /俯卧撑/ })
      .first()
      .click()
    await text('flare_elbow')
    await button('开始俯卧撑训练')
    await page.evaluate(() => (window.deny = true))
    await button('开启相机')
    await text('权限被拒绝')
    await page.evaluate(() => (window.deny = false))
    await page.evaluate(() => (window.noDevice = true))
    await button('重试相机')
    await text('未检测到可用摄像头')
    await page.evaluate(() => (window.noDevice = false))
    await page.evaluate(() => (window.delayCamera = true))
    await button('重试相机')
    await button('暂停并关闭相机')
    await page.evaluate(() => {
      window.delayCamera = false
      window.allowCamera()
    })
    await page.waitForFunction(
      () => window.tracks.length && window.tracks.every((t) => t.readyState === 'ended'),
    )
    failModel = true
    await button('开启相机')
    await text('姿态模型加载失败')
    await released()
    failModel = false
    await button('重试相机')
    await text('相机与模型就绪')
    await text('请后退')
    await page.evaluate(() => {
      Object.defineProperty(document, 'hidden', { value: true, configurable: true })
      document.dispatchEvent(new Event('visibilitychange'))
    })
    await text('相机已释放')
    await released()
    console.log('PASS camera denial, real model failure, retry, local inference, hidden release')
    await page.waitForFunction(() =>
      window.blocked.some((url) => url.startsWith('https://odml.pa.googleapis.com/')),
    )
    console.log('PASS MediaPipe logging blocked by document policy')
    stub = true
    await page.goto(host + 'workout')
    await button('无计划开始')
    await page.waitForURL(/workout\/\d+/)
    await page.locator('.el-select').first().click()
    await page.getByRole('option', { name: '深蹲', exact: true }).click()
    await button('添加动作')
    await page.getByText('姿态教练 · 深蹲').click()
    await button('开始深蹲训练')
    await text('相机未开启')
    assert.equal(await page.evaluate(() => window.tracks.length), 0)
    await capture('camera')
    await page.getByRole('button', { name: '开启相机' }).press('Enter')
    await text('膝角')
    await capture('live', false)
    await button('暂停并关闭相机')
    await released()
    await button('恢复训练')
    await text('膝角')
    await page.evaluate(() => (window.down = true))
    await text('下位')
    await page.evaluate(() => (window.down = false))
    await text('1 / 1')
    offline = true
    await button('结束训练并生成报告')
    await text('上报暂时失败')
    await released()
    offline = false
    await button('重试结束')
    await text('导入今日训练')
    assert.deepEqual(batches.at(-1), batches.at(-2))
    await page.reload()
    await text('建议 1 次')
    await capture('report')
    assert.equal(await page.locator('.import input').count(), 1)
    await page.locator('.import input').fill('2')
    await button('确认导入 1 组')
    await text('已导入训练第 1 组')
    await page.reload()
    await text('已导入训练第 1 组')
    assert.equal(await page.locator('.import input').count(), 0)
    await page.getByRole('link', { name: '返回本次动作', exact: true }).click()
    await text('未填重量 · 2 次')
    assert.ok(page.url().includes('#move-'))
    await button('结束训练')
    await text('训练已完成')
    await page.getByText('姿态报告 · 来源').click()
    await text('组次时间线')
    await page.goBack()
    await text('训练已完成')
    console.log(
      'PASS linked squat, pause, network replay, refresh, correction, import, finish and back',
    )
    await page.goto(host + 'workout')
    await button('无计划开始')
    await page.waitForURL(/workout\/\d+/)
    async function linkMove(name) {
      await page.locator('.el-select').last().click()
      await page.getByRole('option', { name, exact: true }).click()
      await button('添加动作')
      await page.getByText('姿态教练 · ' + name).click()
    }
    await linkMove('俯卧撑')
    await text('flare_elbow')
    await button('开始俯卧撑训练')
    await page.evaluate(() => (window.pushup = true))
    await button('开启相机')
    await text('肘角')
    await page.evaluate(() => (window.down = true))
    await text('下位')
    await page.evaluate(() => (window.down = false))
    await text('1 / 1')
    await button('结束训练并生成报告')
    await text('俯卧撑训练报告')
    assert.ok(await page.evaluate(() => window.spoken.length > 0))
    await text('导入今日训练')
    await text('下放幅度不足')
    assert.ok(batches.some((b) => b.reps.some((r) => r.issue_codes.includes('shallow_rep'))))
    assert.ok(!JSON.stringify(batches).includes('flare_elbow'))
    console.log('PASS side pushup partial rep without flare')
    await page.getByRole('link', { name: '返回本次动作', exact: true }).click()
    await linkMove('平板支撑')
    await button('开始平板支撑训练')
    await page.evaluate(() => (window.plank = true))
    await button('开启相机')
    await text('有效保持')
    await page.waitForTimeout(1200)
    await button('结束训练并生成报告')
    await text('平板支撑训练报告')
    await button('确认导入 1 组')
    await text('已导入训练第 1 组')
    await page.getByRole('link', { name: '返回本次动作', exact: true }).click()
    await page.getByText('姿态教练 · 俯卧撑').click()
    await button('开始俯卧撑训练')
    await page.evaluate(() => (window.deny = true))
    await button('开启相机')
    await text('权限被拒绝')
    await page.getByRole('link', { name: '返回本次动作', exact: true }).click()
    await page.getByLabel('次数', { exact: true }).first().fill('6')
    await button('完成本组')
    await text('未填重量 · 6 次')
    await button('结束训练')
    await text('训练已完成')
    console.log('PASS linked pushup and plank, speech dispatch, denial then manual entry')

    assert.ok(batches.some((b) => b.valid_duration_ms > 1000 && b.reps.length === 0))
    await page.goto(host + 'pose')
    await button('开始深蹲训练')
    await button('开启相机')
    await text('膝角')
    await page.waitForTimeout(500)
    const sent = page.waitForResponse((r) => r.url().endsWith('/events') && r.ok())
    await button('暂停并关闭相机')
    await sent
    await page.reload()
    await text('会话已有上传记录')
    await button('结束训练并生成报告')
    await text('本次数据不完整')
    await text('独立分析')
    assert.equal(await page.locator('.import').count(), 0)
    assert.equal(await page.getByText('质量分明细').count(), 0)
    console.log('PASS refresh with server batches degrades report')
    await page.goto(host + 'pose')
    await button('开始深蹲训练')
    await button('开启相机')
    await text('模型就绪')
    await page.evaluate(() => window.dispatchEvent(new Event('pagehide')))
    await released()
    await button('开启相机')
    await text('模型就绪')
    await page.getByText('返回姿态教练').click()
    await released()
    assert.ok(await page.evaluate(() => window.closedModels > 0))
    console.log('PASS plank, route leave, checked JSON batches', batches.length)
    assert.deepEqual(errors, [])
  } catch (e) {
    console.error(errors, (await page.locator('body').innerText()).slice(0, 800))
    throw e
  } finally {
    await page.unrouteAll({ behavior: 'wait' })
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exit(1)
})
