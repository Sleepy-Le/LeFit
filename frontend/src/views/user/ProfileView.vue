<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import WorkoutSummary from '@/components/workout/WorkoutSummary.vue'
import { computed, onMounted, ref } from 'vue'

import { ElMessage } from 'element-plus'

import { toApiError } from '@/api/errors'
import { getDailySummary, listCheckins } from '@/api/checkin'
import { getPoseReport, listPoseReports } from '@/api/pose'
import { getProfile, listBodyMetrics, listConditions, updateInjuryStatus } from '@/api/profile'
import { listTrainingPlans } from '@/api/trainingPlans'
import BodyMetricChart from '@/components/profile/BodyMetricChart.vue'
import BodyMetricForm from '@/components/profile/BodyMetricForm.vue'
import ConditionSection from '@/components/profile/ConditionSection.vue'
import type { Checkin, DailySummary } from '@/types/checkin'
import type { PoseAction, PoseReport, PoseReportSummary } from '@/types/pose'
import type { BodyMetric, Condition, FitnessGoal, Profile, ProfileEnvelope } from '@/types/profile'
import type { TrainingPlanSummary } from '@/types/trainingPlan'

const loading = ref(true)
const loadError = ref('')
const envelope = ref<ProfileEnvelope | null>(null)
const metrics = ref<BodyMetric[]>([])
const conditions = ref<Condition[]>([])
const adoptedPlan = ref<TrainingPlanSummary | null>(null)
const checkinSummary = ref<DailySummary | null>(null)
const recentCheckins = ref<Checkin[]>([])
const confirming = ref(false)
const poseReports = ref<PoseReportSummary[]>([])
const poseFilter = ref<PoseAction | ''>('')
const poseLatest = ref<PoseReport | null>(null)
const poseLoading = ref(false)

const goalLabels: Record<FitnessGoal, string> = {
  fat_loss: '减脂',
  muscle_gain: '增肌',
  maintain: '维持',
  endurance: '耐力',
}

const experienceLabels: Record<Profile['experience_level'], string> = {
  beginner: '新手',
  intermediate: '进阶',
  advanced: '高级',
}

const injuryLabels: Record<Profile['injury_status'], string> = {
  unconfirmed: '尚未确认伤病情况',
  none: '已确认无伤病或医生限制',
  has_conditions: '存在伤病记录',
}

const profile = computed(() => envelope.value?.profile ?? null)
const recentMetrics = computed(() => metrics.value.slice(0, 5))
const poseLabels: Record<PoseAction, string> = {
  squat: '深蹲',
  pushup: '俯卧撑',
  plank: '平板支撑',
}

async function load(): Promise<void> {
  loading.value = true
  loadError.value = ''
  try {
    const [profileData, metricPage, conditionList, planPage] = await Promise.all([
      getProfile(),
      listBodyMetrics({ page: 1, size: 100 }),
      listConditions(),
      listTrainingPlans({ status: 'adopted', page: 1, size: 1 }).catch(() => null),
    ])
    envelope.value = profileData
    metrics.value = metricPage.items
    conditions.value = conditionList
    adoptedPlan.value = planPage?.items[0] ?? null
    await Promise.all([loadCheckins(), loadPose()])
  } catch (error) {
    loadError.value = toApiError(error).message
  } finally {
    loading.value = false
  }
}

function shanghaiToday(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
}

async function loadCheckins(): Promise<void> {
  try {
    const date = shanghaiToday()
    const [summary, items] = await Promise.all([getDailySummary(date), listCheckins(date)])
    checkinSummary.value = summary
    recentCheckins.value = items
  } catch {
    checkinSummary.value = null
    recentCheckins.value = []
  }
}

async function loadPose(): Promise<void> {
  poseLoading.value = true
  try {
    const response = await listPoseReports({
      action_type: poseFilter.value || undefined,
      page: 1,
      size: 5,
    })
    poseReports.value = response.data.items
    poseLatest.value = null
    if (response.data.items.length > 0) {
      try {
        poseLatest.value = await getPoseReport(response.data.items[0].id)
      } catch {
        poseLatest.value = null
      }
    }
  } catch {
    poseReports.value = []
    poseLatest.value = null
  } finally {
    poseLoading.value = false
  }
}

