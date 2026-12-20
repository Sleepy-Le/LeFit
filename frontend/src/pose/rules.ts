import type {
  PoseAction,
  PoseEngineFrameResult,
  PoseFrame,
  PoseIssueEvent,
  PoseRepEvent,
  PoseRuleConfigPayload,
  PoseRuleEntry,
  PoseSeverity,
  PoseView,
} from '@/types/pose'

import {
  averageElbowAngle,
  averageKneeAngle,
  averageShoulderHipAnkleAngle,
  heelLiftRatio,
  hipVerticalOffset,
  kneeAngle,
  maxEarShoulderHipAngle,
  maxElbowFlareRatio,
  kneeInwardRatio,
  noseBelowShoulders,
  standardDeviation,
  torsoLeanAngle,
} from './angles'
import { checkSetup } from './setup'
import { LANDMARK } from './landmarks'
import { PlankHoldTracker, RepCounter } from './stateMachine'

interface Episode {
  code: string
  severity: PoseSeverity
  startedAtMs: number
  frames: number
  reported: boolean
  repIndex: number | null
}

interface Observation {
  active: boolean
}

type Observations = Record<string, Observation>

export class PoseEngine {
  private counter: RepCounter
  private plank: PlankHoldTracker | null = null
  private episodes = new Map<string, Episode>()
  private outputIssues: PoseIssueEvent[] = []
  private repIndex = 0
  private lastPhase: 'up' | 'down' | 'waiting' = 'up'
  private repIssueCodes = new Set<string>()
  private repHitHigh = false
  private lastAt: number | null = null
  private instabilityEvalAt: number | null = null
  private instabilityFrames = 0
  private hipSamples: Array<{ atMs: number; hipY: number }> = []

  constructor(
    readonly action: PoseAction,
    readonly view: PoseView,
    private readonly config: PoseRuleConfigPayload,
  ) {
    this.counter = this.buildCounter()
    this.resetHold()
  }

  private resetHold() {
    const { config, action } = this
    if (action === 'plank') {
      const hold = config.hold
      this.plank = new PlankHoldTracker({
        angleDeviationDeg: hold?.angle_deviation_deg ?? 12,
        stabilityWindowMs: (hold?.stability_window_seconds ?? 3) * 1000,
        instabilityStd: hold?.instability_std ?? 0.015,
        startHoldMs: (hold?.start_hold_seconds ?? 2) * 1000,
        pauseAfterMs: (hold?.pause_after_seconds ?? 1.5) * 1000,
      })
    }
  }

  beginSet(): void {
    this.interrupt()
    this.repIndex = 0
  }

  // Preserve completed reps and their numbering, never a partial movement.
  interrupt(): PoseIssueEvent[] {
    const issues = this.flushIssues()
    this.previousFrame = this.visibleSince = null
    this.lastAt = null
    this.lastPhase = 'up'
    this.repHitHigh = false
    this.repIssueCodes.clear()
    this.resetHold()
    this.counter = this.buildCounter()
    this.instabilityEvalAt = null
    this.instabilityFrames = 0
    this.hipSamples = []
    return issues
  }

  private previousFrame: number | null = null
  private visibleSince: number | null = null

  track(frame: PoseFrame) {
    const now = frame.timestampMs
    const gap =
      this.previousFrame !== null && (now <= this.previousFrame || now - this.previousFrame > 500)
    const setup = checkSetup(frame, this.config, this.action)
    let interrupted: PoseIssueEvent[] = []
    if (gap || !setup.ok) interrupted = this.interrupt()
    this.previousFrame = now
    if (setup.ok) this.visibleSince ??= now
    const remaining = this.config.setup.hold_seconds * 1000 - (now - (this.visibleSince ?? now))
    return {
      interrupted,
      hint: setup.ok
        ? '全身关键点可见，保持 ' + Math.ceil(Math.max(0, remaining) / 1000) + ' 秒'
        : setup.message,
      result: setup.ok && remaining <= 0 ? this.process(frame) : null,
    }
  }

  process(frame: PoseFrame): PoseEngineFrameResult {
    this.outputIssues = []
    const action = this.action
    if (action === 'plank') {
      return this.processPlank(frame)
    }
    return this.processRepAction(frame)
  }

  flushIssues(): PoseIssueEvent[] {
    const flushed: PoseIssueEvent[] = []
    for (const episode of this.episodes.values()) {
      if (episode.reported) {
        flushed.push(this.toIssueEvent(episode))
      }
    }
    this.episodes.clear()
    this.outputIssues.push(...flushed)
    return flushed
  }

