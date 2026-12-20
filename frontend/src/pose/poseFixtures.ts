import type {
  PoseFrame,
  PoseLandmark,
  PoseRuleConfigPayload,
} from '@/types/pose'

export function landmark(
  x: number,
  y: number,
  z = 0,
  visibility = 1,
): PoseLandmark {
  return { x, y, z, visibility }
}

export function makeFrame(
  overrides: Record<number, PoseLandmark>,
  timestampMs: number,
): PoseFrame {
  const landmarks = Array.from({ length: 33 }, () => landmark(0.5, 0.5))
  for (const [index, value] of Object.entries(overrides)) {
    landmarks[Number(index)] = value
  }
  const worldLandmarks = landmarks.map((item) => ({ ...item }))
  return { landmarks, worldLandmarks, timestampMs }
}

export function squatFrame(
  phase: 'up' | 'down',
  timestampMs: number,
  valgus = false,
): PoseFrame {
  const down = phase === 'down'
  const leftKneeX = down && valgus ? 0.35 : 0.55
  const rightKneeX = down && valgus ? 0.65 : 0.45
  const kneeZ = down ? 0.2 : 0
  return makeFrame(
    {
      7: landmark(0.55, 0.1),
      8: landmark(0.45, 0.1),
      11: landmark(0.55, 0.2),
      12: landmark(0.45, 0.2),
      23: landmark(0.55, 0.4),
      24: landmark(0.45, 0.4),
      25: landmark(leftKneeX, 0.6, kneeZ),
      26: landmark(rightKneeX, 0.6, kneeZ),
      27: landmark(0.55, 0.8),
      28: landmark(0.45, 0.8),
      29: landmark(0.55, 0.85),
      30: landmark(0.45, 0.85),
      31: landmark(0.55, 0.85),
      32: landmark(0.45, 0.85),
    },
    timestampMs,
  )
}

export function pushupFrame(
  elbowAngle: 'straight' | 'bent',
  timestampMs: number,
  flare = false,
): PoseFrame {
  const elbowX = flare ? 0.75 : 0.35
  const elbowY = elbowAngle === 'straight' ? 0.4 : 0.5
  const wristX = elbowAngle === 'straight' ? 0.55 : 0.35
  const wristY = elbowAngle === 'straight' ? 0.5 : 0.5
  return makeFrame(
    {
      7: landmark(0.55, 0.2),
      8: landmark(0.45, 0.2),
      11: landmark(0.55, 0.3),
      12: landmark(0.45, 0.3),
      13: landmark(elbowX, elbowY),
      14: landmark(elbowX, elbowY),
      15: landmark(wristX, wristY),
      16: landmark(wristX, wristY),
      23: landmark(0.55, 0.5),
      24: landmark(0.45, 0.5),
      27: landmark(0.55, 0.7),
      28: landmark(0.45, 0.7),
    },
    timestampMs,
  )
}

export function plankFrame(
  timestampMs: number,
  headDown = false,
): PoseFrame {
  return makeFrame(
    {
      0: landmark(0.5, headDown ? 0.5 : 0.25),
      11: landmark(0.55, 0.4),
      12: landmark(0.45, 0.4),
      23: landmark(0.55, 0.5),
      24: landmark(0.45, 0.5),
      25: landmark(0.55, 0.55),
      26: landmark(0.45, 0.55),
      27: landmark(0.55, 0.6),
      28: landmark(0.45, 0.6),
    },
    timestampMs,
  )
}

export function squatConfig(): PoseRuleConfigPayload {
  return {
    schema_version: 1,
    action_type: 'squat',
    display_name: '深蹲',
    view: { recommended: 'front', hint: '建议正面偏 30–45°' },
    setup: { visibility_min: 0.6, hold_seconds: 3, frame_margin: 0.05 },
    counting: { up_angle: 160, down_angle: 110, consecutive_frames: 3 },
    depth_threshold_angle: 100,
    abandon_after_ms: 8000,
    rules: {
      knee_valgus: {
        severity: 'high',
        frames: 4,
        threshold_ratio: 0.35,
        message: '膝盖向内扣',
      },
      shallow_depth: {
        severity: 'medium',
        min_angle_exclusive: 100,
        max_angle_inclusive: 110,
        message: '下蹲深度不足',
      },
      torso_lean: {
        severity: 'medium',
        frames: 6,
        threshold_deg: 45,
        message: '躯干前倾过多',
      },
      asymmetry: {
        severity: 'medium',
        frames: 6,
        threshold_deg: 15,
        message: '左右膝角度差异较大',
      },
      heel_lift: {
        severity: 'low',
        frames: 5,
        threshold_ratio: 0.08,
        message: '脚跟抬起',
      },
    },
  }
}

