<script setup lang="ts">
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'

import type { TrainingPlanStructured } from '@/types/trainingPlan'

const props = defineProps<{
  plan: TrainingPlanStructured
  planId?: number | null
  adopted?: boolean
  adopting?: boolean
}>()

defineEmits<{ adopt: [planId: number] }>()

const title = computed(() => `${props.plan.cycle_weeks} 周 · ${props.plan.split_type}`)
</script>

<template>
  <el-card class="plan-card" shadow="never">
    <RiskNotice v-if="planId && !adopted" kind="plan" />
    <div class="plan-card__header">
      <div>
        <span class="plan-card__label">训练计划{{ adopted ? '' : '预览' }}</span>
        <h3>{{ title }}</h3>
      </div>
      <div v-if="adopted">
        <el-tag type="success" size="small">已采纳</el-tag>
        <router-link v-if="planId" :to="{ name: 'cycles', query: { plan: planId } }">
          加入周历
        </router-link>
        <router-link v-if="planId" :to="{ name: 'workout', query: { plan: planId } }">
          今日训练 →
        </router-link>
      </div>
      <router-link v-else-if="planId && !canUse('health')" to="/privacy">
        采纳前查看健康授权
      </router-link>
      <el-button
        v-else-if="planId"
        type="primary"
        size="small"
        :loading="adopting"
        @click="$emit('adopt', planId)"
      >
        采纳计划
      </el-button>
    </div>

    <div class="plan-days">
      <section v-for="day in plan.days" :key="day.day_index" class="plan-day">
        <h4>第 {{ day.day_index }} 天 · {{ day.focus }}</h4>
        <ul>
          <li v-for="exercise in day.exercises" :key="`${day.day_index}-${exercise.name}`">
            <strong>{{ exercise.name }}</strong>
            <span>{{ exercise.sets }} 组</span>
            <span v-if="exercise.reps">× {{ exercise.reps }}</span>
            <span v-if="exercise.duration_seconds">{{ exercise.duration_seconds }} 秒</span>
            <span>RPE {{ exercise.rpe }}</span>
            <span>休息 {{ exercise.rest_seconds }} 秒</span>
            <small v-if="exercise.replacement_reason">
              已替换 {{ exercise.replaced_from }}：{{ exercise.replacement_reason }}
            </small>
          </li>
        </ul>
      </section>
    </div>

    <div class="plan-card__section">
      <h4>进阶规则</h4>
      <p>{{ plan.progression }}</p>
    </div>
    <div v-if="plan.cautions.length" class="plan-card__section">
      <h4>注意事项</h4>
      <ul>
        <li v-for="item in plan.cautions" :key="item">{{ item }}</li>
      </ul>
    </div>
    <p v-if="plan.rule_version" class="plan-card__meta">禁忌规则版本：{{ plan.rule_version }}</p>
  </el-card>
</template>

<style scoped>
.plan-card {
  margin-top: 10px;
  border-color: var(--lf-line);
  background: var(--lf-bg);
}

.plan-card__header {
  flex-wrap: wrap;
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.plan-card__label {
  color: var(--lf-action);
  font-size: 12px;
}

.plan-card h3 {
  margin: 4px 0 0;
  font-size: 18px;
}

.plan-days {
  display: grid;
  gap: 12px;
  margin-top: 14px;
}

.plan-day {
  padding: 12px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 10px;
}

.plan-day h4,
.plan-card__section h4 {
  margin: 0 0 8px;
  font-size: 14px;
}

.plan-day ul,
.plan-card__section ul {
  margin: 0;
  padding-left: 18px;
  color: #606266;
  line-height: 1.8;
}

.plan-day li {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.plan-day small {
  flex-basis: 100%;
  color: #845016;
}

.plan-card__section {
  margin-top: 14px;
}

.plan-card__section p {
  margin: 0;
  color: #606266;
  line-height: 1.7;
}

.plan-card__meta {
  margin: 12px 0 0;
  color: #909399;
  font-size: 12px;
}
</style>
