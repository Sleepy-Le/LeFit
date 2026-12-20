<script setup lang="ts">
import { computed } from 'vue'

import type { RiskCheckStructured, RiskLevel } from '@/types/trainingPlan'

const props = defineProps<{ risk: RiskCheckStructured }>()

const levels: Record<RiskLevel, { label: string; type: 'success' | 'warning' | 'danger' }> = {
  low: { label: '低风险', type: 'success' },
  medium: { label: '中风险', type: 'warning' },
  high: { label: '高风险', type: 'danger' },
  contraindicated: { label: '禁忌', type: 'danger' },
}

const level = computed(() => levels[props.risk.level])
</script>

<template>
  <el-card class="risk-card" shadow="never">
    <div class="risk-card__header">
      <h3>风险校验</h3>
      <el-tag :type="level.type">{{ level.label }}</el-tag>
    </div>

    <section>
      <h4>原因</h4>
      <ul>
        <li v-for="(reason, index) in risk.reasons" :key="index">{{ reason.text }}</li>
      </ul>
    </section>

    <section v-if="risk.alternatives.length">
      <h4>可替代动作</h4>
      <ul>
        <li v-for="item in risk.alternatives" :key="item.name">
          <strong>{{ item.name }}</strong>：{{ item.reason }}
        </li>
      </ul>
    </section>

    <section v-if="risk.sources.length">
      <h4>来源</h4>
      <ul>
        <li v-for="(source, index) in risk.sources" :key="index">
          <template v-if="source.kind === 'rule'">
            规则 {{ source.rule_id }}（{{ source.rule_version }}）
          </template>
          <template v-else>
            {{ source.title }} · {{ source.section_path }}（{{ source.chunk_id }}）
          </template>
        </li>
      </ul>
    </section>

    <el-alert
      v-if="risk.see_doctor"
      type="warning"
      :closable="false"
      show-icon
      title="建议停止相关动作并就医，由医生评估后再决定训练安排。"
    />
    <p v-if="risk.rule_version" class="risk-card__meta">禁忌规则版本：{{ risk.rule_version }}</p>
  </el-card>
</template>

<style scoped>
.risk-card {
  margin-top: 10px;
  border-color: #f3d6b3;
  background: #fffdf8;
}

.risk-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.risk-card h3 {
  margin: 0;
  font-size: 18px;
}

.risk-card section {
  margin-top: 12px;
}

.risk-card h4 {
  margin: 0 0 6px;
  font-size: 14px;
}

.risk-card ul {
  margin: 0;
  padding-left: 20px;
  color: #606266;
  line-height: 1.8;
}

.risk-card__meta {
  margin: 12px 0 0;
  color: #909399;
  font-size: 12px;
}
</style>