  private processRepAction(frame: PoseFrame): PoseEngineFrameResult {
    const dt = this.lastAt === null ? 0 : Math.max(0, frame.timestampMs - this.lastAt)
    this.lastAt = frame.timestampMs

    const observations = this.evaluateRepRules(frame)
    this.applyObservations(observations, frame.timestampMs)

    const angle = this.action === 'squat' ? averageKneeAngle(frame) : averageElbowAngle(frame)
    const update = this.counter.update(angle, frame.timestampMs)
    this.lastPhase = update.phase
    if (update.phase === 'down') {
      for (const episode of this.episodes.values()) {
        if (episode.reported) this.markRepIssue(episode)
      }
    }
    const reps: PoseRepEvent[] = []
    let abandoned = 0
    if (update.abandoned) {
      this.repHitHigh = false
      this.repIssueCodes.clear()
      abandoned = 1
    }
    if (update.completed) {
      const nextRep = this.repIndex + 1
      const active = [...this.episodes.values()].filter((episode) => episode.reported)
      for (const episode of active) {
        episode.repIndex ??= nextRep
      }
      const issueCodes = [...this.repIssueCodes, ...active.map((episode) => episode.code)]
      const shallowCode = this.action === 'squat' ? 'shallow_depth' : 'shallow_rep'
      if (update.completed.shallow) {
        const rule = this.config.rules[shallowCode]
        issueCodes.push(shallowCode)
        this.outputIssues.push({
          code: shallowCode,
          severity: rule?.severity ?? 'medium',
          started_at_ms: Math.round(frame.timestampMs - update.completed.durationMs),
          duration_frames: 0,
          rep_index: nextRep,
        })
      }
      const hitHigh = this.repHitHigh || active.some((episode) => episode.severity === 'high')
      reps.push({
        rep_index: nextRep,
        min_angle: round(update.completed.minAngle),
        duration_ms: Math.round(update.completed.durationMs),
        hit_high: hitHigh,
        issue_codes: [...new Set(issueCodes)].sort(),
      })
      this.repIndex = nextRep
      this.repIssueCodes.clear()
      this.repHitHigh = false
    }

    const activeCodes = [...this.episodes.values()]
      .filter((episode) => episode.reported)
      .map((episode) => episode.code)
    const result: PoseEngineFrameResult = {
      reps,
      issues: this.outputIssues,
      abandoned,
      valid_delta_ms: Math.round(dt),
      phase: update.phase,
      count: this.repIndex,
      active_issue_codes: activeCodes,
    }
    return result
  }

  private processPlank(frame: PoseFrame): PoseEngineFrameResult {
    const angle = averageShoulderHipAnkleAngle(frame)
    const deviation = Math.abs(180 - angle)
    const hips = {
      left: frame.landmarks[LANDMARK.leftHip],
      right: frame.landmarks[LANDMARK.rightHip],
    }
    const hipY = (hips.left.y + hips.right.y) / 2
    const holdUpdate = this.plank!.update({
      angleDeviation: deviation,
      hipY,
      hipOffset: hipVerticalOffset(frame),
      atMs: frame.timestampMs,
    })
    const observations: Observations = {}
    const hold = this.config.hold
    const sagRule = this.config.rules.hip_sag
    const pikeRule = this.config.rules.hip_pike
    if (sagRule) {
      observations.hip_sag = {
        active:
          deviation > (sagRule.threshold_deg ?? Number.POSITIVE_INFINITY) &&
          holdUpdate.deviationDirection === 'below',
      }
    }
    if (pikeRule) {
      observations.hip_pike = {
        active:
          deviation > (pikeRule.threshold_deg ?? Number.POSITIVE_INFINITY) &&
          holdUpdate.deviationDirection === 'above',
      }
    }
    const headRule = this.config.rules.head_drop
    if (headRule) {
      observations.head_drop = { active: noseBelowShoulders(frame) }
    }
    this.applyObservations(observations, frame.timestampMs)

    const instabilityRule = this.config.rules.instability
    if (instabilityRule) {
      const windowMs = (hold?.stability_window_seconds ?? 3) * 1000
      const evalMs = (instabilityRule.evaluate_every_seconds ?? 3) * 1000
      this.hipSamples.push({ atMs: frame.timestampMs, hipY })
      this.hipSamples = this.hipSamples.filter(
        (sample) => sample.atMs >= frame.timestampMs - windowMs,
      )
      this.instabilityFrames += 1
      const enoughSamples =
        this.hipSamples.length > 1 && this.hipSamples[0].atMs <= frame.timestampMs - windowMs + 50
      if (
        enoughSamples &&
        (this.instabilityEvalAt === null || frame.timestampMs - this.instabilityEvalAt >= evalMs)
      ) {
        const std = standardDeviation(this.hipSamples.map((sample) => sample.hipY))
        if (std > (instabilityRule.threshold_std ?? Number.POSITIVE_INFINITY)) {
          this.outputIssues.push({
            code: 'instability',
            severity: instabilityRule.severity,
            started_at_ms: Math.max(
              0,
              Math.round(this.instabilityEvalAt ?? frame.timestampMs - windowMs),
            ),
            duration_frames: this.instabilityFrames,
            rep_index: null,
          })
        }
        this.instabilityEvalAt = frame.timestampMs
        this.instabilityFrames = 0
      }
    }

    const result: PoseEngineFrameResult = {
      reps: [],
      issues: this.outputIssues,
      abandoned: 0,
      valid_delta_ms: Math.round(holdUpdate.validDeltaMs),
      phase: holdUpdate.stable && this.plank!.isTiming ? 'holding' : 'idle',
      count: 0,
      active_issue_codes: [...this.episodes.values()]
        .filter((episode) => episode.reported)
        .map((episode) => episode.code),
    }
    return result
  }

