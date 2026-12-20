<script setup lang="ts">
import MarkdownContent from './MarkdownContent.vue'
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { ref, onBeforeUnmount, watch } from 'vue'
import { createSession } from '@/api/chat'
import { toApiError } from '@/api/errors'
import { useCooldown } from '@/composables/useCooldown'
import { useChatStream } from '@/composables/useChatStream'
import type { Resource } from '@/types/chat'

const props = defineProps<{ resource: Resource }>()
const labels = {
  journal: '手帐当日汇总',
  pose: '本次姿态报告',
  cycle: '这份调课差异',
  equipment: '这件器械',
}
const open = ref(false),
  busy = ref(false),
  error = ref(''),
  answer = ref('')
const question = ref('这份记录有哪些需要核对的地方？')
const stream = useChatStream()
const { remaining, wait } = useCooldown('chat')
const origin = ref(''),
  reference = ref('')
let session = 0,
  seq = 0
let retry: { text: string; id: string } | undefined
function shortcut(event: KeyboardEvent) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  if (!event.repeat) void send()
}
function reset() {
  seq++
  stream.stop()
  session = 0
  retry = undefined
  busy.value = open.value = false
  question.value = '这份记录有哪些需要核对的地方？'
  reference.value = origin.value = answer.value = error.value = ''
}
onBeforeUnmount(reset)
watch(
  () => canUse('health', 'ai'),
  (allowed) => {
    if (!allowed) reset()
  },
)
watch(() => JSON.stringify(props.resource), reset)
function stop() {
  if (!busy.value) return
  seq++
  stream.stop()
  retry = undefined
  busy.value = false
  error.value = '已停止，可修改问题后重新发送。'
}
async function send() {
  const text = question.value.trim()
  if (!canUse('health', 'ai') || !text || remaining.value || busy.value || stream.streaming.value)
    return
  const turn = ++seq
  busy.value = true
  reference.value = origin.value = answer.value = error.value = ''
  let result = '',
    finished = false
  try {
    if (!session) {
      const created = await createSession()
      if (turn !== seq) return
      session = created.id
    }
    if (retry?.text !== text) retry = { text, id: crypto.randomUUID() }
    await stream.start(session, retry.id, text, null, {
      resource: props.resource,
      onEvent(event) {
        if (turn !== seq) return
        if (event.type === 'meta') reference.value = event.message_id
        if (event.type === 'result') {
          origin.value = event.origin ?? ''
          result = event.content
        }
        if (event.type === 'done' && event.finish_reason === 'completed' && result) {
          reference.value = event.message_id
          answer.value = result
          finished = true
          retry = undefined
        }
        if (event.type === 'error') {
          error.value = event.message
          retry = undefined
        }
      },
      onAbort() {
        if (turn !== seq) return
        error.value = '已停止，可修改问题后重新发送。'
        retry = undefined
      },
    })
    if (turn === seq && !finished && !error.value) error.value = '连接中断，请重试。'
  } catch (e) {
    const err = toApiError(e)
    if (turn === seq) {
      wait(err.retryAfter)
      error.value = err.retryAfter ? '' : err.fields[0]?.message || err.message
    }
  } finally {
    if (turn === seq) busy.value = false
  }
}
</script>
<template>
  <router-link v-if="!canUse('health', 'ai')" to="/privacy">追问前查看授权</router-link>
  <el-button v-else type="primary" plain @click="open = true">追问 AI</el-button>
  <el-dialog
    v-model="open"
    append-to-body
    class="lf-theme resource-ask"
    top="5dvh"
    :title="'追问 AI · ' + labels[resource.kind]"
    width="min(510px,94vw)"
    :close-on-click-modal="false"
    @close="stop"
  >
    <p>仅引用已保存的记录，问答会保存在 AI 助手中。关闭可返回原位置。</p>
    <p v-if="resource.kind === 'journal'">仅核对当日饮食和训练，不读取正文、照片或草稿。</p>
    <RiskNotice kind="chat" />
    <el-input
      v-model="question"
      aria-label="追问内容"
      type="textarea"
      :rows="3"
      :maxlength="500"
      :disabled="busy"
      @keydown.ctrl.enter="shortcut"
    />
    <p v-if="remaining" role="status">请求过于频繁，请在 {{ remaining }} 秒后再发送。</p>
    <p v-if="busy" role="status">正在核对…</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <ContentOrigin v-if="answer" :origin="origin" :code="reference" />
    <div v-if="answer" :data-ai-ref="reference" :data-origin="origin" class="answer" role="status">
      <MarkdownContent :content="answer" />
    </div>
    <template #footer>
      <el-button @click="open = false">返回原页</el-button>
      <el-button v-if="busy" @click="stop">停止</el-button>
      <el-button v-else type="primary" :disabled="remaining > 0 || !question.trim()" @click="send">
        {{ error ? '重试发送' : '发送追问' }}
      </el-button>
    </template>
  </el-dialog>
</template>
<style scoped>
:global(.el-dialog.resource-ask) {
  min-height: 0;
  max-height: 90dvh;
  overflow: auto;
  border-radius: 20px;
  line-height: 1.55;
}
:global(.resource-ask textarea) {
  font-size: 16px;
}
.answer {
  background: var(--lf-tint);
  color: var(--lf-text);
  padding: 16px;
  line-height: 1.8;
  border-radius: 12px;
  overflow-wrap: anywhere;
  margin-top: 16px;
  max-height: 34vh;
  overflow: auto;
}
[role='alert'] {
  color: #aa3122;
}
</style>
