import { http } from './http'

import type { ApiEnvelope, Page } from '@/types/api'
import type { ChatSession, MessagePage, SessionUpdatePayload } from '@/types/chat'

interface SessionEnvelope {
  session: ChatSession
}

export async function getSession(id: number): Promise<ChatSession> {
  const response = await http.get<ApiEnvelope<SessionEnvelope>>('/chat/sessions/' + id)
  return response.data.data.session
}

export async function createSession(): Promise<ChatSession> {
  const response = await http.post<ApiEnvelope<SessionEnvelope>>('/chat/sessions')
  return response.data.data.session
}

export async function listSessions(params: {
  archived: boolean
  page?: number
  size?: number
}): Promise<Page<ChatSession>> {
  const response = await http.get<ApiEnvelope<Page<ChatSession>>>('/chat/sessions', { params })
  return response.data.data
}

export async function updateSession(
  sessionId: number,
  payload: SessionUpdatePayload,
): Promise<ChatSession> {
  const response = await http.patch<ApiEnvelope<SessionEnvelope>>(
    `/chat/sessions/${sessionId}`,
    payload,
  )
  return response.data.data.session
}

export async function deleteSession(sessionId: number): Promise<void> {
  await http.delete(`/chat/sessions/${sessionId}`)
}

export async function listMessages(
  sessionId: number,
  beforeId?: number | null,
  limit = 30,
): Promise<MessagePage> {
  const response = await http.get<ApiEnvelope<MessagePage>>(
    `/chat/sessions/${sessionId}/messages`,
    {
      params: {
        before_id: beforeId ?? undefined,
        limit,
      },
    },
  )
  return response.data.data
}
