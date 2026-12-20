// Drive real decisions on the isolated test account. Fail on a stale or refused decision.
module.exports = async (page, origin, purposes, label = '单独同意并开启') => {
  await page.goto(origin + 'privacy')
  for (const purpose of purposes) {
    const item = page.locator('[data-purpose="' + purpose + '"]')
    const result = page.waitForResponse(r => r.url().endsWith('/api/v1/privacy') && r.request().method() === 'POST')
    await item.getByRole('button', { name: label, exact: true }).press('Enter')
    if ((await result).status() !== 200) throw Error('privacy decision failed')
    await page.locator('.choices > button:enabled').waitFor()
    await item.getByText(label === '撤回' ? '已撤回' : '已开启', { exact: true }).waitFor()
  }
}
