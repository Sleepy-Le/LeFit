import { it, expect } from 'vitest'
import { nextAction } from './next'
import type { Calendar } from '@/api/cycles'
import type { Overview } from '@/types/workout'
it('selects next steps without counting plans or abandoned sets', () => {
  const today = '2026-12-07'
  const week = { today, cycle: null, slots: [], advice: {} } as unknown as Calendar
  const w = { current: null, items: [], latest_plan_id: null } as unknown as Overview
  const label = (profile = true, pause = false) => nextAction(profile, w, week, pause)[1]
  expect(label(false)).toBe('填写必要资料')
  expect(label()).toBe('向 AI 咨询计划')
  w.latest_plan_id = 1
  expect(label()).toBe('安排训练周历')
  Object.assign(week, { cycle: { start_date: today, end_date: today } })
  expect(label()).toBe('记录今天的生活')
  Object.assign(w, { items: [{ status: 'abandoned', training_date: today }] })
  expect(label()).toBe('记录今天的生活')
  w.items[0].status = 'finished'
  expect(label()).toBe('查看训练记录')
  Object.assign(week, { slots: [{ id: 1, scheduled: today, state: 'pending' }], advice: { 1: {} } })
  expect(label()).toBe('核对差异')
  Object.assign(w, { current: { id: 3, status: 'active' } })
  expect(label()).toBe('继续训练')
  expect(label(true, true)).toBe('查看状态依据')
})
