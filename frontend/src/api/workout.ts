import type { ApiEnvelope } from '@/types/api'
import type { Change, HistoryEntry, Overview, Start, Workout } from '@/types/workout'
import { http } from './http'

export async function overview(date?: string, signal?: AbortSignal) {
  return (await http.get<ApiEnvelope<Overview>>('/workouts', { params: { date }, signal })).data.data
}
export async function workout(id: number) {
  return (await http.get<ApiEnvelope<Workout>>('/workouts/' + id)).data.data
}
export async function start(input: Start) {
  return (await http.post<ApiEnvelope<Workout>>('/workouts', input)).data.data
}
export async function change(id: number, version: number, input: Change) {
  return (
    await http.post<ApiEnvelope<Workout>>('/workouts/' + id + '/actions', { version, ...input })
  ).data.data
}
export async function history(move: number) {
  return (await http.get<ApiEnvelope<HistoryEntry[]>>('/workouts/moves/' + move + '/history')).data
    .data
}
