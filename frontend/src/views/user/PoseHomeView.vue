<script setup lang="ts">
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

import { useRoute, useRouter } from 'vue-router'

import { ElMessage } from 'element-plus'

import { toApiError } from '@/api/errors'
import { createPoseSession, getCurrentPoseRuleConfig, listPoseReports } from '@/api/pose'
import type { PoseAction, PoseReportSummary, PoseRuleConfigView, PoseView } from '@/types/pose'

const router = useRouter()
const route = useRoute()
const linked = computed(
  () => route.query.workout_id !== undefined || route.query.move_id !== undefined,
)
const workoutId = computed(() => Number(route.query.workout_id))
const moveId = computed(() => Number(route.query.move_id))
const reportsError = ref(false)
let disposed = false
onBeforeUnmount(() => {
  disposed = true
  request++
})
let request = 0
const action = ref<PoseAction>('squat')
const view = ref<PoseView>('front')
const plannedSeconds = ref(60)
const ruleConfig = ref<PoseRuleConfigView | null>(null)
const reports = ref<PoseReportSummary[]>([])
const loading = ref(false)
const loadingConfig = ref(false)
const starting = ref(false)
const error = ref('')

const actions: Array<{ value: PoseAction; label: string; description: string }> = [
  { value: 'squat', label: '深蹲', description: '膝关节角度与膝内扣、躯干前倾' },
  { value: 'pushup', label: '俯卧撑', description: '肘角、髋部下沉/抬高与肘部外展' },
  { value: 'plank', label: '平板支撑', description: '肩髋踝直线、髋部下沉与身体晃动' },
]

const views: Array<{ value: PoseView; label: string }> = [
  { value: 'front', label: '正面（可偏 30–45°）' },
  { value: 'side', label: '侧面' },
  { value: 'top', label: '俯视' },
]

const actionLabel = computed(() => actions.find((item) => item.value === action.value)?.label ?? '')
const recommendedView = computed(() => ruleConfig.value?.config.view.recommended)
const disabledRules = computed(() => {
  const config = ruleConfig.value?.config
  if (!config) {
    return []
  }
  return Object.entries(config.rules)
    .filter(([, rule]) => rule.unsupported_views?.includes(view.value))
    .map(([code, rule]) => ({ code, message: rule.message }))
})

async function loadConfig(): Promise<void> {
  const token = ++request
  ruleConfig.value = null
  loadingConfig.value = true
  error.value = ''
  try {
    const result = await getCurrentPoseRuleConfig(action.value)
    if (token !== request) return
    ruleConfig.value = result
    if (ruleConfig.value.config.view.recommended) {
      view.value = ruleConfig.value.config.view.recommended
    }
  } catch (err) {
    if (token !== request) return
    ruleConfig.value = null
    error.value = toApiError(err).message
  } finally {
    if (token === request) loadingConfig.value = false
  }
}

async function loadReports(): Promise<void> {
  reportsError.value = false
  loading.value = true
  try {
    const response = await listPoseReports({ page: 1, size: 5 })
    reports.value = response.data.items
  } catch {
    reportsError.value = true
    reports.value = []
  } finally {
    loading.value = false
  }
}

async function start(): Promise<void> {
  if (starting.value || !ruleConfig.value) {
    return
  }
  if (
    linked.value &&
    (![workoutId.value, moveId.value].every((id) => Number.isSafeInteger(id) && id > 0) ||
      route.query.action !== action.value)
  ) {
    error.value = '动作链接不完整，请从今日训练重新进入。'
    return
  }
  starting.value = true
  error.value = ''
  try {
    const session = await createPoseSession({
      ...(linked.value ? { workout_id: workoutId.value, move_id: moveId.value } : {}),
      action_type: action.value,
      view_angle: view.value,
      planned_duration_ms: action.value === 'plank' ? plannedSeconds.value * 1000 : undefined,
    })
    if (!disposed) await router.push({ name: 'pose-session', params: { id: session.id } })
  } catch (err) {
    if (disposed) return
    const apiError = toApiError(err)
    error.value = apiError.message
    ElMessage.error(apiError.message)
  } finally {
    starting.value = false
  }
}

function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' })
}

