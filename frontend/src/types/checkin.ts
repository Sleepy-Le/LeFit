export type MealType = 'breakfast' | 'lunch' | 'dinner' | 'snack'
export type FoodCategory = 'food' | 'non_food'
export type StickerStyle = 'pixel' | 'cutout'
export type StickerStatus = 'pending' | 'ready' | 'failed'

export interface StickerInfo {
  file_id: number
  original_file_id?: number
  status: StickerStatus
  sticker_style: StickerStyle
  style_version: string
  error_key: string
  low_confidence?: boolean
}

export interface RecognitionItem {
  item_key: string
  name: string
  category: FoodCategory
  portion_value: number | null
  portion_unit: string | null
  calories_min: number | null
  calories_max: number | null
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  confidence: number | null
  basis: string
  source_type: 'knowledge' | 'model_estimate'
  source_ref: string | null
  sticker_file_id?: number | null
  sticker_status?: StickerStatus | ''
}

export interface RecognitionResult {
  reference?: string
  recognition_token: string
  expires_in: number
  items: RecognitionItem[]
  total_calories_min: number
  total_calories_max: number
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  assumptions: string[]
  needs_clarification: boolean
  clarification_question: string | null
}

export interface CorrectionItem {
  item_key: string
  name: string
  category: FoodCategory
  portion_value?: number | null
  portion_unit?: string | null
}

export interface ConfirmItem extends CorrectionItem {
  sticker_file_id?: number | null
  position_x: number
  position_y: number
  scale: number
  rotation: number
  z_index: number
}

export interface ConfirmCheckinRequest {
  reviewed?: boolean
  request_id: string
  meal: MealType
  occurred_at: string
  recognition_token: string
  items: ConfirmItem[]
}

export interface CheckinItem {
  id: number
  item_key: string
  name: string
  category: FoodCategory
  sticker_file_id: number | null
  portion_value: number | null
  portion_unit: string | null
  calories_min: number | null
  calories_max: number | null
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  confidence: number | null
  source: 'recognition' | 'user_corrected' | 'manual'
  position_x: number
  position_y: number
  scale: number
  rotation: number
  z_index: number
}

export interface Checkin {
  id: number
  meal: MealType
  occurred_at: string
  checkin_date: string
  total_calories_min: number
  total_calories_max: number
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  original_file_id: number | null
  items: CheckinItem[]
}

export interface LayoutItem {
  item_id: number
  position_x: number
  position_y: number
  scale: number
  rotation: number
  z_index: number
}

export interface DailySummary {
  target_origin?: string
  target_message_id?: string
  calories_known: boolean
  nutrition_status: NutritionStatus
  date: string
  total_calories_min: number
  total_calories_max: number
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  calorie_target_kcal: number | null
  calorie_delta_kcal: number | null
  protein_target_g: number | null
  protein_delta_g: number | null
  checkin_count: number
  sticker_count: number
  non_food_count: number
  streak_days: number
}

export interface CalendarDay {
  calories_known: boolean
  nutrition_status: NutritionStatus
  date: string
  checkin_count: number
  sticker_count: number
  total_calories_min: number
  total_calories_max: number
  cover_file_id: number | null
}

export interface CheckinStats {
  nutrition_status: NutritionStatus
  available: boolean
  days: number
  checkin_days: number
  avg_calories_min: number | null
  avg_calories_max: number | null
  avg_protein_g: number | null
  recent: Array<{
    date: string
    meal: MealType
    total_calories_min: number
    total_calories_max: number
    items: string[]
  }>
}

export interface NutritionStructured {
  mode: 'food_analysis' | 'planning' | 'general'
  items: RecognitionItem[]
  total_calories_min: number
  total_calories_max: number
  protein_g_min: number | null
  protein_g_max: number | null
  carbs_g_min: number | null
  carbs_g_max: number | null
  fat_g_min: number | null
  fat_g_max: number | null
  assumptions: string[]
  plan: {
    formula: string
    bmr_kcal: number
    activity_factor: number
    tdee_kcal: number
    daily_calories_target_kcal: number
    daily_protein_target_g: number
    meal_distribution: Array<{ meal: string; calories_kcal: number; protein_g: number }>
    calculation: string[]
  } | null
}
export type NutritionStatus = 'empty' | 'photo_only' | 'partial' | 'complete' | 'unavailable'
export type EntryItem = Pick<
  CheckinItem,
  | 'id'
  | 'name'
  | 'category'
  | 'portion_value'
  | 'portion_unit'
  | 'calories_min'
  | 'calories_max'
  | 'protein_g_min'
  | 'protein_g_max'
  | 'carbs_g_min'
  | 'carbs_g_max'
  | 'fat_g_min'
  | 'fat_g_max'
>
export interface EntryRequest {
  request_id: string
  meal: MealType
  occurred_at: string
  items: EntryItem[]
}
