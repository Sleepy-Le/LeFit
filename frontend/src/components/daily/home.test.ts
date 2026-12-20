import { expect, it } from 'vitest'
import { energy, journalPreview, validHomeDate } from './home'
import type { DailySummary } from '@/types/checkin'
import type { Page } from '@/api/journal'
import { nextAction } from './next'
import type { Calendar } from '@/api/cycles'
import type { Overview } from '@/types/workout'

it('rejects impossible, ambiguous and future calendar days', () => {
  for (const d of ['2026-02-29', '2026-13-01', '2026-04-31', '2027-01-01', ['2026-01-01']])
    expect(validHomeDate(d, '2026-12-31')).toBe(false)
  expect(validHomeDate('2024-02-29', '2026-12-31')).toBe(true)
})
it('only previews saved body and at most two distinct original layers', () => {
  const page = {
    version: 0,
    body: '',
    draft: '草稿',
    layers: [null, 3, 3, 6, 9].map((file_id) => ({ file_id })),
  } as Page
  expect(journalPreview(page)).toEqual({ body: '', photos: [], saved: false })
  page.version = 1
  expect(journalPreview(page)).toEqual({ body: '', photos: [3, 6], saved: true })
  page.body = ' 已保存 '
  expect(journalPreview(page).body).toBe('已保存')
})
it('only plots a reliable point against an authorized positive goal', () => {
  const s = {
    total_calories_min: 600,
    total_calories_max: 600,
    calories_known: true,
    nutrition_status: 'complete',
    calorie_target_kcal: 1200,
  } as DailySummary
  expect(energy(s, true).percent).toBe(50)
  expect(energy(s, false).goal).toBeUndefined()
  for (const goal of [null, 0, -10, Infinity])
    expect(energy({ ...s, calorie_target_kcal: goal }, true).percent).toBeUndefined()
  expect(energy({ ...s, total_calories_max: 700 }, true)).toEqual({ text: '600–700', unit: 'kcal' })
  expect(energy({ ...s, calories_known: false }, true).unit).toBeUndefined()
  expect(energy({ ...s, nutrition_status: 'partial' }, true).percent).toBeUndefined()
})
it('keeps a safety pause ahead of an unfinished workout', () => {
  const week = { today: '2026-10-15', slots: [], advice: {} } as unknown as Calendar
  const training = {
    items: [],
    current: { id: 1, title: '训练', status: 'paused' },
  } as unknown as Overview
  expect(nextAction(true, training, week, false)).toEqual(['训练', '恢复训练', '/workout/1'])
  week.paused = true
  expect(nextAction(true, training, week, false)[2]).toBe('#status')
})
