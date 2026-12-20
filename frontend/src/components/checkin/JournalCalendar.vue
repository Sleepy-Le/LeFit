<script setup lang="ts">
import { computed } from 'vue'
import FileImage from '@/components/FileImage.vue'
import type { CalendarDay } from '@/types/checkin'
import type { JournalDay } from '@/api/journal'
import { monthDays, shift } from './journal'
const props = defineProps<{ date: string; nutrition: CalendarDay[]; journals: JournalDay[] }>()
const emit = defineEmits<{ go: [date: string, browsing?: boolean] }>()
const month = computed(() => props.date.slice(0, 7))
const days = computed(() => monthDays(month.value))
const offset = computed(() => (new Date(days.value[0] + 'T00:00:00Z').getUTCDay() + 6) % 7)
const records = computed(() => new Map(props.nutrition.map((d) => [d.date, d])))
const pages = computed(() => new Map(props.journals.map((d) => [d.date, d])))
function cover(d: string) {
  return pages.value.get(d)?.cover_file_id ?? records.value.get(d)?.cover_file_id ?? null
}
const week = computed(() =>
  Array.from({ length: 7 }, (_, i) => {
    const date = shift(props.date, i - 6)
    const r = records.value.get(date)
    return {
      date,
      min: r?.total_calories_min,
      max: r?.total_calories_max,
      known: r?.calories_known,
      missing: r && r.nutrition_status !== 'photo_only' ? '不完整' : '无记录',
    }
  }),
)
const peak = computed(() => Math.max(1, ...week.value.map((d) => (d.known ? (d.max ?? 0) : 0))))
</script>
<template>
  <aside>
    <section>
      <header>
        <button aria-label="上个月" @click="emit('go', shift(days[0], -1), true)">‹</button>
        <b>{{ month.slice(0, 4) }} 年 {{ Number(month.slice(-2)) }} 月</b>
        <button aria-label="下个月" @click="emit('go', shift(days[days.length - 1], 1), true)">
          ›
        </button>
      </header>
      <div class="month">
        <span v-for="w in '一二三四五六日'" :key="w">{{ w }}</span>
        <i v-for="n in offset" :key="n" />
        <button
          v-for="d in days"
          :key="d"
          :aria-label="d + (pages.has(d) ? ' 有手帐' : records.has(d) ? ' 有打卡' : '')"
          :aria-current="d === date ? 'date' : undefined"
          @click="emit('go', d)"
        >
          {{ Number(d.slice(-2)) }}
          <FileImage v-if="cover(d)" :file-id="cover(d)" alt="日页封面" />
          <small v-else-if="pages.has(d) || records.has(d)">{{
            pages.get(d)?.mood || (pages.has(d) ? '手帐' : '饮食')
          }}</small>
        </button>
      </div>
    </section>
    <section>
      <h3>近七天摄入 <small>kcal</small></h3>
      <div v-for="d in week" :key="d.date" class="bar">
        <span>{{ d.date.slice(5) }}</span>
        <div v-if="d.known" class="track">
          <i :style="{ width: ((d.max ?? 0) / peak) * 100 + '%' }" /><i
            :style="{ width: ((d.min ?? 0) / peak) * 100 + '%' }"
          />
        </div>
        <span v-else class="gap" />
        <strong>{{ d.known ? d.min + '–' + d.max : d.missing }}</strong>
      </div>
      <p>深色至浅色表示下限到上限，虚线表示缺失。</p>
    </section>
  </aside>
</template>
<style scoped>
section {
  padding: 12px 8px;
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  margin-bottom: 14px;
}
header,
.bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
h3,
header {
  font-size: 16px;
  margin: 0 0 14px;
}
.month {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 0;
  text-align: center;
}
.month span,
p,
small {
  color: #546750;
  font-size: 12px;
}
.month span {
  margin: 4px 0;
}
button {
  border: 1px solid transparent;
  border-radius: 7px;
  color: var(--lf-text);
  background: transparent;
  cursor: pointer;
  padding: 1px;
}
header button {
  font-size: 22px;
  width: 44px;
  height: 44px;
}
.month button {
  display: flex;
  align-items: center;
  flex-direction: column;
  height: 49px;
  gap: 2px;
}
button:hover,
button[aria-current] {
  background: var(--lf-tint);
  border-color: var(--lf-sage);
  color: var(--lf-pine);
}
.file-image {
  width: 26px;
  height: 23px;
  border-radius: 4px;
}
.bar {
  gap: 8px;
  font-size: 12px;
  margin: 11px 0;
  font-variant-numeric: tabular-nums;
  color: #485947;
}
.bar strong {
  width: 76px;
  text-align: right;
  font-weight: 500;
}
.track,
.gap {
  flex: 1;
  height: 8px;
  position: relative;
  background: #eff3ec;
  border-radius: 6px;
}
.track i {
  position: absolute;
  background: #b5cba8;
  inset: 0;
  border-radius: 6px;
}
.track i + i {
  background: #527749;
}
.gap {
  height: 1px;
  border-bottom: 1px dashed #c1cbdc;
}
p {
  margin-bottom: 0;
  line-height: 1.6;
}
button[aria-current] {
  background: var(--lf-pine);
  color: white;
}
button[aria-current] small {
  color: #fff;
}
.month button {
  font-size: 0.93rem;
}
section + section {
  padding-inline: 18px;
}
</style>
