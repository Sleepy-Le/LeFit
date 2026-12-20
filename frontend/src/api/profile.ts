import type { ApiEnvelope, Page } from '@/types/api'
import type {
  BodyMetric,
  BodyMetricPayload,
  Condition,
  ConditionPayload,
  Profile,
  ProfileEnvelope,
  ProfilePayload,
} from '@/types/profile'

import { http } from './http'

export async function getProfile(signal?: AbortSignal): Promise<ProfileEnvelope> {
  const response = await http.get<ApiEnvelope<ProfileEnvelope>>('/profile', { signal })
  return response.data.data
}

export async function saveProfile(payload: ProfilePayload): Promise<Profile> {
  const response = await http.put<ApiEnvelope<{ profile: Profile }>>('/profile', payload)
  return response.data.data.profile
}

export async function updateGoalTargets(payload: {
  message_id?: string
  daily_calorie_target_kcal: number
  daily_protein_target_g: number
}): Promise<Profile> {
  const response = await http.put<ApiEnvelope<{ profile: Profile }>>('/profile/targets', {
    ...payload,
    confirmed: true,
  })
  return response.data.data.profile
}

export async function updateInjuryStatus(status: 'none' | 'unconfirmed'): Promise<Profile> {
  const response = await http.put<ApiEnvelope<{ profile: Profile }>>('/profile/injury-status', {
    status,
  })
  return response.data.data.profile
}

export async function listBodyMetrics(params: {
  page?: number
  size?: number
  from?: string
  to?: string
}): Promise<Page<BodyMetric>> {
  const response = await http.get<ApiEnvelope<Page<BodyMetric>>>('/profile/body-metrics', { params })
  return response.data.data
}

export async function createBodyMetric(payload: BodyMetricPayload): Promise<BodyMetric> {
  const response = await http.post<ApiEnvelope<{ metric: BodyMetric }>>(
    '/profile/body-metrics',
    payload,
  )
  return response.data.data.metric
}

export async function listConditions(): Promise<Condition[]> {
  const response = await http.get<ApiEnvelope<{ items: Condition[] }>>('/profile/conditions')
  return response.data.data.items
}

export async function createCondition(payload: ConditionPayload): Promise<Condition> {
  const response = await http.post<ApiEnvelope<{ condition: Condition }>>(
    '/profile/conditions',
    payload,
  )
  return response.data.data.condition
}

export async function updateCondition(id: number, payload: ConditionPayload): Promise<Condition> {
  const response = await http.put<ApiEnvelope<{ condition: Condition }>>(
    `/profile/conditions/${id}`,
    payload,
  )
  return response.data.data.condition
}
