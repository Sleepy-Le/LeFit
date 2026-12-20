import { getCurrentInstance, nextTick, onBeforeUnmount, ref, type Ref } from 'vue'

import { FilesetResolver, PoseLandmarker } from '@mediapipe/tasks-vision'

import type { PoseFrame, PoseLandmark } from '@/types/pose'

import { drawSkeleton } from '@/pose/skeleton'

const REQUEST_WIDTH = 1280
const REQUEST_HEIGHT = 720
const REQUEST_FPS = 30
const INFERENCE_INTERVAL_MS = 66
const MODEL_PATH = '/models/pose_landmarker_lite.task'
const WASM_PATH = '/models/wasm'

export type PoseCameraStatus = 'idle' | 'requesting' | 'loading' | 'running' | 'paused' | 'error'

export interface UsePoseCameraOptions {
  onFrame: (frame: PoseFrame) => void
  onError?: (message: string) => void
  onPause?: () => void
  onResume?: () => void
}

export interface UsePoseCamera {
  videoRef: Ref<HTMLVideoElement | null>
  canvasRef: Ref<HTMLCanvasElement | null>
  status: Ref<PoseCameraStatus>
  errorMessage: Ref<string>
  mirrored: Ref<boolean>
  paused: Ref<boolean>
  start: () => Promise<void>
  stop: () => void
  pause: () => void
  resume: () => void
}

