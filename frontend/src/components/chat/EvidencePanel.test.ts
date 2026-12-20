import { mount, RouterLinkStub } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EvidencePanel from './EvidencePanel.vue'
import type { ChatEvidence } from '@/types/chat'

function show(evidence: ChatEvidence) {
  return mount(EvidencePanel, {
    props: { evidence },
    global: { stubs: { RouterLink: RouterLinkStub } },
  })
}

const dates = { from: '2026-12-10', to: '2026-12-16' }
describe('chat evidence', () => {
  it('uses the report id, food date and calendar, never a server supplied path', () => {
    const panel = show({
      kind: 'adjust',
      items: [
        { ...dates, record: 'food', summary: '记录 1 天' },
        { ...dates, record: 'pose', report_id: 24, summary: '<img src=x>' },
      ],
      missing: ['今日问卷'],
    })
    expect(panel.findAllComponents(RouterLinkStub).map((link) => link.props('to'))).toEqual([
      '/checkin/2026-12-16', '/pose/reports/24', '/cycles',
    ])
    expect(panel.text()).toContain('2026-12-10 至 2026-12-16')
    expect(panel.text()).toContain('待核对 · 今日问卷')
    expect(panel.find('img').exists()).toBe(false)
  })

  it('handles empty and unauthorized memory without a report or adjustment action', () => {
    const panel = show({ kind: 'review', items: [], missing: ['可检索的历史偏好'] })
    expect(panel.findComponent(RouterLinkStub).exists()).toBe(false)
    expect(panel.text()).toContain('可检索的历史偏好')
  })
})
