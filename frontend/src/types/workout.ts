import type { TrainingPlanExercise } from './trainingPlan'
export interface WorkoutSummary {
  id: number
  training_date: string
  title: string
  status: 'active' | 'paused' | 'finished' | 'abandoned'
  planned_sets: number
  completed_sets: number
  effective_sets: number
  skipped_sets: number
  volume_kg: number | null
  elapsed_seconds: number
}
export interface Overview {
  active_cycle?: boolean
  current: WorkoutSummary | null
  latest_plan_id: number | null
  items: WorkoutSummary[]
  weeks: { from: string; sessions: number; effective_sets: number; volume_kg: number | null }[]
}
export interface Actual {
  status: 'pending' | 'completed' | 'skipped'
  weight_kg: number | null
  reps: number | null
  duration_seconds: number | null
  rpe: number | null
  warmup: boolean
  bodyweight: boolean
}
export interface WorkoutSet extends Actual {
  id: number
  pose_session_id: number | null
  pose_set_index?: number | null
}
export interface Move {
  id: number
  workout_id: number
  exercise_id: number | null
  name: string
  equipment_id: number | null
  equipment_name: string
  replacement_reason: string
  rest_seconds: number
  target: (TrainingPlanExercise & { equipment_name: string }) | null
  sets: WorkoutSet[]
}
export interface Workout extends WorkoutSummary {
  version: number
  started_at: string
  paused_at: string | null
  paused_ms: number
  ended_at: string | null
  rest_until: string | null
  plan_id: number | null
  plan_version: string | null
  cycle_week: number | null
  day_index: number | null
  feedback: string
  moves: Move[]
}
export type Start = { key: string; plan_id?: number; cycle_week?: number; day_index?: number }
export interface PoseImport {
  set_index: number
  set_id?: number
  mode: 'fill' | 'merge' | 'append'
  reps?: number
  duration_seconds?: number
}
export type Change =
  | { action: 'import_pose'; move_id: number; pose_session_id: number; imports: PoseImport[] }
  | { action: 'pause' | 'resume' | 'abandon' }
  | { action: 'finish'; feedback: string }
  | {
      action: 'add_move'
      exercise_id?: number
      name?: string
      equipment_id?: number
      rest_seconds: number
    }
  | {
      action: 'replace'
      move_id: number
      exercise_id: number
      equipment_id?: number
      reason: string
    }
  | { action: 'add_set'; move_id: number }
  | { action: 'remove_set'; move_id: number; set_id: number }
  | { action: 'save' | 'correct'; move_id: number; set_id: number; actual: Actual }
export type HistoryEntry = Move & { training_date: string }
