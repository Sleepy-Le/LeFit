<script setup lang="ts">
import { inject, ref, watch } from 'vue'
import type { Actual, Change, WorkoutSet } from '@/types/workout'
import { record } from './format'
const props = defineProps<{
  featured?: boolean
  timed?: boolean
  rest?: number
  remaining?: number
  row: WorkoutSet
  index: number
  moveId: number
  finished: boolean
  locked: boolean
  removable: boolean
}>()
const emit = defineEmits<{ dirty: [number, boolean]; change: [command: Change] }>()
const seconds = ref(props.timed)
watch(
  () => props.timed,
  (v) => {
    if (!draft.value.reps && !draft.value.duration_seconds) seconds.value = v
  },
)
const editing = ref(false)
const blank = (): Actual => ({
  status: 'skipped',
  weight_kg: null,
  reps: null,
  duration_seconds: null,
  rpe: null,
  bodyweight: false,
  warmup: false,
})
// A pending row can move between the full list and the featured form.
const drafts = inject<Map<number, Actual>>('workoutDrafts', new Map())
const draft = ref<Actual>(blank())
let baseline = ''
watch(
  draft,
  () => {
    const changed = JSON.stringify(draft.value) !== baseline
    if (changed && props.row.status === 'pending') drafts.set(props.row.id, { ...draft.value })
    else drafts.delete(props.row.id)
    emit('dirty', props.row.id, changed)
  },
  { deep: true },
)
function reset() {
  const a = props.row
  draft.value = {
    status: 'completed',
    weight_kg: a.weight_kg,
    reps: a.reps,
    duration_seconds: a.duration_seconds,
    rpe: a.rpe,
    bodyweight: a.bodyweight,
    warmup: a.warmup,
  }
  baseline = JSON.stringify(draft.value)
  const cached = drafts.get(a.id)
  if (cached && a.status === 'pending') {
    draft.value = { ...cached }
    if(cached.duration_seconds || cached.reps) seconds.value = !!cached.duration_seconds && !cached.reps
  }
  editing.value = false
}
watch(() => JSON.stringify(props.row), reset, { immediate: true })
function save(skip = false) {
  if (props.locked) return
  const a = draft.value
  const actual = skip
    ? blank()
    : {
        ...a,
        weight_kg: a.bodyweight ? null : typeof a.weight_kg === 'number' ? a.weight_kg : null,
        reps: props.featured && seconds.value ? null : a.reps || null,
        duration_seconds: props.featured && !seconds.value ? null : a.duration_seconds || null,
        rpe: a.rpe || null,
      }
  emit('change', {
    action: props.finished ? 'correct' : 'save',
    move_id: props.moveId,
    set_id: props.row.id,
    actual,
  })
}
function toggleUnit() {
  seconds.value = !seconds.value
  draft.value.duration_seconds = null
  draft.value.reps = null
}
function adjust(delta: number) {
  const key = seconds.value ? 'duration_seconds' : 'reps'
  draft.value[key] = Math.min(
    seconds.value ? 86400 : 10000,
    Math.max(1, (Number(draft.value[key]) || 0) + delta),
  )
}
</script>
<template>
  <form v-if="featured" class="featured" @submit.prevent="save()">
    <fieldset :disabled="locked">
      <div v-if="!draft.bodyweight" class="measure">
        重量<button
          type="button"
          aria-label="减少重量"
          @click="
            draft.weight_kg = Math.max(0, Math.round(((draft.weight_kg || 0) - 1) * 100) / 100)
          "
        >
          −
        </button>
        <input
          v-model.number="draft.weight_kg"
          aria-label="重量"
          inputmode="decimal"
          type="number"
          min="0"
          max="2000"
          step=".01"
          placeholder="—"
        >kg
        <button
          type="button"
          aria-label="增加重量"
          @click="
            draft.weight_kg = Math.min(2000, Math.round(((draft.weight_kg || 0) + 1) * 100) / 100)
          "
        >
          ＋
        </button>
      </div>
      <div class="measure">
        {{ seconds ? '时长' : '次数' }}
        <button type="button" aria-label="减少实际值" @click="adjust(-1)">−</button>
        <input
          v-if="seconds"
          v-model.number="draft.duration_seconds"
          aria-label="时长（秒）"
          inputmode="numeric"
          type="number"
          min="1"
          max="86400"
          required
          placeholder="—"
        >
        <input
          v-else
          v-model.number="draft.reps"
          aria-label="次数"
          inputmode="numeric"
          type="number"
          min="1"
          max="10000"
          required
          placeholder="—"
        >
        {{ seconds ? '秒' : '次'
        }}<button type="button" aria-label="增加实际值" @click="adjust(1)">＋</button>
      </div>
      <div class="extras">
        <button
          type="button"
          @click="toggleUnit"
        >
          {{ seconds ? '改记次数' : '改记时长' }}
        </button>
        <label><input v-model="draft.bodyweight" type="checkbox">徒手</label>
        <label><input v-model="draft.warmup" type="checkbox">热身</label>
        <label>RPE<input
          v-model.number="draft.rpe"
          type="number"
          inputmode="decimal"
          min="1"
          max="10"
          step=".01"
        ></label>
      </div>
      <div class="rest">
        <span>◷&emsp;组间休息</span><strong>{{ remaining ? '剩余 ' + remaining : rest }} 秒</strong>
      </div>
      <button class="complete" aria-label="完成本组" type="submit">✓&emsp;完成本组</button>
      <div class="extras">
        <button type="button" @click="save(true)">跳过本组</button>
        <button
          v-if="removable"
          type="button"
          @click="emit('change', { action: 'remove_set', move_id: moveId, set_id: row.id })"
        >
          减组
        </button>
      </div>
    </fieldset>
  </form>
  <div v-else class="set">
    <strong>第 {{ index + 1 }} 组</strong>
    <template v-if="!editing && (finished || row.status !== 'pending')">
      <span class="result" :class="{ done: row.status === 'completed' }">{{ record(row) }}</span>
      <router-link v-if="row.pose_session_id" :to="'/pose/session/' + row.pose_session_id">
        姿态报告 · 来源第 {{ (row.pose_set_index ?? 0) + 1 }} 组
      </router-link>
      <el-button text type="primary" :disabled="locked" @click="editing = true">
        {{ finished ? '更正' : '修改' }}
      </el-button>
    </template>
    <form v-else @submit.prevent="save()">
      <fieldset :disabled="locked">
        <label>重量 kg<input
          v-model.number="draft.weight_kg"
          :disabled="draft.bodyweight"
          type="number"
          min="0"
          max="2000"
          step=".01"
          placeholder="可空"
        ></label>
        <label>次数<input v-model.number="draft.reps" type="number" min="1" max="10000"></label>
        <label>时长（秒）<input
          v-model.number="draft.duration_seconds"
          type="number"
          min="1"
          max="86400"
        ></label>
        <label>RPE<input v-model.number="draft.rpe" type="number" min="1" max="10" step=".01"></label>
        <label><input v-model="draft.bodyweight" type="checkbox">徒手</label>
        <label><input v-model="draft.warmup" type="checkbox">热身</label>
        <el-button
          type="primary"
          native-type="submit"
          :disabled="locked || (!draft.reps && !draft.duration_seconds)"
        >
          {{ finished ? '保存更正' : editing ? '保存' : '完成' }}
        </el-button>
        <el-button v-if="row.status !== 'skipped'" :disabled="locked" @click="save(true)">
          跳过
        </el-button>
        <el-button v-if="editing" text @click="reset">取消</el-button>
        <el-button
          v-else-if="removable"
          text
          type="danger"
          :disabled="locked"
          @click="emit('change', { action: 'remove_set', move_id: moveId, set_id: row.id })"
        >
          减组
        </el-button>
      </fieldset>
    </form>
  </div>
