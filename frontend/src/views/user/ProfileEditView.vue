<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { useUnsavedWarning } from '@/composables/useUnsavedWarning'
import { onUnmounted, onMounted, reactive, ref } from 'vue'

import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { onBeforeRouteLeave, useRouter } from 'vue-router'

import { listCategories } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import { getProfile, saveProfile } from '@/api/profile'
import type { EquipmentCategory } from '@/types/equipment'
import type { ExperienceLevel, FitnessGoal, Gender, ProfilePayload } from '@/types/profile'

interface FormState {
  gender?: Gender
  birth_year?: number
  height_cm?: number
  current_weight_kg?: number
  body_fat_pct?: number
  target_weight_kg?: number
  experience_level?: ExperienceLevel
  goal?: FitnessGoal
  weekly_training_days?: number
  session_duration_min?: number
  available_equipment: number[]
  daily_calorie_target_kcal?: number
  daily_protein_target_g?: number
  sticker_style: 'pixel' | 'cutout'
}

const router = useRouter()
const formRef = ref<FormInstance>()
const loading = ref(true)
const errorMessage = ref('')
const snapshot = ref('')
const existing = ref(false)
const targetOrigin = ref('')
const targetReference = ref('')
function dirty() {
  return !!snapshot.value && snapshot.value !== JSON.stringify(form)
}
useUnsavedWarning(dirty)
onBeforeRouteLeave(
  (to) => to.name === 'login' || !dirty() || window.confirm('档案尚未保存，确定放弃修改？'),
)
const submitting = ref(false)
const categories = ref<EquipmentCategory[]>([])
const fieldErrors = reactive<Record<string, string>>({})

const form = reactive<FormState>({
  body_fat_pct: undefined,
  target_weight_kg: undefined,
  available_equipment: [],
  daily_calorie_target_kcal: undefined,
  daily_protein_target_g: undefined,
  sticker_style: 'pixel',
})

const rules: FormRules = {
  gender: [{ required: true, message: '请选择性别', trigger: 'change' }],
  birth_year: [{ required: true, message: '请填写出生年份', trigger: 'blur' }],
  height_cm: [{ required: true, message: '请填写身高', trigger: 'blur' }],
  current_weight_kg: [{ required: true, message: '请填写当前体重', trigger: 'blur' }],
  experience_level: [{ required: true, message: '请选择经验等级', trigger: 'change' }],
  goal: [{ required: true, message: '请选择目标', trigger: 'change' }],
  weekly_training_days: [{ required: true, message: '请填写每周训练天数', trigger: 'blur' }],
  session_duration_min: [{ required: true, message: '请填写单次训练时长', trigger: 'blur' }],
}

function clearFieldError(field: string): void {
  delete fieldErrors[field]
}

function buildPayload(): ProfilePayload {
  return {
    gender: form.gender!,
    birth_year: form.birth_year!,
    height_cm: form.height_cm!,
    current_weight_kg: form.current_weight_kg!,
    body_fat_pct: form.body_fat_pct ?? null,
    target_weight_kg: form.target_weight_kg ?? null,
    experience_level: form.experience_level!,
    goal: form.goal!,
    weekly_training_days: form.weekly_training_days!,
    session_duration_min: form.session_duration_min!,
    available_equipment: form.available_equipment,
    daily_calorie_target_kcal: form.daily_calorie_target_kcal ?? null,
    daily_protein_target_g: form.daily_protein_target_g ?? null,
    sticker_style: form.sticker_style,
  }
}

async function load(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const [profileData, categoryList] = await Promise.all([getProfile(), listCategories()])
    categories.value = categoryList
    const profile = profileData.profile
    existing.value = !!profile
    if (profile) {
      targetOrigin.value =
        profile.target_origin === 'user_corrected' ? 'revised_ai' : (profile.target_origin ?? '')
      targetReference.value = profile.target_message_id ?? ''
      form.sticker_style = profile.sticker_style
      form.gender = profile.gender
      form.birth_year = profile.birth_year
      form.height_cm = profile.height_cm
      form.current_weight_kg = profile.current_weight_kg
      form.body_fat_pct = profile.body_fat_pct ?? undefined
      form.target_weight_kg = profile.target_weight_kg ?? undefined
      form.experience_level = profile.experience_level
      form.goal = profile.goal
      form.weekly_training_days = profile.weekly_training_days
      form.session_duration_min = profile.session_duration_min
      form.available_equipment = [...profile.available_equipment]
      form.daily_calorie_target_kcal = profile.daily_calorie_target_kcal ?? undefined
      form.daily_protein_target_g = profile.daily_protein_target_g ?? undefined
    }
    snapshot.value = JSON.stringify(form)
  } catch (error) {
    errorMessage.value = toApiError(error).message
  } finally {
    loading.value = false
  }
}

