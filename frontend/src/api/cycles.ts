import { http } from './http'
import type { ApiEnvelope } from '@/types/api'
import type { DailyWindow } from '@/types/daily'
import type { TrainingPlanExercise } from '@/types/trainingPlan'

export type Cycle = {
  id: number
  plan_id: number
  start_date: string
  end_date: string
  weekdays: number[]
  minutes: number
  ended_at: string | null
}
type Schedule = {
  scheduled: string
  state: 'pending' | 'rest' | 'skipped' | 'started'
  targets: (TrainingPlanExercise & { equipment_name: string })[]
}
export type Slot = Schedule & {
  id: number
  cycle_id: number
  week_no: number
  day_index: number
  version: number
  focus: string
  workout_id: number | null
  workout_status: string
}
export type Proposal = {
  key: string
  kind: string
  input_version: string
  rule_version: string
  date: string
  expires: string
  before: Schedule
  after: Schedule
  reasons: string[]
  sources: string[]
}
export type Action = 'accept' | 'reject' | 'undo' | 'rest' | 'skip' | 'move' | 'start' | 'end'
type Event = {
  id: number
  cycle_id: number
  slot_id: number | null
  version: number
  action: Action | 'create'
  proposal: Proposal | null
  created_at: string
}
export type Calendar = {
  today: string
  cycle: Cycle | null
  slots: Slot[]
  notice: string
  paused: boolean
  advice: Record<number, Proposal>
  history: Event[]
  review: null | {
    facts: DailyWindow
    scheduled: number
    finished: number
    comparable_pairs: number
    repeated_issues: string[]
    outcome: 'maintain' | 'reduce' | 'pause'
    reason: string
  }
}
export async function calendar(signal?: AbortSignal) {
  return (await http.get<ApiEnvelope<Calendar>>('/cycles', { signal })).data.data
}
export async function createCycle(input: Pick<Cycle, 'plan_id' | 'start_date' | 'weekdays'>) {
  return (await http.post<ApiEnvelope<Cycle>>('/cycles', input)).data.data
}
export async function decide(input: {
  cycle_id: number
  action: Action
  slot_id?: number
  version?: number
  date?: string
  key?: string
  event_id?: number
}) {
  return (await http.post<ApiEnvelope<Slot>>('/cycles/actions', input)).data.data
}
