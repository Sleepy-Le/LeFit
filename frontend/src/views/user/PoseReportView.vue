<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import ResourceAsk from '@/components/chat/ResourceAsk.vue'
import { computed, onMounted, ref } from 'vue'

import { useRoute } from 'vue-router'

import { toApiError } from '@/api/errors'
import { labels } from '@/pose/labels'
import PoseImport from '@/components/workout/PoseImport.vue'
import { getPoseReport } from '@/api/pose'
import type { PoseAction, PoseReport } from '@/types/pose'

import { usePermission } from '@/api/privacy'
const can = usePermission()
const route = useRoute()
const reportId = Number(route.params.id)
const loading = ref(true)
const error = ref('')
const report = ref<PoseReport | null>(null)

const actionLabels: Record<PoseAction, string> = {
  squat: '深蹲',
  pushup: '俯卧撑',
  plank: '平板支撑',
}
const viewLabels = {
  front: '正面（可偏 30–45°）',
  side: '侧面',
  top: '俯视',
} as const

const actionLabel = computed(() => (report.value ? actionLabels[report.value.action_type] : ''))
const viewLabel = computed(() => (report.value ? viewLabels[report.value.view_angle] : ''))
const isPlank = computed(() => report.value?.action_type === 'plank')

const trend = computed(() =>
  report.value ? [...(report.value.trend ?? [])].reverse().concat(report.value) : [],
)
function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' })
}

function formatPercent(value: number | undefined): string {
  if (value === undefined) {
    return '—'
  }
  return `${(value * 100).toFixed(1)}%`
}

