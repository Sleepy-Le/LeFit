<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import RiskNotice from '@/components/legal/RiskNotice.vue'
import ResourceAsk from '@/components/chat/ResourceAsk.vue'
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { calendar, createCycle, decide, type Calendar, type Action, type Slot } from '@/api/cycles'
import { listTrainingPlans, getTrainingPlan } from '@/api/trainingPlans'
import type { TrainingPlanSummary } from '@/types/trainingPlan'
import { toApiError } from '@/api/errors'
import CycleDiff from '@/components/workout/CycleDiff.vue'

let disposed = false
onBeforeUnmount(() => {
  disposed = true
})
const route = useRoute(),
  router = useRouter()
const data = ref<Calendar>()
const plans = ref<TrainingPlanSummary[]>([]),
  plan = ref(0),
  start = ref(''),
  days = ref<number[]>([])
const chosen = computed(() => plans.value.find((x) => x.id === plan.value))
const busy = ref(false),
  error = ref(''),
  selected = ref(''),
  destination = ref('')
const labels = ['一', '二', '三', '四', '五', '六', '日']
const actions = {
  create: '创建周期',
  move: '改期',
  skip: '跳过',
  rest: '休息',
  accept: '接受建议',
  reject: '拒绝建议',
  undo: '撤销',
  start: '开始训练',
  end: '结束周期',
}
const statuses: Record<string, string> = {
  pending: '待训练',
  rest: '休息',
  skipped: '已跳过',
  active: '进行中',
  paused: '已暂停',
  finished: '已完成',
  abandoned: '已放弃',
}
const cycle = computed(() => data.value?.cycle)
const review = computed(() => data.value?.review)
const slots = computed(() => new Map(data.value?.slots.map((x) => [x.scheduled, x])))
const current = computed(() => slots.value.get(selected.value))
const proposal = computed(() => current.value && data.value?.advice[current.value.id])
const undo = computed(() =>
  data.value?.history.find(
    (e) =>
      e.slot_id === current.value?.id &&
      e.version === current.value?.version &&
      ['move', 'skip', 'rest', 'accept'].includes(e.action),
  ),
)
function plus(date: string, count: number) {
  return new Date(Date.parse(date) + count * 86400000).toISOString().slice(0, 10)
}
function weekday(date: string) {
  return labels[(new Date(date).getUTCDay() + 6) % 7]
}
const week = computed(() =>
  cycle.value
    ? Math.floor((Date.parse(selected.value) - Date.parse(cycle.value.start_date)) / 604800000)
    : 0,
)
const dates = computed(() =>
  cycle.value
    ? Array.from({ length: 7 }, (_, i) => plus(cycle.value!.start_date, 7 * week.value + i))
    : [],
)
function select(date: string) {
  selected.value = date
  destination.value = ''
}
function today() {
  const c = cycle.value,
    t = data.value?.today
  if (c && t) select(t < c.start_date ? c.start_date : t > c.end_date ? c.end_date : t)
}
function status(x?: Slot) {
  return x ? statuses[x.workout_status || x.state] : '休息'
}
async function refresh(reset = false) {
  if(disposed)return
  const v = await calendar()
  if (disposed) return
  data.value = v
  if (v.cycle) {
    const date = route.query.date
    if (reset && typeof date === 'string' && v.slots.some((s) => s.scheduled === date)) select(date)
    else if (reset || selected.value < v.cycle.start_date || selected.value > v.cycle.end_date)
      today()
    return
  }
  start.value = start.value >= v.today ? start.value : v.today
  const items: TrainingPlanSummary[] = []
  for (let page = 1; ; page++) {
    const res = await listTrainingPlans({ status: 'adopted', page, size: 50 })
    if (disposed) return
    items.push(...res.items)
    if (!res.items.length || items.length >= res.total) break
  }
  plans.value = items
  const requested = Number(route.query.plan)
  if (!chosen.value && items.some((x) => x.id === requested)) plan.value = requested
}
async function run(task: () => Promise<void>) {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    await task()
  } catch (e) {
    const failure = toApiError(e)
    error.value = failure.message
    if (failure.code === 2050) {
      data.value = undefined
      destination.value = ''
    }
  } finally {
    busy.value = false
  }
}
function fits(count: number, weeks: number) {
  return count <= 7 ? days.value.length === count : days.value.length * weeks >= count
}
async function create() {
  if (!chosen.value) return
  const detail = await getTrainingPlan(plan.value)
  if (disposed) return
  if (!fits(detail.plan_json.days.length, detail.cycle_weeks)) {
    error.value = '所选日期数与模板不符，请重新核对。'
    return
  }
  await createCycle({ plan_id: plan.value, start_date: start.value, weekdays: days.value })
  if(!disposed) await refresh(true)
}
function apply(action: Action) {
  const c = cycle.value,
    x = current.value
  if (!c || (!x && action !== 'end')) return
  if (action === 'end' && !window.confirm('确认结束本周期？已有训练和历史会保留，剩余安排将停止。'))
    return
  void run(async () => {
    const result = await decide({
      action,
      cycle_id: c.id,
      slot_id: x?.id,
      version: x?.version,
      key: proposal.value?.key,
      date: destination.value,
      event_id: undo.value?.id,
    })
    if (disposed) return
    if (action === 'start') {
      await router.push('/workout/' + result.workout_id)
      return
    }
    if (action === 'end') {
      plan.value = 0
      days.value = []
    } else select(result.scheduled)
    await refresh()
    if (disposed) return
    ElMessage.success(actions[action] + '已记录')
  })
}
onMounted(() => run(() => refresh(true)))
</script>
<template>
  <section class="page cycle">
    <header>
      <div>
        <h1>训练周历</h1>
        <span v-if="data">上海时间 · {{ data.today }} · <router-link to="/home">填写今日状态</router-link></span>
      </div>
      <el-button :loading="busy" @click="run(() => refresh())">刷新周历</el-button>
    </header>
    <div v-if="error" role="alert" class="notice">
      {{ error }} <el-button @click="run(() => refresh())">重新加载</el-button>
    </div>
    <el-skeleton v-if="busy && !data" :rows="6" animated />
    <template v-if="data">
      <el-card v-if="!cycle" shadow="never">
        <h2>安排已采纳计划</h2>
        <p v-if="data.history[0]?.action === 'end'">上个周期已结束，历史训练仍可回看。</p>
        <ContentOrigin v-if="chosen" origin="ai_generated" :code="'plan-' + chosen.id" />
        <p v-if="!plans.length">
          尚无可用计划。<router-link to="/chat">前往 AI 助手生成并采纳计划</router-link>
        </p>
        <form v-else @submit.prevent="run(create)">
          <div class="row">
            <label>训练计划
              <select v-model="plan" :disabled="busy">
                <option :value="0">请选择</option>
                <option v-for="item in plans" :key="item.id" :value="item.id">
                  #{{ item.id }} · {{ item.split_type }} · {{ item.cycle_weeks }} 周 ·
                  {{ item.planned_sessions }} 个模板日
                </option>
              </select></label>
            <label>起始日期
              <input v-model="start" required type="date" :min="data.today" :disabled="busy"></label>
          </div>
          <p>从起始日期起，每七天为一周。模板日按编号依次分配给本周选中的日期，其余日期休息。</p>
          <div class="row">
            <label v-for="(label, i) in labels" :key="label" class="weekday"><input v-model="days" type="checkbox" :value="i + 1" :disabled="busy">周{{
              label
            }}</label>
            <el-button
              type="primary"
              native-type="submit"
              :disabled="
                busy ||
                  !chosen ||
                  !days.length ||
                  !fits(chosen.planned_sessions, chosen.cycle_weeks)
              "
            >
              确认排期
            </el-button>
          </div>
          <p v-if="chosen">
            每次计划 {{ chosen.session_duration_min }} 分钟 ·
            <span v-if="chosen.planned_sessions > 7">
              {{ chosen.planned_sessions }} 个模板日将跨周循环，至少每周选
              {{ Math.ceil(chosen.planned_sessions / chosen.cycle_weeks) }} 天。
            </span>
            <span v-else>已选 {{ days.length }} / {{ chosen.planned_sessions }} 天</span>
          </p>
        </form>
      </el-card>
      <template v-else>
        <el-card shadow="never">
          <header>
            <div>
              <h2>已采纳计划 #{{ cycle.plan_id }} · 第 {{ week + 1 }} 周</h2>
              {{ cycle.start_date }} 至 {{ cycle.end_date }} ·
              {{
                data.today < cycle.start_date
                  ? '尚未开始'
                  : data.today > cycle.end_date
                    ? '周期已结束'
                    : data.paused
                      ? '今日暂停'
                      : '今日' + status(slots.get(data.today))
              }}
            </div>
            <div>
              <el-button :disabled="week === 0 || busy" @click="select(plus(selected, -7))">
                上一周
              </el-button>
              <el-button :disabled="busy" @click="today">今天</el-button>
              <el-button
                :disabled="busy || dates[6] >= cycle.end_date"
                @click="select(plus(selected, 7))"
              >
                下一周
              </el-button>
            </div>
          </header>
          <div class="week">
            <button
              v-for="date in dates"
              :key="date"
              :aria-pressed="date === selected"
              :aria-label="
                [
                  date === data.today ? '今天' : '周' + weekday(date),
                  date,
                  slots.get(date)?.focus,
                  status(slots.get(date)),
                  data.advice[slots.get(date)?.id ?? 0] ? '有建议' : '',
                ].join(' ')
              "
              :disabled="busy"
              @click="select(date)"
            >
              <span>{{ date === data.today ? '今天' : '周' + weekday(date) }}</span>
              <time :datetime="date"><span>{{ date.slice(5, 8) }}</span>{{ date.slice(8) }}</time>
              <strong>{{ slots.get(date)?.focus || '休息日' }}</strong>
              <span class="state">{{ status(slots.get(date))
              }}<b v-if="data.advice[slots.get(date)?.id ?? 0]"> · 有建议</b></span>
            </button>
          </div>
          <div v-if="data.notice" role="status" class="notice">{{ data.notice }}</div>
          <div v-if="current" class="detail" :class="{ single: !proposal }">
            <section
              class="agenda"
              data-origin="ai_generated"
              :data-ai-ref="'plan-' + cycle.plan_id"
            >
              <b class="status">当日排期 · {{ status(current) }}</b>
              <ContentOrigin origin="ai_generated" :code="'plan-' + cycle.plan_id" />
              <span v-if="current.version > 1">含用户确认的排程或规则调整</span>
              <h2>
                {{ selected }} · {{ current.focus }} <small>v{{ current.version }}</small>
              </h2>
              <p v-for="(t, i) in current.targets" :key="i">
                <router-link
                  :to="
                    t.equipment_id
                      ? '/equipment/' + t.equipment_id
                      : { path: '/equipment', query: { tab: 'actions', query: t.name } }
                  "
                >
                  {{ t.name }} {{ t.equipment_name }}
                </router-link>
                · {{ t.sets }} 组 ×
                {{ t.reps || t.duration_seconds + ' 秒' }}
                <span v-if="t.rpe">· RPE {{ t.rpe }}</span> · 休息 {{ t.rest_seconds }} 秒
              </p>
              <router-link v-if="current.workout_id" :to="'/workout/' + current.workout_id">
                {{ status(current) }} · 查看训练 →
              </router-link>

              <template v-else-if="selected >= data.today">
                <RiskNotice
                  v-if="selected === data.today && current.state === 'pending'"
                  kind="training"
                />
                <div v-if="current.state === 'pending'" class="row">
                  <el-button
                    v-if="selected === data.today"
                    :disabled="busy || data.paused"
                    type="primary"
                    @click="apply('start')"
                  >
                    按当前版本开始
                  </el-button>
                  <el-button :disabled="busy" @click="apply('rest')">设为休息</el-button>
                  <el-button :disabled="busy" @click="apply('skip')">跳过本次</el-button>
                </div>
                <div v-if="current.state === 'pending'" class="row">
                  <label>移至空闲日
                    <input
                      v-model="destination"
                      type="date"
                      :min="data.today > cycle.start_date ? data.today : cycle.start_date"
                      :max="cycle.end_date"
                    ></label>
                  <el-button
                    :disabled="busy || !destination || slots.has(destination)"
                    @click="apply('move')"
                  >
                    确认改期
                  </el-button>
                </div>
                <el-button v-if="undo" :disabled="busy || data.paused" @click="apply('undo')">
                  撤销{{ actions[undo.action] }}
                </el-button>
              </template>
            </section>
            <aside v-if="proposal">
              <ContentOrigin origin="rule" :code="'slot-' + current.id" />
              <h2>{{ proposal.kind === 'weekly' ? '周复盘' : '今日' }}建议 · 待确认</h2>
              <CycleDiff :proposal="proposal" />
              <div class="follow">
                <ResourceAsk :resource="{ kind: 'cycle', id: current.id, key: proposal.key }" />
              </div>
              <el-button type="primary" :disabled="busy" @click="apply('accept')">
                接受调整
              </el-button>
              <el-button :disabled="busy" @click="apply('reject')">拒绝建议</el-button>
            </aside>
          </div>
          <p v-else>{{ selected }} 为休息日，可将其他待训练安排移到这一天。</p>
        </el-card>
        <el-card shadow="never">
          <h2>最近一周复盘</h2>
          <template v-if="review">
            <p>
              {{ review.facts.from }} 至 {{ review.facts.to }} · 周期内完成 {{ review.finished }} /
              {{ review.scheduled }} 场
            </p>
            <p>
              同期全部训练 · 有效 {{ review.facts.training.effective_sets }} 组 · 平均 RPE
              {{ review.facts.training.avg_rpe ?? '未填' }} · 平均疲劳
              {{ review.facts.survey.avg_fatigue ?? '未填' }}（{{
                review.facts.survey.fatigue_days
              }}
              天）
            </p>
            <p>
              可比姿态 {{ review.comparable_pairs }} 对 ·
              {{ review.repeated_issues.join('、') || '暂无连续问题证据' }} · 饮食声明记全
              {{ review.facts.nutrition.complete_days }} / 7 天
            </p>
            <strong>{{ review.reason }}</strong>
          </template>
          <p v-else>首周结束后将汇总完成情况、主观反馈、姿态与饮食记录。</p>
        </el-card>
      </template>
      <el-card shadow="never">
        <header>
          <h2>变更历史</h2>
          <el-button v-if="cycle" type="danger" plain :disabled="busy" @click="apply('end')">
            结束周期
          </el-button>
        </header>
        <p v-if="!data.history.length">暂无记录</p>
        <details v-for="event in data.history" :key="event.id">
          <summary>
            周期 #{{ event.cycle_id }} · {{ new Date(event.created_at).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',dateStyle:'short',timeStyle:'short'}) }} ·
            {{ actions[event.action] }}
            <span v-if="event.proposal">· {{ event.proposal.date }} · v{{ event.version }}</span>
          </summary>
          <CycleDiff v-if="event.proposal" :proposal="event.proposal" />
          <span v-else>记录 #{{ event.id }}</span>
        </details>
      </el-card>
    </template>
  </section>
