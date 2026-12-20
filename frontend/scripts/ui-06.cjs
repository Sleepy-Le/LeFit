// Opt-in evidence from the local Go browser fixtures only.
module.exports = (page) => {
  if (!process.env.LEFIT_UI06_DIR) return async () => {}
  page.on('console', (m) => {
    if (['warning', 'error'].includes(m.type()))
      console.log('console', m.type(), m.text().split(' ').slice(0, 3).join(' ').slice(0, 50))
  })
  page.on('response', (r) => {
    if (r.status() >= 400)
      console.log('HTTP', r.status(), new URL(r.url()).pathname.replace(/\d+/g, '#'))
  })
  return async (name, save = true) => {
    for (const [width, height] of [
      [844, 390],
      [360, 800],
      [390, 844],
      [1440, 900],
    ]) {
      await page.setViewportSize({ width, height })
      await page.evaluate(() => window.scrollTo(0, 0))
      if (width === 390 && name === 'cycle') {
        await page.waitForTimeout(250)
        await page.screenshot({ path: process.env.LEFIT_UI06_DIR + '/week-390.png' })
      }
      if (width === 390 && ['cycle', 'report'].includes(name)) {
        await page
          .locator(name === 'cycle' ? '.detail aside' : '.import')
          .evaluate((el) =>
            window.scrollBy(0, el.getBoundingClientRect().top - (name === 'report' ? 270 : 230)),
          )
      }
      await page.waitForTimeout(300)
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      if (width === 360) {
        const enlarged = await page.evaluate(() => {
          document.documentElement.style.fontSize = '125%'
          const excess = document.documentElement.scrollWidth - innerWidth
          document.documentElement.style.fontSize = ''
          return excess
        })
        if (enlarged > 0) throw Error(name + ' enlarged overflow ' + enlarged)
      }
      if (overflow > 0) throw Error(name + ' ' + width + ' overflow ' + overflow)
      if (save && [1440, 390].includes(width))
        await page.screenshot({
          path: process.env.LEFIT_UI06_DIR + '/' + name + '-' + width + '.png',
          animations: 'disabled',
          fullPage: false,
        })
    }
    console.log('PASS viewports', name)
  }
}