export function usePoseCamera(options: UsePoseCameraOptions): UsePoseCamera {
  const videoRef = ref<HTMLVideoElement | null>(null)
  const canvasRef = ref<HTMLCanvasElement | null>(null)
  const status = ref<PoseCameraStatus>('idle')
  const errorMessage = ref('')
  const mirrored = ref(true)
  const paused = ref(false)

  let stream: MediaStream | null = null
  let landmarker: PoseLandmarker | null = null
  let rafId: number | null = null
  let lastInferenceAt = 0
  let lastTimestamp = 0
  let lastLandmarks: PoseLandmark[] | null = null
  let generation = 0
  let lastVideoTime = -1
  let visibilityBound = false

  function fail(message: string): void {
    stop()
    status.value = 'error'
    errorMessage.value = message
    options.onError?.(message)
  }

  async function start(): Promise<void> {
    if (['running', 'loading', 'requesting'].includes(status.value) || document.hidden) {
      return
    }
    errorMessage.value = ''
    if (!navigator.mediaDevices?.getUserMedia) {
      fail('当前浏览器不支持摄像头访问，请更换浏览器后重试。')
      return
    }
    const token = ++generation
    document.addEventListener('visibilitychange', handleVisibility)
    window.addEventListener('pagehide', pause)
    visibilityBound = true
    paused.value = false
    status.value = 'requesting'
    try {
      const incoming = await navigator.mediaDevices.getUserMedia({
        video: {
          width: { ideal: REQUEST_WIDTH },
          height: { ideal: REQUEST_HEIGHT },
          frameRate: { ideal: REQUEST_FPS },
          facingMode: 'user',
        },
        audio: false,
      })
      if (generation !== token) {
        incoming.getTracks().forEach((track) => track.stop())
        return
      }
      stream = incoming
      for (const track of stream.getTracks()) {
        track.onended = () => {
          if (generation === token) fail('摄像头已断开，请重新连接后重试。')
        }
      }
    } catch (error) {
      if (generation !== token) return
      fail(cameraErrorMessage(error))
      return
    }

    let video = videoRef.value
    for (let attempt = 0; attempt < 10 && !video; attempt += 1) {
      await nextTick()
      await new Promise((resolve) => window.setTimeout(resolve, 20))
      video = videoRef.value
    }
    if (generation !== token) return
    if (!video) {
      stopTracks()
      fail('页面尚未准备好摄像头画面。')
      return
    }
    video.srcObject = stream
    video.muted = true
    video.playsInline = true
    try {
      await video.play()
      if (generation !== token) return
    } catch {
      if (generation !== token) return
      stopTracks()
      fail('摄像头画面启动失败，请重试。')
      return
    }
    status.value = 'loading'
    try {
      const loaded = await createLandmarker()
      if (generation !== token) {
        loaded.close()
        return
      }
      landmarker = loaded
    } catch {
      if (generation !== token) return
      stopTracks()
      fail('姿态模型加载失败，请确认本地模型文件已部署。')
      return
    }
    lastVideoTime = -1
    paused.value = false
    status.value = 'running'
    lastInferenceAt = 0
    rafId = requestAnimationFrame(loop)
  }

  async function createLandmarker(): Promise<PoseLandmarker> {
    const fileset = await FilesetResolver.forVisionTasks(WASM_PATH)
    const create = (delegate: 'GPU' | 'CPU') =>
      PoseLandmarker.createFromOptions(fileset, {
        baseOptions: {
          modelAssetPath: MODEL_PATH,
          delegate,
        },
        runningMode: 'VIDEO',
        numPoses: 1,
        minPoseDetectionConfidence: 0.5,
        minPosePresenceConfidence: 0.5,
        minTrackingConfidence: 0.5,
      })
    try {
      return await create('GPU')
    } catch {
      return create('CPU')
    }
  }

  function loop(): void {
    rafId = requestAnimationFrame(loop)
    const video = videoRef.value
    const canvas = canvasRef.value
    if (!video || !canvas || !landmarker || paused.value) {
      return
    }
    if (video.readyState < 2 || video.videoWidth === 0 || video.currentTime === lastVideoTime) {
      const now = performance.now()
      if (now - lastInferenceAt > 500) lost(now)
      return
    }
    syncCanvas(canvas, video)
    drawVideo(canvas, video)

    const now = performance.now()
    if (now - lastInferenceAt < INFERENCE_INTERVAL_MS) {
      if (lastLandmarks) drawSkeletonOverlay(canvas, lastLandmarks)
      return
    }
    lastVideoTime = video.currentTime
    lastInferenceAt = now
    const timestamp = Math.max(now, lastTimestamp + 1)
    lastTimestamp = timestamp
    try {
      const result = landmarker.detectForVideo(video, timestamp)
      const landmarks = result.landmarks[0]
      if (!landmarks || landmarks.length === 0) {
        lost(timestamp)
        return
      }
      const poseLandmarks = landmarks.map(toPoseLandmark)
      const world = result.worldLandmarks[0]?.map(toPoseLandmark) ?? []
      lastLandmarks = poseLandmarks
      drawSkeletonOverlay(canvas, poseLandmarks)
      options.onFrame({
        landmarks: poseLandmarks,
        worldLandmarks: world,
        timestampMs: timestamp,
      })
    } catch {
      if (rafId !== null) {
        cancelAnimationFrame(rafId)
        rafId = null
      }
      fail('姿态推理失败，请重新开始训练。')
    }
  }

  function lost(timestampMs: number) {
    lastLandmarks = null
    lastInferenceAt = timestampMs
    options.onFrame({ landmarks: [], worldLandmarks: [], timestampMs })
  }

  function drawVideo(canvas: HTMLCanvasElement, video: HTMLVideoElement): void {
    const context = canvas.getContext('2d')
    if (!context) {
      return
    }
    context.save()
    context.clearRect(0, 0, canvas.width, canvas.height)
    if (mirrored.value) {
      context.translate(canvas.width, 0)
      context.scale(-1, 1)
    }
    context.drawImage(video, 0, 0, canvas.width, canvas.height)
    context.restore()
  }

  function drawSkeletonOverlay(canvas: HTMLCanvasElement, landmarks: PoseLandmark[]): void {
    const context = canvas.getContext('2d')
    if (!context) {
      return
    }
    context.save()
    if (mirrored.value) {
      context.translate(canvas.width, 0)
      context.scale(-1, 1)
    }
    drawSkeleton(context, landmarks, canvas.width, canvas.height)
    context.restore()
  }

  function syncCanvas(canvas: HTMLCanvasElement, video: HTMLVideoElement): void {
    if (canvas.width !== video.videoWidth || canvas.height !== video.videoHeight) {
      canvas.width = video.videoWidth
      canvas.height = video.videoHeight
    }
  }

  function pause(): void {
    if (paused.value) {
      return
    }
    stop()
    paused.value = true
    status.value = 'paused'
    options.onPause?.()
  }

  function resume(): void {
    if (!paused.value) {
      return
    }
    void start()
    options.onResume?.()
  }

  function handleVisibility(): void {
    if (document.hidden) {
      pause()
    }
  }

  function stopTracks(): void {
    if (stream) {
      for (const track of stream.getTracks()) {
        track.stop()
      }
      stream = null
    }
    const video = videoRef.value
    if (video) {
      video.srcObject = null
    }
  }

  function stop(): void {
    generation++
    if (canvasRef.value) canvasRef.value.width = 0
    if (rafId !== null) {
      cancelAnimationFrame(rafId)
      rafId = null
    }
    stopTracks()
    landmarker?.close()
    landmarker = null
    lastLandmarks = null
    if (visibilityBound) {
      document.removeEventListener('visibilitychange', handleVisibility)
      window.removeEventListener('pagehide', pause)
      visibilityBound = false
    }
    paused.value = false
    status.value = 'idle'
  }

  if (getCurrentInstance()) {
    onBeforeUnmount(stop)
  }

  return {
    videoRef,
    canvasRef,
    status,
    errorMessage,
    mirrored,
    paused,
    start,
    stop,
    pause,
    resume,
  }
}

function toPoseLandmark(landmark: {
  x: number
  y: number
  z: number
  visibility?: number
}): PoseLandmark {
  return {
    x: landmark.x,
    y: landmark.y,
    z: landmark.z,
    visibility: landmark.visibility,
  }
}

function cameraErrorMessage(error: unknown): string {
  if (error instanceof DOMException) {
    if (error.name === 'NotAllowedError') {
      return '摄像头权限被拒绝，请在浏览器设置中允许后重试。'
    }
    if (error.name === 'NotFoundError') {
      return '未检测到可用摄像头。'
    }
    if (error.name === 'NotReadableError') {
      return '摄像头被其他应用占用，请关闭后重试。'
    }
  }
  return '无法启动摄像头，请检查设备与权限。'
}
