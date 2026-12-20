<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { listCategories } from '@/api/equipment'
import type { EquipmentCategory } from '@/types/equipment'
import type { DailyInput, DailyView } from '@/types/daily'

const props = defineProps<{ data: DailyView; saving: boolean }>()
const emit = defineEmits<{ save: [value: DailyInput]; cancel: [] }>()
const a = props.data.survey
const sleep = ref(a.sleep_hours?.toString() ?? '')
const minutes = ref(a.available_minutes?.toString() ?? '')
const fatigue = ref(a.fatigue)
const discomfort = ref(a.discomfort)
const complete = ref(a.diet_complete)
const areas = ref([...(a.soreness ?? [])])
const equipment = ref([...(a.equipment_category_ids ?? [])])
const soreMode = ref(a.soreness === null ? 'unknown' : a.soreness.length ? 'some' : 'none')
const equipmentMode = ref(
  a.equipment_category_ids === null ? 'unknown' : a.equipment_category_ids.length ? 'some' : 'none',
)
const parts = ['肩', '手臂', '胸', '背', '腰', '髋', '大腿', '膝', '小腿', '足踝', '其他']
const categories = ref<EquipmentCategory[]>([])
const failed = ref(false)
const loading = ref(false)
const invalid = computed(() => {
  if (soreMode.value === 'some' && !areas.value.length) return '请选择酸痛部位。'
  if (equipmentMode.value === 'some') {
    if (!equipment.value.length || equipment.value.length > 50) return '请选择 1–50 个器械分类。'
    if (loading.value || failed.value) return '请等待器械分类加载或重试。'
    if (equipment.value.some((id) => !categories.value.some((c) => c.id === id)))
      return '已选分类中有失效项，请清除后重新选择。'
  }
  return ''
})
async function load() {
  loading.value = true
  failed.value = false
  try {
    categories.value = await listCategories()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
function submit() {
  if (invalid.value) return
  emit('save', {
    sleep_hours: sleep.value === '' ? null : Number(sleep.value),
    available_minutes: minutes.value === '' ? null : Number(minutes.value),
    fatigue: fatigue.value,
    discomfort: discomfort.value,
    diet_complete: complete.value,
    soreness: soreMode.value === 'unknown' ? null : soreMode.value === 'none' ? [] : areas.value,
    equipment_category_ids:
      equipmentMode.value === 'unknown'
        ? null
        : equipmentMode.value === 'none'
          ? []
          : equipment.value,
    version: a.version,
    food_version: a.food_version,
  })
}
</script>
<template>
  <form @submit.prevent="submit">
    <fieldset :disabled="saving">
      <legend>{{ data.date }} · 手动记录</legend>
      <p>所有项目均可跳过。时间和器械只用于这一天，不改档案、伤病记录或训练计划。</p>
      <div class="fields">
        <label>昨晚睡眠（0–24 小时，半小时一档）
          <input v-model="sleep" type="number" min="0" max="24" step="0.5" placeholder="未填写"></label>
        <label>疲劳程度（0–3）
          <select v-model="fatigue">
            <option :value="null">未填写</option>
            <option :value="0">0 · 不疲劳</option>
            <option :value="1">1 · 轻微，不影响训练</option>
            <option :value="2">2 · 明显，想减少训练</option>
            <option :value="3">3 · 很疲劳，想休息</option>
          </select></label>
        <label>明显不适（与局部酸痛分开记录）
          <select v-model="discomfort">
            <option :value="null">未确认</option>
            <option :value="true">有明显不适</option>
            <option :value="false">没有明显不适</option>
          </select></label>
        <label>本次可用时间（0–600 分钟）
          <input v-model="minutes" type="number" min="0" max="600" step="1" placeholder="未填写"></label>
        <div>
          <label>局部酸痛
            <select v-model="soreMode">
              <option value="unknown">未填写</option>
              <option value="none">无酸痛</option>
              <option value="some">有酸痛，选择部位</option>
            </select></label>
          <div v-if="soreMode === 'some'" class="choices">
            <label v-for="part in parts" :key="part"><input v-model="areas" type="checkbox" :value="part">{{ part }}</label>
          </div>
        </div>
        <div>
          <label>本次可用器械 / 场地
            <select v-model="equipmentMode">
              <option value="unknown">未填写</option>
              <option value="none">无器械可用</option>
              <option value="some">选择可用分类（最多 50 项）</option>
            </select></label>
          <template v-if="equipmentMode === 'some'">
            <span v-if="loading">正在加载分类…</span>
            <el-button v-else-if="failed" @click="load">分类加载失败，重试</el-button>
            <p v-else-if="!categories.length">暂无已发布器械分类。</p>
            <div v-else class="choices">
              <label v-for="c in categories" :key="c.id"><input v-model="equipment" type="checkbox" :value="c.id">{{ c.name }}</label>
            </div>
            <el-button v-if="equipment.length" text @click="equipment = []">清除已选分类</el-button>
          </template>
        </div>
      </div>
      <label>当日饮食记录（已记 {{ data.day.nutrition.entries }} 条食物打卡）
        <select v-model="complete" :disabled="!data.day.nutrition.available">
          <option :value="null">未声明，完整性未知</option>
          <option :value="false">仅记了部分饮食</option>
          <option :value="true">我已记全当天饮食</option>
        </select></label>
      <p>
        {{
          data.day.nutrition.available
            ? '食物记录变动后，请重新核对完整性。'
            : '添加食物记录后可声明完整性，生活照不计入。'
        }}
      </p>
      <p v-if="invalid" role="alert">{{ invalid }}</p>
      <el-button type="primary" native-type="submit" :loading="saving" :disabled="!!invalid">
        保存状态
      </el-button>
      <el-button :disabled="saving" @click="emit('cancel')">跳过本次填写</el-button>
    </fieldset>
  </form>
</template>
<style scoped>
fieldset {
  border: 1px solid #ccd9ef;
  background: #f7faff;
  border-radius: 10px;
  padding: 14px 20px;
  margin: 14px 0;
}
legend {
  font-weight: 600;
  color: #2455ad;
}
.fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px 28px;
  margin-bottom: 16px;
}
label {
  display: block;
  font-size: 14px;
  color: #34445c;
}
select,
input[type='number'] {
  display: block;
  box-sizing: border-box;
  width: 100%;
  border-radius: 6px;
  border: 1px solid #becbe1;
  background: white;
  padding: 8px 10px;
  margin-top: 6px;
  font: inherit;
  color: inherit;
}
.choices {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 10px;
}
p {
  font-size: 13px;
  color: #536683;
  margin: 4px 0 14px;
}
[role='alert'] {
  color: #a03726;
}
</style>
