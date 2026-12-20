<script setup lang="ts">
import { reactive, ref } from 'vue'

import { ElMessage } from 'element-plus'

import { createCondition, updateCondition } from '@/api/profile'
import { toApiError } from '@/api/errors'
import type { Condition, ConditionPayload, ConditionStatus } from '@/types/profile'

const props = defineProps<{
  conditions: Condition[]
}>()

const emit = defineEmits<{ changed: [] }>()

const dialogVisible = ref(false)
const submitting = ref(false)
const editingId = ref<number | null>(null)
const form = reactive({
  body_part: '',
  description: '',
  status: 'active' as ConditionStatus,
  restrictedText: '',
  doctor_advice_summary: '',
})

function openCreate(): void {
  editingId.value = null
  form.body_part = ''
  form.description = ''
  form.status = 'active'
  form.restrictedText = ''
  form.doctor_advice_summary = ''
  dialogVisible.value = true
}

function openEdit(condition: Condition): void {
  editingId.value = condition.id
  form.body_part = condition.body_part
  form.description = condition.description
  form.status = condition.status
  form.restrictedText = condition.restricted_movements.join('，')
  form.doctor_advice_summary = condition.doctor_advice_summary ?? ''
  dialogVisible.value = true
}

function buildPayload(): ConditionPayload {
  return {
    body_part: form.body_part.trim(),
    description: form.description.trim(),
    status: form.status,
    restricted_movements: form.restrictedText
      .split(/[，,]/)
      .map((item) => item.trim())
      .filter((item) => item.length > 0),
    doctor_advice_summary: form.doctor_advice_summary.trim() || null,
  }
}

async function submit(): Promise<void> {
  if (!form.body_part.trim() || !form.description.trim()) {
    ElMessage.warning('请填写伤病部位和描述')
    return
  }
  if (submitting.value) {
    return
  }
  submitting.value = true
  try {
    const payload = buildPayload()
    if (editingId.value === null) {
      await createCondition(payload)
      ElMessage.success('伤病记录已添加')
    } else {
      await updateCondition(editingId.value, payload)
      ElMessage.success('伤病记录已更新')
    }
    dialogVisible.value = false
    emit('changed')
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="conditions">
    <div class="conditions__header">
      <div>
        <h3>伤病与限制</h3>
        <p>未确认伤病与“已确认无伤病”是不同状态，请如实填写。</p>
      </div>
      <el-button type="primary" plain @click="openCreate">添加伤病</el-button>
    </div>

    <div v-if="props.conditions.length === 0" class="conditions__empty">
      还没有伤病记录。若确认无伤病或医生限制，请在档案中标记“确认无伤病”。
    </div>
    <div v-else class="conditions__list">
      <div v-for="condition in props.conditions" :key="condition.id" class="condition-item">
        <div class="condition-item__head">
          <strong>{{ condition.body_part }}</strong>
          <el-tag :type="condition.status === 'active' ? 'danger' : 'info'" size="small">
            {{ condition.status === 'active' ? '活跃' : '已恢复' }}
          </el-tag>
          <el-button text type="primary" size="small" @click="openEdit(condition)">编辑</el-button>
        </div>
        <p class="condition-item__desc">{{ condition.description }}</p>
        <div v-if="condition.restricted_movements.length > 0" class="condition-item__tags">
          <span>限制动作：</span>
          <el-tag
            v-for="movement in condition.restricted_movements"
            :key="movement"
            size="small"
            type="warning"
          >
            {{ movement }}
          </el-tag>
        </div>
        <p v-if="condition.doctor_advice_summary" class="condition-item__advice">
          医生建议：{{ condition.doctor_advice_summary }}
        </p>
      </div>
    </div>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? '添加伤病记录' : '编辑伤病记录'"
      width="520px"
    >
      <el-form label-position="top">
        <el-form-item label="部位" required>
          <el-input v-model="form.body_part" maxlength="64" placeholder="例如：左膝" />
        </el-form-item>
        <el-form-item label="描述" required>
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="2"
            maxlength="500"
            placeholder="例如：深蹲时疼痛，已持续两周"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="form.status">
            <el-option label="活跃" value="active" />
            <el-option label="已恢复" value="recovered" />
          </el-select>
        </el-form-item>
        <el-form-item label="限制动作关键词">
          <el-input v-model="form.restrictedText" placeholder="用逗号分隔，例如：深蹲，硬拉" />
        </el-form-item>
        <el-form-item label="医生建议摘要">
          <el-input
            v-model="form.doctor_advice_summary"
            type="textarea"
            :rows="2"
            maxlength="1000"
            placeholder="可选"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.conditions__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.conditions__header h3 {
  margin: 0 0 4px;
  font-size: 17px;
}

.conditions__header p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.conditions__empty {
  margin-top: 16px;
  padding: 20px;
  color: var(--lf-muted);
  text-align: center;
  background: #fafbfd;
  border-radius: 10px;
}

.conditions__list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 16px;
}

.condition-item {
  padding: 14px 16px;
  border: 1px solid #ebeef5;
  border-radius: 10px;
}

.condition-item__head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.condition-item__head .el-button {
  margin-left: auto;
}

.condition-item__desc {
  margin: 8px 0;
  color: #606266;
}

.condition-item__tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  color: var(--lf-muted);
  font-size: 13px;
}

.condition-item__advice {
  margin: 8px 0 0;
  color: var(--lf-muted);
  font-size: 13px;
}
.conditions__header,.condition-item__head {flex-wrap:wrap}
</style>