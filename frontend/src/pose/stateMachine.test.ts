import { describe, expect, it } from 'vitest'

import { PlankHoldTracker, RepCounter } from './stateMachine'

function counter(): RepCounter {
  return new RepCounter({
    upAngle: 160,
    downAngle: 110,
    consecutiveFrames: 3,
    depthAngle: 100,
    abandonAfterMs: 8000,
  })
}

describe('RepCounter', () => {
  it('counts only after three down frames and three up frames', () => {
    const rep = counter()
    rep.update(180, 0)
    rep.update(90, 100)
    rep.update(90, 200)
    expect(rep.update(90, 300).completed).toBeUndefined()
    rep.update(180, 1000)
    rep.update(180, 1100)
    const result = rep.update(180, 1200)
    expect(result.completed?.minAngle).toBe(90)
    expect(result.completed?.shallow).toBe(false)
    expect(result.completed?.durationMs).toBe(1100)
  })

  it('marks a minimum angle above the depth threshold as shallow', () => {
    const rep = counter()
    rep.update(180, 0)
    rep.update(105, 100)
    rep.update(105, 200)
    rep.update(105, 300)
    rep.update(180, 1000)
    rep.update(180, 1100)
    const result = rep.update(180, 1200)
    expect(result.completed?.shallow).toBe(true)
  })

  it('ignores one-frame jitter around the down threshold', () => {
    const rep = counter()
    rep.update(180, 0)
    rep.update(90, 100)
    expect(rep.update(180, 200).completed).toBeUndefined()
    expect(rep.update(180, 300).phase).toBe('up')
  })

  it('counts pushup reps with elbow thresholds', () => {
    const rep = new RepCounter({
      upAngle: 160,
      downAngle: 100,
      consecutiveFrames: 3,
      depthAngle: 90,
      abandonAfterMs: 8000,
    })
    rep.update(180, 0)
    rep.update(90, 100)
    rep.update(90, 200)
    rep.update(90, 300)
    rep.update(180, 1000)
    rep.update(180, 1100)
    const result = rep.update(180, 1200)
    expect(result.completed?.minAngle).toBe(90)
    expect(result.completed?.shallow).toBe(false)
  })

  it('discards a rep that stays down past eight seconds', () => {
    const rep = counter()
    rep.update(180, 0)
    rep.update(90, 100)
    rep.update(90, 200)
    rep.update(90, 300)
    expect(rep.update(90, 8401).abandoned).toBe(true)
    rep.update(180, 8500)
    rep.update(180, 8600)
    expect(rep.update(180, 8700).phase).toBe('up')
    rep.update(90, 8800)
    rep.update(90, 8900)
    rep.update(90, 9000)
    rep.update(180, 9100)
    rep.update(180, 9200)
    const result = rep.update(180, 9300)
    expect(result.completed?.minAngle).toBe(90)
  })
})

describe('PlankHoldTracker', () => {
  it('starts timing after two stable seconds and pauses after 1.5 seconds of deviation', () => {
    const tracker = new PlankHoldTracker({
      angleDeviationDeg: 12,
      stabilityWindowMs: 3000,
      instabilityStd: 0.015,
      startHoldMs: 2000,
      pauseAfterMs: 1500,
    })
    let started = false
    for (let t = 0; t <= 3000; t += 100) {
      const update = tracker.update({
        angleDeviation: 5,
        hipY: 0.5,
        hipOffset: 0,
        atMs: t,
      })
      started = started || update.started
    }
    expect(started).toBe(true)
    expect(tracker.isTiming).toBe(true)

    let paused = false
    for (let t = 3100; t <= 4700; t += 100) {
      const update = tracker.update({
        angleDeviation: 20,
        hipY: 0.5,
        hipOffset: 0.1,
        atMs: t,
      })
      paused = paused || update.paused
    }
    expect(paused).toBe(true)
    expect(tracker.isTiming).toBe(false)
  })
})