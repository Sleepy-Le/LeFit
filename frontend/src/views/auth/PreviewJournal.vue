<script setup lang="ts">
import { ref, computed } from 'vue'
import JournalSummary from '@/components/JournalSummary.vue'
import { EditPen, Refresh } from '@element-plus/icons-vue'
const examples = [
  {
    time: '07:42',
    lines: ['沿着林间小路，跑进晨光里。', '烤片吐司，配一杯热咖啡。'],
    workout: '壶铃力量训练',
    minutes: 35,
    moves: 5,
    kcal: 1340,
    goal: 2100,
    place: '阳光洒落的林间跑道',
    meal: '牛油果鸡蛋吐司与咖啡',
  },
  {
    time: '18:36',
    lines: ['沿湖散步，晚霞落满水面。', '回家拌了碗莓果酸奶。'],
    workout: '舒缓瑜伽拉伸',
    minutes: 25,
    moves: 8,
    kcal: 1560,
    goal: 1900,
    place: '晚霞下的湖畔栈道',
    meal: '莓果燕麦酸奶',
  },
]
const index = ref(0)
const sample = computed(() => examples[index.value])
</script>
<template>
  <JournalSummary label="示例手帐" :entry="sample" :class="{ evening: index }">
    <template #main-photo>
      <div class="photo place" role="img" :aria-label="sample.place" />
    </template>
    <template #small-photo>
      <div class="photo meal" role="img" :aria-label="sample.meal" />
    </template>
    <template #training><div class="photo exercise" /></template>
    <template #actions>
      <div class="actions">
        <router-link to="/checkin?section=journal">
          <el-icon><EditPen /></el-icon>登录写手帐
        </router-link>
        <button @click="index = (index + 1) % examples.length">
          <el-icon><Refresh /></el-icon>换个示例
        </button>
      </div>
    </template>
  </JournalSummary>
</template>
<style scoped>
.photo {
  width: 100%;
  height: 100%;
  background: url('@/assets/guest-photos.png') no-repeat;
  background-size: 201% auto;
}
.place {
  background-position: left 6%;
}
.meal {
  background-position: right top;
}
.exercise {
  background-position: left center;
  border-radius: inherit;
}
.evening .exercise {
  background-position: right bottom;
}
.evening .place {
  background-position: right center;
}
.evening .meal {
  background-position: left bottom;
}
.actions,
.actions > * {
  display: flex;
  align-items: center;
  gap: 0.4em;
}
.actions {
  align-self: end;
  gap: 6%;
  margin-top: 5%;
}
.actions > * {
  justify-content: center;
  min-height: 44px;
  cursor: pointer;
}
.actions a {
  border-radius: 99px;
  color: white;
  background: linear-gradient(120deg, #173f1b, #265427);
  padding: 0.24em 1.15em;
  font-size: clamp(1.1rem, 2.22vw, 2rem);
  font-weight: bold;
}
.actions button {
  font: inherit;
  font-size: clamp(1rem, 1.8vw, 1.6rem);
  color: var(--accent);
  border: none;
  background: none;
  padding: 0;
}

.actions button:hover {
  filter: brightness(0.95);
}
@media (max-width: 800px) {
  .actions {
    width: 100%;
    flex-direction: column;
    margin-top: 2%;
  }
  .actions a {
    width: 100%;
    font-size: 1.3rem;
  }
  .actions button {
    font-size: 1.05rem;
  }
}
</style>
