import type { InjectionKey } from 'vue'
import type { EntryItem, MealType, RecognitionResult } from '@/types/checkin'
// Scoped to the current user layout. History and login redirects carry no upload intent.
export const mealUpload: InjectionKey<{ fileId?: number }> = Symbol('mealUpload')
export const meals: Record<MealType, string> = {
  breakfast: '早餐',
  lunch: '午餐',
  dinner: '晚餐',
  snack: '加餐',
}
export function shanghaiTime(date?: string, instant = new Date()) {
  const time = new Date(instant.getTime() + 8 * 3600000).toISOString()
  return (date || time.slice(0, 10)) + time.slice(10, 16)
}

export function nutritionText(
  row:
    | Pick<
        EntryItem,
        | 'calories_min'
        | 'calories_max'
        | 'protein_g_min'
        | 'protein_g_max'
        | 'carbs_g_min'
        | 'carbs_g_max'
        | 'fat_g_min'
        | 'fat_g_max'
      >
    | RecognitionResult,
) {
  const range = (a: number | null, b: number | null, unit = 'g') =>
    a == null || b == null ? '未知' : `${a}–${b} ${unit}`
  const energy =
    'calories_min' in row
      ? range(row.calories_min, row.calories_max, 'kcal')
      : range(row.total_calories_min, row.total_calories_max, 'kcal')
  return [
    energy,
    '蛋白质 ' + range(row.protein_g_min, row.protein_g_max),
    '碳水 ' + range(row.carbs_g_min, row.carbs_g_max),
    '脂肪 ' + range(row.fat_g_min, row.fat_g_max),
  ].join(' · ')
}

export function requestKey() {
  let last = '',
    id = ''
  return (data: unknown) => {
    const next = JSON.stringify(data)
    if (last !== next) {
      last = next
      id = crypto.randomUUID()
    }
    return id
  }
}
