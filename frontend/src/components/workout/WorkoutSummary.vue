<script setup lang="ts">
import { ref, watch } from 'vue'
import { overview } from '@/api/workout'
import type { Overview } from '@/types/workout'
import { totals, volume } from './format'

const props = defineProps<{ date?: string; limit?: number; trend?: boolean; data?: Overview }>()
const result = ref<Overview>()
const failed = ref(false)
let seq = 0
async function load() {
  const token = ++seq
  failed.value = false
  result.value = props.data
  if (props.data) return
  try {
    const data = await overview(props.date)
    if (token === seq) result.value = data
  } catch {
    if (token === seq) failed.value = true
  }
}
watch(() => [props.date, props.data], load, { immediate: true })
</script>
<template>
  <section class="records">
    <header>
      <h3>{{ date ? '当日训练' : '最近训练' }}</h3>
      <router-link
        v-if="!data"
        :to="result?.current ? '/workout/' + result.current.id : '/workout'"
      >
        {{ result?.current ? '返回进行中的训练' : '今日训练 →' }}
      </router-link>
    </header>
    <el-button v-if="failed" @click="load">训练摘要加载失败，点击重试</el-button>
    <el-skeleton v-else-if="!result" :rows="1" animated />
    <template v-else>
      <p v-if="!result.items.length">还没有已完成的训练。</p>
      <router-link
        v-for="w in result.items.slice(0, limit)"
        :key="w.id"
        class="item"
        :to="'/workout/' + w.id"
      >
        <strong>{{ w.training_date }} {{ w.title }}</strong><span>{{ totals(w) }} →</span>
      </router-link>
      <template v-if="trend">
        <h4>近 28 天 · 每 7 天统计一次</h4>
        <div class="weeks">
          <div v-for="week in result.weeks" :key="week.from">
            <small>{{ week.from.slice(5) }} 起 · {{ week.sessions }} 次</small>
            <strong>{{ week.effective_sets }} 有效组</strong>
            <span>容量 {{ volume(week.volume_kg) }}</span>
          </div>
        </div>
      </template>
    </template>
  </section>
</template>
<style scoped>
.records {
  background: #fff;
  border: 1px solid #e1e8f2;
  border-radius: 12px;
  padding: 16px 20px;
  margin: 16px 0;
  color: #34445c;
}
header,
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  justify-content: space-between;
  flex-wrap: wrap;
}
h3 {
  margin: 0;
  font-size: 17px;
}
a {
  color: #235bd6;
  text-decoration: none;
  font-size: 14px;
}
a:hover {
  text-decoration: underline;
}
.item {
  border-top: 1px solid #e8edf4;
  padding-top: 12px;
  margin-top: 12px;
  line-height: 1.6;
}
span,
p,
small {
  color: #566981;
  font-size: 13px;
}
.weeks {
  display: grid;
  grid-template-columns: repeat(auto-fit,minmax(min(100%,150px),1fr));
  gap: 10px;
}
.weeks div {
  background: #f3f7ff;
  border-radius: 8px;
  padding: 12px;
  display: grid;
  gap: 6px;
}
</style>
