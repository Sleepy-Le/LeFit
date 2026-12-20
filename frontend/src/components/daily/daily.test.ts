import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import ElementPlus from 'element-plus'
import type { DailyView } from '@/types/daily'
import { listCategories } from '@/api/equipment'
import DailyForm from './DailyForm.vue'
import FactsPanel from './FactsPanel.vue'

vi.mock('@/api/equipment', () => ({ listCategories: vi.fn(async () => []) }))
function sample() {
  const day = {
    from: '2026-12-01',
    to: '2026-12-01',
    nutrition: {
      days: 1,
      entries: 1,
      available: true,
      kcal_min: 0,
      kcal_max: 100,
      complete_days: 0,
      partial_days: 0,
    },
    training: { days: 0, available: false, planned_sets: 0, completion_pct: null, rpe_count: 0 },
    pose: { days: 0, usable: 0, reports: 1, degraded: 1, available: false, issues: {} },
    survey: {
      days: 0,
      avg_sleep_hours: null,
      avg_fatigue: null,
      fatigue_days: 0,
      sleep_days: 0,
      discomfort_days: 0,
    },
  }
  return {
    date: day.to,
    day,
    recent: day,
    previous: day,
    trend: 'insufficient',
    facts_version: 'fixture',
    decision: { rule_version: 'daily-v1' },
    survey: {
      sleep_hours: null,
      available_minutes: null,
      discomfort: null,
      fatigue: null,
      soreness: null,
      equipment_category_ids: null,
      diet_complete: null,
      version: 0,
      food_version: 'abc',
    },
  } as unknown as DailyView
}
const global = { plugins: [ElementPlus] }
it('keeps missing fields null and sends explicit zeros and empty lists', async () => {
  const w = mount(DailyForm, { props: { data: sample(), saving: false }, global })
  await flushPromises()
  await w.get('form').trigger('submit')
  expect(w.emitted('save')?.[0][0]).toEqual(sample().survey)
  await w.get('input[type=number]').setValue('0')
  const fields = w.findAll('select')
  await fields[1].setValue('false')
  await fields[2].setValue('none')
  await fields[3].setValue('none')
  await fields[4].setValue('true')
  await w.get('form').trigger('submit')
  expect(w.emitted('save')?.[1][0]).toMatchObject({
    sleep_hours: 0,
    discomfort: false,
    soreness: [],
    equipment_category_ids: [],
    diet_complete: true,
  })
  w.unmount()
})
it('blocks empty selection and retries category loading without losing answers', async () => {
  vi.mocked(listCategories)
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValueOnce([{ id: 7, name: '力量区', equipment_count: 1, sort_order: 1 }])
  const w = mount(DailyForm, { props: { data: sample(), saving: false }, global })
  await flushPromises()
  await w.findAll('select')[3].setValue('some')
  await w.get('form').trigger('submit')
  expect(w.emitted('save')).toBeUndefined()
  await w.get('button').trigger('click')
  await flushPromises()
  await w.get('input[type=checkbox]').setValue(true)
  await w.get('form').trigger('submit')
  expect(w.emitted('save')?.[0][0]).toMatchObject({ equipment_category_ids: [7] })
  w.unmount()
})
it('separates recorded calories, coverage, missing performance and degraded reports', async () => {
  const w = mount(FactsPanel, { props: { data: sample() } })
  for (const x of ['0–100 千卡', '实际摄入未知', '完成率 未知', '降级 1 份', '动作质量未知'])
    expect(w.text()).toContain(x)
  await w.findAll('button')[1].trigger('click')
  expect(w.text()).toContain('暂不比较')
  w.unmount()
})
