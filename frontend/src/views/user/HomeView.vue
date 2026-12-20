<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ArrowRight,
  Calendar as CalendarIcon,
  EditPen,
  Plus,
  CaretRight,
  Bowl,
} from '@element-plus/icons-vue'
import { calendar } from '@/api/cycles'
import { getJournal } from '@/api/journal'
import { getDailySummary } from '@/api/checkin'
import { getProfile } from '@/api/profile'
import { overview } from '@/api/workout'
import { usePermission } from '@/api/privacy'
import { useAuthStore } from '@/stores/auth'
import { shanghaiTime } from '@/components/checkin/nutrition'
import DailyCard from '@/components/daily/DailyCard.vue'
import JournalSummary from '@/components/JournalSummary.vue'
import FileImage from '@/components/FileImage.vue'
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { nextAction } from '@/components/daily/next'
import { energy, journalPreview, validHomeDate } from '@/components/daily/home'
import { useDayRead } from '@/components/daily/useDayRead'
import type { DailyView } from '@/types/daily'

defineProps<{ healthUnavailable?: boolean }>()
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const can = usePermission()
const health = computed(() => can('health'))
const daily = ref<InstanceType<typeof DailyCard>>()
const view = ref<DailyView>()
const clock = ref(shanghaiTime())
const today = computed(() => clock.value.slice(0, 10))
const date = computed(() =>
  validHomeDate(route.query.date, today.value) ? route.query.date : today.value,
)
const history = computed(() => date.value !== today.value)
const heading = computed(() => (history.value ? '当日' : '今日'))
const dayLabel = computed(() => {
  const [year, month, day] = date.value.split('-').map(Number)
  const weekday = new Date(date.value + 'T00:00:00Z').getUTCDay()
  return (
    (history.value ? year + '年' : '') + month + '月' + day + '日　周' + '日一二三四五六'[weekday]
  )
})
const greeting = computed(() => {
  const hour = Number(clock.value.slice(11, 13))
  return hour < 6
    ? '你好'
    : hour < 11
      ? '早安'
      : hour < 14
        ? '中午好'
        : hour < 18
          ? '下午好'
          : '晚上好'
})
function selectDay(e: Event) {
  const input = e.target as HTMLInputElement
  const value = input.value
  input.value = date.value
  if (validHomeDate(value, today.value))
    void router.push({ name: 'home', query: value === today.value ? {} : { date: value } })
}
const journalLink = computed(() => '/checkin/' + date.value + '?section=journal')
const {
  value: page,
  error: journalError,
  load: loadJournal,
} = useDayRead(date, async (day, signal) => (await getJournal(day, signal)).page)
const preview = computed(() => journalPreview(page.value))
const photoFailed = ref(false)
watch(page, () => {
  photoFailed.value = false
})
const { value: food, error: foodError, load: loadFood } = useDayRead(date, getDailySummary)
const calories = computed(() => food.value && energy(food.value, health.value && !history.value))
const origin = computed(() =>
  food.value?.target_origin === 'user_corrected' ? 'revised_ai' : food.value?.target_origin,
)
const state = computed(() =>
  health.value && view.value?.date === date.value ? view.value : undefined,
)
const trainingDate = computed(() => (!history.value ? state.value?.date : undefined))
const {
  value: data,
  error,
  load: loadTraining,
} = useDayRead(trainingDate, async (_, signal) => {
  const [week, training, profile] = await Promise.all([
    calendar(signal),
    overview(undefined, signal),
    getProfile(signal),
  ])
  return { week, training, profile: !!profile.profile }
})
const mismatch = computed(() => data.value && data.value.week.today !== date.value)
const pause = computed(
  () => !history.value && (state.value?.decision.state === 'pause' || data.value?.week.paused),
)
const action = computed(() =>
  data.value && trainingDate.value && !mismatch.value
    ? nextAction(data.value.profile, data.value.training, data.value.week, !!pause.value)
    : undefined,
)
const proposals = computed(() =>
  Object.values(data.value?.week.advice ?? {}).sort((a, b) => a.date.localeCompare(b.date)),
)
const slot = computed(() => data.value?.week.slots.find((s) => s.scheduled === date.value))
const detail = computed(() => {
  const current = data.value?.training.current
  if (current)
    return (
      (current.status === 'paused' ? '已暂停' : '进行中') +
      ' · 已完成 ' +
      current.completed_sets +
      ' 组'
    )
  const plan = data.value?.week.cycle
  if (plan && slot.value?.state === 'pending' && slot.value.targets?.length)
    return plan.minutes + ' 分钟 · ' + slot.value.targets.length + ' 个动作'
  return ''
})
function loaded(value?: DailyView) {
  // Saving a survey can change the decision even when its date stays the same.
  if (value && trainingDate.value === value.date) void loadTraining()
  view.value = value
}
function tick() {
  if (!daily.value?.editing) clock.value = shanghaiTime()
}
function refresh() {
  if (daily.value?.editing) return
  const day = date.value
  tick()
  if (day !== date.value) return
  void loadJournal()
  void loadFood()
  void daily.value?.load()
}
function focusStatus() {
  const status = document.getElementById('status')
  status?.focus({ preventScroll: true })
  status?.scrollIntoView({ block: 'start' })
}
const timer = window.setInterval(tick, 30000)
onMounted(() => {
 window.addEventListener('focus', refresh)
 if (route.hash === '#status') focusStatus()
})
onUnmounted(() => {
  window.clearInterval(timer)
  window.removeEventListener('focus', refresh)
})
</script>
<template>
  <main class="home">
    <header class="welcome">
      <h1>
        <span>{{ greeting }}，{{ auth.user?.username }}</span>
        <svg viewBox="0 0 60 48" aria-hidden="true">
          <g stroke="#5a753b" stroke-width="1.3" fill="#b0c88a">
            <path d="M2 46Q28 35 46 14M15 39L20 22M24 33L40 32" fill="none" />
            <path
              d="M34 26Q38 8 57 2Q52 20 34 26ZM17 36Q10 21 23 13Q24 27 17 36ZM29 33Q42 23 53 30Q42 37 29 33Z"
            />
          </g>
        </svg>
      </h1>
      <div class="dates">
        <label title="选择日期（上海时间）">
          <el-icon><CalendarIcon /></el-icon>{{ dayLabel }}
          <input
            type="date"
            aria-label="查看日期"
            :value="date"
            min="1000-01-14"
            :max="today"
            :disabled="daily?.editing"
            @change="selectDay"
          >
        </label>
        <router-link v-if="history || route.query.date" to="/home">回到今天</router-link>
      </div>
    </header>
    <button v-if="pause" class="caution" @click="focusStatus">
      先核对身体状态 · 查看状态依据 <el-icon><ArrowRight /></el-icon>
    </button>
    <JournalSummary
      :label="heading + '手帐'"
      :title="heading + '手帐'"
      :photo-count="preview.photos.length"
    >
      <template #excerpt>
        <div v-if="journalError" role="alert">
          {{ journalError }} <button @click="loadJournal">重试手帐</button>
        </div>
        <div v-else-if="!page" role="status">正在读取手帐…</div>
        <router-link
          v-else
          class="excerpt"
          :to="journalLink"
          :aria-label="preview.saved ? '打开手帐全文' : '写手帐'"
        >
          {{
            preview.body ||
              (preview.photos.length ? '给这一天的照片写几句话吧。' : '这一天，有什么想记下来？')
          }}
        </router-link>
        <button v-if="photoFailed" @click="loadJournal">重新加载照片</button>
      </template>
      <template #main-photo>
        <FileImage :file-id="preview.photos[0]" alt="手帐照片一" @failed="photoFailed = true" />
      </template>
      <template #small-photo>
        <FileImage :file-id="preview.photos[1]" alt="手帐照片二" @failed="photoFailed = true" />
      </template>
      <template #actions>
        <div class="actions">
          <router-link class="write" :to="journalLink">
            <el-icon><EditPen /></el-icon>{{ preview.saved ? '继续写' : page ? '写第一笔' : '写手帐' }}
          </router-link>
          <router-link :to="journalLink + '#journal-calendar'">
            往日手帐 <el-icon><ArrowRight /></el-icon>
          </router-link>
        </div>
      </template>
      <template #summaries>
        <article class="brief workout">
          <svg viewBox="0 0 130 100" aria-hidden="true" class="weight">
            <circle cx="65" cy="50" r="39" fill="#f9f6e6" />
            <g transform="rotate(-30 65 50)" fill="#41664a">
              <rect x="15" y="45" width="100" height="10" rx="4" />
              <rect v-for="x in [33, 83]" :key="x" :x="x" y="22" width="14" height="56" rx="5" />
              <rect v-for="x in [21, 99]" :key="x" :x="x" y="32" width="10" height="36" rx="4" />
            </g>
          </svg>
          <div>
            <b>{{ heading }}训练</b>
            <router-link v-if="!health" class="locked" to="/privacy">
              <strong>{{ healthUnavailable ? '健康与训练记录暂不可用' : '健康与训练记录尚未开启' }}</strong>查看分项授权
            </router-link>
            <button v-else-if="!state && daily?.error" @click="daily.load()">重试每日状态</button>
            <span v-else-if="!state">正在读取每日状态…</span>
            <router-link v-else-if="history" to="/workout">
              <strong>{{
                state.day.training.sessions
                  ? '已结束 ' +
                    state.day.training.sessions +
                    ' 场 · 有效 ' +
                    state.day.training.effective_sets +
                    ' 组'
                  : '还没有已结束训练'
              }}</strong>查看训练记录
            </router-link>
            <div v-else-if="error || mismatch" role="alert">
              {{ mismatch ? '日期已变化，请刷新。' : error }}
              <button @click="mismatch ? refresh() : loadTraining()">重新核对</button>
            </div>
            <button v-else-if="action?.[2] === '#status'" @click="focusStatus">
              {{ action[0] }} · {{ action[1] }}
            </button>
            <router-link v-else-if="action" class="training-link" :to="action[2]">
              <strong>{{ action[0] }}</strong>
              <span v-if="detail" :class="{ extra: data?.training.current }">{{ detail }}</span><span v-if="detail" class="extra"> · </span>
              <span :class="{ extra: detail && !data?.training.current }">{{ action[1] }}</span>
              <el-icon class="arrow">
                <CaretRight v-if="data?.training.current" /><ArrowRight v-else />
              </el-icon>
            </router-link>
            <span v-else>正在核对训练安排…</span>
          </div>
        </article>
        <article class="brief intake">
          <svg v-if="calories?.percent != null" class="ring" viewBox="0 0 40 40" aria-hidden="true">
            <circle cx="20" cy="20" r="17" stroke="#ebe8e4" />
            <circle
              cx="20"
              cy="20"
              r="17"
              pathLength="100"
              :stroke-dasharray="calories.percent + ' 100'"
              stroke="#80a86b"
            />
          </svg>
          <el-icon v-else class="bowl"><Bowl /></el-icon>
          <div>
            <b>{{ heading }}饮食</b>
            <div v-if="foodError" role="alert">
              {{ foodError }} <button @click="loadFood">重试饮食</button>
            </div>
            <template v-else-if="calories && food">
              <div :data-ai-ref="calories.goal && food.target_message_id" :data-origin="origin">
                <strong>{{ calories.text }}</strong><span v-if="calories.goal"> / {{ calories.goal }}</span> {{ calories.unit }}
              </div>
              <small v-if="food.checkin_count">{{
                state?.day.nutrition.complete_days ? '已声明记全' : '全天未确认'
              }}</small>
              <ContentOrigin
                v-if="calories.goal && food.target_message_id"
                :origin="origin"
                :code="food.target_message_id"
              />
            </template>
            <span v-else>正在读取饮食…</span>
            <router-link v-if="!calories?.unit" :to="'/checkin/' + date + '?section=food'">
              手动记饮食
            </router-link>
          </div>
          <router-link class="add" :to="'/checkin/' + date + '?section=food'" aria-label="记录饮食">
            <el-icon><Plus /></el-icon>
          </router-link>
        </article>
      </template>
    </JournalSummary>
    <DailyCard
      v-if="health"
      id="status"
      ref="daily"
      tabindex="-1"
      :date="date"
      :today="today"
      :proposal="slot && data?.week.advice[slot.id]"
      @loaded="loaded"
    >
      <div v-if="data && !mismatch" class="advice">
        <span v-if="data.week.notice">{{ data.week.notice }}</span>
        <span>待确认调整 ·
          {{
            proposals.length
              ? proposals.length + ' 份，最近 ' + proposals[0].date
              : '暂无待确认建议'
          }}</span>
        <router-link
          :to="
            proposals.length ? { name: 'cycles', query: { date: proposals[0].date } } : '/cycles'
          "
        >
          核对周历 →
        </router-link>
      </div>
    </DailyCard>
  </main>
