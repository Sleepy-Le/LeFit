import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import ElementPlus from 'element-plus'
import { overview } from '@/api/workout'
import type { Workout, WorkoutSet, WorkoutSummary } from '@/types/workout'
import SetRow from './SetRow.vue'
import Summary from './WorkoutSummary.vue'
import { clock, record, totals } from './format'

vi.mock('@/api/workout', () => ({ overview: vi.fn() }))
const row: WorkoutSet = {
  id: 32,
  status: 'pending',
  pose_session_id: null,
  reps: null,
  duration_seconds: null,
  weight_kg: null,
  rpe: null,
  warmup: false,
  bodyweight: false,
}
const data: WorkoutSummary = {
  id: 77,
  title: '测试',
  training_date: '2026-12-15',
  status: 'finished',
  planned_sets: 4,
  completed_sets: 3,
  effective_sets: 2,
  skipped_sets: 1,
  volume_kg: null,
  elapsed_seconds: 70,
}

it('keeps blank weight unknown and submits stable ids for bodyweight and timed sets', async () => {
  const view = mount(SetRow, {
    props: { row, index: 2, moveId: 6, finished: false, locked: false, removable: true },
    global: { plugins: [ElementPlus], stubs: { RouterLink: true } },
  })
  const inputs = view.findAll('input')
  await inputs[0].setValue('7')
  await inputs[0].setValue('')
  await inputs[2].setValue('35')
  await inputs[4].setValue(true)
  await view.get('form').trigger('submit')
  expect(view.emitted('change')?.[0][0]).toMatchObject({
    action: 'save',
    move_id: 6,
    set_id: 32,
    actual: { duration_seconds: 35, bodyweight: true, weight_kg: null, reps: null },
  })
  await view.findAll('button')[1].trigger('click')
  expect(view.emitted('change')?.[1][0]).toMatchObject({
    actual: { status: 'skipped', duration_seconds: null, bodyweight: false },
  })
  view.unmount()
})
it('freezes elapsed time and rest after pause and reload across midnight', () => {
  const w = {
    started_at: '2026-12-15T23:59:30+08:00',
    paused_ms: 0,
    paused_at: '2026-12-15T23:59:40+08:00',
    rest_until: '2026-12-16T00:00:30+08:00',
  } as Workout
  expect(clock(w, Date.parse('2026-12-16T00:02:00+08:00'))).toEqual({ seconds: 10, rest: 50 })
})
it('distinguishes planned, completed and effective counts without fabricating load', () => {
  expect(totals(data)).toContain('目标 4 组 · 完成 3 组 · 跳过 1 组 · 有效 2 组')
  expect(totals(data)).toContain('容量 —')
  expect(record({ ...row, status: 'completed', reps: 8 })).toContain('未填重量')
  expect(record({ ...row, status: 'completed', weight_kg: 0, reps: 8 })).toContain('0 kg')
})
it('retries journal summary independently and links back to workout', async () => {
  vi.mocked(overview)
    .mockRejectedValueOnce(new Error())
    .mockResolvedValueOnce({ items: [data], weeks: [], current: null, latest_plan_id: null })
  const view = mount(Summary, {
    props: { date: data.training_date },
    global: {
      plugins: [ElementPlus],
      stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    },
  })
  await flushPromises()
  await view.get('button').trigger('click')
  await flushPromises()
  expect(overview).toHaveBeenLastCalledWith(data.training_date)
  expect(view.get('a.item').attributes('href')).toBe('/workout/77')
  expect(view.text()).toContain('完成 3 组')
  view.unmount()
})

it('keeps timed input while paused and emits one verified duration after resuming', async () => {
  const view = mount(SetRow, {
    global: { plugins: [ElementPlus], stubs: { RouterLink: true } },
    props: {
      row,
      featured: true,
      timed: true,
      index: 0,
      moveId: 6,
      finished: false,
      locked: false,
      removable: false,
    },
  })
  await view.get('[aria-label="时长（秒）"]').setValue('29')
  await view.get('[aria-label="增加实际值"]').trigger('click')
  await view.setProps({ locked: true })
  await view.get('form').trigger('submit')
  expect(view.emitted('change')).toBeUndefined()
  await view.setProps({ locked: false })
  await view.get('form').trigger('submit')
  expect(view.emitted('change')).toHaveLength(1)
  expect(view.emitted('change')?.[0][0]).toMatchObject({
    action: 'save',
    set_id: 32,
    actual: { duration_seconds: 30, reps: null, weight_kg: null },
  })
  view.unmount()
})
