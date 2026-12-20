export interface RepCompletion {
  minAngle: number
  durationMs: number
  shallow: boolean
}

export interface RepCounterUpdate {
  phase: 'up' | 'down' | 'waiting'
  completed?: RepCompletion
  abandoned: boolean
}

export interface RepCounterOptions {
  upAngle: number
  downAngle: number
  consecutiveFrames: number
  depthAngle: number
  abandonAfterMs: number
}

export class RepCounter {
  private phase: 'up' | 'down' | 'waiting' = 'up'
  private candidate: 'up' | 'down' | null = null
  private candidateFrames = 0
  private candidateStartedAt = 0
  private candidateMinAngle = Number.POSITIVE_INFINITY
  private hasBeenUp = false
  private downEnteredAt = 0
  private repMinAngle = Number.POSITIVE_INFINITY

  constructor(private readonly options: RepCounterOptions) {}

  update(angle: number, atMs: number): RepCounterUpdate {
    const { upAngle, downAngle, consecutiveFrames, abandonAfterMs } = this.options

    if (this.phase === 'waiting') {
      return this.updateWaiting(angle, atMs)
    }

    if (this.phase === 'up') {
      if (!this.hasBeenUp) {
        if (angle >= upAngle) {
          this.hasBeenUp = true
        }
        return { phase: 'up', abandoned: false }
      }
      if (angle >= upAngle) {
        this.resetCandidate()
        return { phase: 'up', abandoned: false }
      }
      if (angle <= downAngle) {
        this.accumulate('down', angle, atMs)
        if (this.candidateFrames >= consecutiveFrames) {
          this.phase = 'down'
          this.downEnteredAt = this.candidateStartedAt
          this.repMinAngle = this.candidateMinAngle
          this.resetCandidate()
        }
      } else {
        this.resetCandidate()
      }
      return { phase: this.phase, abandoned: false }
    }

    this.repMinAngle = Math.min(this.repMinAngle, angle)
    if (atMs - this.downEnteredAt > abandonAfterMs) {
      this.phase = 'waiting'
      this.resetCandidate()
      return { phase: 'waiting', abandoned: true }
    }
    if (angle <= upAngle) {
      this.resetCandidate()
      return { phase: 'down', abandoned: false }
    }
    this.accumulate('up', angle, atMs)
    if (this.candidateFrames >= consecutiveFrames) {
      const completion: RepCompletion = {
        minAngle: this.repMinAngle,
        durationMs: atMs - this.downEnteredAt,
        shallow:
          this.repMinAngle > this.options.depthAngle && this.repMinAngle <= downAngle,
      }
      this.phase = 'up'
      this.repMinAngle = Number.POSITIVE_INFINITY
      this.resetCandidate()
      return { phase: 'up', completed: completion, abandoned: false }
    }
    return { phase: 'down', abandoned: false }
  }

  private updateWaiting(angle: number, atMs: number): RepCounterUpdate {
    if (angle >= this.options.upAngle) {
      this.accumulate('up', angle, atMs)
      if (this.candidateFrames >= this.options.consecutiveFrames) {
        this.phase = 'up'
        this.hasBeenUp = true
        this.resetCandidate()
      }
    } else {
      this.resetCandidate()
    }
    return { phase: this.phase, abandoned: false }
  }

  private accumulate(kind: 'up' | 'down', angle: number, atMs: number): void {
    if (this.candidate === kind) {
      this.candidateFrames += 1
    } else {
      this.candidate = kind
      this.candidateFrames = 1
      this.candidateStartedAt = atMs
      this.candidateMinAngle = angle
    }
    this.candidateMinAngle = Math.min(this.candidateMinAngle, angle)
  }

  private resetCandidate(): void {
    this.candidate = null
    this.candidateFrames = 0
    this.candidateMinAngle = Number.POSITIVE_INFINITY
  }
}

export interface PlankMetrics {
  angleDeviation: number
  hipY: number
  hipOffset: number
  atMs: number
}

export interface PlankHoldUpdate {
  validDeltaMs: number
  started: boolean
  paused: boolean
  stable: boolean
  deviationDirection: 'below' | 'above' | null
  hipStd: number
}

export class PlankHoldTracker {
  private samples: Array<{ atMs: number; hipY: number }> = []
  private stableSince: number | null = null
  private timing = false
  private wasStable = false
  private deviationSince: number | null = null
  private lastAt: number | null = null

  constructor(
    private readonly options: {
      angleDeviationDeg: number
      stabilityWindowMs: number
      instabilityStd: number
      startHoldMs: number
      pauseAfterMs: number
    },
  ) {}

  get isTiming(): boolean {
    return this.timing
  }

  update(metrics: PlankMetrics): PlankHoldUpdate {
    const windowStart = metrics.atMs - this.options.stabilityWindowMs
    this.samples.push({ atMs: metrics.atMs, hipY: metrics.hipY })
    this.samples = this.samples.filter((sample) => sample.atMs >= windowStart)

    const mean =
      this.samples.reduce((sum, sample) => sum + sample.hipY, 0) / this.samples.length
    const variance =
      this.samples.reduce((sum, sample) => sum + (sample.hipY - mean) ** 2, 0) /
      this.samples.length
    const hipStd = Math.sqrt(variance)

    const deviationOk = metrics.angleDeviation <= this.options.angleDeviationDeg
    const stable = deviationOk && hipStd <= this.options.instabilityStd
    const previousTiming = this.timing
    let validDeltaMs = 0
    let justPaused = false

    if (stable) {
      this.stableSince ??= metrics.atMs
      this.deviationSince = null
      if (!this.timing && metrics.atMs - this.stableSince >= this.options.startHoldMs) {
        this.timing = true
      }
    } else {
      this.stableSince = null
      if (!deviationOk) {
        this.deviationSince ??= metrics.atMs
        if (
          this.timing &&
          metrics.atMs - (this.deviationSince ?? metrics.atMs) >= this.options.pauseAfterMs
        ) {
          this.timing = false
          justPaused = true
        }
      } else {
        this.deviationSince = null
      }
    }

    if (stable && this.wasStable && previousTiming && this.timing && this.lastAt !== null) {
      validDeltaMs = Math.max(0, metrics.atMs - this.lastAt)
    }
    this.wasStable = stable
    this.lastAt = metrics.atMs

    return {
      validDeltaMs,
      started: !previousTiming && this.timing,
      paused: justPaused,
      stable,
      deviationDirection:
        metrics.hipOffset > 0 ? 'below' : metrics.hipOffset < 0 ? 'above' : null,
      hipStd,
    }
  }
}