let active = true
onUnmounted(() => {
  active = false
})
async function submit(): Promise<void> {
  if (!formRef.value || submitting.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (valid !== true || !active || submitting.value) {
    return
  }
  submitting.value = true
  Object.keys(fieldErrors).forEach(clearFieldError)
  try {
    await saveProfile(buildPayload())
    if (!active) return
    snapshot.value = ''
    ElMessage.success({ message: '档案已保存', duration: 1600, offset: 90 })
    await router.replace({ name: 'profile' })
  } catch (error) {
    if (!active) return
    const apiError = toApiError(error)
    for (const field of apiError.fields) {
      if (field.field in form) {
        fieldErrors[field.field] = field.message
      }
    }
    ElMessage.error(apiError.message)
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="page profile-edit">
    <header class="profile-edit__header">
      <div>
        <h1>{{ loading ? '加载档案' : existing ? '编辑训练档案' : '填写训练档案' }}</h1>
        <p>目标、经验、训练频率和身体指标是后续计划与建议的基础。</p>
      </div>
    </header>

    <el-skeleton v-if="loading" :rows="8" animated />

    <div v-else-if="errorMessage" role="alert">
      {{ errorMessage }} <el-button @click="load">重试</el-button>
    </div>
    <el-form
      v-else
      ref="formRef"
      :model="form"
      :rules="rules"
      label-position="top"
      class="profile-form lf-panel"
      :disabled="submitting"
      @submit.prevent="submit"
    >
      <h2>身体资料</h2>
      <div class="form-grid">
        <el-form-item label="性别" prop="gender" :error="fieldErrors.gender">
          <el-select v-model="form.gender" @change="clearFieldError('gender')">
            <el-option label="男" value="male" />
            <el-option label="女" value="female" />
            <el-option label="其他" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item label="出生年份" prop="birth_year" :error="fieldErrors.birth_year">
          <el-input-number
            v-model="form.birth_year"
            :min="1900"
            :max="2100"
            :controls="false"
            @change="clearFieldError('birth_year')"
          />
        </el-form-item>
        <el-form-item label="身高（cm）" prop="height_cm" :error="fieldErrors.height_cm">
          <el-input-number
            v-model="form.height_cm"
            :min="51"
            :max="299"
            :precision="1"
            @change="clearFieldError('height_cm')"
          />
        </el-form-item>
        <el-form-item
          label="当前体重（kg）"
          prop="current_weight_kg"
          :error="fieldErrors.current_weight_kg"
        >
          <el-input-number
            v-model="form.current_weight_kg"
            :min="21"
            :max="499"
            :precision="1"
            :step="0.1"
            @change="clearFieldError('current_weight_kg')"
          />
        </el-form-item>
      </div>
      <h2>训练安排</h2>
      <div class="form-grid">
        <el-form-item
          label="经验等级"
          prop="experience_level"
          :error="fieldErrors.experience_level"
        >
          <el-select v-model="form.experience_level" @change="clearFieldError('experience_level')">
            <el-option label="新手" value="beginner" />
            <el-option label="进阶" value="intermediate" />
            <el-option label="高级" value="advanced" />
          </el-select>
        </el-form-item>
        <el-form-item label="训练目标" prop="goal" :error="fieldErrors.goal">
          <el-select v-model="form.goal" @change="clearFieldError('goal')">
            <el-option label="减脂" value="fat_loss" />
            <el-option label="增肌" value="muscle_gain" />
            <el-option label="维持" value="maintain" />
            <el-option label="耐力" value="endurance" />
          </el-select>
        </el-form-item>
        <el-form-item
          label="每周训练天数"
          prop="weekly_training_days"
          :error="fieldErrors.weekly_training_days"
        >
          <el-input-number
            v-model="form.weekly_training_days"
            :min="1"
            :max="7"
            @change="clearFieldError('weekly_training_days')"
          />
        </el-form-item>
        <el-form-item
          label="单次训练时长（分钟）"
          prop="session_duration_min"
          :error="fieldErrors.session_duration_min"
        >
          <el-input-number
            v-model="form.session_duration_min"
            :min="5"
            :max="600"
            @change="clearFieldError('session_duration_min')"
          />
        </el-form-item>
      </div>
      <details :open="existing">
        <summary>选填 · 身体目标、营养、贴纸与器械（可跳过）</summary>
        <div class="form-grid">
          <el-form-item label="体脂率（%）" prop="body_fat_pct" :error="fieldErrors.body_fat_pct">
            <el-input-number
              v-model="form.body_fat_pct"
              :min="1"
              :max="99"
              :precision="1"
              :step="0.1"
              @change="clearFieldError('body_fat_pct')"
            />
          </el-form-item>
          <el-form-item label="目标体重（kg）" prop="target_weight_kg">
            <el-input-number
              v-model="form.target_weight_kg"
              :min="21"
              :max="499"
              :precision="1"
              :step="0.1"
            />
          </el-form-item>
          <ContentOrigin v-if="targetReference" :origin="targetOrigin" :code="targetReference" />
          <el-form-item
            :data-ai-ref="targetReference"
            :data-origin="targetOrigin"
            label="每日热量目标（kcal）"
            prop="daily_calorie_target_kcal"
          >
            <el-input-number v-model="form.daily_calorie_target_kcal" :min="1" :max="19999" />
          </el-form-item>
          <el-form-item
            :data-ai-ref="targetReference"
            :data-origin="targetOrigin"
            label="每日蛋白目标（g）"
            prop="daily_protein_target_g"
          >
            <el-input-number v-model="form.daily_protein_target_g" :min="1" :max="1999" />
          </el-form-item>
          <el-form-item label="打卡贴纸风格" prop="sticker_style">
            <el-select v-model="form.sticker_style">
              <el-option value="pixel" label="像素风（默认）" />
              <el-option value="cutout" label="抠图风" />
            </el-select>
          </el-form-item>
        </div>

        <el-form-item label="可用器械 / 场地类型">
          <div v-if="categories.length === 0" class="empty-hint">
            管理员尚未发布器械分类，可先跳过，后续在档案中补填。
          </div>
          <el-checkbox-group v-else v-model="form.available_equipment">
            <el-checkbox v-for="category in categories" :key="category.id" :value="category.id">
              {{ category.name }}
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
      </details>
      <router-link v-if="!existing" to="/home">稍后建档，回到今日</router-link>
      <div class="profile-form__actions">
        <el-button @click="router.back()">取消</el-button>
        <el-button type="primary" native-type="submit" :loading="submitting">保存档案</el-button>
      </div>
    </el-form>
  </section>
</template>

<style scoped>
summary {
  cursor: pointer;
  color: var(--lf-action);
  margin: 16px 0;
}
.profile-edit {
  max-width: 900px;
}

.profile-edit__header {
  margin-bottom: 20px;
}

.profile-edit__header p {
  margin: 0;
}

.profile-form {
  --el-component-size: 44px;
}
.profile-form :deep(.el-input-number) {
  width: 100%;
}
.profile-form :deep(.el-select__wrapper) {
  min-height: 44px;
}
.profile-form :deep(.el-input-number__increase),
.profile-form :deep(.el-input-number__decrease) {
  width: 42px;
}
.profile-form :deep(.el-input-number .el-input__wrapper) {
  padding-inline: 44px;
}
.profile-form h2,
summary {
  font-size: 1.1rem;
  font-weight: 650;
  margin: 0 0 16px;
}
.profile-form h2:not(:first-child),
details {
  border-top: 1px solid var(--lf-line);
  padding-top: 18px;
  margin-top: 10px;
}
.profile-form summary {
  min-height: 44px;
  line-height: 44px;
}
.profile-edit h1 {
  font-size: var(--lf-title);
}
@media (min-width: 850px) {
  .profile-edit .form-grid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}
@media (max-width: 849px) {
  .profile-edit .form-grid {
    grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
  }
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 0 20px;
}

.empty-hint {
  color: var(--lf-muted);
  font-size: 13px;
}

.profile-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 8px;
}
</style>
