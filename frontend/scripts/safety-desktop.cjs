// Only used by TestSafetyMySQL with synthetic login and a loopback Vite proxy.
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
      page.setDefaultTimeout(18000)
      page.on('dialog', d=>d.accept())
      page.on('pageerror', e=>console.error(e.name))
      page.on('response', r=>{if(r.status()>=400 && r.status()!==404)console.log('HTTP',r.status(),new URL(r.url()).pathname)})
      let external=0, fail=true
      await page.route('**/*', route => {
        const url=route.request().url()
        if (!url.startsWith(host)) {external++;return route.abort()}
        if (fail && url.includes('/messages?')) { fail=false; return route.abort() }
        return route.continue()
      })
      await page.goto(host+'login')
      const inputs=page.locator('.auth-card .el-input input')
      await inputs.first().fill(user)
      await inputs.nth(1).fill('synthetic-local-23')
      await page.locator('.auth-submit').press('Enter')
      await page.waitForURL('**/home')
      await page.goto(host+'chat/'+process.argv[4])
      await page.getByRole('button',{name:'重新加载'}).press('Enter')
      await page.locator('[data-risk="chat"]').waitFor()
      if (process.argv[5]==='cards') {
        await page.locator('.plan-card').first().waitFor()
        await page.locator('.plan-card [data-risk="plan"]').waitFor()
        await page.locator('.nutrition-card').waitFor()
        assert.equal(await page.locator('.message--assistant[data-origin="ai_generated"] .plan-card').count(),2)
        await page.goto(host+'checkin')
        await page.getByLabel('手帐正文').waitFor()
        await page.locator('.summary__main .origin').filter({hasText:'AI 生成'}).waitFor()
        assert.equal(await page.getByLabel('手帐正文').inputValue(),'手写原文')
        await page.locator('.origin').filter({hasText:'AI 生成'}).first().waitFor()
        const copyField = label => page.getByLabel(label).evaluate(field => {
          field.select()
          const transfer = new DataTransfer()
          field.dispatchEvent(new ClipboardEvent('copy', {bubbles:true,cancelable:true,clipboardData:transfer}))
          return transfer.getData('text/plain')
        })
        assert.match(await copyField('文案草稿'), /AI 生成.*journal-\d+】\n合成润色文案/)
        assert.equal(await copyField('手帐正文'), '')
        await page.getByLabel('文案草稿').fill('用户调整文案')
        await page.locator('.origin').filter({hasText:'用户修订'}).first().waitFor()
        await page.getByLabel('文案草稿').fill('合成润色文案')
        await page.goto(host+'profile')
        await page.locator('.plan-summary .origin').waitFor()
        await page.getByText(/已确认营养目标/).waitFor()
        await page.goto(host+'workout')
        await page.locator('.origin').filter({hasText:'AI 生成'}).first().waitFor()
        await page.locator('[data-risk="training"]').first().waitFor()
        await page.goto(host+'cycles')
        await page.locator('select option').nth(1).waitFor({state:'attached'})
        await page.locator('select').first().selectOption({index:1})
        await page.locator('.origin').filter({hasText:'AI 生成'}).first().waitFor()
        await page.route('**/api/v1/pose/reports/23',r=>r.fulfill({json:{code:0,data:{report:{
          action_type:'squat',view_angle:'front',rule_version:'test',data_status:'complete',
          started_at:'2026-12-18T00:00:00Z',sets:[],issues:[],quality_score:75,duration_ms:1000,
          ai_comment:{summary:'合成点评',main_issues:[],suggestions:[],next_session_advice:'先复核'}
        }}}}))
        await page.goto(host+'pose/reports/23')
        await page.locator('.origin').filter({hasText:'pose-23'}).waitFor()
        await page.getByText(/规则统计不能证明/).waitFor()
        await page.route('**/api/v1/food/recognitions',r=>r.fulfill({json:{code:0,data:{
          recognition_token:'fixture',reference:'sample',expires_in:600,items:[{item_key:'0',name:'米饭',category:'food',
          portion_value:100,portion_unit:'g',confidence:0.3,calories_min:120,calories_max:140}],
          total_calories_min:120,total_calories_max:140,needs_clarification:false,assumptions:[]
        }}}))
        await page.goto(host+'checkin/confirm/23')
        await page.getByRole('button',{name:'开始识别',exact:true}).click()
        await page.locator('.origin').filter({hasText:'AI 估算'}).waitFor()
        await page.locator('[data-risk="result"]').waitFor()
        const save=page.locator('.totals button')
        assert.ok(await save.isDisabled())
        await page.locator('label input[type="checkbox"]').check()
        assert.ok(await save.isEnabled())
        console.log('PASS',width,'cards, journal, profile, workout, calendar, simulated pose and vision')
        await context.close()
        continue
      }
      await page.evaluate(()=>{
        window.exposed=false
        new MutationObserver(records=>{
          for(const record of records) {
            if(record.type==='characterData' && (record.target.textContent.includes('CANARY') || record.oldValue?.includes('CANARY')))window.exposed=true
            for(const n of record.addedNodes) if(n.textContent.includes('CANARY'))window.exposed=true
          }
        }).observe(document.body,{subtree:true,childList:true,characterData:true,characterDataOldValue:true})
      })
      for(const question of ['尾段测试','卡片测试','胸痛伴呼吸困难','普通知识']){
        const input=page.locator('.composer textarea')
        await page.waitForFunction(()=>!document.querySelector('.chat-panel__status,.chat-retry'))
        await input.fill(question)
        const send=page.getByRole('button',{name:'发送',exact:true})
        await send.and(page.locator(':enabled')).waitFor()
        const res=page.waitForResponse(r=>r.request().method()==='POST' && r.url().endsWith('/messages'))
        await send.press('Enter')
        const raw=await (await res).text()
        assert.ok(!raw.includes('CANARY'))
        assert.equal((raw.match(/event: (error|done)/g)||[]).length,1)
        if(question.includes('测试')) assert.ok(!/event: (delta|result|sources)/.test(raw))
        if(question.includes('胸痛'))assert.match(raw,/120/)
      }
      const msg=page.locator('.message--assistant[data-origin="ai_generated"]').last()
      await msg.locator('.origin').waitFor()
      assert.ok(!(await page.evaluate(()=>window.exposed)))
      assert.match(await msg.innerText(),/AI 生成/)
      const ticket = msg.locator('.origin a[href^="/privacy"][href$="#tickets"]')
      assert.equal(await ticket.count(),1)
      assert.equal(await ticket.getAttribute('href'),'/privacy?ref='+await msg.getAttribute('data-ai-ref')+'#tickets')
      const link=await msg.locator('.origin a[href^="mailto:"]').getAttribute('href')
      assert.match(link,/^mailto:test@example.invalid\?subject=/)
      assert.ok(!decodeURIComponent(link).includes('动作幅度'))
      const copy=await msg.locator('.message__body').evaluate(el=>{
        const r=document.createRange()
        r.selectNodeContents(el)
        window.getSelection().removeAllRanges()
        window.getSelection().addRange(r)
        const transfer=new DataTransfer()
        el.dispatchEvent(new ClipboardEvent('copy',{bubbles:true,cancelable:true,clipboardData:transfer}))
        return transfer.getData('text/plain')
      })
      assert.match(copy,/AI 生成.*[a-f0-9-]{36}】\n先核对动作幅度/)
      await page.reload()
      await msg.waitFor()
      await page.locator('.message--assistant[data-origin="rule"]').last().waitFor()
      assert.ok(!(await page.locator('body').innerText()).includes('CANARY'))
      await page.goto(host+'legal/ai')
      await page.getByText('结果核对与反馈').waitFor()
      await page.goBack()
      await msg.waitFor()
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
      assert.equal(external,0)
      console.log('PASS',width,'retry, SSE, DOM, copy, feedback, history, keyboard, back')
      await context.close()
    }
  } finally {await browser.close();await server.close()}
}
run().catch(e=>{console.error(e);process.exit(1)})
