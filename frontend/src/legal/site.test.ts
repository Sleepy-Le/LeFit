import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import axios from 'axios'
import { compatible, failed, loadSite, revisions, site, trustedRecord } from './site'
import SiteFooter from '@/components/legal/SiteFooter.vue'
import LegalArticle from '@/components/legal/LegalArticle.vue'

const valid = {
  url: 'https://beian.mps.gov.cn/#/query/webSearch?code=00000000000000',
  number: '测公网安备 00000000000000 号',
  icon: '/record.png',
}

beforeEach(() => {
  vi.restoreAllMocks()
  site.value = undefined
  failed.value = false
})
describe('公开信息', () => {
  it('公安备案默认连同图标隐藏，完整且编号一致才显示', () => {
    expect(mount(SiteFooter).findAll('img')).toHaveLength(0)
    expect(trustedRecord(valid)).toEqual(valid)
    for (const patch of [
      { icon: 'https://example.invalid/logo' },
      { number: '' },
      { icon: '' },
      { url: 'javascript:alert(1)' },
      { url: valid.url.replace('gov.cn', 'gov.cn.evil.invalid') },
      { url: valid.url.replace(/0$/, '1') },
    ])
      expect(trustedRecord({ ...valid, ...patch })).toBeUndefined()
  })
  it('加载失败允许重试，网页和接口版本须一致', async () => {
    const ok = (versions: typeof revisions) => ({ data: { code: 0, data: { versions } } })
    vi.spyOn(axios, 'get')
      .mockRejectedValueOnce(new Error())
      .mockResolvedValueOnce(ok({ ...revisions, privacy: 'other' }))
      .mockResolvedValueOnce(ok(revisions))
    await loadSite()
    expect(failed.value).toBe(true)
    await loadSite()
    expect(failed.value).toBe(false)
    expect(compatible.value).toBe(false)
    await loadSite()
    expect(compatible.value).toBe(true)
  })
  it('明确提示未知版本，不把现行文本当作历史快照', () => {
    const doc = mount(LegalArticle, { props: { doc: 'terms', version: 'unknown' } })
    expect(doc.text()).toContain('未找到指定文件')
    expect(doc.find('section').exists()).toBe(false)
  })
})