watch(
  () => route.query.action,
  (value) => {
    if (value === 'squat' || value === 'pushup' || value === 'plank') action.value = value
  },
  { immediate: true },
)
watch(action, loadConfig)

onMounted(async () => {
  await Promise.all([loadConfig(), loadReports()])
})
</script>

<template>
  <section class="page pose-home">
    <header class="pose-home__header">
      <div>
        <h1>姿态教练</h1>
        <p>浏览器本地推理，视频不上传；只提交关键点判定事件与统计。</p>
      </div>
      <router-link :to="{ name: 'profile' }">
        <el-button text>查看训练档案</el-button>
      </router-link>
    </header>

    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />

    <el-button v-if="error" @click="loadConfig">重新加载规则</el-button>
    <p v-if="linked">
      今日训练 · {{ actionLabel }} · 生成报告后可逐组确认导入
      <router-link :to="'/workout/' + workoutId + '#move-' + moveId">返回本次动作</router-link>
    </p>
    <p v-else>
      独立分析仅生成报告。要记录训练组，请从
      <router-link to="/workout">今日训练</router-link> 的动作进入。
    </p>
    <div class="pose-grid">
      <el-card shadow="never" class="pose-card">
        <h2>选择动作</h2>
        <div class="action-list">
          <button
            v-for="item in actions"
            :key="item.value"
            :disabled="linked || starting"
            type="button"
            :aria-pressed="action === item.value"
            class="action-item"
            :class="{ 'action-item--active': action === item.value }"
            @click="action = item.value"
          >
            <strong>{{ item.label }}</strong>
            <span>{{ item.description }}</span>
          </button>
        </div>

        <h2>选择视角</h2>
        <el-radio-group v-model="view">
          <el-radio-button
            v-for="item in views"
            :key="item.value"
            :disabled="starting || (action !== 'pushup' && item.value !== recommendedView)"
            :value="item.value"
          >
            {{ item.label }}
          </el-radio-button>
        </el-radio-group>
        <div class="setup-guide">
          <svg
            viewBox="0 0 170 84"
            width="170"
            height="84"
            aria-hidden="true"
            fill="none"
            stroke="currentColor"
            stroke-width="3"
            stroke-linecap="round"
          >
            <g stroke="var(--lf-action)">
              <rect x="5" y="32" width="22" height="18" rx="4" />
              <path d="M27 37 L36 33 V49 L27 45 M40 37 L70 10 M40 46 L70 73" />
            </g>
            <g v-if="action === 'squat'">
              <circle cx="112" cy="13" r="7" />
              <path d="M112 20 V46 L98 73 M112 46 L126 73 M96 41 L103 27 H121 L128 41" />
            </g>
            <g v-else-if="view === 'front'">
              <circle cx="112" cy="33" r="10" />
              <path d="M76 66 L88 44 H136 L148 66 M67 68 H157" />
            </g>
            <g v-else-if="view === 'top'">
              <circle cx="110" cy="14" r="8" />
              <path d="M110 22 V49 L99 74 M110 49 L121 74 M90 20 L82 33 L110 26 L138 33 L130 20" />
            </g>
            <g v-else>
              <circle cx="76" cy="32" r="7" />
              <path d="M83 37 L120 49 L154 62 V68 M60 69 H162" />
              <path :d="action === 'plank' ? 'M92 41 V66 H70' : 'M92 41 V66 H85'" />
            </g>
          </svg>
          <span>{{
            view === 'top'
              ? '从上方俯拍'
              : view === 'front'
                ? action === 'squat'
                  ? '正面偏 30–45°，镜头约髋高'
                  : '镜头朝向头部'
                : '镜头正对身体侧面，接近躯干高度'
          }}。固定机位，头脚及双侧关节留出边距，全程保持单人入镜。</span>
        </div>
        <p v-if="recommendedView" class="pose-hint">
          当前规则建议视角：{{ views.find((item) => item.value === recommendedView)?.label }}
        </p>
        <el-alert
          v-if="disabledRules.length > 0"
          type="warning"
          :closable="false"
          show-icon
          class="pose-disabled"
          title="当前视角不支持以下规则，训练时不会判断："
        >
          <div v-for="rule in disabledRules" :key="rule.code">
            {{ rule.message }}（{{ rule.code }}）
          </div>
        </el-alert>

        <template v-if="action === 'plank'">
          <h2>计划时长</h2>
          <el-input-number v-model="plannedSeconds" :min="10" :max="600" :step="10" />
          <span class="pose-unit">秒</span>
        </template>

        <div class="pose-rule">
          <span v-if="loadingConfig">正在读取规则配置…</span>
          <span v-else-if="ruleConfig">
            规则版本 {{ ruleConfig.version }} · 深蹲/俯卧撑/平板阈值来自管理员已发布配置
          </span>
          <span v-else>未取得已发布规则配置，不能开始训练。</span>
        </div>

        <RiskNotice kind="training" />
        <el-button
          type="primary"
          size="large"
          :loading="starting"
          :disabled="!ruleConfig || loadingConfig"
          @click="start"
        >
          开始{{ actionLabel }}训练
        </el-button>
      </el-card>

      <el-card shadow="never" class="pose-card">
        <div class="pose-card__header">
          <h2>最近报告</h2>
          <span v-if="reports.length > 0">共 {{ reports.length }} 条</span>
        </div>
        <el-skeleton v-if="loading" :rows="4" animated />
        <el-button v-else-if="reportsError" @click="loadReports">报告加载失败，重试</el-button>
        <div v-else-if="reports.length === 0" class="pose-empty">
          还没有姿态训练报告。选择动作并开始第一次训练。
        </div>
        <router-link
          v-for="report in reports"
          :key="report.id"
          :to="{ name: 'pose-report', params: { id: report.id } }"
          class="report-row"
        >
          <div>
            <strong>{{ actions.find((item) => item.value === report.action_type)?.label }}</strong>
            <span>{{ formatDate(report.created_at) }} · {{ report.rule_version }}</span>
          </div>
          <div class="report-row__score">
            <strong>{{ report.quality_score ?? '—' }}</strong>
            <el-tag v-if="report.data_status === 'degraded'" type="warning" size="small">
              数据不完整
            </el-tag>
          </div>
        </router-link>
      </el-card>
    </div>
  </section>
