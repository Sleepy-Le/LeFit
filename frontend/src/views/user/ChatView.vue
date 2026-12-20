<script setup lang="ts">
import { cleanImage } from '@/api/cleanImage'
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { ElDrawer, ElMessage, ElMessageBox } from 'element-plus'

import {
  createSession,
  deleteSession,
  getSession,
  listMessages,
  listSessions,
  updateSession,
} from '@/api/chat'
import { toApiError } from '@/api/errors'
import { confirmFile, presignFile, uploadToOSS } from '@/api/files'
import { adoptTrainingPlan, listTrainingPlans } from '@/api/trainingPlans'
import ChatComposer from '@/components/chat/ChatComposer.vue'
import ConversationList from '@/components/chat/ConversationList.vue'
import MessageList from '@/components/chat/MessageList.vue'
import { useCooldown } from '@/composables/useCooldown'
import { useChatStream } from '@/composables/useChatStream'
import type { ChatMessage, ChatSession, ChatStreamEvent } from '@/types/chat'

const route = useRoute()
const router = useRouter()
const { streaming, error: streamError, start, stop } = useChatStream()

const drawer = ref(false)
const media = window.matchMedia('(max-width: 860px)')
const narrow = ref(media.matches)
const viewportHeight = ref(window.visualViewport?.height)
function resize() {
  narrow.value = media.matches
  if (!narrow.value) drawer.value = false
  viewportHeight.value = window.visualViewport?.height
  const field = document.activeElement
  if (field instanceof HTMLTextAreaElement && field.closest('.composer')) {
    requestAnimationFrame(() => {
      if (field === document.activeElement)
        field.closest('.composer')?.scrollIntoView({ block: 'end' })
    })
  }
}
media.addEventListener('change', resize)
window.visualViewport?.addEventListener('resize', resize)
onBeforeUnmount(() => {
  media.removeEventListener('change', resize)
  window.visualViewport?.removeEventListener('resize', resize)
})
let historySeq = 0,
  listSeq = 0
const sessions = ref<ChatSession[]>([])
const historyFailed = ref(false)
const examples = ['我上周实际完成了几组？', '上次深蹲有哪些问题？', '今天的饮食记录完整吗？']
const sessionsLoading = ref(false)
const archivedMode = ref(false)
const activeSessionId = ref<number | null>(null)
const messages = ref<ChatMessage[]>([])
const messagesLoading = ref(false)
const hasMore = ref(false)
const nextBeforeId = ref<number | null>(null)
const composerText = ref('')
const pendingImage = ref<File | null>(null)
const messageList = ref<InstanceType<typeof MessageList> | null>(null)
const adoptedPlanIds = ref<number[]>([])
const adoptingPlanId = ref<number | null>(null)

const activeSession = computed(
  () => sessions.value.find((session) => session.id === activeSessionId.value) ?? null,
)
const headerTitle = computed(() => activeSession.value?.title.trim() || 'AI 助手')
const equipmentContextId = computed(() => {
  const raw = Array.isArray(route.query.equipmentId)
    ? route.query.equipmentId[0]
    : route.query.equipmentId
  const parsed = Number(raw)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null
})

function parseSessionId(value: string | string[] | undefined): number | null {
  const raw = Array.isArray(value) ? value[0] : value
  if (!raw) {
    return null
  }
  const parsed = Number(raw)
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null
}

function scrollToBottom(): void {
  messageList.value?.scrollToBottom()
}

async function loadSessions(): Promise<void> {
  streamError.value = null
  historyFailed.value = false
  const seq = ++listSeq
  sessionsLoading.value = true
  try {
    const page = await listSessions({ archived: archivedMode.value, page: 1, size: 100 })
    if (seq !== listSeq) return
    const requested = parseSessionId(route.params.sessionId)
    let target = page.items.find((item) => item.id === requested)
    if (requested && !target) {
      const linked = await getSession(requested)
      if (seq !== listSeq) return
      if (linked.archived !== archivedMode.value) {
        archivedMode.value = linked.archived
        return await loadSessions()
      }
      page.items.unshift(linked)
      target = linked
    }
    sessions.value = page.items
    if (archivedMode.value && !target) return
    target ??= page.items.find((item) => item.id === activeSessionId.value) ?? page.items[0]
    if (target) {
      activeSessionId.value = target.id
      await loadMessages(target.id)
    } else {
      activeSessionId.value = null
      messages.value = []
    }
  } catch (caught) {
    if (seq !== listSeq) return
    historyFailed.value = true
    ElMessage.error(toApiError(caught).message)
  } finally {
    if (seq === listSeq) sessionsLoading.value = false
  }
}

