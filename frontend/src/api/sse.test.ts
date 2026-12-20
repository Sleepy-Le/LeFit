import { describe, expect, it } from 'vitest'

import { parseSSE } from './sse'

function streamFromChunks(chunks: Uint8Array[]): ReadableStream<Uint8Array> {
  return new ReadableStream({
    start(controller) {
      for (const chunk of chunks) {
        controller.enqueue(chunk)
      }
      controller.close()
    },
  })
}

async function collect(stream: ReadableStream<Uint8Array>) {
  const events = []
  for await (const event of parseSSE(stream)) {
    events.push(event)
  }
  return events
}

describe('parseSSE', () => {
  it('parses events split at every byte including UTF-8 boundaries', async () => {
    const text =
      ': ping\n\n' +
      'event: meta\n' +
      'data: {"message_id":"m1","text":"你好"}\n\n' +
      'event: delta\n' +
      'data: {"content":"世界"}\n\n'
    const bytes = new TextEncoder().encode(text)
    const chunks = Array.from(bytes, (byte) => new Uint8Array([byte]))

    const events = await collect(streamFromChunks(chunks))

    expect(events).toHaveLength(2)
    expect(events[0]).toEqual({
      name: 'meta',
      data: '{"message_id":"m1","text":"你好"}',
    })
    expect(events[1]).toEqual({ name: 'delta', data: '{"content":"世界"}' })
  })

  it('handles CRLF boundaries', async () => {
    const text = 'event: done\r\ndata: {"message_id":"m1"}\r\n\r\n'
    const events = await collect(streamFromChunks([new TextEncoder().encode(text)]))

    expect(events).toEqual([{ name: 'done', data: '{"message_id":"m1"}' }])
  })

  it('joins multiple data lines and ignores comments', async () => {
    const text = ': ping\nevent: delta\ndata: {"content":"a"}\ndata: {\n\n'
    const events = await collect(streamFromChunks([new TextEncoder().encode(text)]))

    expect(events).toEqual([{ name: 'delta', data: '{"content":"a"}\n{' }])
  })

  it('parses a trailing event without a final blank line', async () => {
    const text = 'event: delta\ndata: {"content":"a"}'
    const events = await collect(streamFromChunks([new TextEncoder().encode(text)]))

    expect(events).toEqual([{ name: 'delta', data: '{"content":"a"}' }])
  })
})