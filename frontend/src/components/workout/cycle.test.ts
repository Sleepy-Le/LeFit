import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import type { Proposal } from '@/api/cycles'
import CycleDiff from './CycleDiff.vue'

const target = {
  name: '测试推',
  equipment_id: 1,
  exercise_id: 4,
  equipment_name: '器械甲',
  sets: 4,
  reps: '10',
  duration_seconds: null,
  rpe: 7,
  rest_seconds: 60,
}
const date = '2026-12-07'
const proposal: Proposal = {
  key: 'a',
  kind: 'daily',
  date,
  expires: date,
  input_version: 'snapshot',
  rule_version: 'rule',
  before: { scheduled: date, state: 'pending', targets: [target] },
  after: {
    scheduled: date,
    state: 'pending',
    targets: [
      {
        ...target,
        name: '替代推',
        sets: 2,
        exercise_id: 5,
        equipment_id: null,
        equipment_name: '',
      },
    ],
  },
  sources: ['equipment_exercises'],
  reasons: ['缺少器械'],
}
it('shows both versions, source, expiry and reason', () => {
  const view = mount(CycleDiff, { props: { proposal } })
  for (const text of [
    '测试推',
    '器械甲',
    '替代推',
    '4 组',
    '2 组',
    '已发布动作库',
    'snapshot',
    'rule',
    date,
    '缺少器械',
  ])
    expect(view.text()).toContain(text)
})
it('shows equipment changes even when exercise and sets stay the same', () => {
  const after = {
    ...proposal.before,
    targets: [{ ...target, equipment_id: 9, equipment_name: '器械乙' }],
  }
  const view = mount(CycleDiff, { props: { proposal: { ...proposal, after } } })
  expect(view.text()).toContain('器械乙')
})
it('shows schedule changes separately from target adjustments', () => {
  const view = mount(CycleDiff, {
    props: {
      proposal: {
        ...proposal,
        key: '',
        after: { ...proposal.before, state: 'rest', scheduled: '2026-12-09' },
      },
    },
  })
  expect(view.text()).toContain('2026-12-07 → 2026-12-09')
  expect(view.text()).toContain('待训练 → 休息')
  expect(view.find('details').exists()).toBe(false)
})
