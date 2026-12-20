import type { ApiEnvelope } from '@/types/api'
import type { DailyInput, DailyView } from '@/types/daily'
import { http } from './http'

export async function readDaily(date: string, signal?: AbortSignal) {
  return (await http.get<ApiEnvelope<DailyView>>('/daily-state/' + date, { signal })).data.data
}
export async function saveDaily(date: string, input: DailyInput) {
  return (await http.put<ApiEnvelope<DailyView>>('/daily-state/' + date, input)).data.data
}
