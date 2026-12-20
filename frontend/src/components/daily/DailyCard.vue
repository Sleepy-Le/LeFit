<script setup lang="ts">
import { useUnsavedWarning } from '@/composables/useUnsavedWarning'
import { computed, ref, watch, onUnmounted } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import type { Proposal } from '@/api/cycles'
import { readDaily, saveDaily } from '@/api/daily'
import { toApiError } from '@/api/errors'
import { shift } from '@/components/checkin/journal'
import type { DailyInput, DailyView } from '@/types/daily'
import DailyForm from './DailyForm.vue'
import FactsPanel from './FactsPanel.vue'

const props = defineProps<{ proposal?: Proposal; date: string; today: string }>()
const route = useRoute(),
  router = useRouter()
const date = computed(() => props.date)
let controller: AbortController | undefined
onUnmounted(() => {
  token++
  controller?.abort()
})
const state = ref<DailyView>()
const editing = ref(false),
  saving = ref(false),
  error = ref(''),
  saved = ref(false)
const titles = {
  insufficient: '信息不足',
  pause: '暂停并进一步确认',
  adjust: '建议调整',
  as_planned: '按原计划',
}
const actions = {
  review: '查看记录',
  complete_info: '补充信息',
  confirm_limits: '确认限制',
  review_options: '核对本次安排',
  follow_original: '沿用原计划',
}
const limits = computed(() => {
  const p = state.value?.profile
  if (!p) return ''
  if (p.active_conditions || p.injury_status === 'has_conditions') return '有伤病或限制，请查看档案'
  return p.injury_status === 'none' ? '已确认无限制' : '尚未确认'
})
const pending = computed(() =>
  props.proposal?.date === state.value?.date &&
  props.proposal &&
  state.value?.decision.state !== 'pause'
    ? props.proposal
    : undefined,
)
const reasons = computed(() => {
  const decision = state.value?.decision
  if (!decision) return []
  if (!pending.value) return decision.reasons
  return [
    ...pending.value.reasons,
    ...(decision.state === 'as_planned' ? decision.reasons.slice(1) : decision.reasons),
  ]
})
const emit = defineEmits<{ loaded: [state?: DailyView] }>()
watch(state, (value) => emit('loaded', value))
function proceed() {
  return !editing.value || window.confirm('状态尚未保存，确定放弃填写？')
}
useUnsavedWarning(() => editing.value)
onBeforeRouteLeave((to) => to.name === 'login' || proceed())
onBeforeRouteUpdate(proceed)
defineExpose({ load, editing, error })
let token = 0
function edit(open: boolean) {
  editing.value = open
  saved.value = false
  error.value = ''
}
function go(value: string) {
  if (value && value <= props.today && value >= '1000-01-14') {
    if (value === props.today && route.query.date) void router.push({ name: 'home' })
    else if (value === date.value) void load()
    else void router.push({ name: 'home', query: { date: value } })
  }
}
async function load() {
  const n = ++token
  controller?.abort()
  controller = new AbortController()
  error.value = ''
  state.value = undefined
  saved.value = false
  editing.value = false
  saving.value = false
  try {
    const data = await readDaily(date.value, controller.signal)
    if (n === token) state.value = data
  } catch (e) {
    if (n === token) error.value = toApiError(e).message
  }
}
async function submit(input: DailyInput) {
  if (saving.value) return
  const n = ++token
  error.value = ''
  saving.value = true
  try {
    const data = await saveDaily(date.value, input)
    if (n === token) {
      state.value = data
      editing.value = false
      saved.value = true
    }
  } catch (e) {
    if (n === token) error.value = toApiError(e).message
  } finally {
    if (n === token) saving.value = false
  }
}
watch(date, load, { immediate: true })
</script>
<template>
  <section aria-label="每日状态" class="daily">
    <header>
      <h2>{{ date === props.today ? '今日概览' : '每日回顾' }}</h2>
      <el-button :disabled="editing || date <= '1000-01-14'" @click="go(shift(date, -1))">
        前一天
      </el-button>
      <el-button :disabled="editing || date >= props.today" @click="go(shift(date, 1))">
        后一天
      </el-button>
      <el-button text type="primary" :disabled="editing" @click="go(props.today)">今天</el-button>
      <el-button v-if="!editing" text @click="load">刷新概览</el-button>
    </header>
    <template v-if="state">
      <div class="decision" :class="pending ? 'adjust' : state.decision.state" role="status">
        <div class="row">
          <h3>{{ pending ? '待核对周历调整' : titles[state.decision.state] }}</h3>
          <el-button v-if="!editing" type="primary" @click="edit(true)">
            {{ state.survey.version ? '修改状态' : '填写状态（可跳过）' }}
          </el-button>
        </div>
        <p v-for="reason in reasons" :key="reason">{{ reason }}</p>
        <p v-if="pending">确认前保留现有排程。<router-link to="/cycles">查看差异</router-link></p>
        <p v-else>
          建议操作 · {{ state.decision.allowed_actions.map((x) => actions[x]).join('、') }}
        </p>
        <p v-if="state.decision.missing.length">
          缺少信息 · {{ state.decision.missing.join('、') }}
        </p>
        <small>汇总于
          {{ new Date(state.as_of).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }) }}（上海）
          · 仅供核对，不自动改动计划</small>
      </div>
      <slot :state="state" />
      <div class="row meta">
        <span>当前档案限制 · {{ limits }} <router-link to="/profile">核对档案</router-link></span><router-link :to="'/checkin/' + state.date + '?section=food'">查看当日饮食 →</router-link>
      </div>
      <p v-if="date !== props.today" class="meta">
        历史回顾使用当前档案和截至所选日期的记录，不代表当时已给出的建议。
      </p>
      <p v-if="saved" role="status">当日状态已保存。</p>
      <DailyForm
        v-if="editing"
        :data="state"
        :saving="saving"
        @save="submit"
        @cancel="edit(false)"
      />
      <p v-else class="meta">
        明显不适
        {{ state.survey.discomfort === null ? '未确认' : state.survey.discomfort ? '有' : '无' }} ·
        局部酸痛 {{ state.survey.soreness?.join('、') ?? '未填'
        }}{{ state.survey.soreness?.length === 0 ? '无' : '' }} · 可用时间
        {{
          state.survey.available_minutes === null
            ? '未填'
            : state.survey.available_minutes + ' 分钟'
        }}
        · 器械
        {{
          state.survey.equipment_category_ids === null
            ? '未填'
            : state.survey.equipment_category_ids.length + ' 类'
        }}
      </p>
    </template>
    <div v-if="error" role="alert">
      {{ error }}
      <el-button @click="load">{{ editing ? '放弃本次输入并重新加载' : '重试' }}</el-button><span v-if="editing">也可保留输入，重新点「保存状态」。</span>
    </div>
    <el-skeleton v-else-if="!state" :rows="4" animated />
    <FactsPanel v-if="state" :data="state" />
  </section>
