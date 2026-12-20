<script setup lang="ts">
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { computed } from 'vue'

import type { DailySummary } from '@/types/checkin'

const props = defineProps<{ summary: DailySummary }>()

const targetOrigin = computed(() =>
  props.summary.target_origin === 'user_corrected' ? 'revised_ai' : props.summary.target_origin,
)
const calorieText = computed(() =>
  props.summary.nutrition_status === 'unavailable'
    ? '营养汇总暂不可用'
    : props.summary.nutrition_status === 'empty'
      ? '暂无记录'
      : props.summary.nutrition_status === 'photo_only'
        ? '仅生活照，暂无饮食记录'
        : !props.summary.calories_known ||
            props.summary.total_calories_min == null ||
            props.summary.total_calories_max == null
          ? '热量记录不完整'
          : `${props.summary.total_calories_min}–${props.summary.total_calories_max} kcal`,
)
const targetText = computed(() =>
  props.summary.calorie_target_kcal === null
    ? '未设置目标'
    : `目标 ${props.summary.calorie_target_kcal} kcal`,
)
const deltaText = computed(() => {
  const delta = props.summary.calorie_delta_kcal
  if (delta === null) {
    return '暂无摄入对比'
  }
  return delta <= 0 ? `距目标还差 ${Math.abs(delta)} kcal` : `超出目标 ${delta} kcal`
})
</script>

<template>
  <el-card shadow="never" class="summary">
    <div class="summary__main">
      <span class="summary__label">当日摄入 · 规则统计</span>
      <strong>{{ calorieText }}</strong>
      <ContentOrigin
        v-if="canUse('health') && summary.target_message_id"
        :origin="targetOrigin"
        :code="summary.target_message_id"
      />
      <span
        v-if="canUse('health')"
        class="summary__hint"
        :data-origin="targetOrigin"
        :data-ai-ref="summary.target_message_id"
      >{{
        summary.calorie_target_kcal === null ? targetText : `${targetText} · ${deltaText}`
      }}</span>
    </div>
    <div class="summary__metrics">
      <div>
        <span>蛋白</span>
        <strong v-if="summary.protein_g_min != null && summary.protein_g_max != null">{{ summary.protein_g_min }}–{{ summary.protein_g_max }} g</strong><strong v-else>—</strong>
      </div>
      <div>
        <span>碳水</span>
        <strong v-if="summary.carbs_g_min != null && summary.carbs_g_max != null">{{ summary.carbs_g_min }}–{{ summary.carbs_g_max }} g</strong><strong v-else>—</strong>
      </div>
      <div>
        <span>脂肪</span>
        <strong v-if="summary.fat_g_min != null && summary.fat_g_max != null">{{ summary.fat_g_min }}–{{ summary.fat_g_max }} g</strong><strong v-else>—</strong>
      </div>
      <div>
        <span>连续打卡</span>
        <strong>{{ summary.streak_days }} 天</strong>
      </div>
    </div>
    <p v-if="summary.nutrition_status === 'partial'">营养记录不完整，缺失的项目以「—」显示。</p>
    <p class="summary__foot">
      {{ summary.checkin_count }} 次记录 · {{ summary.sticker_count }} 张贴纸 ·
      {{ summary.non_food_count }} 个非食物物品不计热量
    </p>
  </el-card>
</template>

<style scoped>
.summary__main {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.summary__label {
  color: var(--lf-muted);
  font-size: 13px;
}

.summary__main strong {
  font-size: 26px;
  color: var(--lf-pine);
}

.summary__hint,
.summary__foot {
  color: var(--lf-muted);
  font-size: 12px;
}

.summary__metrics {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 10px;
  margin-top: 14px;
}

.summary__metrics div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  background: #ffffffc2;
  border-radius: 8px;
}

.summary__metrics span {
  color: var(--lf-muted);
  font-size: 12px;
}

.summary__metrics strong {
  font-size: 14px;
}

.summary__foot {
  margin: 12px 0 0;
}
</style>
