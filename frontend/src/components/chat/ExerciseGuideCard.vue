<script setup lang="ts">
import type { ExerciseGuideStructured } from '@/types/trainingPlan'

defineProps<{ guide: ExerciseGuideStructured }>()
</script>

<template>
  <el-card class="guide-card" shadow="never">
    <h3>动作指导</h3>
    <section>
      <h4>准备</h4>
      <ul>
        <li v-for="item in guide.preparation_steps" :key="item">{{ item }}</li>
      </ul>
    </section>
    <section>
      <h4>步骤</h4>
      <ol>
        <li v-for="item in guide.action_steps" :key="item">{{ item }}</li>
      </ol>
    </section>
    <section>
      <h4>呼吸</h4>
      <p>{{ guide.breathing }}</p>
    </section>
    <section v-if="guide.common_mistakes.length">
      <h4>常见错误</h4>
      <ul>
        <li v-for="item in guide.common_mistakes" :key="item">{{ item }}</li>
      </ul>
    </section>
    <section v-if="guide.cautions.length">
      <h4>注意</h4>
      <ul>
        <li v-for="item in guide.cautions" :key="item">{{ item }}</li>
      </ul>
    </section>
  </el-card>
</template>

<style scoped>
.guide-card {
  margin-top: 10px;
  border-color: #d9e4ff;
  background: #fbfdff;
}

.guide-card h3 {
  margin: 0 0 12px;
  font-size: 18px;
}

.guide-card section {
  margin-top: 12px;
}

.guide-card h4 {
  margin: 0 0 6px;
  font-size: 14px;
}

.guide-card ul,
.guide-card ol {
  margin: 0;
  padding-left: 20px;
  color: #606266;
  line-height: 1.8;
}

.guide-card p {
  margin: 0;
  color: #606266;
  line-height: 1.7;
}
</style>