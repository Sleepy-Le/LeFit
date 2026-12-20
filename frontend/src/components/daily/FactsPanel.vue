<script setup lang="ts">
import { computed, ref } from 'vue'
import type { DailyView, Grams } from '@/types/daily'
import { labels } from '@/pose/labels'
const props = defineProps<{ data: DailyView }>()
const periods = { day: '当日', recent: '近 7 天', previous: '前 7 天' }
const period = ref<keyof typeof periods>('day')
const w = computed(() => props.data[period.value])
const food = computed(() => w.value.nutrition)
const t = computed(() => w.value.training)
const p = computed(() => w.value.pose)
const q = computed(() => w.value.survey)
const count = computed(() => (period.value === 'day' ? 1 : 7))
const trends = {
  insufficient: '两周均需每天记全且有热量区间，暂不比较。',
  higher: '近 7 天记录的热量区间高于前 7 天。',
  lower: '近 7 天记录的热量区间低于前 7 天。',
  overlap: '两周记录的热量区间重叠，方向不确定。',
}
function time(s: string | null) {
  return s ? new Date(s).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }) : '暂无记录'
}
function grams(v: Grams) {
  return v ? v.min + '–' + v.max + ' 克' : '未知'
}
</script>
<template>
  <div class="periods">
    <button
      v-for="(title, key) in periods"
      :key="key"
      type="button"
      :aria-pressed="period === key"
      @click="period = key"
    >
      {{ title }}
    </button>
    <span>{{ w.from }}{{ count === 7 ? ' 至 ' + w.to : '' }}</span>
  </div>
  <div class="facts" aria-live="polite">
    <article>
      <h4>饮食打卡 · {{ food.days }} 天</h4>
      <strong>{{
        food.kcal_min === null ? '热量未知' : food.kcal_min + '–' + food.kcal_max + ' 千卡'
      }}</strong>
      <p>
        记录 {{ food.entries }} 条 · 记全 {{ food.complete_days }} 天 · 部分
        {{ food.partial_days }} 天 · 未声明 {{ count - food.complete_days - food.partial_days }} 天
      </p>
      <p v-if="food.complete_days < count">仅汇总已记录食物，实际摄入未知。</p>
      <small>{{ time(food.updated_at) }}</small>
    </article>
    <article>
      <h4>结束训练 · {{ t.days }} 天</h4>
      <strong>{{
        t.available ? t.sessions + ' 次 · ' + t.effective_sets + ' 有效组' : '没有已结束记录'
      }}</strong>
      <p>
        目标 {{ t.planned_sets || '—' }} 组 · 达成 {{ t.planned_sets ? t.matched_sets : '—' }} 组 ·
        完成率 {{ t.completion_pct === null ? '未知' : t.completion_pct + '%' }}
      </p>
      <p>平均用力 RPE {{ t.avg_rpe ?? '未填' }}（{{ t.rpe_count }} 组）</p>
      <small>{{ time(t.updated_at) }}</small>
    </article>
    <article>
      <h4>姿态报告 · 可用 {{ p.days }} 天</h4>
      <strong>{{ p.usable }} / {{ p.reports }} 份可用</strong>
      <p>降级 {{ p.degraded }} 份 · 完整无分 {{ p.reports - p.usable - p.degraded }} 份</p>
      <p v-if="!p.available">没有完整有分报告，动作质量未知。</p>
      <p v-else>
        {{
          Object.entries(p.issues)
            .map(([k, n]) => (labels[k] ?? k) + ' × ' + n)
            .join('、') || '未记录动作问题'
        }}
      </p>
      <small>{{ time(p.updated_at) }}</small>
    </article>
    <article>
      <h4>手动问卷 · {{ q.days }} 天</h4>
      <strong>{{
        q.avg_sleep_hours === null ? '睡眠未填' : '平均睡眠 ' + q.avg_sleep_hours + ' 小时'
      }}</strong>
      <p>
        平均疲劳 {{ q.avg_fatigue ?? '未填' }} · 睡眠 / 疲劳各记 {{ q.sleep_days }} /
        {{ q.fatigue_days }} 天
      </p>
      <p>明显不适 {{ q.discomfort_days }} 天 · 已答 {{ q.discomfort_answered_days }} 天</p>
      <small>{{ time(q.updated_at) }}</small>
    </article>
  </div>
  <p v-if="count === 7" class="note">热量对比 · {{ trends[data.trend] }}</p>
  <details>
    <summary>统计口径与来源</summary>
    <p>已记录食物合计 · 蛋白质 {{ grams(food.protein_g) }} · 碳水 {{ grams(food.carbs_g) }} · 脂肪 {{ grams(food.fat_g) }}。任一条缺少某项时，该项合计未知。</p>
    <p>
      仅统计已确认的食物打卡。完成率按已结束训练中每项动作的有效组计算，上限为该动作目标组数。热身不计有效组，额外动作不补其他动作的缺口。用力程度为
      1–10 分，仅平均已填写的有效组。
    </p>
    <p>
      姿态问题只统计完整有分报告中的事件，不据此判断退步。问卷按各项实填天数计算，未填不代表没有不适。各栏时间为现有记录最近更新时间（上海）。
    </p>
    <small>数据版本 {{ data.facts_version.slice(0, 12) }} · {{ data.decision.rule_version }}</small>
  </details>
</template>
<style scoped>
.periods {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  color: var(--lf-muted);
  font-size: 13px;
  margin: 18px 0 10px;
}
.periods span {
  margin-left: auto;
}
button {
  cursor: pointer;
  border: none;
  background: transparent;
  color: var(--lf-muted);
  border-radius: 6px;
  font: inherit;
  padding: 7px 12px;
  min-height:44px;
}
button[aria-pressed='true'] {
  color: var(--lf-action);
  background: var(--lf-tint);
  font-weight: 600;
}
.facts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 225px), 1fr));
  gap: 12px;
}
article {
  background: var(--lf-bg);
  border-radius: 10px;
  padding: 14px;
  display: flex;
  flex-direction: column;
}
h4 {
  font-size: 13px;
  margin: 0 0 8px;
  color: var(--lf-muted);
}
strong {
  font-size: 16px;
  margin-bottom: 6px;
  color: var(--lf-pine);
}
p,
details {
  font-size: 13px;
  line-height: 1.6;
  color: var(--lf-muted);
  margin: 3px 0;
}
small {
  color: var(--lf-muted);
  font-size: 12px;
  margin-top: auto;
  padding-top: 8px;
}
summary {
  cursor: pointer;
  margin-top: 12px;
  width: fit-content;
}
.note {
  margin-top: 10px;
}
</style>
