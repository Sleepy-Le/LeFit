<script setup lang="ts">
import { nextTick, ref, onMounted, onBeforeUnmount } from 'vue'

import MessageBubble from './MessageBubble.vue'

import type { ChatMessage } from '@/types/chat'

const props = defineProps<{
  messages: ChatMessage[]
  loading: boolean
  hasMore: boolean
  adoptedPlanIds?: number[]
  adoptingPlanId?: number | null
}>()

defineEmits<{ loadMore: []; adopt: [planId: number] }>()

const container = ref<HTMLElement | null>(null)

const away = ref(false)
function track() {
  const el = container.value
  if (el) away.value = el.scrollHeight - el.clientHeight - el.scrollTop > 48
}
function preservePosition() {
  const el = container.value
  if (!el) return
  const bottom = el.scrollHeight - el.scrollTop
  void nextTick(() => {
    el.scrollTop = el.scrollHeight - bottom
    track()
  })
}
function scrollToBottom(force = true): void {
  if (!force && away.value) return
  void nextTick(() => {
    const element = container.value
    if (element) {
      element.scrollTop = element.scrollHeight
      track()
    }
  })
}

let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(() => {
    if (away.value) track()
    else scrollToBottom(false)
  })
  if (container.value) observer.observe(container.value)
})
onBeforeUnmount(() => observer?.disconnect())
defineExpose({ scrollToBottom, preservePosition, away })
</script>

<template>
  <div class="reader">
    <div ref="container" tabindex="0" aria-label="对话记录" class="message-list" @scroll="track">
      <el-skeleton v-if="props.loading && !messages.length" :rows="5" animated />
      <template v-else>
        <div v-if="props.hasMore" class="message-list__more">
          <el-button :loading="loading" text type="primary" @click="$emit('loadMore')">
            加载更早消息
          </el-button>
        </div>
        <div v-if="props.messages.length === 0" class="message-list__empty">
          发送第一条消息，开始和 AI 助手对话。
        </div>
        <MessageBubble
          v-for="message in props.messages"
          :key="message.message_id || message.id"
          :message="message"
          :adopted-plan-ids="props.adoptedPlanIds"
          :adopting-plan-id="props.adoptingPlanId"
          @adopt="$emit('adopt', $event)"
        />
      </template>
    </div>
  </div>
</template>

<style scoped>
.reader {
  flex: 1;
  position: relative;
  min-height: 155px;
}

.message-list {
  height: 100%;
  overflow-anchor: none;
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 14px;
  overflow-y: auto;
  padding: 20px;
  background: var(--lf-bg);
}

.message-list__more {
  text-align: center;
}

.message-list__empty {
  margin: auto;
  color: var(--lf-muted);
  font-size: 14px;
}
@media (max-width: 767px) {
  .message-list {
    padding: 10px;
    gap: 10px;
  }
}
</style>
