<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import type { Exercise } from '@/types/equipment'
import type { Change } from '@/types/workout'
const props = defineProps<{ catalog: Exercise[]; busy: boolean; count: number }>()
const emit = defineEmits<{ change: [command: Change] }>()
const selected = ref<number>()
const name = ref('')
const rest = ref(60)
const device = ref<number>()
const exercise = computed(() => props.catalog.find((x) => x.id === selected.value))
watch(selected, () => {
  device.value = undefined
})
watch(
  () => props.count,
  () => {
    name.value = ''
    selected.value = undefined
  },
)
function add() {
  if (props.busy) return
  emit('change', {
    action: 'add_move',
    name: exercise.value ? undefined : name.value.trim(),
    exercise_id: exercise.value?.id,
    equipment_id: device.value,
    rest_seconds: rest.value,
  })
}
</script>
<template>
  <el-card shadow="never">
    <h3>添加本次动作</h3>
    <form @submit.prevent="add">
      <el-select
        v-model="selected"
        style="width: 215px"
        filterable
        clearable
        placeholder="选择标准动作（可选）"
      >
        <el-option v-for="x in catalog" :key="x.id" :label="x.name" :value="x.id" />
      </el-select>
      <el-input
        v-if="!exercise"
        v-model="name"
        style="width: 190px"
        maxlength="100"
        placeholder="或输入自定义动作名"
      />
      <el-select
        v-else-if="exercise.equipment?.length"
        v-model="device"
        style="width: 180px"
        clearable
        :placeholder="exercise.bodyweight ? '留空徒手' : '请选择器械'"
      >
        <el-option v-for="x in exercise.equipment" :key="x.id" :label="x.name" :value="x.id" />
      </el-select>
      <label>休息（秒） <el-input-number v-model="rest" :min="0" :max="600" :precision="0" /></label>
      <el-button
        native-type="submit"
        type="primary"
        plain
        :disabled="
          busy || rest == null || (exercise ? !exercise.bodyweight && !device : !name.trim())
        "
      >
        添加动作
      </el-button>
    </form>
  </el-card>
</template>
<style scoped>
h3 {
  margin: 0 0 14px;
}
form {
  display: flex;
  gap: 14px;
  align-items: center;
  flex-wrap: wrap;
  font-size: 14px;
}
</style>
