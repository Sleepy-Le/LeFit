import type { NutritionStructured } from "./checkin"

export interface TrainingPlanExercise {
  exercise_id?: number | null
  name: string
  equipment_id: number | null
  sets: number
  reps: string | null
  duration_seconds: number | null
  rpe: number
  rest_seconds: number
  replaced_from?: string | null
  replacement_reason?: string | null
}

export interface TrainingPlanDay {
  day_index: number
  focus: string
  exercises: TrainingPlanExercise[]
}

export interface TrainingPlanStructured {
  schema_version: string
  cycle_weeks: number
  split_type: string
  days: TrainingPlanDay[]
  progression: string
  cautions: string[]
  rule_version?: string | null
  source_chunk_ids: string[]
}

export interface ExerciseGuideStructured {
  schema_version: string
  equipment_id?: number | null
  preparation_steps: string[]
  action_steps: string[]
  breathing: string
  common_mistakes: string[]
  cautions: string[]
  source_chunk_ids: string[]
}

export type RiskLevel = 'low' | 'medium' | 'high' | 'contraindicated'

export interface RiskReason {
  text: string
  rule_id?: string | null
  chunk_id?: string | null
}

export interface RiskSource {
  kind: 'rule' | 'knowledge'
  rule_id?: string | null
  rule_version?: string | null
  doc_id?: string | null
  chunk_id?: string | null
  title?: string | null
  section_path?: string | null
}

export interface AlternativeExercise {
  name: string
  reason: string
}

export interface RiskCheckStructured {
  schema_version: string
  level: RiskLevel
  reasons: RiskReason[]
  sources: RiskSource[]
  alternatives: AlternativeExercise[]
  see_doctor: boolean
  rule_version?: string | null
}

export type StructuredAgentResult =
  | TrainingPlanStructured
  | ExerciseGuideStructured
  | RiskCheckStructured
  | NutritionStructured

export interface TrainingPlanSummary {
  id: number
  status: 'generated' | 'adopted'
  goal: string
  experience_level: string
  weekly_training_days: number
  session_duration_min: number
  cycle_weeks: number
  split_type: string
  planned_sessions: number
  planned_sets: number
  rule_version: string | null
  adopted_at: string | null
  created_at: string
}

export interface TrainingPlanDetail extends TrainingPlanSummary {
  plan_json: TrainingPlanStructured
}