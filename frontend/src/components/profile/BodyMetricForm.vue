<script setup lang="ts">
import { ref } from 'vue'

import { ElMessage } from 'element-plus'

import { toApiError } from '@/api/errors'
import { createBodyMetric } from '@/api/profile'

const emit = defineEmits<{ saved: [] }>()

const weight = ref<number | undefined>()
const bodyFat = ref<number | undefined>()
const submitting = ref(false)

async function submit(): Promise<void> {
  if (submitting.value) {
    return
  }
  if (weight.value === undefined && bodyFat.value === undefined) {
    ElMessage.warning('请至少填写体重或体脂率')
    return
  }
  submitting.value = true
  try {
    await createBodyMetric({
      weight_kg: weight.value ?? null,
      body_fat_pct: bodyFat.value ?? null,
    })
    ElMessage.success('指标已记录')
    weight.value = undefined
    bodyFat.value = undefined
    emit('saved')
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="metric-form">
    <div class="metric-form__fields">
      <label>
        <span>体重（kg）</span>
        <el-input-number v-model="weight" :min="21" :max="499" :precision="1" :step="0.1" />
      </label>
      <label>
        <span>体脂率（%）</span>
        <el-input-number v-model="bodyFat" :min="1" :max="99" :precision="1" :step="0.1" />
      </label>
      <el-button type="primary" :loading="submitting" @click="submit">记录指标</el-button>
    </div>
    <p class="metric-form__hint">测量时间默认为当前时间；体重和体脂至少填写一项。</p>
  </div>
</template>

<style scoped>
.metric-form__fields {
  display: flex;
  align-items: flex-end;
  gap: 16px;
  flex-wrap: wrap;
}

.metric-form__fields label {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: #606266;
  font-size: 13px;
}

.metric-form__hint {
  margin: 10px 0 0;
  color: #909399;
  font-size: 12px;
}
</style>