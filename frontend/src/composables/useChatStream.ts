import { ref } from 'vue'

import { useAuthStore } from '@/stores/auth'

import { ChatStreamHttpError, streamChatMessage } from '@/api/chatStream'
import { ApiError, toApiError } from '@/api/errors'

import type { ChatStreamEvent, Resource } from '@/types/chat'

const AUTH_RETRY_KEYS = new Set(['AUTH_TOKEN_EXPIRED', 'AUTH_TOKEN_INVALID'])

export interface ChatStreamCallbacks {
  resource?: Resource
  onEvent: (event: ChatStreamEvent) => void
  onAbort?: () => void
}

export function useChatStream() {
  const auth = useAuthStore()
  const streaming = ref(false)
  const error = ref<ApiError | null>(null)
  let controller: AbortController | null = null

  async function run(
    sessionId: number,
    messageId: string,
    content: string,
    equipmentId: number | null,
    callbacks: ChatStreamCallbacks,
    imageFileId: number | null = null,
  ): Promise<void> {
    if (!controller) {
      throw new ApiError(0, 'NETWORK_ERROR', '生成请求未初始化')
    }
    await streamChatMessage({
      sessionId,
      messageId,
      content,
      imageFileId,
      equipmentId,
      resource: callbacks.resource,
      token: auth.accessToken,
      signal: controller.signal,
      onEvent(event) {
        if (!controller?.signal.aborted) callbacks.onEvent(event)
      },
    })
  }

  async function start(
    sessionId: number,
    messageId: string,
    content: string,
    equipmentId: number | null,
    callbacks: ChatStreamCallbacks,
    imageFileId: number | null = null,
  ): Promise<void> {
    if (streaming.value) {
      return
    }
    streaming.value = true
    error.value = null
    controller = new AbortController()

    try {
      await run(sessionId, messageId, content, equipmentId, callbacks, imageFileId)
    } catch (caught) {
      if (controller?.signal.aborted || isAbortError(caught)) {
        callbacks.onAbort?.()
        return
      }
      const apiError = caught instanceof ChatStreamHttpError ? caught.apiError : toApiError(caught)
      // Renew the session, but leave sending a message to the user.
      if (
        apiError.errorKey === 'AUTH_TERMS_CHANGED' ||
        (caught instanceof ChatStreamHttpError &&
          caught.status === 401 &&
          AUTH_RETRY_KEYS.has(apiError.errorKey))
      ) {
        await auth.refreshSession()
      }
      error.value = apiError
      throw apiError
    } finally {
      streaming.value = false
      controller = null
    }
  }

  function stop(): void {
    controller?.abort()
  }

  return { streaming, error, start, stop }
}

function isAbortError(error: unknown): boolean {
  if (typeof DOMException !== 'undefined' && error instanceof DOMException) {
    return error.name === 'AbortError'
  }
  return error instanceof Error && error.name === 'AbortError'
}
