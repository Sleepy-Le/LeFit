<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { alternatives } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import type { Catalog, Exercise, Limits, Alternatives } from '@/types/equipment'
const props = defineProps<{ data: Catalog; items: Exercise[] }>()
const selected = ref<Exercise>()
const limits = ref<Limits>({
  muscle: '',
  equipment_ids: [],
  avoid_muscles: [],
  exclude_exercise_ids: [],
})
const options = computed(() =>
  Array.from(
    new Map(props.data.items.flatMap((x) => x.equipment ?? []).map((o) => [o.id, o])).values(),
  ),
)
const names = (codes: string[]) =>
  props.data.muscles
    .filter((m) => codes.includes(m.code))
    .map((m) => m.name)
    .join('、')
const result = ref<Alternatives>()
const loading = ref(false),
  error = ref('')
let version = 0
function clear() {
  version++
  result.value = undefined
  loading.value = false
  error.value = ''
}
watch(limits, clear, { deep: true, flush: 'sync' })
watch(
  () => props.items,
  () => {
    selected.value = undefined
    clear()
  },
)
function choose(x: Exercise) {
  selected.value = x
  limits.value.muscle = x.primary_muscles[0]
  clear()
}
async function search() {
  if (!selected.value) return
  const token = ++version
  loading.value = true
  error.value = ''
  result.value = undefined
  try {
    const response = await alternatives(selected.value.id, limits.value)
    if (token === version) result.value = response
  } catch (e) {
    if (token === version) error.value = toApiError(e).message
  } finally {
    if (token === version) loading.value = false
  }
}
</script>
<template>
  <el-empty v-if="!items.length" description="暂无符合条件的已发布动作" :image-size="72" />
  <article v-for="x in items" :key="x.id">
    <h3>
      {{ x.name }} <el-tag v-if="x.bodyweight" type="success">可徒手</el-tag>
      <el-tag v-if="x.pose_code">支持姿态检测</el-tag>
    </h3>
    <p>
      主练 {{ names(x.primary_muscles) }}
      <span v-if="x.secondary_muscles.length"> · 辅助 {{ names(x.secondary_muscles) }}</span>
    </p>
    <p v-if="x.aliases.length">别名 {{ x.aliases.join('、') }}</p>
    <p class="steps">{{ x.steps }}</p>
    <p v-if="x.equipment?.length">可用器械 {{ x.equipment.map((o) => o.name).join('、') }}</p>
    <p class="source">资料来源 {{ x.source }}</p>
    <el-button plain type="primary" @click="choose(x)">查找替代动作</el-button>
    <el-form v-if="selected?.id === x.id" label-position="top" @submit.prevent="search">
      <el-form-item label="训练部位">
        <el-select v-model="limits.muscle">
          <el-option
            v-for="code in x.primary_muscles"
            :key="code"
            :value="code"
            :label="names([code])"
          />
        </el-select>
      </el-form-item>
      <el-form-item label="可用器械">
        <el-select v-model="limits.equipment_ids" multiple placeholder="留空只看徒手">
          <el-option v-for="o in options" :key="o.id" :label="o.name" :value="o.id" />
        </el-select>
      </el-form-item>
      <el-form-item label="避开肌群（含次要肌群）">
        <el-select v-model="limits.avoid_muscles" multiple>
          <el-option v-for="m in data.muscles" :key="m.code" :label="m.name" :value="m.code" />
        </el-select>
      </el-form-item>
      <el-form-item label="排除动作">
        <el-select v-model="limits.exclude_exercise_ids" multiple>
          <el-option v-for="a in data.items" :key="a.id" :value="a.id" :label="a.name" />
        </el-select>
      </el-form-item>
      <el-button type="primary" native-type="submit" :loading="loading">
        {{ error ? '重试' : '查询候选' }}
      </el-button>
    </el-form>
    <div v-if="selected?.id === x.id" aria-live="polite">
      <p>{{ error || result?.reason }}</p>
      <p v-for="item in result?.items" :key="item.exercise.id">
        <strong>{{ item.exercise.name }}</strong> · {{ item.reason }} {{ item.exercise.steps }}
      </p>
    </div>
  </article>
</template>
<style scoped>
article {
  padding: 16px 20px;
  margin: 12px 0;
  border: 1px solid #e1e7ee;
  border-radius: 12px;
  background: white;
  overflow-wrap: anywhere;
}
h3 {
  margin-top: 0;
}
.source {
  font-size: 13px;
  color: #606266;
}
.steps {
  white-space: pre-line;
}
form {
  margin-top: 16px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 18px;
}
@media (max-width: 650px) {
  form {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