function formatDuration(ms: number): string {
  const totalSeconds = Math.floor(ms / 1000)
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = Number(((ms % 60000) / 1000).toFixed(3))
  return `${minutes}分${seconds}秒`
}

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  if (!Number.isFinite(reportId) || reportId <= 0) {
    error.value = '报告编号无效'
    loading.value = false
    return
  }
  try {
    report.value = await getPoseReport(reportId)
  } catch (err) {
    error.value = toApiError(err).message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="page pose-report-page">
    <el-skeleton v-if="loading" :rows="8" animated />

    <template v-else>
      <header class="report-header">
        <div>
          <strong v-if="report">{{
            report.workout_id && report.move_id
              ? '来自训练 #' + report.workout_id + ' · 动作 #' + report.move_id
              : '独立分析 · 不写入训练组'
          }}</strong>
          <h1>{{ actionLabel }}训练报告</h1>
          <p v-if="report">
            {{ viewLabel }} · 规则 {{ report.rule_version }} ·
            {{ formatDate(report.started_at) }}
          </p>
        </div>
        <div class="report-header__actions">
          <ResourceAsk
            v-if="report && report.data_status === 'complete' && report.quality_score != null"
            :resource="{ kind: 'pose', id: reportId }"
          />
          <router-link :to="{ name: 'pose-home' }">
            <el-button>再练一次</el-button>
          </router-link>
          <router-link :to="{ name: 'profile' }">
            <el-button text>训练档案</el-button>
          </router-link>
        </div>
      </header>

      <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />

      <el-button v-if="error" @click="load">重试</el-button>
      <template v-else-if="report">
        <p v-if="report.action_type === 'pushup' && report.view_angle === 'side'">
          侧面不支持肘部外展检测。
        </p>
        <el-alert
          v-if="report.data_status === 'degraded'"
          type="warning"
          :closable="false"
          show-icon
          :title="
            '本次数据不完整（' +
              (report.gap_reason || '事件缺失') +
              '），质量分不计算，统计仅供参考，不用于自动调课。'
          "
        />

        <div class="report-grid">
          <el-card shadow="never" class="score-card">
            <span class="score-card__label">质量分</span>
            <strong class="score-card__value">
              {{ report.quality_score ?? '—' }}
            </strong>
            <span class="score-card__hint">
              {{
                report.quality_score === null
                  ? '数据不完整或分母为零，不产出完整质量分'
                  : '满分 100'
              }}
            </span>
          </el-card>

          <el-card shadow="never" class="summary-card">
            <div class="summary-item">
              <span>时长</span>
              <strong>{{ formatDuration(report.duration_ms) }}</strong>
            </div>
            <div class="summary-item">
              <span>{{ isPlank ? '有效保持' : '有效 / 总次数' }}</span>
              <strong>
                {{
                  isPlank
                    ? formatDuration(report.valid_duration_ms)
                    : report.valid_reps + ' / ' + report.total_reps
                }}
              </strong>
            </div>
            <div class="summary-item">
              <span>组数</span>
              <strong>{{ report.sets.length }}</strong>
            </div>
            <div class="summary-item">
              <span>超时未完成</span>
              <strong>{{ report.abandoned_count }}</strong>
            </div>
          </el-card>
        </div>

        <PoseImport v-if="report.workout_id && report.move_id" :report="report" />
        <p v-if="!isPlank">有效次数按未触发高级别问题的完整计数统计，半程另看幅度达标率。</p>
        <el-card v-if="report.score_breakdown" shadow="never" class="section-card">
          <h2>质量分明细</h2>
          <div class="breakdown">
            <div v-if="report.score_breakdown.valid_rep_rate !== undefined">
              <span>有效次数率</span>
              <strong>{{ formatPercent(report.score_breakdown.valid_rep_rate) }}</strong>
              <small>× 40</small>
            </div>
            <div v-if="report.score_breakdown.depth_rate !== undefined">
              <span>幅度达标率</span>
              <strong>{{ formatPercent(report.score_breakdown.depth_rate) }}</strong>
              <small>× 30</small>
            </div>
            <div v-if="report.score_breakdown.valid_duration_rate !== undefined">
              <span>有效时长率</span>
              <strong>{{ formatPercent(report.score_breakdown.valid_duration_rate) }}</strong>
              <small>× 70</small>
            </div>
            <div>
              <span>姿势类问题</span>
              <strong>{{ report.score_breakdown.posture_issue_count }} 次</strong>
              <small>得分 {{ report.score_breakdown.posture_score }} × 30%</small>
            </div>
          </div>
        </el-card>

        <el-card shadow="never" class="section-card">
          <h2>分组统计</h2>
          <p v-if="!report.sets.length" class="empty">暂无分组记录。</p>
          <dl v-for="row in report.sets" :key="row.set_index">
            <div>
              <dt>组</dt>
              <dd>第 {{ row.set_index + 1 }} 组</dd>
            </div>
            <template v-if="!isPlank">
              <div>
                <dt>有效次数</dt>
                <dd>{{ row.valid_reps }}</dd>
              </div>
              <div>
                <dt>总次数</dt>
                <dd>{{ row.reps }}</dd>
              </div>
              <div>
                <dt>最低角度</dt>
                <dd>{{ row.min_angle == null ? '—' : row.min_angle + '°' }}</dd>
              </div>
            </template>
            <div>
              <dt>{{ isPlank ? '有效时长' : '各次用时之和' }}</dt>
              <dd>{{ formatDuration(row.duration_ms) }}</dd>
            </div>
          </dl>
        </el-card>

        <el-card shadow="never" class="section-card">
          <h2>问题统计</h2>
          <div v-if="report.issues.length === 0" class="empty">本次未记录规则问题。</div>
          <dl v-for="row in report.issues" :key="row.code">
            <div>
              <dt>规则</dt>
              <dd>{{ labels[row.code] || row.code }}</dd>
            </div>
            <div>
              <dt>级别</dt>
              <dd>{{ labels[row.severity] || row.severity }}</dd>
            </div>
            <div>
              <dt>次数</dt>
              <dd>{{ row.count }}</dd>
            </div>
            <div>
              <dt>占比</dt>
              <dd>{{ formatPercent(row.ratio) }}</dd>
            </div>
            <div>
              <dt>平均持续帧数</dt>
              <dd>{{ row.avg_duration_frames }}</dd>
            </div>
          </dl>
        </el-card>

        <el-card shadow="never" class="section-card">
          <h2>组次时间线与关键事件</h2>
          <p v-if="report.issue_events?.length">
            事件时标从本地首帧起算，旧版以页面加载为起点。仅记录统计事件，无视频回放。
          </p>
          <p v-if="!report.sets.length" class="empty">没有可重建的记录。</p>
          <details v-for="set in report.sets" :key="set.set_index" open>
            <summary>
              第 {{ set.set_index + 1 }} 组 ·
              {{ isPlank ? formatDuration(set.duration_ms) : set.valid_reps + ' 次有效' }}
            </summary>
            <p
              v-for="rep in report.rep_events?.filter((x) => x.set_index === set.set_index)"
              :key="rep.rep_index"
            >
              第 {{ rep.rep_index }} 次 · {{ formatDuration(rep.duration_ms) }} · 最低
              {{ rep.min_angle }}° · {{ rep.hit_high ? '高级别问题' : '有效' }}
              {{ rep.issue_codes?.map((c) => labels[c] || c).join('、') }}
            </p>
            <p
              v-for="(issue, i) in report.issue_events?.filter(
                (x) => x.set_index === set.set_index,
              )"
              :key="'event' + i"
            >
              {{ (issue.started_at_ms / 1000).toFixed(1) }} 秒 ·
              {{ issue.rep_index ? '动作序号 ' + issue.rep_index : '组内事件' }} ·
              {{ labels[issue.code] || issue.code }} · {{ labels[issue.severity] }}级别
              {{ issue.duration_frames ? '· 持续 ' + issue.duration_frames + ' 帧' : '' }}
            </p>
          </details>
        </el-card>
        <el-card shadow="never" class="section-card">
          <h2>同动作趋势</h2>
          <p>仅比较同视角、同规则版本及相同计划时长的完整报告，最多回看前五次。</p>
          <p v-if="trend.length < 2" class="empty">暂无可比数据。</p>
          <ol v-else>
            <li v-for="(item, i) in trend" :key="i">
              {{ formatDate(item.started_at) }} ·
              {{ isPlank ? formatDuration(item.valid_duration_ms) : item.valid_reps + ' 次有效' }}
              {{ i === trend.length - 1 ? '（本次）' : '' }}
            </li>
          </ol>
        </el-card>
        <el-card shadow="never" class="section-card">
          <h2>AI 点评</h2>
          <div
            v-if="can('ai') && report.ai_comment"
            data-origin="ai_generated"
            :data-ai-ref="'pose-' + reportId"
          >
            <ContentOrigin origin="ai_generated" :code="'pose-' + reportId" />
            <p class="comment-summary">{{ report.ai_comment.summary }}</p>
            <div class="comment-block">
              <strong>主要问题</strong>
              <ul>
                <li v-for="item in report.ai_comment.main_issues" :key="item">{{ item }}</li>
              </ul>
            </div>
            <div class="comment-block">
              <strong>改进建议</strong>
              <ul>
                <li v-for="item in report.ai_comment.suggestions" :key="item">{{ item }}</li>
              </ul>
            </div>
            <div class="comment-block">
              <strong>下次建议</strong>
              <p>{{ report.ai_comment.next_session_advice }}</p>
            </div>
            <span class="comment-model">模型：{{ report.model_name ?? '—' }}</span>
          </div>
          <div v-else class="empty">本次点评暂不可用，请参考已记录的统计。</div>
        </el-card>

        <p class="disclaimer">
          规则统计不能证明动作安全。规则基于二维/三维关键点估计，存在误差，不构成医疗或专业评估。
        </p>
      </template>
    </template>
  </section>