async function loadMessages(sessionId: number): Promise<void> {
  historyFailed.value = false
  const seq = ++historySeq
  messagesLoading.value = true
  try {
    messages.value = []
    hasMore.value = false
    const page = await listMessages(sessionId)
    if (seq !== historySeq) return
    messages.value = page.items
    nextBeforeId.value = page.next_before_id
    hasMore.value = page.has_more
    scrollToBottom()
  } catch (caught) {
    if (seq !== historySeq) return
    historyFailed.value = true
    ElMessage.error(toApiError(caught).message)
  } finally {
    if (seq === historySeq) messagesLoading.value = false
  }
}

async function loadEarlier(): Promise<void> {
  if (!activeSessionId.value || !nextBeforeId.value || messagesLoading.value) {
    return
  }
  historyFailed.value = false
  const seq = ++historySeq
  messagesLoading.value = true
  try {
    const page = await listMessages(activeSessionId.value, nextBeforeId.value)
    if (seq !== historySeq) return
    messageList.value?.preservePosition()
    messages.value = [...page.items, ...messages.value]
    nextBeforeId.value = page.next_before_id
    hasMore.value = page.has_more
  } catch (caught) {
    if (seq !== historySeq) return
    historyFailed.value = true
    ElMessage.error(toApiError(caught).message)
  } finally {
    if (seq === historySeq) messagesLoading.value = false
  }
}

async function selectSession(sessionId: number): Promise<void> {
  if (streaming.value || creating.value || sending.value) {
    ElMessage.warning('请先停止当前生成')
    return
  }
  if (sending.value || creating.value || sessionsLoading.value) return
  drawer.value = false
  activeSessionId.value = sessionId
  await router.replace({ name: 'chat', params: { sessionId } })
  if (activeSessionId.value === sessionId) await loadMessages(sessionId)
}

const creating = ref(false)
async function newSession(): Promise<void> {
  if (!canUse('ai', 'health')) return
  if (creating.value || sending.value || remaining.value || streaming.value || archivedMode.value) {
    return
  }
  const turn = permissionEpoch
  creating.value = true
  try {
    const session = await createSession()
    if (turn !== permissionEpoch) return
    drawer.value = false
    historySeq++
    messagesLoading.value = hasMore.value = historyFailed.value = false
    sessions.value = [session, ...sessions.value]
    activeSessionId.value = session.id
    messages.value = []
    await router.replace({ name: 'chat', params: { sessionId: session.id }, query: route.query })
  } catch (caught) {
    wait(toApiError(caught).retryAfter)
    ElMessage.error(toApiError(caught).message)
  } finally {
    creating.value = false
  }
}

async function refreshSessions(): Promise<void> {
  const seq = listSeq
  try {
    const page = await listSessions({ archived: archivedMode.value, page: 1, size: 100 })
    if (seq !== listSeq) return
    const current = activeSession.value
    sessions.value =
      current && !page.items.some((item) => item.id === current.id)
        ? [...page.items, current]
        : page.items
  } catch {
    // Keep the current list; the message stream already succeeded.
  }
}

let permissionEpoch = 0
let planSeq = 0
async function loadAdoptedPlans(): Promise<void> {
  try {
    const turn = ++planSeq
    const page = await listTrainingPlans({ status: 'adopted', page: 1, size: 100 })
    if (turn !== planSeq || !canUse('health')) return
    adoptedPlanIds.value = [
      ...new Set([...adoptedPlanIds.value, ...page.items.map((item) => item.id)]),
    ]
  } catch {
    // Plan status is supplementary; chat remains usable.
  }
}

