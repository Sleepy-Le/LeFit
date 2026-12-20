import { afterEach, describe, expect, it, vi } from 'vitest'

import { ApiError } from './errors'
import { streamChatMessage } from './chatStream'

import type { ChatStreamEvent } from '@/types/chat'

function streamFromText(text: string): ReadableStream<Uint8Array> {
  return new ReadableStream({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(text))
      controller.close()
    },
  })
}

function collectOptions(events: ChatStreamEvent[]) {
  return {
    sessionId: 5,
    messageId: 'message-1',
    content: '今天练什么',
    token: 'token-1',
    signal: new AbortController().signal,
    onEvent: (event: ChatStreamEvent) => events.push(event),
  }
}

describe('streamChatMessage', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('keeps the pre-stream wait without automatically resending', async () => {
    const request = vi.fn().mockResolvedValue(
      new Response('{}', {
        status: 429,
        headers: { 'Retry-After': '19' },
      }),
    )
    vi.stubGlobal('fetch', request)
    await expect(streamChatMessage(collectOptions([]))).rejects.toMatchObject({
      status: 429,
      apiError: { retryAfter: 19 },
    })
    expect(request).toHaveBeenCalledTimes(1)
  })

  it('sends fetch with auth and parses SSE events', async () => {
    const events: ChatStreamEvent[] = []
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        new Response(
          streamFromText(
            'event: meta\ndata: {"message_id":"assistant-1","session_id":5,"selected_agent":"general","request_id":"r"}\n\n' +
              'event: delta\ndata: {"content":"你好"}\n\n' +
              'event: done\ndata: {"message_id":"assistant-1","finish_reason":"completed","input_tokens":1,"output_tokens":2,"duration_ms":3}\n\n',
          ),
          { status: 200, headers: { 'Content-Type': 'text/event-stream' } },
        ),
      )
    vi.stubGlobal('fetch', fetchMock)

    await streamChatMessage(collectOptions(events))

    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, options] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/api/v1/chat/sessions/5/messages')
    expect(options.method).toBe('POST')
    expect((options.headers as Record<string, string>).Authorization).toBe('Bearer token-1')
    expect(JSON.parse(String(options.body))).toEqual({
      message_id: 'message-1',
      content: '今天练什么',
    })
    expect(events.map((event) => event.type)).toEqual(['meta', 'delta', 'done'])
    expect(events[1]).toEqual({ type: 'delta', content: '你好' })
  })

  it('sends image_file_id for an image-only message', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(streamFromText('event: done\ndata: {"finish_reason":"completed"}\n\n'), {
        status: 200,
        headers: { 'Content-Type': 'text/event-stream' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const options = collectOptions([])

    await streamChatMessage({ ...options, content: '', imageFileId: 33 })

    const [, request] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(String(request.body))).toEqual({
      message_id: 'message-1',
      content: '',
      image_file_id: 33,
    })
  })

  it('rejects EOF before completion and ignores events after failure', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValueOnce(new Response(streamFromText('event: result\ndata: {}\n\n')))
        .mockResolvedValueOnce(
          new Response(streamFromText('event: error\ndata: {}\n\nevent: done\ndata: {}\n\n')),
        ),
    )
    await expect(streamChatMessage(collectOptions([]))).rejects.toMatchObject({
      errorKey: 'NETWORK_ERROR',
    })
    const events: ChatStreamEvent[] = []
    await streamChatMessage(collectOptions(events))
    expect(events.map((e) => e.type)).toEqual(['error'])
  })

  it('maps HTTP errors to ChatStreamHttpError', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 3001,
          error_key: 'AI_CAPABILITY_NOT_AVAILABLE',
          message: '该能力暂未开放',
          data: null,
          request_id: 'r',
        }),
        { status: 409, headers: { 'Content-Type': 'application/json' } },
      ),
    )
    vi.stubGlobal('fetch', fetchMock)

    await expect(streamChatMessage(collectOptions([]))).rejects.toMatchObject({
      name: 'ChatStreamHttpError',
      status: 409,
      apiError: { code: 3001, errorKey: 'AI_CAPABILITY_NOT_AVAILABLE' },
    })
  })

  it('rejects malformed stream JSON', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(streamFromText('event: delta\ndata: not-json\n\n'), {
        status: 200,
        headers: { 'Content-Type': 'text/event-stream' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)

    await expect(streamChatMessage(collectOptions([]))).rejects.toEqual(
      new ApiError(3004, 'AI_INVALID_OUTPUT', '流式响应格式不正确'),
    )
  })

  it('omits Authorization when no token is available', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(streamFromText('event: done\ndata: {"finish_reason":"completed"}\n\n'), {
        status: 200,
        headers: { 'Content-Type': 'text/event-stream' },
      }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const options = collectOptions([])
    options.token = ''

    await streamChatMessage({ ...options, token: null })

    const [, request] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect((request.headers as Record<string, string>).Authorization).toBeUndefined()
  })
})