async function refreshMetrics(): Promise<void> {
  try {
    const page = await listBodyMetrics({ page: 1, size: 100 })
    metrics.value = page.items
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function refreshConditions(): Promise<void> {
  try {
    const [profileData, conditionList] = await Promise.all([getProfile(), listConditions()])
    envelope.value = profileData
    conditions.value = conditionList
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function confirmNoInjury(): Promise<void> {
  confirming.value = true
  try {
    const updated = await updateInjuryStatus('none')
    if (envelope.value) {
      envelope.value = { ...envelope.value, profile: updated }
    }
    ElMessage.success('已记录：确认无伤病或医生限制')
  } catch (error) {
    const apiError = toApiError(error)
    ElMessage.error(apiError.message)
  } finally {
    confirming.value = false
  }
}

function formatDate(value: string): string {
  return new Date(value).toLocaleDateString('zh-CN', { timeZone: 'Asia/Shanghai' })
}

onMounted(load)
</script>

<template>
  <section class="page profile-page">
    <el-skeleton v-if="loading" :rows="6" animated />

    <template v-else>
      <header class="profile-header">
        <div>
          <h1>训练档案</h1>
          <p>查看身体指标、伤病限制与训练记录。</p>
        </div>
        <router-link v-if="profile" :to="{ name: 'profile-edit' }">
          <el-button type="primary" plain>编辑档案</el-button>
        </router-link>
      </header>

      <el-alert v-if="loadError" type="error" :title="loadError" :closable="false" show-icon />

      <nav class="settings" aria-label="个人设置">
        <router-link to="/privacy">隐私与安全</router-link>
        <router-link to="/memories">长期记忆</router-link>
        <router-link to="/privacy#rights">个人数据管理</router-link>
        <router-link to="/privacy#tickets">投诉与申请</router-link>
      </nav>
      <template v-if="!loadError">
        <el-card v-if="!profile" class="onboarding" shadow="never">
          <h2>还没有训练档案</h2>
          <p>先填写目标、经验、每周训练天数和身体指标，后续训练计划与建议才有依据。</p>
          <router-link :to="{ name: 'profile-edit' }">
            <el-button type="primary">开始填写档案</el-button>
          </router-link>
        </el-card>

        <template v-else>
          <div class="summary-grid">
            <el-card shadow="never" class="summary-card">
              <span class="summary-card__label">当前体重</span>
              <strong>{{ profile.current_weight_kg }} kg</strong>
              <span class="summary-card__hint">{{ profile.height_cm }} cm</span>
            </el-card>
            <el-card shadow="never" class="summary-card">
              <span class="summary-card__label">体脂率</span>
              <strong>{{ profile.body_fat_pct ?? '未填写' }}{{ profile.body_fat_pct ? '%' : '' }}</strong>
              <span class="summary-card__hint">目标体重 {{ profile.target_weight_kg ?? '未填写' }}</span>
            </el-card>
            <el-card shadow="never" class="summary-card">
              <span class="summary-card__label">目标 / 经验</span>
              <strong>{{ goalLabels[profile.goal] }}</strong>
              <span class="summary-card__hint">{{
                experienceLabels[profile.experience_level]
              }}</span>
            </el-card>
            <el-card shadow="never" class="summary-card">
              <span class="summary-card__label">训练频率</span>
              <strong>每周 {{ profile.weekly_training_days }} 天</strong>
              <span class="summary-card__hint">单次 {{ profile.session_duration_min }} 分钟</span>
            </el-card>
          </div>

          <el-card shadow="never" class="section-card injury-card">
            <div class="injury-card__body">
              <div>
                <h2>伤病与限制</h2>
                <p>{{ injuryLabels[profile.injury_status] }}</p>
              </div>
              <el-button
                v-if="profile.injury_status === 'unconfirmed'"
                type="warning"
                plain
                :loading="confirming"
                @click="confirmNoInjury"
              >
                确认无伤病
              </el-button>
            </div>
          </el-card>

          <el-card shadow="never" class="section-card">
            <div class="section-card__header">
              <div>
                <h2>训练计划</h2>
                <p>展示最近采纳的计划，计划正文可在 AI 助手中查看。</p>
              </div>
              <router-link :to="{ name: 'chat' }">
                <el-button type="primary" plain size="small">去 AI 助手生成</el-button>
              </router-link>
            </div>
            <ContentOrigin
              v-if="profile?.target_message_id"
              :code="profile.target_message_id"
              :origin="
                profile.target_origin === 'user_corrected' ? 'revised_ai' : profile.target_origin
              "
            />
            <p
              v-if="profile?.target_message_id"
              :data-ai-ref="profile.target_message_id"
              :data-origin="
                profile.target_origin === 'user_corrected' ? 'revised_ai' : profile.target_origin
              "
            >
              已确认营养目标 {{ profile.daily_calorie_target_kcal }} kcal · 蛋白
              {{ profile.daily_protein_target_g }} g
            </p>
            <div
              v-if="adoptedPlan"
              class="plan-summary"
              data-origin="ai_generated"
              :data-ai-ref="'plan-' + adoptedPlan.id"
            >
              <ContentOrigin origin="ai_generated" :code="'plan-' + adoptedPlan.id" />
              <div class="plan-summary__main">
                <strong>{{ adoptedPlan.cycle_weeks }} 周 · {{ adoptedPlan.split_type }}</strong>
                <span>
                  每周 {{ adoptedPlan.weekly_training_days }} 天 · 单次
                  {{ adoptedPlan.session_duration_min }} 分钟
                </span>
                <span>
                  {{ adoptedPlan.planned_sessions }} 个训练日 · {{ adoptedPlan.planned_sets }} 组
                </span>
              </div>
              <el-tag type="success" size="small">已采纳</el-tag>
              <span v-if="adoptedPlan.adopted_at" class="plan-summary__date">
                采纳于 {{ formatDate(adoptedPlan.adopted_at) }}
              </span>
            </div>
            <div v-else class="placeholder-empty">
              尚未采纳训练计划。可在 AI 助手中生成计划并点击“采纳计划”。
            </div>
          </el-card>

          <el-card shadow="never" class="section-card">
            <div class="section-card__header">
              <div>
                <h2>身体指标趋势</h2>
                <p>体重与体脂按测量时间保存，不以覆盖历史代替趋势。</p>
              </div>
            </div>
            <BodyMetricChart :items="metrics" />
            <BodyMetricForm @saved="refreshMetrics" />
            <el-table
              v-if="recentMetrics.length > 0"
              :data="recentMetrics"
              size="small"
              class="metric-table"
            >
              <el-table-column label="测量日期" width="140">
                <template #default="{ row }">{{ formatDate(row.recorded_at) }}</template>
              </el-table-column>
              <el-table-column label="体重（kg）" width="120">
                <template #default="{ row }">{{ row.weight_kg ?? '—' }}</template>
              </el-table-column>
              <el-table-column label="体脂率（%）">
                <template #default="{ row }">{{ row.body_fat_pct ?? '—' }}</template>
              </el-table-column>
            </el-table>
          </el-card>

          <el-card shadow="never" class="section-card">
            <ConditionSection :conditions="conditions" @changed="refreshConditions" />
          </el-card>
        </template>

        <WorkoutSummary :limit="5" trend />
        <el-card shadow="never" class="section-card pose-card">
          <div class="section-card__header">
            <div>
              <h2>姿态课程</h2>
              <p>本地推理的姿态训练历史；报告按当时规则版本解释。</p>
            </div>
            <div class="pose-card__actions">
              <el-radio-group v-model="poseFilter" size="small" @change="loadPose">
                <el-radio-button value="">全部</el-radio-button>
                <el-radio-button value="squat">深蹲</el-radio-button>
                <el-radio-button value="pushup">俯卧撑</el-radio-button>
                <el-radio-button value="plank">平板支撑</el-radio-button>
              </el-radio-group>
              <router-link :to="{ name: 'pose-home' }">
                <el-button size="small" type="primary" plain>去训练</el-button>
              </router-link>
            </div>
          </div>
          <el-skeleton v-if="poseLoading" :rows="3" animated />
          <template v-else-if="poseReports.length > 0">
            <div v-if="poseLatest && poseLatest.issues.length > 0" class="pose-problems">
              <span>最近问题：</span>
              <el-tag
                v-for="issue in poseLatest.issues.slice(0, 3)"
                :key="issue.code"
                size="small"
                type="warning"
              >
                {{ issue.code }} × {{ issue.count }}
              </el-tag>
            </div>
            <router-link
              v-for="report in poseReports"
              :key="report.id"
              :to="{ name: 'pose-report', params: { id: report.id } }"
              class="pose-row"
            >
              <div>
                <strong>{{ poseLabels[report.action_type] }}</strong>
                <span>{{ formatDate(report.created_at) }} · {{ report.rule_version }}</span>
              </div>
              <div class="pose-row__score">
                <strong>{{ report.quality_score ?? '—' }}</strong>
                <el-tag v-if="report.data_status === 'degraded'" type="warning" size="small">
                  数据不完整
                </el-tag>
              </div>
            </router-link>
          </template>
          <div v-else class="placeholder-empty">暂无姿态课程记录。选择动作开始第一次训练。</div>
        </el-card>

        <div class="placeholder-grid">
          <el-card shadow="never">
            <div class="section-card__header">
              <div>
                <h3>饮食打卡</h3>
                <p>按 Asia/Shanghai 自然日汇总。</p>
              </div>
              <router-link :to="{ name: 'checkin' }">
                <el-button size="small" type="primary" plain>去打卡</el-button>
              </router-link>
            </div>
            <div v-if="checkinSummary && checkinSummary.checkin_count > 0">
              <p>
                <span v-if="checkinSummary.nutrition_status === 'photo_only'">今日仅生活照</span>
                <span v-else-if="!checkinSummary.calories_known">今日热量不完整</span>
                <span v-else>今日 {{ checkinSummary.total_calories_min }}–{{
                  checkinSummary.total_calories_max
                }}
                  kcal
                  {{ checkinSummary.nutrition_status === 'partial' ? '（记录不完整）' : '' }}</span>
                · 连续 {{ checkinSummary.streak_days }} 天
              </p>
              <p class="placeholder-empty">
                {{ recentCheckins.length }} 次记录 · {{ checkinSummary.sticker_count }} 张贴纸
              </p>
            </div>
            <div v-else class="placeholder-empty">暂无饮食打卡记录。上传食物图片开始记录。</div>
          </el-card>
        </div>
      </template>
    </template>
  </section>
</template>

<style scoped>
.profile-page {
  max-width: 1080px;
}

.profile-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.profile-header p {
  margin: 0;
}

.onboarding {
  padding: 8px 4px;
}

.onboarding h2 {
  margin: 0 0 8px;
}

.onboarding p {
  margin: 0 0 16px;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.summary-card :deep(.el-card__body) {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.summary-card__label {
  color: var(--lf-muted);
  font-size: 13px;
}

.summary-card strong {
  font-size: 22px;
}

.summary-card__hint {
  color: var(--lf-muted);
  font-size: 12px;
}

.section-card {
  margin-bottom: 16px;
}

.section-card__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 12px;
}

.section-card__header h2,
.injury-card h2 {
  margin: 0 0 4px;
  font-size: 18px;
}

.section-card__header p,
.injury-card p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.injury-card__body {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.metric-table {
  margin-top: 16px;
}

.plan-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 14px;
  padding: 16px;
  background: var(--lf-tint);
  border: 1px solid var(--lf-line);
  border-radius: 10px;
}

.plan-summary__main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 220px;
}

.plan-summary__main strong {
  font-size: 16px;
}

.plan-summary__main span,
.plan-summary__date {
  color: var(--lf-muted);
  font-size: 12px;
}

.pose-card__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
}

.pose-problems {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 10px;
  color: var(--lf-muted);
  font-size: 12px;
}

.pose-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 4px;
  border-bottom: 1px solid #f0f2f5;
}

.pose-row:last-child {
  border-bottom: none;
}

.pose-row div {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.pose-row span {
  color: var(--lf-muted);
  font-size: 12px;
}

.pose-row__score {
  align-items: flex-end;
}

.placeholder-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 14px;
  margin-top: 16px;
}

.placeholder-grid h3 {
  margin: 0 0 10px;
  font-size: 16px;
}

.placeholder-empty {
  padding: 24px 12px;
  color: var(--lf-muted);
  text-align: center;
  background: #fafbfd;
  border-radius: 10px;
  font-size: 13px;
  line-height: 1.6;
}

.settings {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px;
  margin-bottom: 20px;
}
.settings a {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 54px;
  padding: 8px 16px;
  background: var(--lf-tint);
  border-radius: 16px;
  color: var(--lf-pine);
  font-weight: 600;
}
.settings a::after {
  content: '›';
  font-size: 1.4rem;
}
.profile-header,
.section-card__header,
.injury-card__body {
  flex-wrap: wrap;
  gap: 10px;
}
.profile-header h1 {
  font-size: var(--lf-title);
}
.profile-page {
  --el-component-size: 44px;
}
@media (max-width: 760px) {
  .settings {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 6px;
  }
  .settings a {
    padding: 6px 10px;
    font-size: 0.9rem;
  }
  .summary-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .summary-card strong {
    font-size: 1.08rem;
  }
  .profile-page :deep(.el-card__body) {
    padding: 14px;
  }
  .pose-card__actions {
    justify-content: flex-start;
  }
  .pose-card__actions :deep(.el-radio-button__inner) {
    padding: 14px 8px;
  }
}
</style>
