<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import RiskNotice from '@/components/legal/RiskNotice.vue'
import LeFitLogo from '@/layouts/LeFitLogo.vue'
import SetRow from '@/components/workout/SetRow.vue'
import { usePermission } from '@/api/privacy'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { provide, inject, nextTick, computed, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { catalog } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import { getTrainingPlan } from '@/api/trainingPlans'
import * as api from '@/api/workout'
import AddMove from '@/components/workout/AddMove.vue'
import MovePanel from '@/components/workout/MovePanel.vue'
import WorkoutSummary from '@/components/workout/WorkoutSummary.vue'
import { clock, totals, volume } from '@/components/workout/format'
import type { Exercise } from '@/types/equipment'
import type { TrainingPlanDetail } from '@/types/trainingPlan'
import type { Actual, Change, Overview, Start, Workout } from '@/types/workout'

const route = useRoute()
const router = useRouter()
const info = ref<Overview>()
const plan = ref<TrainingPlanDetail>()
const week = ref(1)
const day = ref<number>()
const focus = computed(() => plan.value?.plan_json.days.find((x) => x.day_index === day.value))
const current = ref<Workout>()
const exercises = ref<Exercise[]>([])
const catalogError = ref(false)
const planError = ref(false)
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const conflict = ref(false)
const feedback = ref('')
const can = usePermission()
const mode = inject<(value: boolean) => void>('workoutMode', () => {})
const drafts = new Map<number, Actual>()
provide('workoutDrafts', drafts)
const edits = ref(new Set<number>())
const dirty = computed(() => edits.value.size > 0)
function mark(id: number, changed: boolean) {
  if (changed) edits.value.add(id)
  else edits.value.delete(id)
}
function jump(id: string) {
  const target = document.getElementById(id)
  target?.focus({ preventScroll: true })
  target?.scrollIntoView({ block: 'start' })
}
watch(
  () => current.value?.id,
  () => drafts.clear(),
)
const confirmLeave = () =>
  !(busy.value || dirty.value || feedback.value) ||
  window.confirm('提交可能仍在处理，未保存的内容将丢失。确定离开？')
onBeforeRouteLeave(confirmLeave)
onBeforeRouteUpdate(confirmLeave)
function guard(e: BeforeUnloadEvent) {
  if (busy.value || dirty.value || feedback.value) {
    e.preventDefault()
    e.returnValue = true
  }
}
window.addEventListener('beforeunload', guard)
let sequence = 0
const now = ref(Date.now())
function tick() {
  now.value = Date.now()
}
onUnmounted(() => {
  mode(false)
  window.removeEventListener('beforeunload', guard)
  sequence++
})
const timing = computed(() =>
  current.value ? clock(current.value, now.value) : { seconds: 0, rest: 0 },
)
const active = computed(() => current.value?.status === 'active')
const finished = computed(() => current.value?.status === 'finished')
const ongoing = computed(() => active.value || current.value?.status === 'paused')
const position = computed(
  () => current.value?.moves.findIndex((m) => m.sets.some((a) => a.status === 'pending')) ?? -1,
)
const move = computed(() => current.value?.moves[position.value])
const index = computed(() => move.value?.sets.findIndex((a) => a.status === 'pending') ?? -1)
const row = computed(() => move.value?.sets[index.value])
const guide = computed(() => exercises.value.find((x) => x.id === move.value?.exercise_id))
const display = computed(() =>
  [Math.floor(timing.value.seconds / 60), timing.value.seconds % 60]
    .map((n) => String(n).padStart(2, '0'))
    .join(':'),
)
watch(ongoing, (running, _, cleanup) => {
  mode(running)
  if (!running) return
  tick()
  const timer = window.setInterval(tick, 1000)
  document.addEventListener('visibilitychange', sync)
  window.addEventListener('pageshow', sync)
  cleanup(() => {
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', sync)
    window.removeEventListener('pageshow', sync)
  })
})
async function sync() {
  tick()
  if (document.hidden || !current.value || busy.value || !ongoing.value || !can('health')) return
  await reconcile(true)
}
async function reconcile(silent = false) {
  const original = current.value
  const token = sequence
  busy.value = true
  try {
    if (original) {
      const latest = await api.workout(original.id)
      if (token !== sequence) return
      current.value = latest
      if (latest.version !== original.version) {
        error.value = '训练状态已更新，请核对已保存记录。'
        if (!ongoing.value) {
          feedback.value = ''
          edits.value.clear()
        }
      } else if (!silent || conflict.value)
        error.value = '已核对训练记录，未发现新提交。请检查输入后再操作。'
    } else {
      const latest = await api.overview()
      if (token !== sequence) return
      info.value = latest
      error.value = latest.current
        ? '请返回训练核对记录。'
        : '未发现进行中的训练，请核对后重新开始。'
    }
    conflict.value = false
    tick()
  } catch {
    if (token === sequence) {
      conflict.value = true
      error.value = '无法确认最新训练状态。请先核对记录，再继续。'
    }
  } finally {
    if (token === sequence) busy.value = false
  }
}
const pending = computed(
  () =>
    current.value?.moves.reduce(
      (n, m) => n + m.sets.filter((x) => x.status === 'pending').length,
      0,
    ) ?? 0,
)

async function loadCatalog() {
  const token = sequence
  catalogError.value = false
  try {
    const result = await catalog()
    if (token === sequence) exercises.value = result.items
  } catch {
    if (token === sequence) catalogError.value = true
  }
}
async function load() {
  const token = ++sequence
  current.value = undefined
  info.value = undefined
  plan.value = undefined
  planError.value = false
  feedback.value = ''
  week.value = 1
  day.value = undefined
  error.value = ''
  busy.value = false
  edits.value.clear()
  conflict.value = false
  loading.value = true
  try {
    if (route.params.id) {
      const data = await api.workout(Number(route.params.id))
      if (token !== sequence) return
      current.value = data
      void loadCatalog()
    } else {
      const data = await api.overview()
      if (token !== sequence) return
      info.value = data
      const id = Number(route.query.plan) || data.latest_plan_id
      if (id && !data.current && !data.active_cycle) {
        try {
          const p = await getTrainingPlan(id)
          if (token !== sequence) return
          if (p.status !== 'adopted') throw new Error()
          plan.value = p
          day.value = p.plan_json.days[0]?.day_index
        } catch {
          if (token === sequence) planError.value = true
        }
      }
    }
  } catch (e) {
    if (token === sequence) error.value = toApiError(e).message
  } finally {
    if (token === sequence) {
      loading.value = false
      await nextTick()
      if (/^#move-\d+$/.test(route.hash)) {
        const target = document.getElementById(route.hash.slice(1))
        target?.focus()
        target?.scrollIntoView({ block: 'center' })
      }
    }
  }
}
watch(
  () => route.query.plan,
  () => {
    if (route.name === 'workout') void load()
  },
  { immediate: true },
)

async function submit(request: () => Promise<Workout>, starting = false) {
  if (!can('health') || busy.value || conflict.value) return
  const token = sequence
  busy.value = true
  error.value = ''

  try {
    const data = await request()
    if (token !== sequence) return
    if (starting) {
      busy.value = false
      await router.push('/workout/' + data.id)
    } else {
      const wasFinished = finished.value
      current.value = data
      if (!ongoing.value) {
        feedback.value = ''
        edits.value.clear()
      }
      now.value = Date.now()
      if (wasFinished) ElMessage.success('更正已保存，统计已更新')
    }
  } catch (e) {
    if (token !== sequence) return
    const failure = toApiError(e)
    conflict.value = failure.errorKey === 'WORKOUT_CONFLICT'
    error.value = failure.message
    if (conflict.value || !failure.code || failure.code === 500 || failure.code >= 5000)
      await reconcile()
    await nextTick()
    document.querySelector<HTMLElement>('.workout .notice')?.focus()
  } finally {
    if (token === sequence) busy.value = false
  }
}
function begin(planned: boolean) {
  const input: Start = { key: crypto.randomUUID() }
  if (planned && plan.value)
    Object.assign(input, { plan_id: plan.value.id, cycle_week: week.value, day_index: day.value })
  void submit(() => api.start(input), true)
}
function send(input: Change) {
  const w = current.value
  if (!w || busy.value || conflict.value) return
  if (
    input.action === 'finish' &&
    dirty.value &&
    !window.confirm('未提交的输入不会保存，确定结束训练？')
  )
    return
  const token = sequence
  const before = w.version
  void submit(() => api.change(w.id, before, input)).then(async () => {
    if (sequence !== token || current.value?.version === before || !current.value) return
    if ('set_id' in input && !current.value.moves.some(m=>m.sets.some(a=>a.id===input.set_id && a.status==='pending'))) {
      edits.value.delete(input.set_id)
      drafts.delete(input.set_id)
    }
    if (input.action === 'add_move') edits.value.delete(-1)
    if (!ongoing.value || ['save', 'add_move'].includes(input.action)) {
      await nextTick()
      if (sequence === token && current.value?.id === w.id) window.scrollTo(0, 0)
    }
  })
}
</script>

<template>
  <section class="page workout" :class="{ session: ongoing }">
    <header v-if="!ongoing">
      <div>
        <h1>{{ current ? current.title : '今日训练' }}</h1>
        <p v-if="current">
          {{ current.training_date }} · 按开始日归档 · 版本 {{ current.version }}
          <router-link v-if="current.plan_version?.startsWith('cycle:')" to="/cycles">
            周历 · {{ current.plan_version }}
          </router-link>
        </p>
        <p v-else><router-link to="/cycles">训练周历</router-link> · 安排计划或开始自由训练。</p>
      </div>
      <router-link v-if="route.params.id" to="/workout">← 返回今日训练</router-link>
    </header>
    <div v-if="error" role="alert" class="notice" tabindex="-1">
      {{ error }}
      <el-button v-if="conflict" :disabled="busy" @click="reconcile()">核对记录</el-button>
      <el-button v-else-if="!info && !current" @click="load">重新加载</el-button>
      <el-button v-else @click="error = ''">知道了</el-button>
    </div>
    <el-skeleton v-if="loading" :rows="6" animated />
    <template v-else-if="info">
      <el-card shadow="never">
        <template v-if="info.current">
          <h2>
            {{ info.current.title }} · {{ info.current.status === 'paused' ? '已暂停' : '进行中' }}
          </h2>
          <p>
            始于 {{ info.current.training_date }}，已完成 {{ info.current.completed_sets }} 组。
          </p>
          <el-button type="primary" @click="router.push('/workout/' + info.current.id)">
            返回训练
          </el-button>
        </template>
        <template v-else>
          <RiskNotice kind="training" />
          <template v-if="info.active_cycle">
            <h2>已启用训练周期</h2>
            <router-link to="/cycles">查看今天的安排，按确认版本开始训练 →</router-link>
          </template>
          <template v-else-if="plan">
            <ContentOrigin origin="ai_generated" :code="'plan-' + plan.id" />
            <h2 data-origin="ai_generated" :data-ai-ref="'plan-' + plan.id">
              {{ plan.split_type }} · {{ plan.cycle_weeks }} 周计划
            </h2>
            <div class="controls">
              <label>周期周
                <el-input-number v-model="week" :min="1" :max="plan.cycle_weeks" :precision="0" /></label>
              <label>训练日
                <el-select v-model="day" style="width: 240px">
                  <el-option
                    v-for="item in plan.plan_json.days"
                    :key="item.day_index"
                    :value="item.day_index"
                    :label="'第 ' + item.day_index + ' 天 · ' + item.focus"
                  /> </el-select></label>
            </div>
            <p v-if="focus" data-origin="ai_generated" :data-ai-ref="'plan-' + plan.id">
              {{ focus.exercises.map((x) => x.name + ' ' + x.sets + ' 组').join(' / ') }}
            </p>
            <el-button
              type="primary"
              :disabled="busy || !focus || !week || conflict"
              @click="begin(true)"
            >
              按计划开始
            </el-button>
          </template>
          <p v-else-if="planError">无法读取已采纳计划。<el-button @click="load">重试</el-button></p>
          <p v-else>还没有已采纳的计划。<router-link to="/chat">去 AI 助手生成计划</router-link></p>
          <el-button
            :disabled="busy || conflict"
            :type="plan ? 'default' : 'primary'"
            @click="begin(false)"
          >
            无计划开始
          </el-button>
        </template>
      </el-card>
      <WorkoutSummary :data="info" trend />
    </template>
    <template v-else-if="current">
      <template v-if="ongoing">
        <header class="top">
          <router-link to="/workout" aria-label="返回今日训练">
            <LeFitLogo /><span>‹</span>
          </router-link>
          <h1>{{ current.title }}</h1>
          <strong><svg
            viewBox="0 0 24 24"
            width="1.1em"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
          >
            <path d="M9 2h6m-3 0v4m0 3v5m6-7 2-2" />
            <circle cx="12" cy="14" r="8" /></svg>{{ display }}</strong>
          <button
            :aria-label="active ? '暂停' : '继续'"
            :disabled="busy || conflict"
            @click="send({ action: active ? 'pause' : 'resume' })"
          >
            {{ active ? 'Ⅱ' : '▶' }}
          </button>
          <a href="#finish-panel" class="end" @click.prevent="jump('finish-panel')">结束训练</a>
        </header>
        <div class="segments moves" aria-hidden="true">
          <i
            v-for="(m, i) in current.moves"
            :key="m.id"
            :class="{ lit: i === position || m.sets.every((a) => a.status !== 'pending') }"
          />
        </div>
        <div v-if="!active" class="paused" role="status">
          已暂停 · 计时已停止<button
            :disabled="busy || conflict"
            @click="send({ action: 'resume' })"
          >
            恢复训练
          </button>
        </div>
        <div v-if="move && row" class="stage">
          <aside>
            <div class="guide">
              <span>{{ guide?.steps ? '动作教学' : '动作说明' }} ·
                {{ move.equipment_name || move.name }}</span>
              <div v-if="guide?.steps" class="steps">{{ guide.steps }}</div>
              <div v-else class="steps">暂无匹配的教学资料，可按实际完成情况手动记录。</div>
              <small v-if="guide?.source">来源 · {{ guide.source }}</small>
              <a :href="'#move-' + move.id" @click.prevent="jump('move-' + move.id)">查看各组与历史 ↓</a>
            </div>
          </aside>
          <article id="focus-set" tabindex="-1">
            <b>动作 {{ position + 1 }} / {{ current.moves.length }}</b>
            <h2>{{ move.name }}</h2>
            <div class="target">
              第 {{ index + 1 }} 组 / 共 {{ move.sets.length }} 组
              <small
                v-if="
                  move.target &&
                    !move.replacement_reason &&
                    (move.target.duration_seconds || move.target.reps)
                "
              >目标
                {{
                  move.target.duration_seconds
                    ? move.target.duration_seconds + ' 秒'
                    : move.target.reps + ' 次'
                }}</small>
            </div>
            <div class="segments">
              <i
                v-for="a in move.sets"
                :key="a.id"
                :class="{
                  lit: a.status === 'completed' || a.id === row.id,
                  skipped: a.status === 'skipped',
                }"
              />
            </div>
            <SetRow
              :key="row.id"
              featured
              :timed="guide?.pose_code === 'plank' || !!move.target?.duration_seconds"
              :row="row"
              :index="index"
              :move-id="move.id"
              :finished="false"
              :locked="!active || busy || conflict"
              :removable="move.sets.length > 1"
              :rest="move.rest_seconds"
              :remaining="timing.rest"
              @dirty="mark"
              @change="send"
            />
          </article>
        </div>
        <div v-else-if="current.moves.length" class="paused">
          所有组已处理，可加组、添加动作或结束训练。<span v-if="timing.rest">休息 {{ timing.rest }} 秒</span>
        </div>
        <div class="meta">
          <span>{{ current.training_date }} · 按开始日归档 · 版本 {{ current.version }}</span>
          <span>目标 {{ current.planned_sets || '—' }} 组 · 已完成 {{ current.completed_sets }} · 有效
            {{ current.effective_sets }} · 跳过 {{ current.skipped_sets }}</span>
          <router-link v-if="current.plan_version?.startsWith('cycle:')" to="/cycles">
            周历 · {{ current.plan_version }}
          </router-link>
          <a href="#finish-panel" @click.prevent="jump('finish-panel')">结束与反馈 ↓</a>
        </div>
      </template>
      <el-card v-else shadow="never">
        <h2>{{ finished ? '训练已完成' : '训练已放弃 · 不计入统计' }}</h2>
        <strong>{{ totals(current) }}</strong>
        <p v-if="current.feedback">训练反馈 · {{ current.feedback }}</p>
        <p v-if="finished">
          更正组记录会保留旧版本并更新统计。<router-link :to="'/checkin/' + current.training_date">
            查看当日手帐 →
          </router-link>
        </p>
      </el-card>
      <ContentOrigin
        v-if="current.plan_id"
        origin="ai_generated"
        :code="'plan-' + current.plan_id"
      />
      <p v-if="ongoing">
        填写次数或秒数后点「完成本组」保存该组并开始休息。未提交的输入刷新后会丢失。增减组和替换只影响本次。
      </p>
      <p v-if="catalogError">
        教学和替代资料加载失败。<el-button @click="loadCatalog">重试</el-button>
      </p>
      <p v-if="!current.moves.length && active">先添加一个动作，再记录实际组次。</p>
      <MovePanel
        v-for="m in current.moves"
        :key="m.id"
        :move="m"
        :current-set="ongoing ? row?.id : undefined"
        :active="active"
        :finished="finished"
        :catalog="exercises"
        :busy="busy || conflict"
        @dirty="mark"
        @focus-set="jump('focus-set')"
        @change="send"
      />
      <AddMove
        v-if="ongoing && current.moves.length < 30"
        v-show="active"
        :count="current.moves.length"
        :catalog="exercises"
        :busy="busy || conflict"
        @input="mark(-1, true)"
        @change="send"
      />
      <el-card v-if="ongoing" id="finish-panel" tabindex="-1" class="finish" shadow="never">
        <h3>训练后反馈</h3>
        <p v-if="!current.completed_sets">至少完成一组才能结束并计入统计。</p>
        <el-input
          v-model="feedback"
          type="textarea"
          placeholder="选填，记录感受或下次要调整的地方"
          maxlength="500"
          show-word-limit
        />
        <p>
          本次容量 {{ volume(current.volume_kg) }} · 还有
          {{ pending }} 组未完成，结束后将保留为未完成。
        </p>
        <el-button
          type="primary"
          :disabled="busy || conflict || !current.completed_sets"
          @click="send({ action: 'finish', feedback })"
        >
          结束训练
        </el-button>
        <el-popconfirm
          title="放弃后不可继续，也不会计入统计。确认放弃？"
          confirm-button-text="确认放弃"
          cancel-button-text="取消"
          @confirm="send({ action: 'abandon' })"
        >
          <template #reference>
            <el-button type="danger" plain :disabled="busy || conflict">放弃</el-button>
          </template>
        </el-popconfirm>
      </el-card>
    </template>
    <p class="hint">
      仅统计已结束的训练。完成组含热身，有效组排除热身、跳过及未完成组。容量只累计有效组中明确填写的外部重量
      × 次数，徒手、计时和缺重组不计。横线表示没有可比较的数据。
    </p>
  </section>
</template>
<style scoped src="./workout.css"></style>
