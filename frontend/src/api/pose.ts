import { http } from './http'

import type { ApiEnvelope } from '@/types/api'
import type {
  CreatePoseSessionRequest,
  PoseAction,
  PoseReport,
  PoseReportSummary,
  PoseRuleConfigView,
  PoseSession,
  PoseSessionSummary,
  ReportEventsRequest,
  ReportEventsResponse,
} from '@/types/pose'

export async function getCurrentPoseRuleConfig(
  actionType: PoseAction,
): Promise<PoseRuleConfigView> {
  const response = await http.get<ApiEnvelope<PoseRuleConfigView>>(
    '/pose/rule-configs/current',
    { params: { action_type: actionType } },
  )
  return response.data.data
}

export async function createPoseSession(
  payload: CreatePoseSessionRequest,
): Promise<PoseSession> {
  const response = await http.post<ApiEnvelope<{ session: PoseSession }>>(
    '/pose/sessions',
    payload,
  )
  return response.data.data.session
}

export async function getPoseSession(id: number): Promise<PoseSession> {
  const response = await http.get<ApiEnvelope<{ session: PoseSession }>>(
    `/pose/sessions/${id}`,
  )
  return response.data.data.session
}

export async function reportPoseEvents(
  sessionId: number,
  payload: ReportEventsRequest,
): Promise<ReportEventsResponse> {
  const response = await http.post<ApiEnvelope<ReportEventsResponse>>(
    `/pose/sessions/${sessionId}/events`,
    payload,
  )
  return response.data.data
}

export async function finishPoseSession(sessionId: number, incomplete = false): Promise<PoseReport> {
  const response = await http.post<ApiEnvelope<{ report: PoseReport }>>(
    `/pose/sessions/${sessionId}/finish` + (incomplete ? '?incomplete=1' : ''),
  )
  return response.data.data.report
}

export async function listPoseSessions(
  params: { action_type?: PoseAction; page?: number; size?: number } = {},
): Promise<ApiEnvelope<{ page: number; size: number; total: number; items: PoseSessionSummary[] }>> {
  const response = await http.get<
    ApiEnvelope<{ page: number; size: number; total: number; items: PoseSessionSummary[] }>
  >('/pose/sessions', { params })
  return response.data
}

export async function listPoseReports(
  params: { action_type?: PoseAction; page?: number; size?: number } = {},
): Promise<ApiEnvelope<{ page: number; size: number; total: number; items: PoseReportSummary[] }>> {
  const response = await http.get<
    ApiEnvelope<{ page: number; size: number; total: number; items: PoseReportSummary[] }>
  >('/pose/reports', { params })
  return response.data
}

export async function getPoseReport(id: number): Promise<PoseReport> {
  const response = await http.get<ApiEnvelope<{ report: PoseReport }>>(`/pose/reports/${id}`)
  return response.data.data.report
}
