// Only used by TestPrivacyMySQL with synthetic login and a loopback Vite proxy.
async function run() {
  const { default: assert } = await import('node:assert/strict')
  const { createRequire } = await import('node:module')
  const { chromium } = createRequire(__filename)('playwright')
  const { createServer } = await import('vite')
  const [api, user] = process.argv.slice(2)
  assert.match(api, /^http:\/\/127\.0\.0\.1:\d+$/)
  const server = await createServer({ server: { host: '127.0.0.1', port: 34942, strictPort: true, hmr: false, proxy: { '/api': { target: api } } } })
  await server.listen()
  const host = server.resolvedUrls.local[0]
  const browser = await chromium.launch({executablePath:process.env.LEFIT_CHROMIUM,args:['--use-fake-device-for-media-stream','--use-fake-ui-for-media-stream']})
  try {
    for (const width of [1366,390]) {
      const context = await browser.newContext({ viewport: {width,height:844} })
      const page = await context.newPage()
      page.setDefaultTimeout(10000)
      let external=0, vision=0, fail=false
      await page.route('**/*', route => {
        const url=route.request().url()
        if (!url.startsWith(host)) {external++;return route.abort()}
        if (url.includes('/recognitions')) vision++
        if (fail && url.endsWith('/privacy/history')) return route.abort()
        return route.continue()
      })
      await page.goto(host+'login')
      const inputs=page.locator('.auth-card .el-input input')
      await inputs.first().fill(user)
      await inputs.nth(1).fill('synthetic-local-22')
      await page.locator('.auth-submit').press('Enter')
      await page.waitForURL('**/home')
      await page.getByText('健康与训练记录尚未开启').waitFor()
      await page.getByRole('button', {name:'我的', exact:true}).click()
      await page.locator('nav a[href="/privacy"]').click()
      const item = p => page.locator('[data-purpose="'+p+'"]')
      const decide = async (p,label) => {
        const response = page.waitForResponse(r=>r.url().endsWith('/privacy') && r.request().method()==='POST')
        await item(p).getByText(label,{exact:true}).press('Enter')
        assert.equal((await response).status(),200)
        await page.locator('.choices > button:enabled').waitFor()
      }
      const stale = await page.context().newPage()
      stale.setDefaultTimeout(8000)
      await stale.route('**/*', r => r.request().url().startsWith(host) ? r.continue() : r.abort())
      // Simulate a missed storage notification to exercise the actual stale revision.
      await stale.addInitScript(()=>window.addEventListener('storage',e=>{if(e.key==='lefit-privacy-change')e.stopImmediatePropagation()}))
      await stale.goto(host+'privacy')
      const grant=stale.locator('[data-purpose="health"]').getByText('单独同意并开启')
      await grant.waitFor()
      await decide('health','拒绝')
      await decide('health','单独同意并开启')
      await page.reload()
      await item('health').getByText('已开启').waitFor()
      await decide('health','撤回')
      const rejected=stale.waitForResponse(r=>r.url().endsWith('/privacy') && r.request().method()==='POST')
      await grant.click()
      assert.equal((await rejected).status(),409)
      await stale.locator('.choices [role=alert]').waitFor()
      await stale.close()
      await page.getByRole('button', {name:'训练', exact:true}).click()
      await page.locator('nav a[href="/equipment"]').click()
      await page.goBack()
      await item('health').getByText('已撤回').waitFor()
      fail=true
      await page.getByText('重新读取状态',{exact:true}).click()
      await page.locator('.choices [role=alert]').waitFor()
      fail=false
      await page.getByText('重新读取状态',{exact:true}).press('Enter')
      await item('health').waitFor()
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      await decide('photo','单独同意并开启')
      await page.locator('nav a[href="/checkin?section=journal"]').click()
      await page.getByText('选择图片',{exact:true}).waitFor()
      assert.equal(await page.getByText('选择图片',{exact:true}).count(),1)
      await page.evaluate(()=>{
        const get=navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices)
        navigator.mediaDevices.getUserMedia=async arg=>{window.media=await get(arg);return window.media}
      })
      await page.getByText('相机拍照',{exact:true}).click()
      await page.waitForFunction(()=>window.media?.active)
      await page.getByRole('button',{name:'取消',exact:true}).click()
      await page.waitForFunction(()=>window.media.getTracks().every(t=>t.readyState==='ended'))
      await page.evaluate(()=>{navigator.mediaDevices.getUserMedia=()=>Promise.reject(new Error('denied'))})
      await page.getByText('相机拍照',{exact:true}).click()
      await page.getByText(/未授权/).waitFor()
      await page.getByRole('button',{name:'取消',exact:true}).click()
      await page.getByText('手动录入',{exact:true}).click()
      await page.locator('.el-dialog:visible input').first().waitFor()
      const result=await page.evaluate(async()=>{
        const {cleanImage}=await import('/src/api/cleanImage.ts')
        const canvas=document.createElement('canvas')
        canvas.width=36;canvas.height=12
        const raw=new Uint8Array(await (await new Promise(resolve=>canvas.toBlob(resolve,'image/jpeg'))).arrayBuffer())
        const tag=[69,120,105,102,0,0,73,73,42,0,8,0,0,0,1,0,18,1,3,0,1,0,0,0,6,0,0,0,0,0,0,0,...new TextEncoder().encode('GPS_SYNTHETIC')]
        const file=new File([raw.slice(0,2),new Uint8Array([255,225,0,tag.length+2,...tag]),raw.slice(2)],'location.jpg',{type:'image/jpeg'})
        const clean=await cleanImage(file)
        const pic=await createImageBitmap(clean)
        const text=await clean.text()
        return [pic.width,pic.height,text.includes('GPS_SYNTHETIC'),text.includes('Exif')]
      })
      assert.deepEqual(result,[12,36,false,false])
      await page.goto(host+'privacy')
      await decide('photo','撤回')
      assert.equal(vision,0)
      assert.equal(external,0)
      console.log(width,'privacy reload/back/keyboard/retry OK, camera release/manual OK, JPEG 36x12 -> 12x36 EXIF=0 vision=0')
      await context.close()
    }
  } finally {await browser.close();await server.close()}
}
run().catch(e=>{console.error(e);process.exit(1)})
