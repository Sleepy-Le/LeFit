<script setup lang="ts">
import { ref } from 'vue'
import { saveEntry } from '@/api/checkin'
import { toApiError } from '@/api/errors'
import type { Checkin, EntryItem, MealType } from '@/types/checkin'
import { meals, shanghaiTime, requestKey } from './nutrition'
const props = defineProps<{ date: string; record?: Checkin }>()
const emit = defineEmits<{ close: []; saved: [record: Checkin] }>()
const meal = ref<MealType>(props.record?.meal ?? 'lunch')
const time = ref(
  props.record ? shanghaiTime('', new Date(props.record.occurred_at)) : shanghaiTime(props.date),
)
const ranges = [
  ['热量 (kcal)', 'calories_min', 'calories_max'],
  ['蛋白质 (g)', 'protein_g_min', 'protein_g_max'],
  ['碳水 (g)', 'carbs_g_min', 'carbs_g_max'],
  ['脂肪 (g)', 'fat_g_min', 'fat_g_max'],
] as const
const empty = {
  calories_min: null,
  calories_max: null,
  protein_g_min: null,
  protein_g_max: null,
  carbs_g_min: null,
  carbs_g_max: null,
  fat_g_min: null,
  fat_g_max: null,
}
const items = ref<EntryItem[]>(
  props.record?.items.map((i) => {
    const copy: EntryItem = {
      ...empty,
      id: i.id,
      name: i.name,
      category: i.category,
      portion_value: i.portion_value,
      portion_unit: i.portion_unit,
    }
    for (const [, a, b] of ranges) {
      copy[a] = i[a]
      copy[b] = i[b]
    }
    return copy
  }) ?? [{ ...empty, id: 0, name: '', category: 'food', portion_value: null, portion_unit: 'g' }],
)
const saving = ref(false),
  error = ref('')
const key = requestKey()
function resetNutrition(item: EntryItem) {
  if (props.record) Object.assign(item, empty)
}
async function save() {
  if (saving.value) return
  error.value = ''
  for (const i of items.value) {
    if (!i.name.trim() || !time.value) {
      error.value = '请填写名称和发生时间'
      return
    }
    if (i.category === 'non_food') continue
    if (!i.portion_value || !i.portion_unit?.trim()) {
      error.value = '请填写份量和单位'
      return
    }
    for (const [label, a, b] of ranges) {
      const lo = i[a],
        hi = i[b]
      if (lo == null && hi == null && a !== 'calories_min') continue
      if (lo == null || hi == null || lo > hi) {
        error.value = label + ' 需要完整且按从小到大排列的区间'
        return
      }
    }
  }
  const body = { meal: meal.value, occurred_at: time.value + ':00+08:00', items: items.value }
  saving.value = true
  try {
    const result = await saveEntry({ ...body, request_id: key(body) }, props.record?.id)
    emit('saved', result)
  } catch (e) {
    const err = toApiError(e)
    error.value = err.fields[0]?.message || err.message
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <el-dialog
    :model-value="true"
    width="680px"
    class="day-dialog"
    :title="record ? '更正打卡' : '手动录入'"
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @close="emit('close')"
  >
    <p>请填写整份食物的营养值。热量必填，单一数值请在两栏填相同数字。未知的宏量营养素留空。</p>
    <p v-if="record">更改名称、份量、单位或类别后请重新填写营养值。原图和贴纸排版保留。</p>
    <fieldset :disabled="saving">
      <div class="line">
        <label>餐次<select v-model="meal">
          <option v-for="(label, k) in meals" :key="k" :value="k">{{ label }}</option>
        </select></label>
        <label>发生时间（上海）<input v-model="time" type="datetime-local"></label>
      </div>
      <section v-for="item in items" :key="item.id">
        <div class="line">
          <label>名称<input v-model="item.name" maxlength="100" @input="resetNutrition(item)"></label>
          <label>份量<el-input-number
            v-model="item.portion_value"
            :min="0.01"
            :max="999999.99"
            :precision="2"
            :controls="false"
            aria-label="份量"
            :disabled="saving"
            @change="resetNutrition(item)"
          /></label>
          <label>单位<input v-model="item.portion_unit" maxlength="32" @input="resetNutrition(item)"></label>
          <label v-if="record?.original_file_id">类别<select v-model="item.category" @change="resetNutrition(item)">
            <option value="food">食物</option>
            <option value="non_food">非食物</option>
          </select></label>
        </div>
        <div v-if="item.category === 'food'" class="grid">
          <div v-for="[label, a, b] in ranges" :key="a">
            <div>{{ label }}</div>
            <el-input-number
              v-model="item[a]"
              :aria-label="label + '下限'"
              :controls="false"
              :min="0"
              :precision="a === 'calories_min' ? 0 : 1"
              :disabled="saving"
              placeholder="下限"
            />
            至
            <el-input-number
              v-model="item[b]"
              :aria-label="label + '上限'"
              :controls="false"
              :min="0"
              :precision="a === 'calories_min' ? 0 : 1"
              :disabled="saving"
              placeholder="上限"
            />
          </div>
        </div>
        <p v-else>生活照，不计入营养。</p>
      </section>
    </fieldset>
    <template #footer>
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
      <el-button :disabled="saving" @click="emit('close')">取消</el-button><el-button type="primary" :loading="saving" @click="save">确认保存</el-button>
    </template>
  </el-dialog>
</template>
<style scoped>
fieldset {
  border: 0;
  padding: 0;
}
p {
  line-height: 1.6;
  color: #606266;
}
.line {
  display: flex;
  gap: 14px;
  margin: 16px 0;
}
label {
  display: grid;
  gap: 6px;
  min-width: 0;
}
input,
select {
  min-width: 0;
  height: 44px;
  padding: 0 10px;
  border: 1px solid #dcdfe6;
  border-radius: 4px;
  color: #303133;
}
.grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
  background: var(--lf-tint);
  padding: 14px;
  border-radius: 8px;
  line-height: 2;
}
.el-input-number {
  width: 110px;
  max-width: 100%;
}
@media (max-width: 700px) {
  fieldset {
    min-width: 0;
  }
  .grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .grid .el-input-number {
    width: calc(50% - 20px);
  }
  .line {
    flex-wrap: wrap;
  }
  .line label {
    flex: 1 1 96px;
  }
  .line label:first-child,
  .line label:has(input[type='datetime-local']) {
    flex-basis: 100%;
  }
  .line .el-input-number {
    width: 100%;
  }
  input,
  select {
    height: 44px;
    font-size: 1rem;
    width: 100%;
  }
}
</style>
