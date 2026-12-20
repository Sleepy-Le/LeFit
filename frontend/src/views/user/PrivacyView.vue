<script setup lang="ts">
import RightsPanel from '@/components/legal/RightsPanel.vue'
import { useRoute } from 'vue-router'
import { useCooldown } from '@/composables/useCooldown'
import { onMounted, onUnmounted, watch, nextTick, ref } from 'vue'
import {
  decide,
  history,
  status,
  titles,
  noticeVersion,
  type Decision,
  type Entry,
  type Purpose,
  type Status,
} from '@/api/privacy'
import { toApiError } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
const auth = useAuthStore()
const state = ref<Status>()
const entries = ref<Entry[]>([])
const busy = ref(false)
const error = ref('')
const actions = { grant: '同意', withdraw: '撤回', deny: '拒绝' }
const details: Record<Purpose, string> = {
  health:
    '为记录变化、适配训练和提示限制，保存身体指标、目标、伤病与医嘱限制、每日疲劳疼痛和训练情况。姿态视频只在浏览器处理，服务器保存事件、统计与报告。泄露可能暴露病史，误判可能影响训练安全。可跳过，关闭后暂停档案、状态、训练与姿态功能。',
  ai: '聊天与追问需另开健康授权。文本模型使用你的问题、本次授权期间的近期对话、摘要、所选记录的必要统计和目标、经验、伤病确认状态等，生成回答、标题、摘要及姿态点评。检索可能将问题发给向量服务。手帐润色只发送自选短句、餐数及照片数。输入可能暴露隐私，建议可能有误。可随时退出 AI。',
  photo:
    '只为私有展示与制作贴纸，把去除定位等元数据的图片传至阿里云 OSS，经本站服务生成贴纸。画面仍可能暴露脸部与住址，请先遮挡。撤回停止新上传和制图。',
  vision:
    '需先同意照片存储。把你选择的餐照或聊天图片和问题交给视觉模型估算食物和份量。画面可能暴露健康习惯，结果可能错误。生活照不参与识别。撤回停止新识别，可手动录入。',
  memory:
    '需先同意健康与 AI。为跨会话检索，保存你主动选择的摘要、偏好、反馈，将内容与查询主题送向量服务，匹配片段可用于 AI 回答。可能推断生活规律。关闭停止保存与检索、清理索引，保留列表。再次开启会重建索引，可在长期记忆页另行清空。',
}