</template>

<style scoped>
.pose-home {
  max-width: 1080px;
}

.pose-home__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.pose-home__header h1 {
  margin: 0 0 4px;
}

.pose-home__header p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.pose-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(280px, 0.7fr);
  gap: 16px;
}

@media (max-width: 860px) {
  .pose-grid {
    grid-template-columns: 1fr;
  }
}

.pose-card h2 {
  margin: 0 0 10px;
  font-size: 17px;
}

.action-list {
  display: grid;
  gap: 8px;
  margin-bottom: 18px;
}

.action-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  text-align: left;
  cursor: pointer;
  background: #fff;
  border: 1px solid #e4e7ed;
  border-radius: 10px;
}

.action-item span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.action-item--active {
  background: var(--lf-tint);
  border-color: var(--lf-sage);
}

.setup-guide {
  display: flex;
  align-items: center;
  margin-top: 10px;
  padding: 6px 12px;
  color: var(--lf-pine);
  background: var(--lf-tint);
  border-radius: 12px;
  font-size: 14px;
  line-height: 1.6;
}
.setup-guide svg {
  flex-shrink: 0;
}

.pose-hint {
  margin: 8px 0 0;
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.pose-disabled {
  margin-top: 12px;
}

.pose-unit {
  margin-left: 8px;
  color: var(--lf-muted);
}

.pose-rule {
  margin: 16px 0;
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.pose-card__header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.pose-card__header span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.pose-empty {
  padding: 28px 12px;
  color: var(--lf-muted);
  text-align: center;
  background: #fafbfd;
  border-radius: 10px;
  font-size: 13px;
}

.report-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 4px;
  border-bottom: 1px solid #f0f2f5;
}

.report-row:last-child {
  border-bottom: none;
}

.report-row div {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.report-row span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.report-row__score {
  align-items: flex-end;
}
a {
  color: var(--lf-action);
  text-decoration: underline;
}
.pose-home__header {
  flex-wrap: wrap;
}
.action-item {
  color: var(--lf-pine);
  font-size: 1rem;
}
:deep(.el-radio-button__inner) {
  padding: 14px 10px;
}
@media (max-width: 550px) {
  .setup-guide {
    flex-direction: column;
  }
  .pose-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
