import { describe, expect, it } from 'vitest'

import {
  angleDeg,
  averageKneeAngle,
  heelLiftRatio,
  kneeInwardRatio,
  torsoLeanAngle,
} from './angles'
import { landmark, makeFrame, squatFrame } from './poseFixtures'

describe('pose angles', () => {
  it('computes a right angle from three points', () => {
    const angle = angleDeg(
      landmark(1, 0),
      landmark(0, 0),
      landmark(0, 1),
    )
    expect(angle).toBeCloseTo(90, 6)
  })

  it('computes squat knee angles from world landmarks', () => {
    expect(averageKneeAngle(squatFrame('up', 0))).toBeCloseTo(180, 6)
    expect(averageKneeAngle(squatFrame('down', 0))).toBeCloseTo(90, 6)
  })

  it('detects inward knee displacement relative to hip width', () => {
    expect(kneeInwardRatio(squatFrame('down', 0, true), 'left')).toBeGreaterThan(0.35)
    expect(kneeInwardRatio(squatFrame('down', 0, false), 'left')).toBe(0)
  })

  it('computes heel lift ratio from foot index and heel', () => {
    const frame = makeFrame(
      {
        23: landmark(0.55, 0.4),
        24: landmark(0.45, 0.4),
        29: landmark(0.55, 0.85),
        30: landmark(0.45, 0.85),
        31: landmark(0.55, 0.86),
        32: landmark(0.45, 0.86),
      },
      0,
    )
    expect(heelLiftRatio(frame)).toBeCloseTo(0.1, 6)
  })

  it('computes torso lean against vertical', () => {
    const frame = makeFrame(
      {
        11: landmark(0.8, 0.2),
        12: landmark(0.8, 0.2),
        23: landmark(0.5, 0.4),
        24: landmark(0.5, 0.4),
      },
      0,
    )
    expect(torsoLeanAngle(frame)).toBeGreaterThan(45)
  })
})