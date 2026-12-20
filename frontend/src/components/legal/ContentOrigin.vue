<script setup lang="ts">
import { computed } from 'vue'
import { site } from '@/legal/site'
import { originLabel } from '@/legal/origin'

const props = defineProps<{ origin?: string; code: string }>()
const label = computed(() => originLabel(props.origin))
const contact = computed(() =>
  site.value?.email
    ? 'mailto:' +
      site.value.email +
      '?subject=' +
      encodeURIComponent('LeFit 举报 / 误判申诉 / 反馈 ' + props.code)
    : '/legal/ai#contact',
)
</script>

<template>
  <div class="origin">
    <strong>{{ label }}</strong>
    <span v-if="label.includes('AI')">仅供参考，请核对</span>
    <a :href="contact" target="_blank" rel="noopener noreferrer">举报 / 误判申诉 / 反馈</a>
    <a
      :href="
        /^[a-zA-Z0-9_-]{1,128}$/.test(code)
          ? '/privacy?ref=' + code + '#tickets'
          : '/privacy#tickets'
      "
      target="_blank"
      rel="noopener"
    >提交工单</a>
    <small>{{ code }}</small>
  </div>
</template>

<style scoped>
.origin {
  display: flex;
  gap: 4px 12px;
  flex-wrap: wrap;
  align-items: baseline;
  font:
    14px/1.6 system-ui,
    sans-serif;
  color: #244259;
  background: #eff7fc;
  padding: 6px 10px;
  border-radius: 6px;
  margin-block: 6px;
  overflow-wrap: anywhere;
}
.origin a {
  color: #154d89;
  text-decoration: underline;
}
</style>
