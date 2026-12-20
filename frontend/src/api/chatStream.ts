import { ApiError, retrySeconds } from './errors'
import { parseSSE } from './sse'

import type { ApiEnvelope, ValidationData } from '@/types/api'
import type { ChatStreamEvent, Resource } from '@/types/chat'

const STREAM_EVENT_NAMES = new Set([
  'meta',
  'progress',
  'delta',
  'sources',
  'result',
  'done',
  'error',
])

export class ChatStreamHttpError extends Error {
  readonly status: number
  readonly apiError: ApiError

  constructor(status: number, apiError: ApiError) {
    super(apiError.message)
    this.name = 'ChatStreamHttpError'
    this.status = status
    this.apiError = apiError
  }
}

export interface StreamChatOptions {
  resource?: Resource
  sessionId: number
  messageId: string
  content: string
  imageFileId?: number | null
  equipmentId?: number | null
  token: string | null
  signal: AbortSignal
  onEvent: (event: ChatStreamEvent) => void
}

export async function streamChatMessage(options: StreamChatOptions): Promise<void> {
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    Accept: 'text/event-stream',
  }
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`
  }

  const response = await fetch(`/api/v1/chat/sessions/${options.sessionId}/messages`, {
    method: 'POST',
    headers,
    body: JSON.stringify({
      resource: options.resource,
      message_id: options.messageId,
      content: options.content,
      image_file_id: options.imageFileId ?? undefined,
      equipment_id: options.equipmentId ?? undefined,
    }),
    credentials: 'same-origin',
    signal: options.signal,
  })

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as Partial<
      ApiEnvelope<ValidationData>
    > | null
    const apiError = new ApiError(
      body?.code ?? 0,
      body?.error_key ?? 'NETWORK_ERROR',
      body?.message ?? '请求失败，请稍后重试',
      body?.data?.fields ?? [],
      retrySeconds(response.status, response.headers.get('Retry-After')),
    )
    throw new ChatStreamHttpError(response.status, apiError)
  }
  if (!response.body) {
    throw new ApiError(0, 'NETWORK_ERROR', '浏览器未收到流式响应')
  }

  for await (const event of parseSSE(response.body)) {
    if (!STREAM_EVENT_NAMES.has(event.name)) {
      continue
    }
    let payload: unknown
    try {
      payload = JSON.parse(event.data)
    } catch {
      throw new ApiError(3004, 'AI_INVALID_OUTPUT', '流式响应格式不正确')
    }
    options.onEvent({
      ...(payload as Record<string, unknown>),
      type: event.name,
    } as ChatStreamEvent)
    if (event.name === 'done' || event.name === 'error') return
  }
  throw new ApiError(0, 'NETWORK_ERROR', '连接中断，请重新加载会话核对消息。')
}