const route = useRoute()
const { remaining, wait } = useCooldown('privacy')
const paths: Record<Purpose, string> = {
  health: '关闭后仍可浏览器械、写手帐和手动记饮食。撤回也会关闭长期记忆。',
  ai: '可继续手写手帐、查阅对话。撤回也会关闭长期记忆。',
  photo: '仍可用文字记录生活。撤回也会关闭云端图片识别。',
  vision: '需要照片存储授权。关闭后可手动记饮食。',
  memory: '需要健康和 AI 授权。关闭后仍可查阅和删除已有记忆。',
}
function ready(p: Purpose) {
  const available = (key: Purpose) =>
    state.value?.allowed[key] && !state.value.unavailable?.includes(key)
  return p === 'memory'
    ? available('health') && available('ai')
    : p !== 'vision' || available('photo')
}
function decision(p: Purpose) {
  const last = entries.value.find((e) => e.purpose === p)
  if (!last) return '尚未选择'
  if (last.version !== noticeVersion) return '需重新确认'
  return last.action === 'deny' ? '已拒绝' : last.action === 'withdraw' ? '已撤回' : '未生效'
}
let sequence = 0
async function load(message = '') {
  const id = ++sequence
  busy.value = true
  error.value = message
  state.value = undefined
  try {
    const [s, rows] = await Promise.all([status(), history()])
    if (id !== sequence) return
    if (s.version !== noticeVersion) throw new Error()
    state.value = s
    entries.value = rows
  } catch (e) {
    if (id !== sequence) return
    wait(toApiError(e).retryAfter)
    error.value = '无法获取当前授权或版本已更新，请刷新后重试。'
  } finally {
    if (id === sequence) busy.value = false
  }
}
async function change(p: Purpose, action: Decision) {
  if (!state.value || busy.value || remaining.value) return
  if (
    action === 'grant' &&
    (auth.user?.pending_confirmations || !ready(p) || state.value.unavailable?.includes(p))
  )
    return
  const id = ++sequence
  busy.value = true
  error.value = ''
  try {
    const updated = await decide(state.value, p, action)
    try {
      localStorage.setItem('lefit-privacy-change', String(Date.now()))
    } catch {
      if (id === sequence) error.value = '其他标签页无法同步，请手动刷新。'
    }
    if (id !== sequence) return
    if (updated.version !== noticeVersion) throw new Error()
    state.value = updated
    const rows = await history()
    if (id === sequence) entries.value = rows
  } catch (e) {
    if (id !== sequence) return
    const failure = toApiError(e)
    if (failure.errorKey === 'PRIVACY_CHANGED' || failure.code === 1019)
      return load('授权已变化，请核对最新状态后重新选择。')
    wait(failure.retryAfter)
    state.value = undefined
    error.value = failure.message + ' 请重新读取状态，核对后再操作。'
  } finally {
    if (id === sequence) busy.value = false
  }
}
function sync(event: StorageEvent) {
  if (event.key === 'lefit-privacy-change') void load()
}
async function jump() {
  await nextTick()
  if (['#rights', '#tickets', '#clear', '#choices', '#history'].includes(route.hash)) {
    const target = document.getElementById(route.hash.slice(1))
    target?.focus({ preventScroll: true })
    target?.scrollIntoView()
  }
}
watch(() => route.hash, jump)
onMounted(async () => {
  window.addEventListener('storage', sync)
  await load()
  await jump()
})
onUnmounted(() => {
  sequence++
  window.removeEventListener('storage', sync)
})
</script>
<template>
  <section class="choices">
    <h1>隐私与安全</h1>
    <nav aria-label="隐私设置">
      <router-link
        v-for="(label, hash) in {
          '#choices': '分项授权',
          '#history': '授权历史',
          '#rights': '数据管理',
          '#tickets': '投诉与申请',
        }"
        :key="hash"
        :class="{ selected: hash === (route.hash || '#choices') }"
        :to="{ hash, query: route.query }"
      >
        {{ label }}
      </router-link>
    </nav>

    <p>
      版本
      {{
        noticeVersion
      }}。各用途默认关闭，可随时在这里撤回。注册确认、相机权限和风险提示都不会开启这些用途。
    </p>
    <details>
      <summary>数据保留、外部服务与风险说明</summary>
      <p>
        业务记录和附件跨登录保留至主动删除、用途结束或不再必要时，法定留存除外。撤回会停止新处理，无法收回已发送的请求，也不会清空历史。可从聊天、饮食和长期记忆页查阅或删除，其他记录请通过<a
          href="/legal/privacy"
        >隐私政策</a>中的邮箱申请查阅、删除。
      </p>
      <p>
        默认文本接口为 DeepSeek
        开放平台（杭州深度求索人工智能基础技术研究有限公司），公开条款允许特定情况下使用输入输出训练。阿里云
        OSS/STS
        用于存储，百炼用于视觉和向量，百炼声明不用于训练但会留存调用数据。实际合同、地区、期限及出境情况待核实。核实前请勿提交真实敏感资料。
      </p>
    </details>
    <p class="alternatives">
      <router-link to="/equipment">浏览器械</router-link> ·
      <router-link to="/checkin?section=food">手动记饮食</router-link> ·
      <router-link to="/memories">管理记忆</router-link>
    </p>

    <p v-if="auth.user?.pending_confirmations">请先复核协议。当前仍可拒绝或撤回授权。</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy && !state" role="status">正在读取授权…</p>
    <button class="refresh" :disabled="busy || remaining > 0" @click="load()">
      {{ remaining ? remaining + ' 秒后重试' : '重新读取状态' }}
    </button>
    <h2 id="choices" tabindex="-1">分项授权</h2>
    <template v-if="state">
      <div class="purposes">
        <section v-for="(label, p) in titles" :key="p" :data-purpose="p">
          <header>
            <h3>{{ label }}</h3>
            <strong
              aria-live="polite"
              :class="{ on: state.allowed[p] && !state.unavailable?.includes(p) }"
            >
              {{
                state.unavailable?.includes(p)
                  ? '服务不可用'
                  : state.allowed[p]
                    ? '已开启'
                    : decision(p)
              }}</strong>
          </header>
          <p>{{ details[p] }}</p>
          <p class="path">{{ paths[p] }}</p>
          <p v-if="state.unavailable?.includes(p)">
            该外部处理尚未开放，暂不能授权或使用。{{
              state.allowed[p] ? '此前已同意，仍可撤回。' : decision(p)
            }}
          </p>
          <div class="actions">
            <button v-if="state.allowed[p]" :disabled="busy" @click="change(p, 'withdraw')">
              撤回
            </button>
            <template v-else>
              <button
                class="grant"
                :disabled="
                  busy ||
                    !!auth.user?.pending_confirmations ||
                    state.unavailable?.includes(p) ||
                    !ready(p)
                "
                @click="change(p, 'grant')"
              >
                单独同意并开启
              </button>
              <button :disabled="busy" @click="change(p, 'deny')">拒绝</button>
            </template>
          </div>
        </section>
      </div>
      <section id="history" tabindex="-1">
        <h2>授权历史</h2>
        <p v-if="!entries.length">暂无决定</p>
        <p v-for="e in entries" :key="e.id">
          {{ new Date(e.decided_at).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai' }) }} ·
          {{ titles[e.purpose] }} · {{ actions[e.action] }} · {{ e.version }}
        </p>
      </section>
    </template>
    <RightsPanel />
  </section>
</template>
<style scoped>
.choices {
  max-width: 68rem;
  margin: auto;
  line-height: 1.7;
  color: var(--lf-muted);
}
h1,
h2,
h3 {
  color: var(--lf-text);
  margin: 0;
}
h1 {
  font-size: var(--lf-title);
}
h2 {
  font-size: 1.25rem;
  margin-top: 20px;
}
h3 {
  font-size: 1.08rem;
}
nav,
.actions,
header {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}
nav {
  margin: 14px 0;
  display: grid;
  grid-template-columns: repeat(4, 1fr);
}
nav a,
button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: white;
  border: 1px solid #cad5c8;
  border-radius: 16px;
  padding: 6px 16px;
  font: inherit;
  min-height: 44px;
}
button,
a,
summary {
  color: var(--lf-action);
  cursor: pointer;
  font-weight: 600;
}
summary,
p a {
  min-height: 44px;
  line-height: 44px;
}
p a {
  display: inline-block;
  text-decoration: underline;
}
.alternatives {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}
p {
  margin: 6px 0;
}
button:disabled {
  background: #edf0eb;
  color: #626d63;
  cursor: default;
}
.grant:enabled {
  background: var(--lf-pine);
  color: white;
}
header {
  justify-content: space-between;
}
strong {
  border-radius: 22px;
  background: #f6f2eb;
  padding: 3px 10px;
  font-size: 0.875rem;
}
.on,
.path,
nav a:hover,
nav a.selected {
  background: var(--lf-tint);
  color: var(--lf-action);
}
.refresh {
  float: right;
  font-size: 0.88rem;
}
#choices {
  line-height: 44px;
  margin: 0;
}
.purposes {
  clear: both;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  margin-top: 14px;
}
[data-purpose],
#history {
  display: flex;
  flex-direction: column;
  padding: clamp(16px, 2vw, 24px);
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
}
.path {
  margin-top: auto;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 0.9rem;
}
.actions {
  margin-top: 10px;
}
#history {
  margin-top: 16px;
  max-height: 22rem;
  overflow: auto;
}
#history h2 {
  margin: 0;
}
[role='alert'] {
  color: #96321e;
}
@media (max-width: 767px) {
  .purposes {
    grid-template-columns: minmax(0, 1fr);
  }
  nav {
    grid-template-columns: repeat(2, 1fr);
  }
  nav a {
    padding: 6px;
  }
}
</style>
