<script setup lang="ts">
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'

import { useRoute, useRouter } from 'vue-router'

import { ElMessage } from 'element-plus'

import { toApiError } from '@/api/errors'
import { finishPoseSession, getPoseSession } from '@/api/pose'
import { usePoseCamera } from '@/composables/usePoseCamera'
import { usePoseReporter } from '@/composables/usePoseReporter'
import { useSpeechFeedback } from '@/composables/useSpeechFeedback'
import { PoseEngine } from '@/pose/rules'
import { averageElbowAngle, averageKneeAngle, averageShoulderHipAnkleAngle } from '@/pose/angles'
import type {
  PoseAction,
  PoseFrame,
  PoseIssueInput,
  PoseRepInput,
  PoseSession,
  PoseView,
  ReportEventsRequest,
} from '@/types/pose'

const route = useRoute()
const router = useRouter()
const sessionId = Number(route.params.id)

const loading = ref(true)
const loadError = ref('')
const session = ref<PoseSession | null>(null)
const engine = shallowRef<PoseEngine>()
const currentCount = ref(0)
const validReps = ref(0)
const validMs = ref(0)
const phase = ref('')
const angle = ref('')
const setIndex = ref(0)
const hint = ref('')
const setupHint = ref('确认全身入镜后开启摄像头')
const ready = ref(false)
const started = ref(false)
const finishing = ref(false)
const ending = ref(false)
const interrupted = ref(false)
let disposed = false
let origin: number | undefined
const phases = {
  up: '上位',
  down: '下位',
  waiting: '等待复位',
  holding: '有效保持',
  idle: '等待稳定',
}

const speech = useSpeechFeedback()

let pendingReps: PoseRepInput[] = []
let pendingIssues: PoseIssueInput[] = []
let pendingDuration = 0
let pendingAbandoned = 0
function interrupt() {
  pendingIssues.push(...(engine.value?.interrupt() ?? []))
  ready.value = false
  angle.value = hint.value = ''
  speech.cancel()
  reporter.sendNow()
}
const camera = usePoseCamera({
  onFrame: handleFrame,
  onError: interrupt,
  onPause: interrupt,
})

const { videoRef: videoEl, canvasRef: canvasEl } = camera

const reporter = usePoseReporter({
  sessionId,
  collect: collectBatch,
})

const actionLabels: Record<PoseAction, string> = {
  squat: '深蹲',
  pushup: '俯卧撑',
  plank: '平板支撑',
}

const viewLabels: Record<PoseView, string> = {
  front: '正面（可偏 30–45°）',
  side: '侧面',
  top: '俯视',
}

const actionLabel = computed(() => (session.value ? actionLabels[session.value.action_type] : ''))
const viewLabel = computed(() => (session.value ? viewLabels[session.value.view_angle] : ''))
const isPlank = computed(() => session.value?.action_type === 'plank')
const cameraLabel = computed(() => {
  switch (camera.status.value) {
    case 'requesting':
      return '正在请求摄像头…'
    case 'loading':
      return '正在加载姿态模型…'
    case 'running':
      return ready.value ? '相机与模型就绪 · 跟踪正常' : '相机与模型就绪 · 等待就位'
    case 'paused':
      return '已暂停，相机已释放'
    case 'error':
      return camera.errorMessage.value
    default:
      return ending.value ? '相机已关闭' : '相机未开启'
  }
})

function collectBatch(): Omit<ReportEventsRequest, 'seq'> | null {
  if (
    pendingReps.length === 0 &&
    pendingIssues.length === 0 &&
    pendingDuration === 0 &&
    pendingAbandoned === 0
  ) {
    return null
  }
  const batch: Omit<ReportEventsRequest, 'seq'> = {
    set_index: setIndex.value,
    reps: pendingReps,
    issues: pendingIssues,
    valid_duration_ms: pendingDuration,
    abandoned: pendingAbandoned,
  }
  pendingReps = []
  pendingIssues = []
  pendingDuration = 0
  pendingAbandoned = 0
  return batch
}

function handleFrame(frame: PoseFrame) {
  const data = session.value
  const tracker = engine.value
  if (!data || !tracker || ending.value) return
  origin ??= frame.timestampMs
  const now = frame.timestampMs - origin
  const tracked = tracker.track({ ...frame, timestampMs: now })
  pendingIssues.push(...tracked.interrupted)
  const result = tracked.result
  if (!result) {
    if (ready.value) speech.cancel()
    ready.value = false
    setupHint.value = tracked.hint
    return
  }
  ready.value = started.value = true
  reporter.start()
  const metrics = {
    squat: ['膝角', averageKneeAngle],
    pushup: ['肘角', averageElbowAngle],
    plank: ['肩髋踝', averageShoulderHipAnkleAngle],
  } as const
  const [name, degrees] = metrics[data.action_type]
  angle.value = name + ' ' + Math.round(degrees(frame)) + '°'
  phase.value = phases[result.phase]
  currentCount.value = result.count
  validReps.value += result.reps.filter((rep) => !rep.hit_high).length
  validMs.value += result.valid_delta_ms
  pendingDuration += result.valid_delta_ms
  pendingAbandoned += result.abandoned
  pendingReps.push(...result.reps)
  pendingIssues.push(...result.issues)
  hint.value = speech.feedback(
    data.rule_config.rules,
    result.active_issue_codes,
    result.issues
      .filter((x) => ['shallow_depth', 'shallow_rep', 'instability'].includes(x.code))
      .map((x) => x.code),
    now,
  )
}

