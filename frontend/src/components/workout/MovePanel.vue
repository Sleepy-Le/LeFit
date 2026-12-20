<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { alternatives } from '@/api/equipment'
import { history } from '@/api/workout'
import type { Exercise, Alternatives } from '@/types/equipment'
import type { Change, Move, HistoryEntry } from '@/types/workout'
import SetRow from './SetRow.vue'
import { record } from './format'

const props = defineProps<{
  currentSet?: number
  move: Move
  catalog: Exercise[]
  active: boolean
  finished: boolean
  busy: boolean
}>()
const emit = defineEmits<{ dirty: [number, boolean]; focusSet: []; change: [command: Change] }>()
const entries = ref<HistoryEntry[]>()
const failed = ref(false)
const guide = computed(() => props.catalog.find((x) => x.id === props.move.exercise_id))
const canSwap = computed(
  () =>
    props.active &&
    (props.move.target?.exercise_id ?? props.move.exercise_id) &&
    props.move.sets.every((a) => a.status === 'pending'),
)
const devices = computed(() =>
  Array.from(
    new Map(props.catalog.flatMap((x) => x.equipment || []).map((x) => [x.id, x])).values(),
  ),
)
const selected = ref<number[]>([])
const reason = ref('器械被占用')
const open = ref(false)
const searching = ref(false)
const error = ref(false)
const options = ref<Alternatives>()
let seq = 0
async function load() {
  const token = ++seq
  entries.value = undefined
  failed.value = false
  try {
    const data = await history(props.move.id)
    if (token === seq) entries.value = data
  } catch {
    if (token === seq) failed.value = true
  }
}
watch(
  () => [props.move.id, props.move.exercise_id].join('/'),
  () => {
    open.value = false
    void load()
  },
  { immediate: true },
)
function openChoices() {
  open.value = true
  void search()
}
async function search() {
  const id = props.move.target?.exercise_id ?? props.move.exercise_id
  if (!id) return
  searching.value = true
  error.value = false
  options.value = undefined
  try {
    options.value = await alternatives(id, {
      muscle: '',
      equipment_ids: selected.value,
      exclude_exercise_ids: [],
      avoid_muscles: [],
    })
  } catch {
    error.value = true
  } finally {
    searching.value = false
  }
}
function replace(exercise_id: number, equipment_id?: number) {
  emit('change', {
    action: 'replace',
    move_id: props.move.id,
    exercise_id,
    equipment_id,
    reason: reason.value,
  })
  open.value = false
}
</script>
<template>
  <el-card :id="'move-' + move.id" class="move" tabindex="-1" shadow="never">
    <div class="heading">
      <h3>
        {{ move.name }}
        <small>{{
          move.equipment_name || (move.equipment_id ? '器械 #' + move.equipment_id : '')
        }}</small>
      </h3>
      <router-link
        v-if="active && !busy && guide?.pose_code"
        :to="{
          name: 'pose-home',
          query: { workout_id: move.workout_id, move_id: move.id, action: guide.pose_code },
        }"
      >
        姿态教练 · {{ move.name }}
      </router-link>
      <el-button v-if="canSwap" plain :disabled="busy" @click="openChoices"> 替换动作 </el-button>
    </div>
    <p v-if="move.target" class="goal">
      {{ move.target.sets ? '原目标' : '本次原动作' }} · {{ move.target.name }}
      {{
        move.target.equipment_name ||
          (move.target.equipment_id ? '器械 #' + move.target.equipment_id : '')
      }}
      <span v-if="move.target.sets"> {{ move.target.sets }} 组</span>
      <span v-if="move.target.reps"> × {{ move.target.reps }} 次</span>
      <span v-if="move.target.duration_seconds"> × {{ move.target.duration_seconds }} 秒</span>
      <span v-if="move.target.rpe"> · RPE {{ move.target.rpe }}</span> · 休息
      {{ move.rest_seconds }} 秒
    </p>
    <p v-else>本次添加 · 休息 {{ move.rest_seconds }} 秒</p>
    <p v-if="move.replacement_reason">本次替换原因 · {{ move.replacement_reason }}</p>
    <details v-if="guide">
      <summary>动作教学</summary>
      <p class="steps">{{ guide.steps }}</p>
      <small>来源 · {{ guide.source }}</small>
    </details>
    <small v-else>暂无可用教学，可按原名记录。</small>
    <details v-if="entries?.length">
      <summary>
        上次实际 · {{ entries[0].training_date }} · {{ record(entries[0].sets[0]) }} 查看同动作历史
      </summary>
      <p v-for="entry in entries" :key="entry.id">
        <router-link :to="'/workout/' + entry.workout_id">
          {{ entry.training_date }} {{ entry.name }} {{ entry.equipment_name }}
        </router-link>
        <span v-for="a in entry.sets" :key="a.id"> {{ record(a) }}</span>
      </p>
    </details>
    <el-button v-else-if="failed" text @click="load">历史读取失败，重试</el-button>
    <p v-else>{{ entries ? '还没有此动作的完成记录' : '正在读取历史…' }}</p>
    <template v-for="(row, index) in move.sets" :key="row.id">
      <a
        v-if="row.id === currentSet"
        href="#focus-set"
        class="current"
        @click.prevent="emit('focusSet')"
      >第 {{ index + 1 }} 组 · 当前记录 ↑</a>
      <SetRow
        v-else
        :move-id="move.id"
        :row="row"
        :index="index"
        :finished="finished"
        :locked="busy || (!active && !finished)"
        :removable="move.sets.length > 1"
        @dirty="(id, changed) => emit('dirty', id, changed)"
        @change="emit('change', $event)"
      />
    </template>
    <el-button
      v-if="active"
      :disabled="busy || move.sets.length >= 50"
      plain
      @click="emit('change', { action: 'add_set', move_id: move.id })"
    >
      ＋ 增加一组
    </el-button>
    <el-dialog v-model="open" title="替换本次动作" width="560px">
      <p>按原动作的模式和主要肌群筛选。未选器械时只查徒手动作。</p>
      <el-select
        v-model="selected"
        multiple
        filterable
        placeholder="可用器械"
        :disabled="searching"
        @change="search"
      >
        <el-option v-for="d in devices" :key="d.id" :value="d.id" :label="d.name" />
      </el-select>
      <p><el-input v-model="reason" maxlength="200" placeholder="请填写替换原因" /></p>
      <el-skeleton v-if="searching" :rows="2" />
      <el-button v-if="error" @click="search">查询失败，重试</el-button>
      <p v-if="options?.reason">{{ options.reason }}</p>
      <div v-for="item in options?.items" :key="item.exercise.id">
        <p>
          <strong>{{ item.exercise.name }}</strong> {{ item.reason }}
        </p>
        <el-button
          v-if="item.exercise.bodyweight"
          :disabled="!reason.trim() || busy"
          @click="replace(item.exercise.id)"
        >
          使用徒手动作
        </el-button>
        <el-button
          v-for="device in item.exercise.equipment"
          :key="device.id"
          :disabled="!reason.trim() || busy"
          @click="replace(item.exercise.id, device.id)"
        >
          使用{{ device.name }}
        </el-button>
      </div>
    </el-dialog>
  </el-card>
</template>
<style scoped>
.move {
  margin: 16px 0;
  border-radius: 12px;
}
.current {
  display: block;
  padding: 12px 0;
  font-weight: bold;
}
.heading {
  flex-wrap: wrap;
  gap: 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}
h3 {
  margin: 0;
}
p,
small {
  font-size: 14px;
  line-height: 1.65;
  color: #52647c;
}
.goal {
  background: #f3f7fe;
  padding: 10px 14px;
  border-radius: 8px;
  color: #254a87;
}
details {
  margin: 12px 0;
}
summary {
  cursor: pointer;
  color: #235bd6;
  font-size: 14px;
}
.steps {
  white-space: pre-line;
}
</style>
