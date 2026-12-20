<script setup lang="ts">
import type { Proposal } from '@/api/cycles'
defineProps<{ proposal: Proposal }>()
const sources: Record<string, string> = {
  daily_states: '每日问卷',
  training_cycles: '周期计划',
  equipment_exercises: '已发布动作库',
  workouts: '已结束训练',
  workout_sets: '逐组记录',
  calendar: '本人操作',
}
const state = { pending: '待训练', rest: '休息', skipped: '跳过', started: '已开始' }
</script>
<template>
  <section class="diff">
    <strong v-if="proposal.key">{{ proposal.date }} · {{ proposal.sources.map((x) => sources[x] ?? x).join('、') }}</strong>
    <p v-for="reason in proposal.reasons" :key="reason">{{ reason }}</p>
    <div v-if="proposal.before.scheduled !== proposal.after.scheduled">
      {{ proposal.before.scheduled }} → {{ proposal.after.scheduled }}
    </div>
    <div v-if="proposal.before.state !== proposal.after.state">
      {{ state[proposal.before.state] }} → {{ state[proposal.after.state] }}
    </div>
    <template v-for="(target, i) in proposal.after.targets" :key="i">
      <div
        v-if="
          target.sets !== proposal.before.targets[i].sets ||
            target.equipment_id !== proposal.before.targets[i].equipment_id ||
            target.exercise_id !== proposal.before.targets[i].exercise_id
        "
      >
        {{ proposal.before.targets[i].name }} {{ proposal.before.targets[i].equipment_name }} ·
        {{ proposal.before.targets[i].sets }} 组 →
        <strong>{{ target.name }} {{ target.equipment_name }} · {{ target.sets }} 组</strong>
      </div>
    </template>
    <details v-if="proposal.key">
      <summary>查看依据与有效期</summary>
      <p>
        {{ proposal.sources.map((x) => sources[x] ?? x).join('、') }} · {{ proposal.rule_version }}
      </p>
      <p>
        用于 {{ proposal.date }}，上海时间
        {{ proposal.expires }} 当天有效。输入、版本变化或训练开始后失效。
      </p>
      <p>输入版本 {{ proposal.input_version }}</p>
    </details>
  </section>
</template>
<style scoped>
.diff {
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.diff > div {
  padding: 10px 12px;
  background: var(--lf-surface);
  border-radius: 12px;
  margin: 8px 0;
}
.diff > div strong {
  color: var(--lf-action);
}
.diff p {
  margin: 4px 0;
}
details {
  margin: 8px 0;
  color: var(--lf-muted);
  font-size: 13px;
}
summary {
  cursor: pointer;
  min-height: 44px;
  line-height: 44px;
}
</style>