  private evaluateRepRules(frame: PoseFrame): Observations {
    const rules = this.config.rules
    const observations: Observations = {}
    if (this.action === 'squat') {
      const valgus = rules.knee_valgus
      if (valgus && this.enabled(valgus)) {
        const ratio = Math.max(kneeInwardRatio(frame, 'left'), kneeInwardRatio(frame, 'right'))
        observations.knee_valgus = {
          active: ratio > (valgus.threshold_ratio ?? Number.POSITIVE_INFINITY),
        }
      }
      const lean = rules.torso_lean
      if (lean && this.enabled(lean)) {
        observations.torso_lean = {
          active: torsoLeanAngle(frame) > (lean.threshold_deg ?? Number.POSITIVE_INFINITY),
        }
      }
      const asymmetry = rules.asymmetry
      if (asymmetry && this.enabled(asymmetry)) {
        const diff = Math.abs(kneeAngle(frame, 'left') - kneeAngle(frame, 'right'))
        observations.asymmetry = {
          active: diff > (asymmetry.threshold_deg ?? Number.POSITIVE_INFINITY),
        }
      }
      const heel = rules.heel_lift
      if (heel && this.enabled(heel)) {
        observations.heel_lift = {
          active: heelLiftRatio(frame) > (heel.threshold_ratio ?? Number.POSITIVE_INFINITY),
        }
      }
      return observations
    }

    const sag = rules.sagging_hip
    if (sag && this.enabled(sag)) {
      observations.sagging_hip = {
        active:
          averageShoulderHipAnkleAngle(frame) < (sag.threshold_deg ?? Number.NEGATIVE_INFINITY) &&
          hipVerticalOffset(frame) > 0,
      }
    }
    const pike = rules.piked_hip
    if (pike && this.enabled(pike)) {
      observations.piked_hip = {
        active:
          averageShoulderHipAnkleAngle(frame) < (pike.threshold_deg ?? Number.NEGATIVE_INFINITY) &&
          hipVerticalOffset(frame) < 0,
      }
    }
    const head = rules.forward_head
    if (head && this.enabled(head)) {
      observations.forward_head = {
        active: maxEarShoulderHipAngle(frame) < (head.threshold_deg ?? Number.NEGATIVE_INFINITY),
      }
    }
    const flare = rules.flare_elbow
    if (flare && this.enabled(flare)) {
      observations.flare_elbow = {
        active: maxElbowFlareRatio(frame) > (flare.threshold_ratio ?? Number.POSITIVE_INFINITY),
      }
    }
    return observations
  }

  private applyObservations(observations: Observations, atMs: number): void {
    for (const [code, observation] of Object.entries(observations)) {
      const rule = this.config.rules[code]
      if (!rule) {
        continue
      }
      const existing = this.episodes.get(code)
      if (observation.active) {
        if (!existing) {
          this.episodes.set(code, {
            code,
            severity: rule.severity,
            startedAtMs: atMs,
            frames: 1,
            reported: false,
            repIndex: null,
          })
        } else {
          existing.frames += 1
        }
        const episode = this.episodes.get(code)!
        const wasReported = episode.reported
        const reached = rule.seconds
          ? atMs - episode.startedAtMs >= rule.seconds * 1000
          : episode.frames >= (rule.frames ?? 1)
        if (reached) {
          episode.reported = true
          if (!wasReported) {
            this.markRepIssue(episode)
          }
        }
      } else if (existing) {
        if (existing.reported) {
          existing.repIndex ??= this.currentRepNumber()
          this.outputIssues.push(this.toIssueEvent(existing))
        }
        this.episodes.delete(code)
      }
    }
  }

  private toIssueEvent(episode: Episode): PoseIssueEvent {
    return {
      code: episode.code,
      severity: episode.severity,
      started_at_ms: Math.round(episode.startedAtMs),
      duration_frames: episode.frames,
      rep_index: episode.repIndex,
    }
  }

  private markRepIssue(episode: Episode): void {
    if (this.action === 'plank' || this.lastPhase !== 'down') {
      return
    }
    this.repIssueCodes.add(episode.code)
    if (episode.severity === 'high') {
      this.repHitHigh = true
    }
  }

  private currentRepNumber(): number | null {
    if (this.action === 'plank') {
      return null
    }
    if (this.lastPhase === 'down') {
      return this.repIndex + 1
    }
    return this.repIndex > 0 ? this.repIndex : null
  }

  private enabled(rule: PoseRuleEntry): boolean {
    return !(rule.unsupported_views ?? []).includes(this.view)
  }

  private buildCounter(): RepCounter {
    const counting = this.config.counting
    return new RepCounter({
      upAngle: counting?.up_angle ?? 160,
      downAngle: counting?.down_angle ?? 110,
      consecutiveFrames: counting?.consecutive_frames ?? 3,
      depthAngle: this.config.depth_threshold_angle ?? counting?.down_angle ?? 110,
      abandonAfterMs: this.config.abandon_after_ms ?? 8000,
    })
  }
}

function round(value: number): number {
  return Math.round(value * 100) / 100
}
