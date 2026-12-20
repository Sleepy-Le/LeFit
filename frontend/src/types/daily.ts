export type DailyInput = {
  sleep_hours: number | null
  fatigue: number | null
  discomfort: boolean | null
  soreness: string[] | null
  available_minutes: number | null
  equipment_category_ids: number[] | null
  diet_complete: boolean | null
  version: number
  food_version: string
}
type Coverage = { source: string; available: boolean; days: number; updated_at: string | null }
export type Grams = { min: number; max: number } | null
export type DailyWindow = {
  from: string
  to: string
  nutrition: Coverage & {
    entries: number
    kcal_min: number | null
    kcal_max: number | null
    protein_g: Grams
    carbs_g: Grams
    fat_g: Grams
    complete_days: number
    partial_days: number
  }
  training: Coverage & {
    sessions: number
    planned_sets: number
    matched_sets: number
    effective_sets: number
    completion_pct: number | null
    rpe_count: number
    avg_rpe: number | null
  }
  pose: Coverage & {
    reports: number
    usable: number
    degraded: number
    issues: Record<string, number>
  }
  survey: Coverage & {
    sleep_days: number
    avg_sleep_hours: number | null
    fatigue_days: number
    avg_fatigue: number | null
    discomfort_days: number
    discomfort_answered_days: number
  }
}
export type DailyView = {
  date: string
  as_of: string
  facts_version: string
  survey: DailyInput & { source: string; updated_at: string | null }
  profile: {
    injury_status: string
    active_conditions: number
    session_duration_min: number
    equipment_category_ids: number[] | null
    has_adopted_plan: boolean
  }
  day: DailyWindow
  recent: DailyWindow
  previous: DailyWindow
  trend: 'insufficient' | 'higher' | 'lower' | 'overlap'
  decision: {
    state: 'pause' | 'insufficient' | 'adjust' | 'as_planned'
    rule_version: string
    reasons: string[]
    missing: string[]
    allowed_actions: (
      | 'review'
      | 'complete_info'
      | 'confirm_limits'
      | 'review_options'
      | 'follow_original'
    )[]
  }
}