async function adoptPlan(planId: number): Promise<void> {
  if (!canUse('health')) {
    ElMessage.warning('采纳训练计划前请先核对健康授权')
    return
  }
  if (adoptingPlanId.value) return
  const turn = permissionEpoch
  try {
    await ElMessageBox.confirm(
      '请确认已核对动作、负荷和注意事项。采纳后计划将保存到你的训练计划中。',
      '确认采纳计划',
      { customClass: 'chat-confirm', confirmButtonText: '确认采纳', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  if (turn !== permissionEpoch || !canUse('health') || adoptingPlanId.value) return
  adoptingPlanId.value = planId
  try {
    await adoptTrainingPlan(planId)
    if (turn !== permissionEpoch) return
    if (!adoptedPlanIds.value.includes(planId)) {
      adoptedPlanIds.value = [...adoptedPlanIds.value, planId]
    }
    ElMessage.success('已采纳训练计划')
  } catch (caught) {
    ElMessage.error(toApiError(caught).fields[0]?.message || toApiError(caught).message)
  } finally {
    adoptingPlanId.value = null
  }
}

// Keep the original id and confirmed upload only for an explicit retry after HTTP 429.
let retry:
  | {
      content: string
      image: File | null
      imageFileId: number | null
      messageId: string
      equipmentId: number | null
    }
  | undefined
const sending = ref(false)
const { remaining, wait } = useCooldown('chat')
async function send(): Promise<void> {
  if (creating.value || sessionsLoading.value || sending.value || remaining.value) return
  sending.value = true
  try {
    await sendOnce()
  } finally {
    sending.value = false
  }
}

async function sendOnce(): Promise<void> {
  if (!canUse('health', 'ai') || (pendingImage.value && !canUse('photo', 'vision'))) return
  const turn = permissionEpoch
  const content = composerText.value.trim()
  if ((!content && !pendingImage.value) || streaming.value) {
    return
  }
  if (activeSession.value?.archived) {
    ElMessage.warning('归档会话不能继续发送消息')
    return
  }
  const sessionId = activeSessionId.value
  if (!sessionId || !activeSession.value || messagesLoading.value || historyFailed.value) return
  const image = pendingImage.value
  if (retry?.image !== image || retry?.content !== content) retry = undefined
  let imageFileId = retry?.imageFileId ?? null
  if (pendingImage.value && !imageFileId) {
    try {
      const clean = await cleanImage(pendingImage.value)
      if (turn !== permissionEpoch) return
      const presign = await presignFile({
        purpose: 'chat_image',
        filename: clean.name,
        size_bytes: clean.size,
        content_type: clean.type,
      })
      if (turn !== permissionEpoch) return
      await uploadToOSS(clean, presign, () => undefined)
      if (turn !== permissionEpoch) return
      const confirmed = await confirmFile(presign.file_id)
      if (turn !== permissionEpoch) return
      imageFileId = confirmed.file_id
    } catch (caught) {
      wait(toApiError(caught).retryAfter)
      ElMessage.error(toApiError(caught).message)
      return
    }
  }

  const messageId = retry?.messageId ?? crypto.randomUUID()
  const now = new Date().toISOString()
  const tempId = -Date.now()
  const userMessage: ChatMessage = {
    id: tempId,
    message_id: messageId,
    role: 'user',
    content,
    image_file_id: imageFileId,
    status: 'completed',
    intent: null,
    error_key: null,
    created_at: now,
    completed_at: now,
  }
  const assistantMessage = reactive<ChatMessage>({
    id: tempId - 1,
    message_id: '',
    role: 'assistant',
    content: '',
    status: 'streaming',
    intent: null,
    error_key: null,
    created_at: now,
    completed_at: null,
    sources: [],
    structured: null,
    plan_id: null,
  })
  messages.value.push(userMessage, assistantMessage)
  composerText.value = ''
  pendingImage.value = null
  scrollToBottom()

  const equipmentId = retry?.equipmentId ?? equipmentContextId.value
  retry = undefined
  if (equipmentId) {
    await router.replace({ name: 'chat', params: { sessionId }, query: {} })
  }

  try {
    if (turn !== permissionEpoch) return
    await start(
      sessionId,
      messageId,
      content,
      equipmentId,
      {
        onEvent: (event) => {
          if (turn === permissionEpoch) applyStreamEvent(assistantMessage, event)
        },
        onAbort: () => {
          assistantMessage.status = 'cancelled'
          assistantMessage.completed_at = new Date().toISOString()
        },
      },
      imageFileId,
    )
  } catch (caught) {
    if (turn !== permissionEpoch) return
    const apiError = toApiError(caught)
    if (apiError.retryAfter) {
      wait(apiError.retryAfter)
      messages.value = messages.value.filter((m) => m.id !== tempId && m.id !== tempId - 1)
      composerText.value = content
      retry = { image, imageFileId, content, messageId, equipmentId }
      pendingImage.value = image
      streamError.value = null
      return
    }
    assistantMessage.status = 'failed'
    assistantMessage.error_key = apiError.errorKey
    assistantMessage.completed_at = new Date().toISOString()
    // The inline error remains available until the user retries.
  } finally {
    if (turn === permissionEpoch) messageList.value?.scrollToBottom(false)
    if (turn === permissionEpoch) await refreshSessions()
  }
}

function applyStreamEvent(message: ChatMessage, event: ChatStreamEvent): void {
  switch (event.type) {
    case 'meta':
      message.message_id = event.message_id
      break
    case 'delta':
      // The reviewed result carries the origin together with the full text.
      break
    case 'result':
      message.origin = event.origin
      message.content = event.content
      message.evidence = event.evidence ?? null
      message.intent = event.intent
      message.structured = event.structured ?? null
      message.plan_id = event.needs_clarification ? null : (event.plan_id ?? null)
      break
    case 'done':
      message.message_id = event.message_id
      message.status = event.finish_reason === 'completed' ? 'completed' : 'cancelled'
      message.completed_at = new Date().toISOString()
      break
    case 'error':
      message.status = 'failed'
      message.error_key = event.error_key
      ElMessage.error(event.message)
      break
    case 'sources':
      message.sources = event.items
      break
    case 'progress':
      break
  }
}

function stopGeneration(): void {
  stop()
}

async function togglePin(session: ChatSession): Promise<void> {
  try {
    await updateSession(session.id, { pinned: !session.pinned })
    await refreshSessions()
  } catch (caught) {
    ElMessage.error(toApiError(caught).message)
  }
}

async function renameSession(session: ChatSession): Promise<void> {
  const turn = permissionEpoch
  try {
    const result = await ElMessageBox.prompt('输入新的会话标题', '重命名会话', {
      inputValue: session.title || '新对话',
      inputPattern: /^.{1,100}$/,
      inputErrorMessage: '标题不能为空且不超过 100 个字符',
      customClass: 'chat-confirm',
      confirmButtonText: '保存',
      cancelButtonText: '取消',
    })
    if (turn !== permissionEpoch || !canUse('health', 'ai')) return
    await updateSession(session.id, { title: result.value.trim() })
    await refreshSessions()
  } catch (caught) {
    if (caught !== 'cancel' && caught !== 'close') {
      ElMessage.error(toApiError(caught).message)
    }
  }
}

async function archiveSession(session: ChatSession): Promise<void> {
  try {
    await updateSession(session.id, { archived: !session.archived })
    if (activeSessionId.value === session.id) {
      activeSessionId.value = null
      messages.value = []
      await router.replace({ name: 'chat' })
    }
    await loadSessions()
  } catch (caught) {
    ElMessage.error(toApiError(caught).message)
  }
}

async function removeSession(session: ChatSession): Promise<void> {
  const turn = permissionEpoch
  try {
    await ElMessageBox.confirm('删除后消息将不可恢复，确认删除？', '删除会话', {
      type: 'warning',
      customClass: 'chat-confirm',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    if (turn !== permissionEpoch) return
    await deleteSession(session.id)
    if (activeSessionId.value === session.id) {
      activeSessionId.value = null
      messages.value = []
      await router.replace({ name: 'chat' })
    }
    await loadSessions()
  } catch (caught) {
    if (caught !== 'cancel' && caught !== 'close') {
      ElMessage.error(toApiError(caught).message)
    }
  }
}

async function toggleArchivedMode(): Promise<void> {
  if (streaming.value || creating.value || sending.value) {
    ElMessage.warning('请先停止当前生成')
    return
  }
  archivedMode.value = !archivedMode.value
  activeSessionId.value = null
  messages.value = []
  await router.replace({ name: 'chat' })
  await loadSessions()
}

watch(
  () => route.params.sessionId,
  (value) => {
    const sessionId = parseSessionId(value)
    if (!sessionId && activeSessionId.value) {
      activeSessionId.value = null
      messages.value = []
      archivedMode.value = false
      void loadSessions()
    }
    if (sessionId && sessionId !== activeSessionId.value) {
      activeSessionId.value = null
      messages.value = []
      if (!sessions.value.some((item) => item.id === sessionId)) {
        void loadSessions()
        return
      }
      activeSessionId.value = sessionId
      void loadMessages(sessionId)
    }
  },
)

watch(
  [() => canUse('health'), () => canUse('health', 'ai'), () => canUse('photo', 'vision')],
  ([health, chat, images]) => {
    permissionEpoch++
    retry = undefined
    stop()
    if (!chat) composerText.value = ''
    if (!images) pendingImage.value = null
    if (health) void loadAdoptedPlans()
    else {
      planSeq++
      adoptedPlanIds.value = []
    }
  },
  { immediate: true },
)
onMounted(() => {
  void loadSessions()
})
watch(
  activeSessionId,
  () => {
    permissionEpoch++
    retry = undefined
    historySeq++
    stop()
    messagesLoading.value = false
    streamError.value = null
    pendingImage.value = null
    composerText.value = ''
  },
  { flush: 'sync' },
)
onBeforeUnmount(() => {
  planSeq++
  permissionEpoch++
  historySeq++
  listSeq++
  stop()
})
</script>

<template>
  <section
    class="chat-page"
    :style="{ '--visible': viewportHeight ? viewportHeight + 'px' : '100dvh' }"
  >
    <div class="chat-shell">
      <component
        :is="narrow ? ElDrawer : 'div'"
        v-bind="
          narrow
            ? {
              modelValue: drawer,
              direction: 'ltr',
              size: 'min(330px,90vw)',
              title: '会话管理',
              class: 'chat-drawer',
            }
            : { class: 'sidebar' }
        "
        @update:model-value="drawer = $event"
      >
        <ConversationList
          :writable="canUse('health', 'ai')"
          :busy="sending || creating || sessionsLoading"
          :cooling="remaining > 0"
          :sessions="sessions"
          :active-id="activeSessionId"
          :archived="archivedMode"
          :loading="sessionsLoading"
          @select="selectSession"
          @create="newSession"
          @toggle-archived="toggleArchivedMode"
          @pin="togglePin"
          @rename="renameSession"
          @archive="archiveSession"
          @delete="removeSession"
        />
      </component>
      <section class="chat-panel">
        <header class="chat-panel__header">
          <el-button v-if="narrow" round @click="drawer = true">☰ 会话</el-button>
          <div>
            <h2>{{ headerTitle }}</h2>
            <p v-if="activeSession?.archived">该会话已归档</p>
            <p v-if="equipmentContextId" class="chat-panel__equipment">
              已带入器械 #{{ equipmentContextId }}，仅作用于下一条消息
            </p>
          </div>
          <el-button v-if="messageList?.away" round @click="scrollToBottom">↓ 回到底部</el-button>
          <span v-if="streaming" class="chat-panel__status">生成中…</span>
        </header>

        <div v-if="historyFailed || streamError" class="chat-retry">
          <span>请重新加载会话，核对已保存的消息。</span>
          <el-button :disabled="streaming" @click="loadSessions()"> 重新加载 </el-button>
        </div>
        <p v-if="remaining && !activeSession" role="status">
          请求过于频繁，请在 {{ remaining }} 秒后再试。
        </p>
        <div v-if="!activeSession && sessionsLoading" role="status">正在读取会话…</div>
        <div v-else-if="!activeSession" class="chat-panel__empty">
          <router-link v-if="!canUse('health', 'ai')" to="/privacy">聊天前查看分项授权</router-link>
          <p v-else>
            {{ archivedMode ? '归档会话不可继续对话。' : '选择已有会话，或新建一个会话。' }}
          </p>
          <el-button
            v-if="!archivedMode && canUse('ai', 'health')"
            :disabled="creating || sessionsLoading || remaining > 0"
            type="primary"
            @click="newSession"
          >
            新建会话
          </el-button>
        </div>

        <template v-else>
          <MessageList
            ref="messageList"
            :messages="messages"
            :loading="messagesLoading"
            :has-more="hasMore"
            :adopted-plan-ids="adoptedPlanIds"
            :adopting-plan-id="adoptingPlanId"
            @load-more="loadEarlier"
            @adopt="adoptPlan"
          />
          <el-alert
            v-if="streamError"
            class="chat-panel__error"
            type="error"
            :title="streamError.message"
            :closable="false"
            show-icon
          />
          <div
            v-if="
              !messages.length &&
                !messagesLoading &&
                !sessionsLoading &&
                !historyFailed &&
                canUse('ai', 'health') &&
                !activeSession.archived
            "
            class="examples"
          >
            <el-button v-for="q in examples" :key="q" size="small" round @click="composerText = q">
              {{ q }}
            </el-button>
          </div>
          <p v-if="remaining" role="status">请求过于频繁，请在 {{ remaining }} 秒后再发送。</p>
          <router-link v-if="!canUse('ai', 'health')" to="/privacy">
            查看历史或删除会话仍可用，聊天需开启健康和 AI 授权
          </router-link>
          <ChatComposer
            v-else
            v-model="composerText"
            :image-file="pendingImage"
            :streaming="streaming"
            :disabled="
              creating ||
                remaining > 0 ||
                (sending && !streaming) ||
                sessionsLoading ||
                messagesLoading ||
                historyFailed ||
                Boolean(activeSession.archived)
            "
            @select-image="pendingImage = $event"
            @remove-image="pendingImage = null"
            @send="send"
            @stop="stopGeneration"
          />
        </template>
      </section>
    </div>
  </section>
</template>

<style scoped>
.examples,
.chat-retry {
  padding: 10px 20px;
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
  color: #606266;
  font-size: 13px;
}

.examples .el-button {
  margin-left: 0;
}

.chat-page {
  max-width: 1180px;
  margin: 0 auto;
  padding: 0;
}

.chat-shell {
  display: flex;
  height: calc(
    var(--visible) - var(--lf-header) - var(--lf-dock) - 2 * var(--lf-space) -
      env(safe-area-inset-top) - 2px
  );
  min-height: 320px;
  max-height: 920px;
  overflow: hidden;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  background: #fff;
  box-shadow: 0 12px 32px rgb(31 45 80 / 8%);
}

.chat-panel {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.chat-panel__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--lf-line);
}

.chat-panel__header h2 {
  margin: 0;
  font-size: 18px;
}

.chat-panel__header p {
  margin: 4px 0 0;
  color: var(--lf-muted);
  font-size: 12px;
}

.chat-panel__status {
  color: var(--lf-action);
  font-size: 13px;
}

.chat-panel__empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: var(--lf-muted);
  font-size: 14px;
}

.chat-panel__error {
  margin: 0 20px 8px;
}

.sidebar {
  width: 280px;
}
.chat-panel {
  overflow: auto;
}
.chat-panel > * {
  flex-shrink: 0;
}
.chat-panel__header {
  gap: 10px;
}
.chat-panel__header div {
  min-width: 0;
  flex: 1;
}
.chat-panel__header h2 {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.chat-panel > a,
.chat-panel > p {
  padding: 14px;
  color: var(--lf-action);
  margin: 0;
}
.chat-panel__error {
  margin: 0;
}
.examples .el-button {
  height: auto;
  min-height: 44px;
  white-space: normal;
}
.chat-shell :deep(.chat-drawer .el-drawer__body) {
  padding: 0;
}
.chat-shell :deep(.chat-drawer .el-drawer__header) {
  margin: 0;
  padding: 16px;
  color: var(--lf-pine);
}
.chat-shell :deep(.el-drawer__close-btn) {
  min-width: 44px;
  min-height: 44px;
}
.chat-shell :deep(.chat-drawer .conversations) {
  width: 100%;
  padding-bottom: env(safe-area-inset-bottom);
}
@media (max-width: 860px) {
  .chat-panel__header {
    padding: 6px 10px;
  }
  .chat-panel__header h2 {
    font-size: 16px;
  }
  .examples {
    flex-wrap: nowrap;
    overflow: auto;
    padding: 6px 10px;
  }
  .examples .el-button {
    white-space: nowrap;
  }
  .chat-page {
    margin: calc(6px - var(--lf-space)) -6px;
  }
  .chat-shell {
    height: calc(
      var(--visible) - var(--lf-header) - var(--lf-dock) - env(safe-area-inset-top) - 14px
    );
  }
}
:global(.el-message-box.chat-confirm) {
  border-radius: 20px;
  max-width: calc(100vw - 32px);
  padding: 20px;
  --el-color-primary: #25482d;
}
:global(.chat-confirm .el-button) {
  min-height: 44px;
  border-radius: 22px;
}
:global(.chat-confirm .el-button--primary) {
  background: #25482d;
  border-color: #25482d;
}
</style>
