import type { PoseLandmark } from '@/types/pose'

import { SKELETON_CONNECTIONS } from './landmarks'

const CONNECTION_COLOR = 'rgba(47, 107, 255, 0.9)'
const JOINT_COLOR = 'rgba(255, 255, 255, 0.95)'
const LOW_VISIBILITY_COLOR = 'rgba(250, 173, 20, 0.9)'

export function drawSkeleton(
  context: CanvasRenderingContext2D,
  landmarks: PoseLandmark[],
  width: number,
  height: number,
): void {
  if (landmarks.length === 0) {
    return
  }

  context.lineWidth = Math.max(2, width / 480)
  for (const [from, to] of SKELETON_CONNECTIONS) {
    const start = landmarks[from]
    const end = landmarks[to]
    if (!start || !end) {
      continue
    }
    context.strokeStyle =
      visibility(start) < 0.5 || visibility(end) < 0.5
        ? LOW_VISIBILITY_COLOR
        : CONNECTION_COLOR
    context.beginPath()
    context.moveTo(start.x * width, start.y * height)
    context.lineTo(end.x * width, end.y * height)
    context.stroke()
  }

  context.fillStyle = JOINT_COLOR
  for (const landmark of landmarks) {
    if (visibility(landmark) < 0.5) {
      continue
    }
    context.beginPath()
    context.arc(
      landmark.x * width,
      landmark.y * height,
      Math.max(2.5, width / 320),
      0,
      Math.PI * 2,
    )
    context.fill()
  }
}

function visibility(landmark: PoseLandmark): number {
  return landmark.visibility ?? 1
}