function completeSet() {
  if (!engine.value || ending.value) return
  interrupt()
  setIndex.value++
  engine.value.beginSet()
  currentCount.value = validReps.value = validMs.value = 0
  ElMessage.success('已记录本组，请重新就位')
}

async function finish() {
  if (finishing.value) return
  finishing.value = ending.value = true
  camera.stop()
  reporter.stop()
  interrupt()
  try {
    const report = interrupted.value
      ? await finishPoseSession(sessionId, true)
      : await reporter.finish()
    if (!disposed) await router.replace({ name: 'pose-report', params: { id: report.id } })
  } catch (error) {
    ElMessage.error(
      reporter.pending.value ? '请恢复网络后重试结束，暂勿刷新或离开' : toApiError(error).message,
    )
    finishing.value = false
  }
}

async function load(): Promise<void> {
  loading.value = true
  loadError.value = ''
  if (!Number.isFinite(sessionId) || sessionId <= 0) {
    loadError.value = '会话编号无效'
    loading.value = false
    return
  }
  try {
    const data = await getPoseSession(sessionId)
    if (disposed) return
    session.value = data
    if (data.report_id) {
      await router.replace({ name: 'pose-report', params: { id: data.report_id } })
      return
    }
    if (data.last_seq > 0) {
      interrupted.value = true
      return
    }
    if (data.status !== 'active') {
      loadError.value = '该会话已结束，请从历史记录查看报告。'
      loading.value = false
      return
    }
    if (data.action_type !== 'pushup' && data.view_angle !== data.rule_config.view.recommended) {
      loadError.value = '当前视角不支持此动作，请按推荐机位重新开始。'
      return
    }
    engine.value = new PoseEngine(data.action_type, data.view_angle, data.rule_config)
    loading.value = false
  } catch (error) {
    loadError.value = toApiError(error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)

onBeforeUnmount(() => {
  disposed = true
  speech.cancel()
})
</script>

<template>
  <section class="page pose-session-page">
    <el-skeleton v-if="loading" :rows="6" animated />

    <template v-else>
      <header class="pose-header">
        <div>
          <h1>{{ actionLabel }}训练</h1>
          <p>
            {{ viewLabel }} · 规则 {{ session?.rule_version ?? '—' }} · 第 {{ setIndex + 1 }} 组
          </p>
        </div>
        <div class="pose-header__actions">
          <span v-if="!speech.supported.value">语音不可用，使用文字</span>
          <el-tag :type="camera.status.value === 'error' ? 'danger' : 'info'">
            {{ cameraLabel }}
          </el-tag>
          <el-button text @click="speech.toggleMute">
            {{ speech.muted.value ? '开启语音' : '关闭语音' }}
          </el-button>
        </div>
      </header>

      <el-alert v-if="loadError" type="error" :title="loadError" :closable="false" show-icon />

      <el-button v-if="loadError" @click="load">重新加载</el-button>
      <el-alert
        v-else-if="interrupted"
        type="warning"
        :closable="false"
        title="会话已有上传记录。刷新后无法核实未同步片段，可结束并查看不完整报告，或重新开练。"
      />
      <template v-else-if="session">
        <p v-if="session.action_type === 'pushup' && session.view_angle === 'side'">
          侧面视角已禁用肘部外展检测。
        </p>
        <div v-if="!ending" class="pose-stage" :class="{ live: camera.status.value === 'running' }">
          <video ref="videoEl" class="pose-video" playsinline muted />
          <canvas ref="canvasEl" class="pose-canvas" />
          <div v-if="!ready" class="pose-overlay">
            <div class="pose-overlay__card">
              <svg
                v-if="camera.status.value === 'idle'"
                width="54"
                height="44"
                viewBox="0 0 54 44"
                stroke="currentColor"
                fill="none"
                stroke-width="3"
                aria-hidden="true"
              >
                <rect x="3" y="10" width="31" height="24" rx="6" />
                <path d="M34 17L50 10V34L34 27" />
              </svg>
              <strong>{{ camera.status.value === 'running' ? setupHint : cameraLabel }}</strong>
              <span v-if="camera.status.value !== 'running'">{{ setupHint }}</span><span>{{ viewLabel }} · 连续就位
                {{ session.rule_config.setup.hold_seconds }} 秒后开始判定</span>
              <span v-if="started">暂停判定 · 已记录
                {{ isPlank ? (validMs / 1000).toFixed(1) + ' 秒' : validReps + ' 次有效' }}</span>
            </div>
          </div>
          <div v-else class="pose-hud">
            <div class="pose-hud__count">
              <strong>{{
                isPlank ? (validMs / 1000).toFixed(1) + ' 秒' : validReps + ' / ' + currentCount
              }}</strong>
              <span>{{ isPlank ? '本组有效时长' : '本组有效 / 总次数' }}</span>
            </div>
            <div class="pose-hud__count">{{ angle }} · {{ phase }}</div>
            <div v-if="hint" role="status" class="pose-hud__count">{{ hint }}</div>
          </div>
        </div>
      </template>
      <RiskNotice
        v-if="
          engine &&
            !ending &&
            !loadError &&
            !['running', 'loading', 'requesting'].includes(camera.status.value)
        "
        kind="camera"
      />
      <p v-if="session?.workout_id && camera.status.value === 'error'">
        可返回本次动作手动填写，不需要开启相机。
      </p>
      <div class="pose-actions">
        <template v-if="engine && !ending && !loadError">
          <el-button
            v-if="['running', 'loading', 'requesting'].includes(camera.status.value)"
            @click="camera.pause"
          >
            暂停并关闭相机
          </el-button>
          <el-button v-else type="primary" @click="camera.start">
            {{ camera.status.value === 'error' ? '重试相机' : started ? '恢复训练' : '开启相机' }}
          </el-button>
          <el-button
            :disabled="!ready || (isPlank ? validMs < 1000 : !currentCount)"
            @click="completeSet"
          >
            完成本组
          </el-button>
        </template>
        <el-button
          v-if="started || interrupted"
          type="primary"
          :loading="finishing"
          @click="finish"
        >
          {{ ending ? '重试结束' : '结束训练并生成报告' }}
        </el-button>
        <router-link
          v-if="session?.workout_id"
          :to="'/workout/' + session.workout_id + '#move-' + session.move_id"
        >
          返回本次动作
        </router-link>
        <router-link v-if="!session?.workout_id" to="/workout">手动记录训练</router-link>
        <router-link to="/pose">返回姿态教练</router-link>
        <span v-if="finishing" role="status">正在同步并生成报告，点评超时仍保留统计。</span>
        <span v-if="reporter.pending.value">待同步 {{ reporter.pending.value }} 批</span>
      </div>
      <el-alert
        v-if="reporter.lastError.value"
        type="warning"
        :title="`上报暂时失败：${reporter.lastError.value}。恢复网络后可重试，请勿刷新或离开。`"
        :closable="false"
        show-icon
      />
      <el-alert
        v-if="reporter.overflowed.value"
        type="warning"
        title="离线事件超过 200 条，最早事件已丢弃；本次报告可能标记为数据不完整。"
        :closable="false"
        show-icon
      />
    </template>
  </section>
</template>

<style scoped>
.pose-session-page {
  max-width: 1080px;
}

.pose-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}

.pose-header h1 {
  margin: 0 0 4px;
}

.pose-header p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.pose-header__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pose-stage {
  background: var(--lf-tint);
  border-radius: var(--lf-radius);
  border: 1px solid var(--lf-line);
}
.pose-stage:not(.live) .pose-canvas {
  display: none;
}
.pose-stage.live {
  background: var(--lf-training-bg);
}
.pose-stage.live .pose-overlay__card,
.pose-stage.live .pose-overlay__card span {
  color: white;
  min-height: 0;
  padding: 8px;
}
.pose-overlay svg {
  margin: 0 auto 6px;
  color: var(--lf-action);
}
.pose-header__actions :deep(.el-tag) {
  height: auto;
  min-height: 32px;
  white-space: normal;
  padding: 6px;
  line-height: 1.5;
}
.pose-actions {
  align-items: center;
}
.pose-actions :deep(.el-button) {
  margin: 0;
}
.pose-actions a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: var(--lf-action);
  text-decoration: underline;
}
@media (max-width: 600px) {
  .pose-header {
    gap: 8px;
  }
  .pose-actions {
    gap: 8px;
  }
  .pose-actions a {
    font-size: 0.875rem;
  }
}

.pose-video {
  display: none;
}

.pose-canvas {
  display: block;
  object-fit: contain;
  width: 100%;
  height: auto;
  max-height: clamp(160px, 52dvh, 540px);
  border-radius: 16px;
}

.pose-overlay {
  display: grid;
  place-items: center;
}

.pose-overlay__card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 18px 24px;
  color: var(--lf-pine);
  min-height: clamp(180px, 30dvh, 310px);
  justify-content: center;
  text-align: center;
  border-radius: 12px;
}

.pose-overlay__card span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.pose-hud {
  padding: 8px;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 16px;
  color: #fff;
}

.pose-hud__count {
  display: flex;
  flex-direction: column;
  padding: 10px 16px;
  background: rgba(0, 0, 0, 0.5);
  border-radius: 10px;
}

.pose-hud__count strong {
  font-size: 24px;
  line-height: 1;
}

.pose-hud__count span {
  margin-top: 4px;
  color: #c0c4cc;
  font-size: 0.875rem;
}

.pose-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin: 16px 0;
}
@media (max-width: 760px) {
  .pose-header,
  .pose-header__actions {
    flex-wrap: wrap;
  }
}
</style>
