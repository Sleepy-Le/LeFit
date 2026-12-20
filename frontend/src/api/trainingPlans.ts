import { http } from './http'

import type { ApiEnvelope, Page } from '@/types/api'
import type {
  TrainingPlanDetail,
  TrainingPlanStructured,
  TrainingPlanSummary,
} from '@/types/trainingPlan'

export async function listTrainingPlans(params: {
  status?: 'generated' | 'adopted'
  page?: number
  size?: number
}): Promise<Page<TrainingPlanSummary>> {
  const response = await http.get<ApiEnvelope<Page<TrainingPlanSummary>>>('/training-plans', {
    params,
  })
  return response.data.data
}

export async function getTrainingPlan(id: number): Promise<TrainingPlanDetail> {
  const response = await http.get<ApiEnvelope<TrainingPlanDetail>>(`/training-plans/${id}`)
  return response.data.data
}

export async function adoptTrainingPlan(id: number): Promise<TrainingPlanDetail> {
  const response = await http.post<ApiEnvelope<TrainingPlanDetail>>(
    `/training-plans/${id}/adopt`,
  )
  return response.data.data
}

export type { TrainingPlanStructured }