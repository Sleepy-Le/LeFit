import { shanghaiTime } from '@/components/checkin/nutrition'
import type { Page } from '@/api/journal'
import type { DailySummary } from '@/types/checkin'

export function validHomeDate(
  value: unknown,
  today = shanghaiTime().slice(0, 10),
): value is string {
  if (
    typeof value !== 'string' ||
    !/^\d{4}-\d{2}-\d{2}$/.test(value) ||
    value < '1000-01-14' ||
    value > today
  )
    return false
  const date = new Date(value + 'T00:00:00Z')
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value
}

// Only saved page layers have passed the server's ownership and date checks.
export function journalPreview(page?: Page) {
  const saved = !!page && page.version > 0
  const layers = saved ? page.layers : []
  const photos = [
    ...new Set(layers.map((l) => l.file_id).filter((id): id is number => !!id && id > 0)),
  ].slice(0, 2)
  return { saved, photos, body: saved ? page.body.trim() : '' }
}

const format = (value: number) => value.toLocaleString('en-US')
export function energy(summary: DailySummary, allowGoal: boolean) {
  const {
    total_calories_min: min,
    total_calories_max: max,
    calorie_target_kcal: goal,
    nutrition_status: status,
  } = summary
  if (status === 'empty' || status === 'photo_only') return { text: '还没有饮食记录' }
  if (status === 'unavailable') return { text: '营养汇总暂不可用' }
  if (
    !summary.calories_known ||
    !Number.isFinite(min) ||
    !Number.isFinite(max) ||
    min < 0 ||
    max < min
  )
    return { text: '热量记录不完整' }
  const text = min === max ? format(min) : format(min) + '–' + format(max)
  if (
    allowGoal &&
    goal != null &&
    Number.isFinite(goal) &&
    goal > 0 &&
    min === max &&
    status === 'complete'
  )
    return { text, unit: 'kcal', goal: format(goal), percent: Math.min(100, (100 * min) / goal) }
  return { text, unit: 'kcal' }
}
