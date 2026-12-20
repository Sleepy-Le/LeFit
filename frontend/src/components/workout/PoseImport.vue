<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { change, workout } from '@/api/workout'
import { toApiError } from '@/api/errors'
import type { PoseReport } from '@/types/pose'
import type { PoseImport, Workout } from '@/types/workout'
import { record } from './format'

const props = defineProps<{ report: PoseReport }>()
const data = ref<Workout>()
const move = computed(() => data.value?.moves.find((m) => m.id === props.report.move_id))
const plank = props.report.action_type === 'plank'
const unit = plank ? '秒' : '次'
const error = ref('')
const busy = ref(false)
const success = ref(false)
const rows = ref<
  {
    index: number
    value: number
    original: number
    target: number
    imported?: number
    usable: boolean
  }[]
>([])
const selected = computed(() => rows.value.filter((r) => r.target !== -1))
const targets = computed(() => selected.value.map((r) => r.target).filter(Boolean))
const overLimit = computed(
  () => (move.value?.sets.length ?? 0) + selected.value.filter((r) => r.target === 0).length > 50,
)
const duplicate = computed(() => new Set(targets.value).size !== targets.value.length)

function preview(current: Workout) {
  data.value = current
  const sets = move.value?.sets ?? []
  rows.value = props.report.sets.map((s) => {
    const original = plank ? Math.floor(s.duration_ms / 1000) : s.valid_reps
    const imported = sets.findIndex(
      (a) => a.pose_session_id === props.report.session_id && a.pose_set_index === s.set_index,
    )
    const same = sets[s.set_index]
    return {
      index: s.set_index,
      original,
      value: original,
      usable: plank ? original > 0 : s.reps > 0,
      imported: imported >= 0 ? imported + 1 : undefined,
      target: imported < 0 && original > 0 && same?.status === 'pending' ? same.id : -1,
    }
  })
}
async function load() {
  busy.value = true
  error.value = ''
  try {
    preview(await workout(props.report.workout_id!))
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}
async function confirm() {
  if (
    error.value ||
    !data.value ||
    !move.value ||
    busy.value ||
    overLimit.value ||
    duplicate.value ||
    !selected.value.length
  )
    return
  const imports: PoseImport[] = selected.value.map((r) => {
    const set = move.value!.sets.find((a) => a.id === r.target)
    return {
      set_index: r.index,
      set_id: set?.id,
      mode: !set ? 'append' : set.status === 'pending' ? 'fill' : 'merge',
      ...(plank ? { duration_seconds: r.value } : { reps: r.value }),
    }
  })
  busy.value = true
  error.value = ''
  try {
    preview(
      await change(data.value.id, data.value.version, {
        action: 'import_pose',
        move_id: move.value.id,
        pose_session_id: props.report.session_id,
        imports,
      }),
    )
    success.value = true
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>

<template>
  <el-card shadow="never" class="import">
    <h2>导入今日训练 · {{ move?.name }}</h2>
    <p v-if="error" role="alert">{{ error }} <el-button @click="load">重新加载</el-button></p>
    <el-skeleton v-if="busy && !data" :rows="2" />
    <p v-else-if="report.data_status !== 'complete'">
      数据不完整，已停用导入。请返回训练手动核对。
    </p>
    <p v-else-if="data && (data.status !== 'active' || !move)">
      仅进行中的原动作可导入，请先返回训练核对状态。
    </p>
    <form v-else-if="move" @submit.prevent="confirm">
      <p>
        请核对{{
          plank ? '有效整秒' : '有效次数'
        }}。选择合并会替换该项并标记完成，保留其余手填值。每个来源组只能导入一次。
      </p>
      <fieldset :disabled="busy">
        <div v-for="r in rows" :key="r.index" class="row">
          <span>姿态第 {{ r.index + 1 }} 组 · 建议 {{ r.original }} {{ unit }}</span>
          <strong v-if="r.imported">已导入训练第 {{ r.imported }} 组</strong>
          <span v-else-if="!r.usable">记录不足，请手动填写</span>
          <template v-else>
            <label>修正为
              <input
                v-model.number="r.value"
                type="number"
                :required="r.target !== -1"
                :disabled="r.target === -1"
                min="1"
                :max="plank ? 86400 : 10000"
              >
              {{ unit }}</label>
            <select v-model="r.target" :aria-label="'第' + (r.index + 1) + '组导入方式'">
              <option :value="-1">保留原记录，不导入</option>
              <option
                v-for="(a, i) in move.sets"
                :key="a.id"
                :disabled="!!a.pose_session_id"
                :value="a.id"
              >
                {{ a.pose_session_id ? '已关联' : a.status === 'pending' ? '填入' : '合并至' }}第
                {{ i + 1 }} 组 · {{ record(a) }}
              </option>
              <option v-if="move.sets.length < 50" :value="0">追加新组</option>
            </select>
          </template>
        </div>
      </fieldset>
      <p v-if="overLimit" role="alert">每个动作最多 50 组，请减少追加数量。</p>
      <p v-if="duplicate" role="alert">同一目标组不能重复选择。</p>
      <p v-if="success" role="status">已保存到本次训练，结束训练后计入摘要。</p>
      <el-button
        type="primary"
        native-type="submit"
        :disabled="!!error || !selected.length || duplicate || overLimit"
        :loading="busy"
      >
        确认导入 {{ selected.length }} 组
      </el-button>
    </form>
    <router-link :to="'/workout/' + report.workout_id + '#move-' + report.move_id">
      返回本次动作
    </router-link>
  </el-card>
</template>
<style scoped>
.import {
  margin: 16px 0;
  border-color: var(--lf-sage);
  background: var(--lf-tint);
}
h2 {
  margin: 0;
  font-size: 17px;
}
p,
.row {
  color: var(--lf-muted);
  font-size: 14px;
}
fieldset {
  min-width: 0;
  border: none;
  padding: 0;
  margin-bottom: 14px;
}
.row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid #edf0f5;
}
input,
select {
  max-width: 100%;
  min-height: 44px;
  padding: 7px;
  background: white;
  border: 1px solid var(--lf-sage);
  border-radius: 6px;
}
input {
  width: 80px;
}
a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: var(--lf-action);
  margin-top: 12px;
}
@media (max-width: 600px) {
  .row {
    gap: 8px;
  }
  select {
    width: 100%;
  }
  input,
  select {
    font-size: 1rem;
  }
  .import :deep(.el-card__body) {
    padding: 14px;
  }
}
</style>
