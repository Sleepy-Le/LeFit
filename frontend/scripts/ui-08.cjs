const load = process.getBuiltinModule('node:module').createRequire(__filename)
const fs = load('node:fs'),
  path = load('node:path'),
  assert = load('node:assert/strict')
const { fixtures, today } = load('./ui-fixtures.cjs')
const webkit = process.argv[2] === 'webkit'
const out = path.resolve(__dirname, '../../docs/ui-acceptance/08', webkit ? 'webkit' : '.')
fs.mkdirSync(out, { recursive: true })
const sizes = [
  [360, 800],
  [1440, 900],
  [390, 844],
  [844, 390],
  [768, 1024],
  [1024, 768],
  [1366, 768],
  [1920, 1080],
  [430, 932],
]
const routes = [
  ...fs
    .readFileSync('src/router/index.ts', 'utf8')
    .matchAll(/path:\s*'([^']*)',\s*name:\s*'([^']+)'/g),
].map(([, s, name]) => [name, (name.startsWith('admin-') ? '/admin/' : '/') + s.replace(/^\//, '')])
const moves = ['哑铃深蹲', '平板支撑'].map((name, i) => ({
  id: i + 1,
  exercise_id: i + 1,
  workout_id: 77,
  name,
  rest_seconds: 45,
  target: { name, sets: 3, reps: '8–10' },
  sets: [1, 2, 3].map((n) => ({ id: n + i * 3, status: 'pending', weight_kg: null, reps: null })),
}))
const workout = {
  id: 77,
  title: '下肢与核心训练',
  training_date: today,
  started_at: new Date(Date.now() - 183000).toISOString(),
  paused_ms: 0,
  version: 1,
  status: 'active',
  planned_sets: 6,
  completed_sets: 0,
  effective_sets: 0,
  skipped_sets: 0,
  moves,
}
const data = {
  ...fixtures,
  '/privacy': {
    version: '2026-12-18.22',
    revision: 1,
    allowed: { health: true, photo: true, vision: true, ai: true, memory: false },
  },
  ['/food/journal/' + today]: {
    page_id: 88,
    page: {
      version: 2,
      body: '风吹过树梢，光落在脚边。\n回家做了一盘蔬果沙拉。',
      draft: '',
      theme: 'linen',
      mood: '',
      layers: [41, 42].map((file_id, i) => ({
        id: 'life' + i,
        file_id,
        x: 0.5,
        y: 0.5,
        z_index: i,
        rotation: 0,
        scale: 1,
        style: 'original',
        content: '',
        checkin_id: null,
      })),
    },
    sources: [],
  },
  '/food/summary': {
    ...fixtures['/food/summary'],
    nutrition_status: 'complete',
    calories_known: true,
    checkin_count: 2,
    total_calories_min: 1260,
    total_calories_max: 1260,
    calorie_target_kcal: 1950,
  },
  '/cycles': {
    ...fixtures['/cycles'],
    cycle: { minutes: 40, start_date: today },
    slots: [
      { scheduled: today, id: 4, focus: '全身力量训练', state: 'pending', targets: [{}, {}, {}] },
    ],
  },
  '/workouts/77': workout,
  '/exercises': {
    items: moves.map((m) => ({
      id: m.id,
      name: m.name,
      steps: '双手握住哑铃，双脚自然分开。\n屈髋下蹲，保持躯干稳定。\n脚掌踩稳地面，平稳起身。',
      source: '本地测试动作库',
    })),
    muscles: [],
  },
}
const results = []
async function check(browser, host, width, height) {
  const touch = width < 1024,
    ctx = await browser.newContext({
      viewport: { width, height },
      hasTouch: touch,
      isMobile: touch,
      locale: 'zh-CN',
      reducedMotion: 'reduce',
    })
  const p = await ctx.newPage()
  p.setDefaultTimeout(6000)
  let role = '',
    issues = [],
    missing = [],
    viewportWarnings = 0
  p.on('pageerror', (e) => issues.push(e.name))
  p.on('console', (m) => {
    if (
      webkit &&
      m.text() === 'Viewport argument key "interactive-widget" not recognized and ignored.'
    ) {
      viewportWarnings++
      return
    }
    if (['warning', 'error'].includes(m.type()) && !/401|404/.test(m.text())) issues.push(m.type())
  })
  await ctx.route('**/*', async (r) => {
    const q = r.request(),
      u = new URL(q.url())
    if (u.origin !== host) {
      issues.push('external')
      return r.abort()
    }
    if (u.pathname.startsWith('/test-images/'))
      return r.fulfill({
        path: path.join(
          __dirname,
          'fixtures',
          u.pathname.endsWith('41') ? 'woods.jpg' : 'meal.jpg',
        ),
        contentType: 'image/jpeg',
      })
    if (!u.pathname.startsWith('/api/')) return r.continue()
    const key = u.pathname.slice(7)
    if (key === '/auth/refresh')
      return role
        ? r.fulfill({
            json: {
              code: 0,
              data: { user: { id: 7, role, username: '小禾' }, access_token: 'fixture' },
            },
          })
        : r.fulfill({ status: 401, json: { code: 401 } })
    if (q.method() !== 'GET' || (!role && !key.startsWith('/public/'))) {
      issues.push('unexpected ' + key)
      return r.abort()
    }
    let d =
      key === '/profile' && new URL(p.url()).pathname === '/home' ? { profile: {} } : data[key]
    if (key.startsWith('/files/')) d = { url: host + '/test-images/' + key.split('/')[2] }
    if (key.endsWith('/history') && !d) d = []
    if (!d) {
      if (!key.startsWith('/admin/') && !key.endsWith('/999')) issues.push('missing fixture')
      missing.push(key)
      return r.fulfill({ status: 404, json: { code: 404, message: '测试记录不存在' } })
    }
    return r.fulfill({ json: { code: 0, data: d } })
  })
  async function snap(name, route, zoom = false) {
    await p.waitForTimeout(250)
    const file = name + '-' + width + (zoom ? '-200' : '') + '.png'
    const info = await p.evaluate(() => ({
      width: document.documentElement.scrollWidth,
      active: document
        .querySelector('.masthead .tab.active,.masthead .tab[aria-current]')
        ?.textContent.trim(),
      height: document.documentElement.scrollHeight,
    }))
    if (['guest', 'home', 'login'].includes(name)) {
      const ok = await p.evaluate(() => {
        const rect = (s) => document.querySelector(s)?.getBoundingClientRect()
        const brand = rect('.bar .wordmark'),
          nav = rect('.bar nav'),
          login = rect('.sign-in')
        return (
          brand &&
          (nav.top >= brand.bottom || brand.right <= nav.left) &&
          (!login ||
            (login.left >= brand.right && (nav.top >= brand.bottom || login.left >= nav.right)))
        )
      })
      if (!ok) issues.push('header overlap')
    }
    await p.screenshot({ path: path.join(out, file), animations: 'disabled' })
    const row = {
      name,
      route,
      file,
      viewportWarnings,
      ...info,
      viewport: [width, height],
      issues,
      missing,
      url: new URL(p.url()).pathname,
    }
    if (new URL(host + route).pathname !== row.url) issues.push('redirect')
    results.push(row)
    console.log(JSON.stringify(row))
    issues = []
    missing = []
    viewportWarnings = 0
  }
  for (const [name, url, selector] of [
    ['guest', '/', '.sign-in'],
    ['login', '/login', '.auth-card'],
    ['home', '/home', '.home .facts'],
    ['workout', '/workout/77', '.complete'],
  ]) {
    if (name === 'home') role = 'USER'
    if (name === 'login') {
      const l = p.locator('.sign-in')
      await (touch ? l.tap() : l.click())
    } else await p.goto(host + url)
    await p.locator(selector).first().waitFor()
    if (name === 'login') assert.equal(await p.evaluate(() => scrollY), 0)
    if (name === 'home')
      await p.waitForFunction(
        () =>
          [...document.querySelectorAll('.paper img')].filter((i) => i.naturalWidth).length === 2,
      )
    await snap(name, url)
    if ([360, 1024, 1440].includes(width)) {
      await p.evaluate(() => (document.documentElement.style.fontSize = '200%'))
      await snap(name, url, true)
      await p.evaluate(() => (document.documentElement.style.fontSize = ''))
    }
  }
  if (width === 390) {
    await p.setViewportSize({ width: 844, height: 390 })
    await p.locator('.complete').waitFor()
    assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    await p.setViewportSize({ width, height })
  }
  if ([360, 1440].includes(width)) {
    for (const [name, s] of routes) {
      if (['guest', 'home', 'login', 'workout'].includes(name)) continue
      role = name.startsWith('admin-')
        ? 'ADMIN'
        : ['legal', 'register', 'forbidden', 'not-found'].includes(name)
          ? ''
          : 'USER'
      const url =
        {
          legal: '/legal/privacy',
          'not-found': '/missing',
          checkin: '/checkin/' + today + '?section=journal',
          chat: '/chat',
        }[name] || s.replace(/:\w+\??/g, '999')
      await p.goto(host + url)
      await p.waitForTimeout(460)
      await snap(name, url)
    }
  }
  await ctx.close()
}
async function run() {
  const { preview } = await import('vite')
  const server = await preview({ configFile: false, preview: { host: '127.0.0.1', port: 0 } })
  const browser = webkit
    ? await load('playwright').webkit.launch()
    : await load('playwright').chromium.launch({ executablePath: process.env.LEFIT_CHROMIUM })
  try {
    for (let i = 0; i < sizes.length; i += 3)
      await Promise.all(
        sizes
          .slice(i, i + 3)
          .map((size) => check(browser, server.resolvedUrls.local[0].replace(/\/$/, ''), ...size)),
      )
    fs.writeFileSync(
      path.join(out, 'routes.json'),
      JSON.stringify({ browser: browser.version(), routes, results }, null, 2),
    )
    assert(!results.some((r) => r.width > r.viewport[0] || r.issues.length))
  } finally {
    await browser.close()
    await server.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
