import type { PoseFrame, PoseLandmark } from '@/types/pose'

import { LANDMARK } from './landmarks'

const EPSILON = 1e-9

export function angleDeg(a: PoseLandmark, b: PoseLandmark, c: PoseLandmark): number {
  const abx = a.x - b.x
  const aby = a.y - b.y
  const abz = a.z - b.z
  const cbx = c.x - b.x
  const cby = c.y - b.y
  const cbz = c.z - b.z
  const dot = abx * cbx + aby * cby + abz * cbz
  const magnitude = Math.hypot(abx, aby, abz) * Math.hypot(cbx, cby, cbz)
  if (magnitude < EPSILON) {
    return 0
  }
  const cosine = Math.min(1, Math.max(-1, dot / magnitude))
  return (Math.acos(cosine) * 180) / Math.PI
}

export function midpoint(a: PoseLandmark, b: PoseLandmark): PoseLandmark {
  return {
    x: (a.x + b.x) / 2,
    y: (a.y + b.y) / 2,
    z: (a.z + b.z) / 2,
    visibility: Math.min(a.visibility ?? 1, b.visibility ?? 1),
  }
}

export function distance2D(a: PoseLandmark, b: PoseLandmark): number {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

export function hipWidth(landmarks: PoseLandmark[]): number {
  return distance2D(landmarks[LANDMARK.leftHip], landmarks[LANDMARK.rightHip])
}

export function shoulderWidth(landmarks: PoseLandmark[]): number {
  return distance2D(landmarks[LANDMARK.leftShoulder], landmarks[LANDMARK.rightShoulder])
}

function angleForSide(
  frame: PoseFrame,
  indices: readonly [number, number, number],
  useWorld: boolean,
): number {
  const points = useWorld && frame.worldLandmarks.length > 0 ? frame.worldLandmarks : frame.landmarks
  return angleDeg(points[indices[0]], points[indices[1]], points[indices[2]])
}

export function kneeAngle(frame: PoseFrame, side: 'left' | 'right'): number {
  const indices =
    side === 'left'
      ? ([LANDMARK.leftHip, LANDMARK.leftKnee, LANDMARK.leftAnkle] as const)
      : ([LANDMARK.rightHip, LANDMARK.rightKnee, LANDMARK.rightAnkle] as const)
  return angleForSide(frame, indices, true)
}

export function elbowAngle(frame: PoseFrame, side: 'left' | 'right'): number {
  const indices =
    side === 'left'
      ? ([LANDMARK.leftShoulder, LANDMARK.leftElbow, LANDMARK.leftWrist] as const)
      : ([LANDMARK.rightShoulder, LANDMARK.rightElbow, LANDMARK.rightWrist] as const)
  return angleForSide(frame, indices, true)
}

export function averageKneeAngle(frame: PoseFrame): number {
  return (kneeAngle(frame, 'left') + kneeAngle(frame, 'right')) / 2
}

export function averageElbowAngle(frame: PoseFrame): number {
  return (elbowAngle(frame, 'left') + elbowAngle(frame, 'right')) / 2
}

export function shoulderHipAnkleAngle(frame: PoseFrame, side: 'left' | 'right'): number {
  const indices =
    side === 'left'
      ? ([LANDMARK.leftShoulder, LANDMARK.leftHip, LANDMARK.leftAnkle] as const)
      : ([LANDMARK.rightShoulder, LANDMARK.rightHip, LANDMARK.rightAnkle] as const)
  return angleForSide(frame, indices, true)
}

export function averageShoulderHipAnkleAngle(frame: PoseFrame): number {
  return (
    (shoulderHipAnkleAngle(frame, 'left') + shoulderHipAnkleAngle(frame, 'right')) / 2
  )
}

export function earShoulderHipAngle(frame: PoseFrame, side: 'left' | 'right'): number {
  const indices =
    side === 'left'
      ? ([LANDMARK.leftEar, LANDMARK.leftShoulder, LANDMARK.leftHip] as const)
      : ([LANDMARK.rightEar, LANDMARK.rightShoulder, LANDMARK.rightHip] as const)
  return angleForSide(frame, indices, true)
}

export function maxEarShoulderHipAngle(frame: PoseFrame): number {
  return Math.max(earShoulderHipAngle(frame, 'left'), earShoulderHipAngle(frame, 'right'))
}

export function torsoLeanAngle(frame: PoseFrame): number {
  const shoulders = midpoint(
    frame.landmarks[LANDMARK.leftShoulder],
    frame.landmarks[LANDMARK.rightShoulder],
  )
  const hips = midpoint(frame.landmarks[LANDMARK.leftHip], frame.landmarks[LANDMARK.rightHip])
  const vx = shoulders.x - hips.x
  const vy = shoulders.y - hips.y
  const magnitude = Math.hypot(vx, vy)
  if (magnitude < EPSILON) {
    return 0
  }
  const cosine = Math.min(1, Math.max(-1, -vy / magnitude))
  return (Math.acos(cosine) * 180) / Math.PI
}

export function kneeInwardRatio(
  frame: PoseFrame,
  side: 'left' | 'right',
): number {
  const hip = frame.landmarks[side === 'left' ? LANDMARK.leftHip : LANDMARK.rightHip]
  const knee = frame.landmarks[side === 'left' ? LANDMARK.leftKnee : LANDMARK.rightKnee]
  const ankle = frame.landmarks[side === 'left' ? LANDMARK.leftAnkle : LANDMARK.rightAnkle]
  const width = hipWidth(frame.landmarks)
  if (width < EPSILON) {
    return 0
  }
  const centerX =
    (frame.landmarks[LANDMARK.leftHip].x + frame.landmarks[LANDMARK.rightHip].x) / 2
  const lineX = xAtY(hip, ankle, knee.y)
  const inward = (centerX - lineX) * (knee.x - lineX)
  return inward > 0 ? Math.abs(knee.x - lineX) / width : 0
}

export function heelLiftRatio(frame: PoseFrame): number {
  const width = hipWidth(frame.landmarks)
  if (width < EPSILON) {
    return 0
  }
  const left = (frame.landmarks[LANDMARK.leftFootIndex].y - frame.landmarks[LANDMARK.leftHeel].y) / width
  const right = (frame.landmarks[LANDMARK.rightFootIndex].y - frame.landmarks[LANDMARK.rightHeel].y) / width
  return Math.max(0, left, right)
}

export function elbowFlareRatio(frame: PoseFrame, side: 'left' | 'right'): number {
  const shoulder = frame.landmarks[side === 'left' ? LANDMARK.leftShoulder : LANDMARK.rightShoulder]
  const elbow = frame.landmarks[side === 'left' ? LANDMARK.leftElbow : LANDMARK.rightElbow]
  const wrist = frame.landmarks[side === 'left' ? LANDMARK.leftWrist : LANDMARK.rightWrist]
  const width = shoulderWidth(frame.landmarks)
  if (width < EPSILON) {
    return 0
  }
  const centerX =
    (frame.landmarks[LANDMARK.leftShoulder].x + frame.landmarks[LANDMARK.rightShoulder].x) / 2
  const lineX = xAtY(shoulder, wrist, elbow.y)
  const outward = (elbow.x - lineX) * (elbow.x - centerX)
  return outward > 0 ? Math.abs(elbow.x - lineX) / width : 0
}

export function maxElbowFlareRatio(frame: PoseFrame): number {
  return Math.max(elbowFlareRatio(frame, 'left'), elbowFlareRatio(frame, 'right'))
}

export function hipVerticalOffset(frame: PoseFrame): number {
  const shoulders = midpoint(
    frame.landmarks[LANDMARK.leftShoulder],
    frame.landmarks[LANDMARK.rightShoulder],
  )
  const hips = midpoint(frame.landmarks[LANDMARK.leftHip], frame.landmarks[LANDMARK.rightHip])
  const ankles = midpoint(
    frame.landmarks[LANDMARK.leftAnkle],
    frame.landmarks[LANDMARK.rightAnkle],
  )
  return hips.y - yAtX(shoulders, ankles, hips.x)
}

export function noseBelowShoulders(frame: PoseFrame): boolean {
  const shouldersY =
    (frame.landmarks[LANDMARK.leftShoulder].y + frame.landmarks[LANDMARK.rightShoulder].y) / 2
  return frame.landmarks[LANDMARK.nose].y > shouldersY
}

export function landmarkVisible(
  landmarks: PoseLandmark[],
  index: number,
  minVisibility: number,
): boolean {
  const landmark = landmarks[index]
  if (!landmark) {
    return false
  }
  return (landmark.visibility ?? 0) >= minVisibility
}

export function allVisible(
  landmarks: PoseLandmark[],
  indices: readonly number[],
  minVisibility: number,
): boolean {
  return indices.every((index) => landmarkVisible(landmarks, index, minVisibility))
}

export function insideFrame(
  landmarks: PoseLandmark[],
  indices: readonly number[],
  margin: number,
): boolean {
  return indices.every((index) => {
    const landmark = landmarks[index]
    if (!landmark) {
      return false
    }
    return (
      landmark.x >= margin &&
      landmark.x <= 1 - margin &&
      landmark.y >= margin &&
      landmark.y <= 1 - margin
    )
  })
}

export function standardDeviation(values: number[]): number {
  if (values.length === 0) {
    return 0
  }
  const mean = values.reduce((sum, value) => sum + value, 0) / values.length
  const variance =
    values.reduce((sum, value) => sum + (value - mean) ** 2, 0) / values.length
  return Math.sqrt(variance)
}

function xAtY(a: PoseLandmark, b: PoseLandmark, y: number): number {
  const dy = b.y - a.y
  if (Math.abs(dy) < EPSILON) {
    return (a.x + b.x) / 2
  }
  return a.x + ((b.x - a.x) * (y - a.y)) / dy
}

function yAtX(a: PoseLandmark, b: PoseLandmark, x: number): number {
  const dx = b.x - a.x
  if (Math.abs(dx) < EPSILON) {
    return (a.y + b.y) / 2
  }
  return a.y + ((b.y - a.y) * (x - a.x)) / dx
}