export type EquipmentStatus = 'draft' | 'published'

export interface EquipmentCategory {
  id: number
  name: string
  sort_order: number
  equipment_count: number
}

export interface EquipmentCard {
  id: number
  name: string
  category_id: number
  category_name: string
  summary: string
  image_file_id: number | null
}

export interface EquipmentDetail extends EquipmentCard {
  guide: Guide
  exercises: Exercise[]
  usage_steps: string[]
  target_muscles: string[]
  common_mistakes: string[]
  precautions: string[]
  status: EquipmentStatus
  created_at: string
  updated_at: string
}

export interface CategoryPayload {
  name: string
  sort_order: number
}

export interface EquipmentPayload {
  guide: Guide
  exercise_ids: number[]
  save_as_draft: boolean
  category_id: number
  name: string
  summary: string
  image_file_id: number | null
  usage_steps: string[]
  target_muscles: string[]
  common_mistakes: string[]
  precautions: string[]
}
export interface Guide {
  aliases: string[]
  muscles: string[]
  preparation: string[]
  source: string
  step_images: (number | null)[]
}
export interface Muscle {
  code: string
  name: string
  aliases: string[]
}
export interface ExerciseForm {
  name: string
  aliases: string[]
  primary_muscles: string[]
  secondary_muscles: string[]
  bodyweight: boolean
  pattern: string
  steps: string
  source: string
  status: EquipmentStatus
}
export interface Exercise extends ExerciseForm {
  id: number
  pose_code: string | null
  equipment: { id: number; name: string }[] | null
}
export interface Catalog {
  items: Exercise[]
  muscles: Muscle[]
}
export interface Limits {
  muscle: string
  equipment_ids: number[]
  avoid_muscles: string[]
  exclude_exercise_ids: number[]
}
export interface Alternatives {
  items: { exercise: Exercise; reason: string }[]
  reason?: string
}
