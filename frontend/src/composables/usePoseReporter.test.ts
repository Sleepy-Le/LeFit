import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import type { ReportEventsRequest } from '@/types/pose'

import { usePoseReporter } from './usePoseReporter'

const api = vi.hoisted(() => ({
  report: vi.fn(),
  finish: vi.fn(),
}))

vi.mock('@/api/pose', () => ({
  reportPoseEvents: api.report,
  finishPoseSession: api.finish,
}))

function batch(): Omit<ReportEventsRequest, 'seq'> {
  return {
    set_index: 0,
    reps: [
      {
        rep_index: 1,
        min_angle: 90,
        duration_ms: 1000,
        hit_high: false,
        issue_codes: [],
      },
    ],
    issues: [],
    valid_duration_ms: 1000,
    abandoned: 0,
  }
}

describe('usePoseReporter', () => {
  beforeEach(() => {
    api.report.mockReset()
    api.finish.mockReset()
  })

  it('does not continue queued writes after unmount during finish', async () => {
    let release!: () => void
    api.report.mockReturnValueOnce(
      new Promise<void>((resolve) => {
        release = resolve
      }),
    )
    let reporter!: ReturnType<typeof usePoseReporter>
    const view = mount({
      setup() {
        reporter = usePoseReporter({ sessionId: 4, collect: batch })
        return () => null
      },
    })
    reporter.sendNow()
    const finishing = reporter.finish()
    view.unmount()
    release()
    await expect(finishing).rejects.toThrow()
    expect(api.report).toHaveBeenCalledTimes(1)
    expect(api.finish).not.toHaveBeenCalled()
  })
  it('keeps at most 200 queued batches and marks overflow', async () => {
    api.report.mockRejectedValue(new Error('offline'))
    const reporter = usePoseReporter({ sessionId: 1, collect: batch })
    for (let i = 0; i < 205; i += 1) {
      reporter.sendNow()
    }
    await Promise.resolve()
    await Promise.resolve()
    expect(reporter.pending.value).toBe(200)
    expect(reporter.overflowed.value).toBe(true)
    expect(reporter.lastError.value).not.toBe('')
  })

  it('replays queued batches in order after recovery', async () => {
    api.report.mockRejectedValueOnce(new Error('offline'))
    const reporter = usePoseReporter({ sessionId: 2, collect: batch })
    reporter.sendNow()
    await Promise.resolve()
    await Promise.resolve()
    expect(reporter.pending.value).toBe(1)

    api.report.mockResolvedValue({
      accepted: true,
      duplicate: false,
      seq: 1,
      last_seq: 1,
    })
    const ok = await reporter.flush()
    expect(ok).toBe(true)
    expect(reporter.pending.value).toBe(0)
    expect(api.report).toHaveBeenCalledTimes(2)
  })

  it('finishes the session through the API', async () => {
    api.report.mockResolvedValue({
      accepted: true,
      duplicate: false,
      seq: 1,
      last_seq: 1,
    })
    api.finish.mockResolvedValue({ id: 9 })
    const reporter = usePoseReporter({ sessionId: 3, collect: batch })
    const report = await reporter.finish()
    expect(report.id).toBe(9)
    expect(api.finish).toHaveBeenCalledWith(3)
  })

  it('waits for an in-flight flush before finishing', async () => {
    let resolveFirst: ((value: unknown) => void) | undefined
    api.report.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFirst = resolve
        }),
    )
    api.report.mockResolvedValue({
      accepted: true,
      duplicate: false,
      seq: 2,
      last_seq: 2,
    })
    api.finish.mockResolvedValue({ id: 10 })
    const reporter = usePoseReporter({ sessionId: 4, collect: batch })
    reporter.sendNow()
    await Promise.resolve()
    const finishing = reporter.finish()
    await Promise.resolve()
    expect(api.finish).not.toHaveBeenCalled()
    resolveFirst?.({
      accepted: true,
      duplicate: false,
      seq: 1,
      last_seq: 1,
    })
    await finishing
    expect(api.finish).toHaveBeenCalledWith(4)
  })

  it('retains the failed last batch until a retry succeeds', async () => {
    api.report.mockRejectedValueOnce(new Error('offline')).mockResolvedValue({})
    api.finish.mockResolvedValue({ id: 20 })
    const collect = vi.fn().mockReturnValueOnce(batch()).mockReturnValue(null)
    const reporter = usePoseReporter({ sessionId: 1, collect })
    await expect(reporter.finish()).rejects.toThrow()
    expect(api.finish).not.toHaveBeenCalled()
    expect(reporter.pending.value).toBe(1)
    await reporter.finish()
    expect(api.report.mock.calls[1]).toEqual(api.report.mock.calls[0])
    expect(reporter.pending.value).toBe(0)
  })
})