</template>
<style scoped>
.set,
fieldset {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}
form {
  max-width: 100%;
}
.set {
  padding: 12px 0;
  border-top: 1px solid #e6ecf4;
  font-size: 14px;
}
fieldset {
  min-width: 0;
  border: 0;
  margin: 0;
  padding: 0;
}
label {
  font-size: 13px;
  color: #52647c;
  cursor: pointer;
}
input[type='number'] {
  display: block;
  width: 85px;
  border-radius: 6px;
  border: 1px solid #bdcce3;
  line-height: 30px;
  margin-top: 4px;
  padding: 0 6px;
}
input:focus {
  outline: 2px solid #2f6bff;
}
.el-button + .el-button {
  margin: 0;
}
.result {
  flex: 1;
}
.done {
  color: #127156;
}
.featured fieldset {
  display: grid;
  gap: 12px;
  grid-template-columns: minmax(0, 1fr);
}
.featured button,
.featured label,
.featured input {
  font: inherit;
  color: inherit;
  background: transparent;
  border: 0;
  min-height: 44px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  margin: 0;
}
.featured input[type='number'] {
  min-width: 0;
  width: 100%;
  appearance: textfield;
  font-size: clamp(1.6rem, 3vw, 3rem);
  font-weight: bold;
  text-align: center;
  padding: 0;
  cursor: text;
}
.featured input::-webkit-inner-spin-button,
.featured input::-webkit-outer-spin-button {
  appearance: none;
}
.featured input::placeholder {
  color: #aab5ae;
}
.measure,
.rest {
  background: #242d28;
  display: grid;
  grid-template-columns: 1fr 46px minmax(0, 1.45fr) 0.52fr 46px;
  align-items: center;
  padding: clamp(10px, 1.35vw, 22px);
  font-size: clamp(1rem, 1.75vw, 1.6rem);
  border-radius: 16px;
  font-weight: 600;
}
.measure button {
  width: 44px;
  height: 44px;
  border: 2px solid;
  border-radius: 50%;
  font-size: 24px;
}
.rest,
.extras {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
}
.rest {
  font-size: clamp(1rem, 1.5vw, 1.35rem);
}
.extras {
  color: #d0ddd4;
  font-size: 0.9rem;
}
.extras button {
  color: var(--lf-training-accent);
  padding: 0 4px;
}
.extras label {
  gap: 4px;
}
.extras input[type='number'] {
  width: 3rem;
  font-size: 1rem;
  border: 1px solid #748076;
}
.featured .complete {
  font-size: clamp(1.5rem, 2.35vw, 2.25rem);
  font-weight: 800;
  background: var(--lf-training-accent);
  color: #10180f;
  min-height: clamp(68px, 6.4vw, 96px);
  border-radius: 24px;
}
.featured :disabled {
  cursor: default;
}
.featured fieldset:disabled {
  opacity: 0.62;
}
.featured :focus-visible {
  outline: 3px solid white;
}
.featured input[type='number']:focus {
  outline: 0;
  box-shadow: inset 0 -2px var(--lf-training-accent);
}
.set input[type='number'] {
  min-height: 44px;
  font-size: 1rem;
}
.set label {
  min-height: 44px;
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

@media (max-width: 767px) {
  .featured fieldset {
    gap: 8px;
  }
  .measure {
    grid-template-columns: 1fr 44px minmax(0, 1.65fr) minmax(1.25em, 0.5fr) 44px;
  }
  .measure input[type='number'] {
    font-size: 1.85rem;
  }
  .rest {
    min-height: 52px;
  }
}
</style>
