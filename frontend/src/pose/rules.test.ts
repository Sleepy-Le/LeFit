import { describe, expect, it } from 'vitest'

import type { PoseIssueEvent, PoseRepEvent } from '@/types/pose'

import {
  plankConfig,
  plankFrame,
  pushupConfig,
  pushupFrame,
  squatConfig,
  squatFrame,
  squatShallowFrame,
} from './poseFixtures'
import { PoseEngine } from './rules'

describe('squat rule engine', () => {
  it('counts a rep and carries a high knee valgus issue into the rep', () => {
    const engine = new PoseEngine('squat', 'front', squatConfig())
    for (const t of [0, 100, 200]) {
      engine.process(squatFrame('up', t))
    }
    const issues: PoseIssueEvent[] = []
    for (const t of [300, 400, 500, 600]) {
      issues.push(...engine.process(squatFrame('down', t, true)).issues)
    }
    let rep: PoseRepEvent | undefined
    for (const t of [700, 800, 900]) {
      const result = engine.process(squatFrame('up', t))
      issues.push(...result.issues)
      rep = result.reps[0] ?? rep
    }
    expect(rep?.rep_index).toBe(1)
    expect(rep?.hit_high).toBe(true)
    expect(rep?.issue_codes).toContain('knee_valgus')
    expect(issues.some((issue) => issue.code === 'knee_valgus')).toBe(true)
  })

  it('counts a shallow squat and marks shallow_depth', () => {
    const engine = new PoseEngine('squat', 'front', squatConfig())
    for (const t of [0, 100, 200]) {
      engine.process(squatFrame('up', t))
    }
    const issues: PoseIssueEvent[] = []
    for (const t of [300, 400, 500]) {
      issues.push(...engine.process(squatShallowFrame(t)).issues)
    }
    let rep: PoseRepEvent | undefined
    for (const t of [600, 700, 800]) {
      const result = engine.process(squatFrame('up', t))
      issues.push(...result.issues)
      rep = result.reps[0] ?? rep
    }
    expect(rep?.min_angle).toBeGreaterThan(100)
    expect(rep?.min_angle).toBeLessThanOrEqual(110)
    expect(rep?.issue_codes).toContain('shallow_depth')
    expect(issues.some((issue) => issue.code === 'shallow_depth')).toBe(true)
  })
})

describe('pushup view limits', () => {
  it('disables flare elbow in side view', () => {
    const engine = new PoseEngine('pushup', 'side', pushupConfig())
    let issues: PoseIssueEvent[] = []
    for (let t = 0; t < 600; t += 100) {
      issues = issues.concat(engine.process(pushupFrame('bent', t, true)).issues)
    }
    issues = issues.concat(engine.process(pushupFrame('bent', 600, false)).issues)
    expect(issues.some((issue) => issue.code === 'flare_elbow')).toBe(false)
  })

  it('detects flare elbow in front view', () => {
    const engine = new PoseEngine('pushup', 'front', pushupConfig())
    let issues: PoseIssueEvent[] = []
    for (let t = 0; t < 600; t += 100) {
      issues = issues.concat(engine.process(pushupFrame('bent', t, true)).issues)
    }
    issues = issues.concat(engine.process(pushupFrame('bent', 600, false)).issues)
    expect(issues.some((issue) => issue.code === 'flare_elbow')).toBe(true)
  })
})

describe('plank rule engine', () => {
  it('records head drop after two seconds', () => {
    const engine = new PoseEngine('plank', 'side', plankConfig())
    let issues: PoseIssueEvent[] = []
    for (let t = 0; t <= 2400; t += 100) {
      issues = issues.concat(engine.process(plankFrame(t, true)).issues)
    }
    issues = issues.concat(engine.process(plankFrame(2500, false)).issues)
    const headDrop = issues.find((issue) => issue.code === 'head_drop')
    expect(headDrop).toBeDefined()
    expect(headDrop?.duration_frames).toBeGreaterThanOrEqual(20)
  })
})