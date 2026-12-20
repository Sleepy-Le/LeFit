import { http } from './http'

import type { ApiEnvelope } from '@/types/api'
import type { PoseAction, PoseRuleConfigPayload, PoseRuleConfigView } from '@/types/pose'

export async function listAdminPoseRuleConfigs(
  params: { action_type?: PoseAction; status?: string } = {},
): Promise<PoseRuleConfigView[]> {
  const response = await http.get<ApiEnvelope<{ items: PoseRuleConfigView[] }>>(
    '/admin/pose/rule-configs',
    { params },
  )
  return response.data.data.items
}

export async function getAdminPoseRuleConfig(id: number): Promise<PoseRuleConfigView> {
  const response = await http.get<ApiEnvelope<PoseRuleConfigView>>(
    `/admin/pose/rule-configs/${id}`,
  )
  return response.data.data
}

export async function createAdminPoseRuleConfig(payload: {
  version: string
  config: PoseRuleConfigPayload
}): Promise<PoseRuleConfigView> {
  const response = await http.post<ApiEnvelope<PoseRuleConfigView>>(
    '/admin/pose/rule-configs',
    payload,
  )
  return response.data.data
}

export async function updateAdminPoseRuleConfig(
  id: number,
  config: PoseRuleConfigPayload,
): Promise<PoseRuleConfigView> {
  const response = await http.put<ApiEnvelope<PoseRuleConfigView>>(
    `/admin/pose/rule-configs/${id}`,
    { config },
  )
  return response.data.data
}

export async function publishAdminPoseRuleConfig(id: number): Promise<PoseRuleConfigView> {
  const response = await http.post<ApiEnvelope<PoseRuleConfigView>>(
    `/admin/pose/rule-configs/${id}/publish`,
  )
  return response.data.data
}