</template>
<style scoped>
.home {
  color: #102d20;
}
.welcome,
h1,
.dates,
.dates label,
.actions,
.actions a,
.advice,
.caution {
  display: flex;
  align-items: center;
  gap: 0.38em;
}
.welcome {
  justify-content: space-between;
  margin: 0 var(--lf-gutter) clamp(14px, 1.6vw, 24px);
  flex-wrap: wrap;
}
h1 {
  font-size: clamp(1.6rem, 3.75vw, 3.25rem);
  line-height: 1.4;
  margin: 0;
  gap: 0.24em;
  max-width: 100%;
}
h1 span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
h1 svg {
  width: 1.2em;
  flex-shrink: 0;
}
.dates {
  font-size: clamp(1rem, 1.75vw, 1.6rem);
  flex-wrap: wrap;
  gap: 0 1em;
}
.dates label {
  min-width: 140px;
  position: relative;
  gap: 0.6em;
  min-height: 44px;
}
.dates label:focus-within {
  outline: 3px solid var(--lf-action);
  border-radius: 6px;
}
.dates input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
.dates label input:focus-visible {
  outline: none;
}
@media (pointer: fine) {
  .dates input:focus-visible {
    opacity: 1;
    background: var(--lf-bg);
    color: var(--lf-pine);
    border: 0;
    font: inherit;
  }
}
.dates input::-webkit-calendar-picker-indicator {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  cursor: pointer;
}
.dates a,
.brief a,
.advice a {
  color: var(--lf-action);
  display: block;
  min-height: 44px;
  align-content: center;
}
button {
  background: none;
  padding: 0;
  font: inherit;
  font-size: 1rem;
  color: var(--lf-action);
  border: 0;
  min-height: 44px;
  cursor: pointer;
  text-align: left;
}
.caution {
  background: #fff1e6;
  color: #843415;
  padding: 6px 1em;
  border-radius: 16px;
  margin: 0 0 10px;
  font-weight: 600;
}
.excerpt {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
  white-space: pre-line;
  color: #201f19;
  width: 94%;
  background: repeating-linear-gradient(
    transparent 0 calc(1.8em - 1px),
    #a78b6438 calc(1.8em - 1px) 1.8em
  );
}
.actions {
  align-self: end;
  gap: 7%;
  margin-top: 5%;
  flex-wrap: wrap;
  font-size: clamp(1rem, 1.8vw, 1.6rem);
  color: var(--accent);
}
.actions a {
  min-height: 44px;
  justify-content: center;
}
.actions .write {
  border-radius: 99px;
  padding: 0.25em 1.5em;
  color: white;
  font-size: clamp(1.1rem, 2.22vw, 2rem);
  background: linear-gradient(115deg, #315e30, #446b30);
  font-weight: 600;
}
.actions a:hover,
button:hover,
.brief a:hover {
  filter: brightness(0.85);
  text-decoration: underline;
}
.brief {
  min-width: 0;
  font-size: clamp(0.93rem, 1.45vw, 1.32rem);
  position: relative;
}
.brief > div {
  min-width: 0;
}
.brief b {
  display: block;
  font-size: 1.14em;
}
.brief strong {
  font-size: 1.5em;
  color: #102d20;
  line-height: 1.4;
}
.workout strong {
  display: block;
}
.workout .locked strong {
  font-size: 1.04em;
}
.training-link {
  padding-right: 2.2em;
}
.arrow,
.brief .add {
  width: max(2em, 44px);
  height: max(2em, 44px);
  font-size: 1.18em;
  border-radius: 50%;
  flex: none;
  display: grid;
  place-items: center;
}
.training-link::after {
  content: '';
  position: absolute;
  inset: 0;
}
.arrow {
  position: absolute;
  right: 4%;
  top: 50%;
  transform: translateY(-50%);
  border: 2px solid var(--accent);
}
.weight {
  width: 27%;
  border-radius: 14px;
  background: linear-gradient(135deg, #f0ebd7, #b3c3a8);
  flex: none;
}
.brief .add {
  margin-left: auto;
  background: #e3ecd9;
}
.ring,
.bowl {
  width: 18%;
  flex: none;
}
.bowl {
  font-size: 2.4em;
  color: #648154;
}
.ring {
  transform: rotate(-90deg);
  fill: none;
  stroke-width: 4;
  stroke-linecap: round;
}
small {
  color: var(--lf-muted);
  display: block;
}
.advice {
  flex-wrap: wrap;
  gap: 0 1em;
  margin-top: 12px;
  font-size: 0.95rem;
}
[role='alert'] {
  color: #913626;
  font:
    1rem/1.6 system-ui,
    sans-serif;
}
@media (max-width: 800px) {
  .welcome {
    max-width: 540px;
    margin: 0 auto 6px;
    padding-inline: 6px;
    flex-direction: column;
    align-items: flex-start;
    gap: 0;
  }
  h1 {
    font-size: clamp(1.5rem, 7.7vw, 2rem);
  }
  .dates {
    font-size: 1.04rem;
  }
  .actions {
    width: 100%;
    margin-top: 3%;
    gap: 4%;
    justify-content: center;
    font-size: 1rem;
  }
  .actions .write {
    flex: 1;
    font-size: 1.22rem;
    padding: 0.2em 0.7em;
  }
  .excerpt {
    width: 100%;
    -webkit-line-clamp: 2;
  }
  .brief {
    font-size: clamp(0.87rem, 3.7vw, 1.08rem);
  }
  .brief b {
    font-size: 1em;
  }
  .brief strong {
    font-size: 1.3em;
  }
  .intake strong {
    font-size: 1.45em;
  }
  .workout .weight {
    width: 22%;
  }
  .training-link {
    padding-right: 41px;
  }
  .training-link .extra {
    position: absolute;
    width: 1px;
    height: 1px;
    clip-path: inset(50%);
    overflow: hidden;
  }
  .arrow,
  .brief .add {
    width: 36px;
    height: 36px;
  }
  .brief .add {
    min-height: 44px;
    width: 44px;
  }
  .actions .write {
    min-height: 46px;
  }
}
</style>