</template>

<style scoped>
.pose-report-page {
  max-width: 960px;
}

.report-header {
  flex-wrap: wrap;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.report-header h1 {
  margin: 0 0 4px;
}

.report-header p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.report-header__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.report-grid {
  display: grid;
  grid-template-columns: minmax(180px, 0.6fr) minmax(0, 1.4fr);
  gap: 14px;
  margin: 16px 0;
}

@media (max-width: 720px) {
  .report-grid {
    grid-template-columns: 1fr;
  }
}

.score-card :deep(.el-card__body) {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 24px 12px;
}

.score-card__label {
  color: var(--lf-muted);
  font-size: 13px;
}

.score-card__value {
  font-size: 44px;
  line-height: 1;
}

.score-card__hint {
  color: var(--lf-muted);
  font-size: 14px;
  text-align: center;
}

.summary-card :deep(.el-card__body) {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 16px;
}

.summary-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.summary-item span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.summary-item strong {
  font-size: 20px;
}

.section-card {
  margin-bottom: 14px;
}

.section-card h2 {
  margin: 0 0 12px;
  font-size: 17px;
}

details,
li,
.section-card p {
  font-size: 14px;
  line-height: 1.7;
  color: #475569;
}
summary {
  cursor: pointer;
  color: #2456af;
}
details p {
  margin: 6px 18px;
}
.breakdown {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}

.breakdown > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  background: #fafbfd;
  border-radius: 10px;
}

.breakdown span {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.breakdown small {
  color: var(--lf-muted);
}

.empty {
  padding: 24px 12px;
  color: var(--lf-muted);
  text-align: center;
  background: #fafbfd;
  border-radius: 10px;
  font-size: 13px;
}

.comment-summary {
  margin: 0 0 14px;
  font-size: 15px;
  line-height: 1.7;
}

.comment-block {
  margin-bottom: 12px;
}

.comment-block ul {
  margin: 6px 0 0;
  padding-left: 20px;
}

.comment-model {
  color: var(--lf-muted);
  font-size: 0.875rem;
}

.disclaimer {
  color: var(--lf-muted);
  font-size: 0.875rem;
  text-align: center;
}
.score-card__value,
.report-header strong {
  color: var(--lf-action);
}
@media (max-width: 600px) {
  .report-header {
    gap: 8px;
  }
  .report-header__actions {
    gap: 4px;
  }
  .summary-card :deep(.el-card__body) {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding: 14px;
  }
  .score-card :deep(.el-card__body) {
    padding: 10px;
    flex-direction: row;
    justify-content: center;
    flex-wrap: wrap;
  }
  .score-card__value {
    font-size: 1.8rem;
  }
}
dl {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--lf-line);
}
dt {
  font-size: 0.875rem;
  color: var(--lf-muted);
}
dd {
  margin: 0;
  font-weight: bold;
}
</style>