export function pushupConfig(): PoseRuleConfigPayload {
  return {
    schema_version: 1,
    action_type: 'pushup',
    display_name: '俯卧撑',
    view: { recommended: 'side', hint: '建议正侧面' },
    setup: { visibility_min: 0.6, hold_seconds: 3, frame_margin: 0.05 },
    counting: { up_angle: 160, down_angle: 100, consecutive_frames: 3 },
    depth_threshold_angle: 90,
    abandon_after_ms: 8000,
    rules: {
      sagging_hip: {
        severity: 'high',
        frames: 4,
        threshold_deg: 160,
        direction: 'below',
        message: '髋部下沉',
      },
      piked_hip: {
        severity: 'medium',
        frames: 4,
        threshold_deg: 160,
        direction: 'above',
        message: '髋部抬高',
      },
      shallow_rep: {
        severity: 'medium',
        min_angle_exclusive: 90,
        max_angle_inclusive: 100,
        message: '下放幅度不足',
      },
      forward_head: {
        severity: 'low',
        frames: 6,
        threshold_deg: 150,
        message: '头部前伸',
      },
      flare_elbow: {
        severity: 'low',
        frames: 4,
        threshold_ratio: 0.15,
        message: '肘部向外打开',
        unsupported_views: ['side'],
      },
    },
  }
}

export function plankConfig(): PoseRuleConfigPayload {
  return {
    schema_version: 1,
    action_type: 'plank',
    display_name: '平板支撑',
    view: { recommended: 'side', hint: '建议正侧面' },
    setup: { visibility_min: 0.6, hold_seconds: 3, frame_margin: 0.05 },
    hold: {
      angle_deviation_deg: 12,
      stability_window_seconds: 3,
      instability_std: 0.015,
      start_hold_seconds: 2,
      pause_after_seconds: 1.5,
      evaluate_every_seconds: 3,
    },
    rules: {
      hip_sag: {
        severity: 'high',
        seconds: 1.5,
        threshold_deg: 12,
        direction: 'below',
        message: '髋部下沉',
      },
      hip_pike: {
        severity: 'medium',
        seconds: 1.5,
        threshold_deg: 12,
        direction: 'above',
        message: '髋部抬高',
      },
      instability: {
        severity: 'low',
        window_seconds: 3,
        threshold_std: 0.015,
        evaluate_every_seconds: 3,
        message: '身体晃动较大',
      },
      head_drop: {
        severity: 'low',
        seconds: 2,
        message: '头部下垂',
      },
    },
  }
}
export function squatShallowFrame(timestampMs: number): PoseFrame {
  return makeFrame(
    {
      7: landmark(0.55, 0.1),
      8: landmark(0.45, 0.1),
      11: landmark(0.55, 0.2),
      12: landmark(0.45, 0.2),
      23: landmark(0.55, 0.4),
      24: landmark(0.45, 0.4),
      25: landmark(0.55, 0.6, 0.1535),
      26: landmark(0.45, 0.6, 0.1535),
      27: landmark(0.55, 0.8),
      28: landmark(0.45, 0.8),
      29: landmark(0.55, 0.85),
      30: landmark(0.45, 0.85),
      31: landmark(0.55, 0.85),
      32: landmark(0.45, 0.85),
    },
    timestampMs,
  )
}

export function pushup(t: number, angle: number) {
  const f = pushupFrame('straight', t)
  for (const [i, x] of [
    [13, 0.55],
    [14, 0.45],
  ]) {
    const rad = (angle * Math.PI) / 180
    f.worldLandmarks[i] = landmark(x, 0.4)
    f.worldLandmarks[i + 2] = landmark(x + Math.sin(rad) * 0.1, 0.4 - Math.cos(rad) * 0.1)
  }
  return f
}
