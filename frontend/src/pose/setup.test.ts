import { describe, expect, it } from 'vitest'

import { landmark, makeFrame, squatConfig } from './poseFixtures'
import { checkSetup } from './setup'

describe('checkSetup', () => {
  it('accepts a fully framed visible pose', () => {
    const result = checkSetup(makeFrame({}, 0), squatConfig(), 'squat')
    expect(result.ok).toBe(true)
  })

  it('reports low visibility only when keypoints are inside the frame', () => {
    const frame = makeFrame({}, 0)
    frame.landmarks[23] = landmark(0.5, 0.5, 0, 0.1)
    const result = checkSetup(frame, squatConfig(), 'squat')
    expect(result.ok).toBe(false)
    expect(result.message).toContain('光线不足')
  })

  it('reports going back when keypoints are outside the frame even with low visibility', () => {
    const frame = makeFrame({}, 0)
    frame.landmarks[23] = landmark(0.5, 2, 0, 0.01)
    const result = checkSetup(frame, squatConfig(), 'squat')
    expect(result.ok).toBe(false)
    expect(result.message).toContain('请后退')
  })

  it('reports going back when required keypoints are missing', () => {
    const frame = makeFrame({}, 0)
    frame.landmarks = frame.landmarks.slice(0, 20)
    const result = checkSetup(frame, squatConfig(), 'squat')
    expect(result.ok).toBe(false)
    expect(result.message).toContain('请后退')
  })
})