import { describe, expect, it, vi, afterEach } from 'vitest'
import { useSpeechFeedback } from '@/composables/useSpeechFeedback'
import { PoseEngine } from './rules'
import {
  pushup,
  plankConfig,
  plankFrame,
  pushupConfig,
  squatConfig,
  squatFrame,
} from './poseFixtures'

describe.each(['squat', 'pushup'] as const)('%s continuous tracking', (action) => {
  it('rejects jitter, occlusion and missing frames, restores numbering and resets on a new set', () => {
    const engine =
      action === 'pushup'
        ? new PoseEngine(action, 'side', pushupConfig())
        : new PoseEngine(action, 'front', squatConfig())
    let t = 0
    const frame = (down = false) => {
      t += 100
      return action === 'squat' ? squatFrame(down ? 'down' : 'up', t) : pushup(t, down ? 85 : 178)
    }
    function run(n: number, down = false) {
      return Array.from({ length: n }, () => engine.track(frame(down)).result).at(-1)
    }
    run(35)
    run(2, true)
    expect(run(4)?.count).toBe(0)
    run(4, true)
    const occluded = frame()
    occluded.landmarks[23].visibility = 0.1
    expect(engine.track(occluded).result).toBeNull()
    expect(run(3)).toBeNull()
    expect(run(34)?.count).toBe(0)
    run(4, true)
    t += 1200
    expect(run(1)).toBeNull()
    expect(run(34)?.count).toBe(0)
    run(4, true)
    expect(run(3)?.reps[0]).toMatchObject({ rep_index: 1, hit_high: false })
    engine.interrupt()
    run(34)
    run(4, true)
    expect(run(3)?.reps[0].rep_index).toBe(2)
    engine.beginSet()
    expect(run(34)?.count).toBe(0)
  })
})
it('records a partial pushup without side-view flare', () => {
  const e = new PoseEngine('pushup', 'side', pushupConfig())
  const result = [180, 180, 180, 95, 95, 95, 95, 180, 180, 180].map((angle, i) =>
    e.process(pushup(i * 100, angle)),
  )
  expect(result.at(-1)?.reps[0].issue_codes).toEqual(['shallow_rep'])
})
it('counts only stable plank segments across jitter, tracking loss and a set boundary', () => {
  const e = new PoseEngine('plank', 'side', plankConfig())
  let t = 0
  const run = (n: number, jitter = false) =>
    Array.from({ length: n }, (_, i) => {
      const f = plankFrame((t += 100))
      if (jitter) f.landmarks[23].y += i % 2 ? 0.2 : -0.2
      return e.track(f).result?.valid_delta_ms ?? 0
    }).reduce((a, b) => a + b, 0)
  expect(run(61)).toBe(1000)
  expect(run(20, true)).toBe(0)
  const lost = plankFrame((t += 100))
  lost.worldLandmarks = []
  expect(e.track(lost).result).toBeNull()
  expect(run(51)).toBe(0)
  expect(run(10)).toBe(1000)
  t += 1200
  expect(run(51)).toBe(0)
  e.beginSet()
  expect(run(51)).toBe(0)
})
afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
})
it.each([squatConfig(), pushupConfig(), plankConfig()])(
  'prioritizes and deduplicates $action_type speech with text fallback',
  (config) => {
    const speak = vi.fn()
    const cancel = vi.fn()
    vi.stubGlobal(
      'SpeechSynthesisUtterance',
      class {
        constructor(public text: string) {}
      },
    )
    vi.stubGlobal('speechSynthesis', { speak, cancel })
    const voice = useSpeechFeedback()
    const codes = Object.keys(config.rules)
    const high = codes.find((k) => config.rules[k].severity === 'high')!
    const low = codes.find((k) => config.rules[k].severity === 'low')!
    voice.feedback(config.rules, [low], [], 0)
    expect(speak).not.toHaveBeenCalled()
    voice.feedback(config.rules, [low], [], 650)
    expect(speak).toHaveBeenCalledTimes(1)
    expect(voice.feedback(config.rules, [low, high], [], 700)).toBe(config.rules[high].message)
    voice.feedback(config.rules, [high], [], 3500)
    expect(speak).toHaveBeenCalledTimes(2)
    voice.feedback(config.rules, [high], [], 4800)
    expect(speak).toHaveBeenCalledTimes(3)
    voice.toggleMute()
    expect(voice.feedback(config.rules, [high], [], 10000)).toBe(config.rules[high].message)
    expect(speak).toHaveBeenCalledTimes(3)
    expect(cancel).toHaveBeenCalled()
  },
)
