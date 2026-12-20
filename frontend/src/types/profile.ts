export type Gender = 'male' | 'female' | 'other'
export type ExperienceLevel = 'beginner' | 'intermediate' | 'advanced'
export type FitnessGoal = 'fat_loss' | 'muscle_gain' | 'maintain' | 'endurance'
export type InjuryStatus = 'unconfirmed' | 'none' | 'has_conditions'
export type ConditionStatus = 'active' | 'recovered'

export interface Profile {
  target_origin?: string
  target_message_id?: string
  user_id: number
  gender: Gender
  birth_year: number
  height_cm: number
  current_weight_kg: number
  body_fat_pct: number | null
  target_weight_kg: number | null
  experience_level: ExperienceLevel
  goal: FitnessGoal
  weekly_training_days: number
  session_duration_min: number
  available_equipment: number[]
  daily_calorie_target_kcal: number | null
  daily_protein_target_g: number | null
  sticker_style: 'pixel' | 'cutout'
  injury_status: InjuryStatus
  created_at: string
  updated_at: string
}

export interface ProfileEnvelope {
  profile: Profile | null
  onboarding_completed: boolean
}

export interface ProfilePayload {
  gender: Gender
  birth_year: number
  height_cm: number
  current_weight_kg: number
  body_fat_pct: number | null
  target_weight_kg: number | null
  experience_level: ExperienceLevel
  goal: FitnessGoal
  weekly_training_days: number
  session_duration_min: number
  available_equipment: number[]
  daily_calorie_target_kcal: number | null
  daily_protein_target_g: number | null
  sticker_style?: 'pixel' | 'cutout'
}

export interface BodyMetric {
  id: number
  weight_kg: number | null
  body_fat_pct: number | null
  recorded_at: string
}

export interface BodyMetricPayload {
  weight_kg?: number | null
  body_fat_pct?: number | null
  recorded_at?: string
}

export interface Condition {
  id: number
  body_part: string
  description: string
  status: ConditionStatus
  restricted_movements: string[]
  doctor_advice_summary: string | null
  created_at: string
  updated_at: string
}

export interface ConditionPayload {
  body_part: string
  description: string
  status: ConditionStatus
  restricted_movements: string[]
  doctor_advice_summary: string | null
}