</template>
<style scoped>
.daily {
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  padding: var(--lf-space);
  color: var(--lf-text);
  margin-top: 16px;
}
header,
.row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.row {
  justify-content: space-between;
}
h2 {
  margin: 0 auto 0 0;
  font-size: 20px;
}
h3 {
  margin: 0;
  font-size: 19px;
}
header {
  margin-bottom: 16px;
}
header .el-button {
  margin: 0;
}

.decision {
  border-left: 4px solid var(--lf-sage);
  background: var(--lf-tint);
  border-radius: 8px;
  padding: 14px 18px;
}
.pause {
  background: #fff2ef;
  border-color: #cb5345;
}
.adjust {
  background: #fff7ea;
  border-color: #d78b1c;
}
.as_planned {
  background: #ebf8f3;
  border-color: #248064;
}
p,
.meta {
  font-size: 14px;
  line-height: 1.55;
  margin: 5px 0;
}
.meta {
  margin-top: 12px;
  color: var(--lf-muted);
}
small {
  color: var(--lf-muted);
}
a {
  color: var(--lf-action);
  text-decoration: none;
}
[role='alert'] {
  color: #ab3524;
  font-size: 14px;
}
@media (max-width: 767px) {
  header {
    gap: 6px;
  }
  h2 {
    flex: 1;
    min-width: max-content;
  }
  header .el-button {
    padding-inline: 8px;
  }
  header .el-button:not(.is-text) {
    order: 1;
  }
  header::after {
    content: '';
    flex-basis: 100%;
  }
}
@media (max-width: 350px) {
  h2 {
    flex-basis: 100%;
  }
}
</style>
