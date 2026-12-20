<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'

import { getFileURL } from '@/api/files'

const emit = defineEmits<{ failed: [] }>()
const props = defineProps<{
  fileId: number | null
  alt?: string
}>()

const url = ref<string | null>(null)
const state = ref<'idle' | 'loading' | 'ready' | 'failed'>('idle')
let requestSeq = 0
let controller: AbortController | undefined
let retried = false

async function load(fileId: number, seq: number): Promise<void> {
  state.value = 'loading'
  try {
    controller = new AbortController()
    const result = await getFileURL(fileId, controller.signal)
    if (seq !== requestSeq) {
      return
    }
    url.value = result.url
    state.value = 'ready'
  } catch {
    if (seq === requestSeq) {
      state.value = 'failed'
      emit('failed')
    }
  }
}

watch(
  () => props.fileId,
  (fileId) => {
    controller?.abort()
    const seq = ++requestSeq
    url.value = null
    retried = false
    if (!fileId) {
      state.value = 'idle'
      return
    }
    void load(fileId, seq)
  },
  { immediate: true },
)

function handleImageError(): void {
  if (!props.fileId || retried) {
    state.value = 'failed'
    emit('failed')
    return
  }
  retried = true
  const seq = ++requestSeq
  url.value = null
  void load(props.fileId, seq)
}

onBeforeUnmount(() => {
  controller?.abort()
  url.value = null
  requestSeq++
})
</script>

<template>
  <div class="file-image">
    <img v-if="state === 'ready' && url" :src="url" :alt="alt ?? ''" @error="handleImageError">
    <div v-else-if="state === 'loading'" class="file-image__placeholder">图片加载中...</div>
    <div v-else-if="state === 'failed'" class="file-image__placeholder">图片加载失败</div>
    <div v-else class="file-image__placeholder">暂无图片</div>
  </div>
</template>

<style scoped>
.file-image {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: #f2f5fa;
}

.file-image img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.file-image__placeholder {
  color: #a8abb2;
  font-size: 13px;
}
</style>
