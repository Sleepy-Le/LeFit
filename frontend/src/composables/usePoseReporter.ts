import { getCurrentInstance, onBeforeUnmount, ref, type Ref } from 'vue'

import { toApiError } from '@/api/errors'
import { finishPoseSession, reportPoseEvents } from '@/api/pose'
import type { PoseReport, ReportEventsRequest } from '@/types/pose'

const MAX_QUEUE = 200
const REPORT_INTERVAL_MS = 5000

export interface UsePoseReporterOptions {
  sessionId: number
  collect: () => Omit<ReportEventsRequest, 'seq'> | null
}

export interface UsePoseReporter {
  pending: Ref<number>
  flushing: Ref<boolean>
  lastError: Ref<string>
  overflowed: Ref<boolean>
  start: () => void
  sendNow: () => void
  flush: () => Promise<boolean>
  finish: () => Promise<PoseReport>
  stop: () => void
}

export function usePoseReporter(options: UsePoseReporterOptions): UsePoseReporter {
  const queue: ReportEventsRequest[] = []
  const pending = ref(0)
  const flushing = ref(false)
  const lastError = ref('')
  const overflowed = ref(false)
  let seq = 0
  let timer: number | null = null
  let activeFlush: Promise<boolean> | null = null

  function enqueue(batch: Omit<ReportEventsRequest, 'seq'>): void {
    seq += 1
    queue.push({ ...batch, seq })
    if (queue.length > MAX_QUEUE) {
      queue.shift()
      overflowed.value = true
    }
    pending.value = queue.length
    void flush()
  }

  function flush(): Promise<boolean> {
    if (activeFlush) {
      return activeFlush
    }
    activeFlush = doFlush().finally(() => {
      activeFlush = null
    })
    return activeFlush
  }

  let disposed = false
  async function doFlush(): Promise<boolean> {
    flushing.value = true
    try {
      while (!disposed && queue.length > 0) {
        const next = queue[0]
        try {
          await reportPoseEvents(options.sessionId, next)
          if (queue[0] === next) queue.shift()
          lastError.value = ''
        } catch (error) {
          lastError.value = toApiError(error).message
          break
        }
      }
    } finally {
      flushing.value = false
      pending.value = queue.length
    }
    return queue.length === 0
  }

  function sendNow(): void {
    const batch = options.collect()
    if (batch) {
      enqueue(batch)
    }
  }

  function start(): void {
    if (timer !== null) {
      return
    }
    timer = window.setInterval(() => {
      sendNow()
      if (pending.value) retry()
    }, REPORT_INTERVAL_MS)
    window.addEventListener('online', retry)
  }

  function retry(): void {
    void flush()
  }

  function stop(): void {
    if (timer !== null) {
      window.clearInterval(timer)
      timer = null
    }
    window.removeEventListener('online', retry)
  }

  async function finish(): Promise<PoseReport> {
    stop()
    sendNow()
    if (!(await flush()) || disposed || queue.length) {
      throw new Error('仍有待同步事件，请恢复网络后重试结束')
    }
    if (overflowed.value) return finishPoseSession(options.sessionId, true)
    return finishPoseSession(options.sessionId)
  }

  if (getCurrentInstance()) {
    onBeforeUnmount(() => {
      disposed = true
      stop()
    })
  }

  return {
    pending,
    flushing,
    lastError,
    overflowed,
    start,
    sendNow,
    flush,
    finish,
    stop,
  }
}
