<script setup lang="ts">
import { ref, watch, onBeforeUnmount } from 'vue'
import { ensureSticker, getSticker, retrySticker } from '@/api/checkin'
import type { Layer } from '@/api/journal'
import type { StickerInfo } from '@/types/checkin'
import { usePermission } from '@/api/privacy'
import FileImage from '@/components/FileImage.vue'
const canUse = usePermission()
const props = defineProps<{ layer: Layer }>()
const info = ref<StickerInfo>()
const failed = ref(false)
const imageFailed = ref(false)
let epoch = 0
let timer: ReturnType<typeof setTimeout> | undefined
function stop() {
  epoch++
  clearTimeout(timer)
}
async function resolve(retry = false) {
  stop()
  const seq = epoch
  const { file_id: file, style } = props.layer
  const previous = info.value
  info.value = undefined
  failed.value = false
  imageFailed.value = false
  if (!canUse('photo') || !file || !style || style === 'original') return
  try {
    let result =
      retry && previous?.status === 'failed'
        ? await retrySticker(previous.file_id)
        : await ensureSticker(file, style)
    while (seq === epoch) {
      info.value = result
      if (result.status !== 'pending') return
      const id = result.file_id
      result = await new Promise<StickerInfo>((accept, reject) => {
        timer = setTimeout(() => getSticker(id).then(accept, reject), 2000)
      })
    }
  } catch {
    if (seq === epoch) failed.value = true
  }
}
watch(
  () => [props.layer.file_id, props.layer.style, canUse('photo')],
  () => resolve(),
  { immediate: true },
)
onBeforeUnmount(stop)
</script>
<template>
  <FileImage
    :file-id="info?.status === 'ready' && !imageFailed ? info.file_id : layer.file_id"
    :alt="layer.checkin_id ? '饮食照片' : '生活照片'"
    @failed="imageFailed = true"
  />
  <button
    v-if="canUse('photo') && (failed || (imageFailed && layer.style !== 'original') || info?.status === 'failed')"
    class="flag"
    type="button"
    @pointerdown.stop
    @click.stop="resolve(true)"
  >
    重试贴纸
  </button>
  <span v-else-if="canUse('photo') && layer.style !== 'original' && info?.status !== 'ready'" class="flag">生成中</span>
</template>
<style scoped>
.flag {
  position: absolute;
  bottom: 0;
  left: 50%;
  transform: translateX(-50%);
  white-space: nowrap;
  background: #fff;
  color: #355592;
  padding: 3px 7px;
  border: 1px solid #d4def4;
  border-radius: 5px;
  font-size: 12px;
}
button {
  cursor: pointer;
}
</style>
