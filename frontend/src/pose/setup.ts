import type { PoseAction, PoseFrame, PoseRuleConfigPayload } from '@/types/pose'

import { allVisible, insideFrame } from './angles'
import { REQUIRED_LANDMARKS } from './landmarks'

export interface SetupCheck {
  ok: boolean
  message: string
}

export function checkSetup(
  frame: PoseFrame,
  config: PoseRuleConfigPayload,
  action: PoseAction,
): SetupCheck {
  const required = REQUIRED_LANDMARKS[action]
  if (required.some((index) => !frame.landmarks[index])) {
    return { ok: false, message: '请后退让全身入镜' }
  }
  if (!insideFrame(frame.landmarks, required, config.setup.frame_margin)) {
    return { ok: false, message: '请后退让全身入镜' }
  }
  if (!allVisible(frame.landmarks, required, config.setup.visibility_min)) {
    return { ok: false, message: '关键点可见性低，请检查遮挡或光线不足' }
  }
  if (
    required.some((i) => {
      const point = frame.worldLandmarks[i]
      return !point || ![point.x, point.y, point.z].every(Number.isFinite)
    })
  ) {
    return { ok: false, message: '三维关键点缺失，请重新就位' }
  }
  return { ok: true, message: '保持不动，正在确认就位…' }
}
