export interface SSEEvent {
  name: string
  data: string
}

interface EventBoundary {
  index: number
  length: number
}

const EVENT_BOUNDARY = /\r?\n\r?\n/

function findBoundary(buffer: string): EventBoundary | null {
  const match = EVENT_BOUNDARY.exec(buffer)
  if (!match || match.index === undefined) {
    return null
  }
  return { index: match.index, length: match[0].length }
}

function parseBlock(block: string): SSEEvent | null {
  let name = ''
  const data: string[] = []

  for (const line of block.split(/\r?\n/)) {
    if (!line || line.startsWith(':')) {
      continue
    }
    const separator = line.indexOf(':')
    const field = separator === -1 ? line : line.slice(0, separator)
    let value = separator === -1 ? '' : line.slice(separator + 1)
    if (value.startsWith(' ')) {
      value = value.slice(1)
    }
    if (field === 'event') {
      name = value
    } else if (field === 'data') {
      data.push(value)
    }
  }

  if (!name && data.length === 0) {
    return null
  }
  return { name: name || 'message', data: data.join('\n') }
}

export async function* parseSSE(
  stream: ReadableStream<Uint8Array>,
): AsyncGenerator<SSEEvent> {
  const reader = stream.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) {
        break
      }
      buffer += decoder.decode(value, { stream: true })

      let boundary = findBoundary(buffer)
      while (boundary) {
        const block = buffer.slice(0, boundary.index)
        buffer = buffer.slice(boundary.index + boundary.length)
        const event = parseBlock(block)
        if (event) {
          yield event
        }
        boundary = findBoundary(buffer)
      }
    }

    buffer += decoder.decode()
    const trailing = parseBlock(buffer)
    if (trailing) {
      yield trailing
    }
  } finally {
    reader.releaseLock()
  }
}