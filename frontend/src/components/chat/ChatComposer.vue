<script setup lang="ts">
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{
  modelValue: string
  streaming: boolean
  disabled: boolean
  imageFile: File | null
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
  selectImage: [file: File]
  removeImage: []
  send: []
  stop: []
}>()

const fileInput = ref<HTMLInputElement | null>(null)
const previewUrl = ref<string | null>(null)
let objectUrl: string | null = null

const canSend = computed(
  () =>
    (props.modelValue.trim().length > 0 || props.imageFile !== null) &&
    !props.streaming &&
    !props.disabled,
)

watch(
  () => props.imageFile,
  (file) => {
    if (objectUrl) {
      URL.revokeObjectURL(objectUrl)
      objectUrl = null
    }
    if (!file) {
      previewUrl.value = null
      return
    }
    objectUrl = URL.createObjectURL(file)
    previewUrl.value = objectUrl
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (objectUrl) {
    URL.revokeObjectURL(objectUrl)
  }
})

function update(value: string): void {
  emit('update:modelValue', value)
}

function chooseImage(): void {
  fileInput.value?.click()
}

function handleFile(event: Event): void {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0]
  target.value = ''
  if (!file) {
    return
  }
  if (!['image/jpeg', 'image/png'].includes(file.type)) {
    return
  }
  if (file.size > 8 * 1024 * 1024) {
    return
  }
  emit('selectImage', file)
}

function enter(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  if (!event.repeat) handleSend()
}

function handleSend(): void {
  if (canSend.value) {
    emit('send')
  }
}
</script>

<template>
  <div class="composer">
    <RiskNotice kind="chat" />
    <div v-if="previewUrl" class="composer__preview">
      <img :src="previewUrl" alt="待发送图片">
      <el-button text size="small" @click="$emit('removeImage')">移除</el-button>
    </div>
    <el-input
      :model-value="props.modelValue"
      type="textarea"
      :autosize="{ minRows: 2, maxRows: 6 }"
      maxlength="8000"
      show-word-limit
      placeholder="描述你的训练目标、问题或身体感受…（Enter 发送，Shift+Enter 换行）"
      :disabled="disabled || streaming"
      aria-label="消息内容"
      @update:model-value="update"
      @keydown.enter.exact="enter"
    />
    <div class="composer__actions">
      <input
        ref="fileInput"
        type="file"
        accept="image/jpeg,image/png"
        class="composer__file"
        @change="handleFile"
      >
      <template v-if="canUse('photo', 'vision')">
        <small>发送时图片上传阿里云 OSS 并交视觉模型识别，可只发文字。</small>
        <el-button text :disabled="props.streaming || disabled" @click="chooseImage">
          添加图片
        </el-button>
      </template>
      <router-link v-else to="/privacy">图片识别授权</router-link>
      <el-button v-if="props.streaming" @click="$emit('stop')">停止生成</el-button>
      <el-button v-else type="primary" :disabled="!canSend" @click="handleSend">发送</el-button>
    </div>
  </div>
</template>

<style scoped>
.composer {
  padding: 12px 20px 16px;
  background: #fff;
  border-top: 1px solid #ebeef5;
}

.composer__preview {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}

.composer__preview img {
  width: 88px;
  height: 88px;
  border-radius: 8px;
  object-fit: cover;
  border: 1px solid #ebeef5;
}

.composer__file {
  display: none;
}

.composer__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 8px;
}

.composer__actions small {
  flex: 1;
  color: var(--lf-muted);
}
.composer__actions a {
  margin-right: auto;
}
.composer__actions .el-button {
  margin: 0;
  min-width: 80px;
}
.composer :deep(textarea) {
  border-radius: 14px;
  padding: 10px 14px 20px;
  font-size: 16px;
  resize: none;
}
.composer :deep(.risk-notice) {
  margin: 0 0 10px;
  font-size: 13px;
  line-height: 1.55;
  border-radius: 10px;
}
.composer :deep(.risk-notice strong) {
  font-weight: 500;
}
@media (max-width: 767px) {
  .composer {
    padding: 10px;
  }
  .composer__actions small {
    flex-basis: 100%;
    font-size: 12px;
  }
  .composer__actions {
    gap: 6px;
  }
}
</style>
