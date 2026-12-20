<script setup lang="ts">
import { computed, ref } from 'vue'

import { ElMessage } from 'element-plus'

import { updateGoalTargets } from '@/api/profile'
import { toApiError } from '@/api/errors'

import type { NutritionStructured } from '@/types/checkin'

const props = defineProps<{ messageId?: string; nutrition: NutritionStructured }>()

const items = computed(() => props.nutrition.items.filter((item) => item.category === 'food'))
const nonFood = computed(() =>
  props.nutrition.items.filter((item) => item.category === 'non_food'),
)
const hasCalories = computed(
  () => props.nutrition.total_calories_max > 0 || items.value.length > 0,
)
const savingTargets = ref(false)

async function confirmTargets(): Promise<void> {
  if (!props.nutrition.plan) {
    return
  }
  savingTargets.value = true
  try {
    await updateGoalTargets({
      message_id: props.messageId,
      daily_calorie_target_kcal: props.nutrition.plan.daily_calories_target_kcal,
      daily_protein_target_g: props.nutrition.plan.daily_protein_target_g,
    })
    ElMessage.success('目标已写入训练档案')
  } catch (caught) {
    ElMessage.error(toApiError(caught).message)
  } finally {
    savingTargets.value = false
  }
}
</script>

<template>
  <el-card shadow="never" class="nutrition-card">
    <div class="nutrition-card__header">
      <h3>{{ nutrition.mode === 'food_analysis' ? '饮食识别' : '营养建议' }}</h3>
      <el-tag v-if="nutrition.mode === 'planning'" type="success" size="small">饮食规划</el-tag>
      <el-tag v-else-if="nutrition.mode === 'food_analysis'" type="warning" size="small">
        AI 估算
      </el-tag>
    </div>

    <div v-if="hasCalories" class="nutrition-card__total">
      <strong>
        {{ nutrition.total_calories_min }}–{{ nutrition.total_calories_max }} kcal
      </strong>
      <span>热量为估算区间，不代表精确值</span>
    </div>

    <ul v-if="items.length" class="nutrition-card__items">
      <li v-for="item in items" :key="item.item_key">
        <div>
          <strong>{{ item.name }}</strong>
          <span v-if="item.portion_value">
            {{ item.portion_value }}{{ item.portion_unit ?? '' }}
          </span>
        </div>
        <span>
          {{ item.calories_min ?? '—' }}–{{ item.calories_max ?? '—' }} kcal
        </span>
      </li>
    </ul>

    <p v-else-if="nutrition.mode === 'food_analysis'" class="nutrition-card__empty">图片中没有识别到食物。</p>

    <p v-if="nonFood.length" class="nutrition-card__hint">
      另有 {{ nonFood.length }} 个非食物物品仅作贴纸记录，不计入热量。
    </p>

    <div v-if="nutrition.assumptions.length" class="nutrition-card__assumptions">
      <span>估算假设：</span>
      <ul>
        <li v-for="(assumption, index) in nutrition.assumptions" :key="index">
          {{ assumption }}
        </li>
      </ul>
    </div>

    <div v-if="nutrition.plan" class="nutrition-card__plan">
      <h4>规划建议（确认后才会写入档案）</h4>
      <p>
        {{ nutrition.plan.formula }} · BMR {{ nutrition.plan.bmr_kcal }} · 活动系数
        {{ nutrition.plan.activity_factor }} · TDEE {{ nutrition.plan.tdee_kcal }}
      </p>
      <p>
        目标 {{ nutrition.plan.daily_calories_target_kcal }} kcal / 蛋白
        {{ nutrition.plan.daily_protein_target_g }} g
      </p>
      <ul>
        <li v-for="(meal, index) in nutrition.plan.meal_distribution" :key="index">
          {{ meal.meal }}：{{ meal.calories_kcal }} kcal，蛋白 {{ meal.protein_g }} g
        </li>
      </ul>
      <ul class="nutrition-card__calculation">
        <li v-for="(step, index) in nutrition.plan.calculation" :key="index">{{ step }}</li>
      </ul>
      <el-button size="small" type="primary" :loading="savingTargets" @click="confirmTargets">
        确认写入档案目标
      </el-button>
    </div>
  </el-card>
</template>

<style scoped>
.nutrition-card {
  margin-top: 8px;
}

.nutrition-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.nutrition-card__header h3,
.nutrition-card__plan h4 {
  margin: 0;
}

.nutrition-card__total {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-top: 10px;
}

.nutrition-card__total strong {
  font-size: 22px;
  color: #2f6bff;
}

.nutrition-card__total span,
.nutrition-card__hint,
.nutrition-card__empty {
  color: #909399;
  font-size: 12px;
}

.nutrition-card__items {
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
}

.nutrition-card__items li {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 0;
  border-bottom: 1px dashed #ebeef5;
}

.nutrition-card__items li div {
  display: flex;
  gap: 8px;
  align-items: baseline;
}

.nutrition-card__items li span {
  color: #606266;
  font-size: 13px;
}

.nutrition-card__assumptions,
.nutrition-card__plan {
  margin-top: 10px;
  color: #606266;
  font-size: 13px;
}

.nutrition-card__assumptions ul,
.nutrition-card__plan ul {
  margin: 4px 0 0;
  padding-left: 18px;
}

.nutrition-card__calculation {
  color: #909399;
}
</style>