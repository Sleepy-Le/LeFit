<script setup lang="ts">
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { computed } from 'vue'

import FileImage from '@/components/FileImage.vue'

import MarkdownContent from './MarkdownContent.vue'
import EvidencePanel from './EvidencePanel.vue'
import SourceList from './SourceList.vue'
import StructuredResult from './StructuredResult.vue'

import type { ChatMessage } from '@/types/chat'

const props = defineProps<{
  message: ChatMessage
  adoptedPlanIds?: number[]
  adoptingPlanId?: number | null
}>()

defineEmits<{ adopt: [planId: number] }>()

const isAssistant = computed(() => props.message.role === 'assistant')
const isStreaming = computed(() => props.message.status === 'streaming')
const planAdopted = computed(() => {
  const planId = props.message.plan_id
  return Boolean(planId && props.adoptedPlanIds?.includes(planId))
})

function formatTime(value: string): string {
  return new Date(value).toLocaleTimeString('zh-CN', {
    timeZone: 'Asia/Shanghai',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>

<template>
  <article
    :data-ai-ref="isAssistant ? message.message_id : undefined"
    :data-origin="message.origin"
    class="message"
    :class="isAssistant ? 'message--assistant' : 'message--user'"
  >
    <div class="message__meta">
      <span>{{ isAssistant ? 'AI 助手' : '我' }}</span>
      <span>{{ formatTime(message.created_at) }}</span>
    </div>
    <ContentOrigin
      v-if="isAssistant && message.message_id && (message.origin || !isStreaming)"
      :origin="message.origin"
      :code="message.message_id"
    />
    <div v-if="!isAssistant && message.image_file_id" class="message__image">
      <router-link v-if="!canUse('photo')" to="/privacy">查看照片授权</router-link>
      <FileImage v-else :file-id="message.image_file_id" alt="用户上传的图片" />
    </div>
    <div class="message__body">
      <MarkdownContent v-if="isAssistant && message.content" :content="message.content" />
      <p v-else-if="isAssistant && isStreaming" class="message__thinking">正在思考…</p>
      <p v-else class="message__text">{{ message.content }}</p>
      <span v-if="isAssistant && isStreaming && message.content" class="message__cursor" />
    </div>
    <StructuredResult
      v-if="isAssistant && message.status === 'completed' && message.structured && message.intent"
      :message-id="message.message_id"
      :intent="message.intent"
      :structured="message.structured"
      :plan-id="message.plan_id"
      :adopted="planAdopted"
      :adopting="adoptingPlanId === message.plan_id"
      @adopt="$emit('adopt', $event)"
    />
    <EvidencePanel v-if="isAssistant && message.evidence" :evidence="message.evidence" />
    <SourceList v-if="isAssistant && message.sources?.length" :sources="message.sources" />
    <el-tag v-if="message.status === 'cancelled'" size="small" type="info">已停止</el-tag>
    <div v-else-if="message.status === 'failed'" class="message__error">
      生成失败<span v-if="message.error_key">（{{ message.error_key }}）</span>
    </div>
  </article>
</template>

<style scoped>
.message {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex-shrink: 0;
  overflow-wrap: anywhere;
  max-width: min(780px, 100%);
  min-width: 0;
  padding: 12px 14px;
  border-radius: 18px;
  line-height: 1.7;
}

.message--assistant {
  align-self: flex-start;
  width: min(780px, 100%);
  border-top-left-radius: 4px;
  background: #fff;
  border: 1px solid #ebeef5;
}

.message--user {
  align-self: flex-end;
  border-bottom-right-radius: 4px;
  color: #fff;
  background: var(--lf-pine);
}

.message__meta {
  display: flex;
  gap: 10px;
  font-size: 12px;
  color: #536458;
}

.message--user .message__meta {
  color: rgb(255 255 255 / 75%);
}

.message__image {
  width: min(320px, 100%);
  aspect-ratio: 4 / 3;
  overflow: hidden;
  border-radius: 8px;
}

.message__text {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.message__thinking {
  margin: 0;
  color: #536458;
}

.message__cursor {
  display: inline-block;
  width: 2px;
  height: 1em;
  margin-left: 2px;
  vertical-align: text-bottom;
  background: var(--lf-pine);
  animation: blink 1s steps(1) infinite;
}

.message__error {
  font-size: 12px;
  color: #a6382d;
}

@keyframes blink {
  50% {
    opacity: 0;
  }
}
.message :deep(.origin) {
  background: var(--lf-tint);
  color: var(--lf-pine);
  border-radius: 12px;
}
.message :deep(.origin a) {
  color: var(--lf-action);
}
.message :deep(.el-tag) {
  height: auto;
  white-space: normal;
  max-width: 100%;
}
.message :deep(.el-card__body) {
  padding: 12px;
}
.message :deep(.el-button) {
  min-height: 44px;
}
</style>
