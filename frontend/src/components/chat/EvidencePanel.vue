<script setup lang="ts">
import type { ChatEvidence, ChatRecord } from '@/types/chat'

defineProps<{ evidence: ChatEvidence }>()

const records: Record<ChatRecord, [string, string]> = {
  journal: ['手帐', '/checkin'],
  training: ['实际训练', '/workout'],
  food: ['饮食打卡', '/checkin'],
  pose: ['姿态报告', '/pose'],
  state: ['每日状态', '/home'],
  cycle: ['训练周历', '/cycles'],
  memory: ['长期记忆', '/memories'],
  profile: ['健身档案', '/profile'],
  catalog: ['动作与器械', '/equipment'],
}

function destination(item: ChatEvidence['items'][number]) {
  if (
    item.record === 'pose' &&
    Number.isSafeInteger(item.report_id) &&
    Number(item.report_id) > 0
  ) {
    return '/pose/reports/' + item.report_id
  }
  if ((item.record === 'food' || item.record === 'journal') && /^\d{4}-\d{2}-\d{2}$/.test(item.to))
    return '/checkin/' + item.to
  return records[item.record]?.[1] ?? '/home'
}
</script>

<template>
  <aside aria-label="本轮依据">
    <strong>本轮依据</strong>
    <div v-for="(item, index) in evidence.items" :key="index" class="record">
      <span class="kind">{{ item.record === 'catalog' ? '公共目录' : '个人记录' }} · </span><RouterLink :to="destination(item)">{{ records[item.record]?.[0] }}</RouterLink>
      <span>{{ item.from }}{{ item.to === item.from ? '' : ' 至 ' + item.to }}</span>
      <div>{{ item.summary }}</div>
    </div>
    <div v-if="evidence.missing.length" class="missing">
      待核对 · {{ evidence.missing.join('、') }}
    </div>
    <RouterLink v-if="evidence.kind === 'adjust'" class="review" to="/cycles">
      去周历核对差异
    </RouterLink>
  </aside>
</template>

<style scoped>
aside {
  padding: 12px 16px;
  border-radius: 10px;
  background: var(--lf-tint);
  font-size: 14px;
  color: #334155;
  overflow-wrap: anywhere;
}
.kind {
  margin: 0;
}
.record a {
  margin-right: 10px;
}
.record {
  margin-top: 6px;
}
span {
  display: inline-block;
  margin-right: 4px;
  color: #52647b;
  font-variant-numeric: tabular-nums;
}
a {
  color: #315c2a;
  text-underline-offset: 3px;
}
.missing {
  margin-top: 8px;
  color: #845016;
}
.review {
  display: inline-block;
  margin-top: 10px;
  font-weight: 600;
}
</style>
