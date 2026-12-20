<script setup lang="ts">
import { cleanImage } from '@/api/cleanImage'
const props = defineProps<{ life?: boolean }>()
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { ref, onBeforeUnmount } from 'vue'
import { ElMessage } from 'element-plus'
import { confirmFile, presignFile, uploadToOSS } from '@/api/files'
import { toApiError } from '@/api/errors'
const emit = defineEmits<{ uploaded: [id: number, style?: 'pixel' | 'cutout'] }>()
const input = ref<HTMLInputElement>(),
  video = ref<HTMLVideoElement>()
const open = ref(false),
  busy = ref(false),
  ready = ref(false)
const url = ref(''),
  error = ref('')
let transfer: AbortController | undefined
let stream: MediaStream | undefined,
  file: File | undefined,
  epoch = 0
function stop() {
  epoch++
  stream?.getTracks().forEach((t) => t.stop())
  stream = undefined
  if (video.value) video.value.srcObject = null
  ready.value = false
}
function clear() {
  transfer?.abort()
  transfer = undefined
  busy.value = false
  stop()
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
  error.value = ''
  file = undefined
}
function close() {
  clear()
  open.value = false
}
function hide() {
  if (document.hidden && !busy.value && !file) close()
}
document.addEventListener('visibilitychange', hide)
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', hide)
  clear()
})
function choose(selected?: File) {
  if (!selected) return
  if (
    !['image/jpeg', 'image/png'].includes(selected.type) ||
    !selected.size ||
    selected.size > 8 * 1024 * 1024
  ) {
    ElMessage.error('请选择不超过 8 MB 的 JPEG 或 PNG 图片')
    return
  }
  clear()
  file = selected
  url.value = URL.createObjectURL(selected)
  open.value = true
}
function select() {
  choose(input.value?.files?.[0])
  if (input.value) input.value.value = ''
}
async function camera() {
  clear()
  open.value = true
  const seq = epoch
  try {
    const media = await navigator.mediaDevices.getUserMedia({ video: true, audio: false })
    if (seq !== epoch) {
      media.getTracks().forEach((t) => t.stop())
      return
    }
    stream = media
    media.getVideoTracks().forEach((track) =>
      track.addEventListener(
        'ended',
        () => {
          if (seq === epoch) {
            stop()
            error.value = '摄像头已断开，请重拍或选择图片'
          }
        },
        { once: true },
      ),
    )
    if (video.value) video.value.srcObject = stream
  } catch {
    if (seq === epoch) {
      stop()
      error.value = '摄像头不可用或未授权，请选择本地图片或手动录入。'
    }
  }
}
function snap() {
  const v = video.value
  if (!v?.videoWidth) return
  const canvas = document.createElement('canvas')
  canvas.width = v.videoWidth
  canvas.height = v.videoHeight
  canvas.getContext('2d')?.drawImage(v, 0, 0)
  const seq = epoch
  canvas.toBlob(
    (blob) => {
      if (seq !== epoch) return
      if (blob) choose(new File([blob], 'camera.jpg', { type: 'image/jpeg' }))
      else {
        stop()
        error.value = '拍摄失败，请重试'
      }
    },
    'image/jpeg',
    0.9,
  )
}
async function upload() {
  if (!file || busy.value) return
  busy.value = true
  error.value = ''
  const seq = epoch
  try {
    const selected = await cleanImage(file)
    if (seq !== epoch) return
    const auth = await presignFile({
      purpose: props.life ? 'life_image' : 'food_image',
      filename: selected.name,
      size_bytes: selected.size,
      content_type: selected.type,
    })
    if (seq !== epoch) return
    transfer = new AbortController()
    await uploadToOSS(selected, auth, () => undefined, transfer.signal)
    if (seq !== epoch) return
    const result = await confirmFile(auth.file_id)
    if (seq === epoch) {
      close()
      if (result.sticker) emit('uploaded', result.file_id, result.sticker.sticker_style)
      else emit('uploaded', result.file_id)
    }
  } catch (e) {
    if (seq === epoch) error.value = toApiError(e).message
  } finally {
    if (seq === epoch) busy.value = false
  }
}
</script>
<template>
  <small style="flex-basis: 100%; color: var(--lf-muted); line-height: 1.65">{{
    life
      ? '生活照仅存至阿里云 OSS 并制作贴纸，不送视觉模型。'
      : '餐照将上传阿里云 OSS 并送视觉模型估算饮食。可取消并手动录入。'
  }}</small>
  <input ref="input" hidden type="file" accept="image/jpeg,image/png" @change="select">
  <el-button @click="camera">相机拍照</el-button><el-button style="margin: 0" type="primary" @click="input?.click()">选择图片</el-button>
  <el-dialog
    :model-value="open"
    :title="life ? '确认生活照' : '确认食物照'"
    class="day-dialog"
    width="min(600px,94vw)"
    :show-close="!busy"
    :close-on-click-modal="!busy"
    :close-on-press-escape="!busy"
    @close="close"
    @opened="video && stream && (video.srcObject = stream)"
  >
    <img v-if="url" :src="url" alt="待上传照片">
    <video v-else-if="!error" ref="video" autoplay muted playsinline @canplay="ready = true" />
    <p v-if="!url && !ready && !error">正在打开相机…</p>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <p v-if="life">仅存生活照并制作贴纸，请避开人脸和住址。</p>
    <RiskNotice v-else-if="url" kind="upload" />
    <template #footer>
      <el-button @click="close">取消</el-button>
      <el-button :disabled="busy" @click="input?.click()">改选文件</el-button>
      <el-button v-if="url || error" :disabled="busy" @click="camera">重拍</el-button>
      <el-button v-if="url" type="primary" :loading="busy" @click="upload">确认上传</el-button>
      <el-button v-else type="primary" :disabled="!ready" @click="snap">拍摄</el-button>
    </template>
  </el-dialog>
</template>
<style scoped>
video,
img {
  width: 100%;
  max-height: 44dvh;
  object-fit: contain;
  background: #f7f9fc;
  border-radius: 8px;
}
</style>