</template>
<style scoped>
.cycle {
  max-width: 1120px;
  display: grid;
  gap: 18px;
  color: var(--lf-text);
  grid-template-columns: minmax(0, 1fr);
}
h1,
h2 {
  margin: 0 0 8px;
  color: var(--lf-pine);
}
h2 {
  font-size: 18px;
}
header,
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.row {
  justify-content: flex-start;
  margin: 16px 0;
}
input,
select,
.weekday {
  font: inherit;
  border: 1px solid var(--lf-line);
  padding: 7px;
  border-radius: 6px;
  color: inherit;
  background: white;
}
.weekday,
summary,
button {
  cursor: pointer;
}
.week {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 8px;
  margin: 20px 0;
}
.week button {
  display: grid;
  text-align: left;
  gap: 10px;
  padding: 14px 10px;
  border-radius: 10px;
  border: 1px solid var(--lf-line);
  background: var(--lf-bg);
  color: var(--lf-muted);
  overflow-wrap: anywhere;
}
.week button:hover,
.week button[aria-pressed='true'] {
  border-color: var(--lf-sage);
  color: var(--lf-pine);
  background: var(--lf-tint);
}
.week strong {
  font-size: 16px;
}
.week b {
  color: #a44e00;
}
.detail {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 22px;
  overflow-wrap: anywhere;
}
aside,
.notice {
  background: var(--lf-tint);
  padding: 16px;
  border-radius: 10px;
}
.notice {
  background: #fff6e5;
  color: #764618;
  margin-bottom: 14px;
}
details {
  padding: 12px 0;
  border-top: 1px solid #e7edf7;
}
.follow {
  margin-bottom: 12px;
}
.single {
  grid-template-columns: minmax(0, 1fr);
}
.agenda {
  min-width: 0;
}
.status {
  display: block;
  color: var(--lf-action);
  margin-bottom: 8px;
}
a {
  color: var(--lf-action);
  text-decoration: underline;
  text-underline-offset: 4px;
}
label,
select,
input {
  max-width: 100%;
  min-width: 0;
}
select,
input:not([type='checkbox']),
.weekday,
summary {
  min-height: 44px;
}
.weekday {
  display: flex;
  align-items: center;
}
.row :deep(.el-button) {
  margin: 0;
}
.week button {
  font: inherit;
  font-size: 0.875rem;
  border-radius: 16px;
  gap: 4px;
}
.week time {
  font-size: 1.2rem;
  font-weight: 700;
}
.week button[aria-pressed='true'],
.week button[aria-pressed='true'] b {
  background: var(--lf-pine);
  color: white;
}
aside {
  border-radius: 18px;
}
@media (max-width: 850px) {
  .detail {
    grid-template-columns: minmax(0, 1fr);
  }
  .week {
    gap: 2px;
    margin: 14px 0;
  }
  .week button {
    text-align: center;
    justify-items: center;
    padding: 10px 0;
    font-size: 0.75rem;
    border-radius: 12px;
  }
  .week strong,
  .week time span,
  .week .state {
    display: none;
  }
  .week button:has(b)::after {
    content: '';
    width: 6px;
    height: 6px;
    background: currentColor;
    border-radius: 50%;
  }
  .cycle :deep(.el-card__body) {
    padding: 14px 10px;
  }
  aside {
    padding: 14px;
  }
  .cycle > header > div {
    flex: 1;
    min-width: 0;
  }
  .cycle > header span {
    font-size: 0.875rem;
  }
  header .el-button {
    margin: 0 3px 0 0;
    padding-inline: 12px;
  }
}
</style>
