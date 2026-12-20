<script setup lang="ts">
import { useCooldown } from '@/composables/useCooldown'
import { useRoute } from 'vue-router'
import { computed, onMounted, ref, watch } from 'vue'
import { http } from '@/api/http'
import { toApiError } from '@/api/errors'
import { site } from '@/legal/site'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{ admin?: boolean }>()
const auth = useAuthStore()
const base = props.admin ? '/admin/rights' : '/rights'
const kinds = { privacy: '隐私申请', complaint: '投诉', report: '举报', appeal: '误判申诉' }
const labels = { received: '已收到', processing: '处理中', answered: '已答复' }
const stages = {
  private: '核查私有索引及缓存',
  objects: '清理对象版本',
  rescan: '等待凭证过期后复扫',
  review: '待人工复核',
  reviewed: '已记录复核，留存和备份以人工核实为准',
}
type Ticket = {
  id: number
  kind: keyof typeof kinds
  state: keyof typeof labels
  body: string
  reply: string
  created_at: string
}
type Job = {
  id: number
  receipt: string
  stage: keyof typeof stages
  attempts: number
  last_error: string
  due: string
}
type Box = { tickets: Ticket[]; jobs?: Job[]; grant?: { receipt: string; expires_at: string } }
const actions = {
  export: '申请导出',
  metric: '删除一条身体指标',
  condition: '删除一条伤病记录',
  journal: '删除一页手帐及润色记录',
  clear: '清空长期记忆',
  close: '永久注销账号',
}
const box = ref<Box>()
const kind = ref('privacy')
const body = ref('')
const action = ref<keyof typeof actions>(location.hash === '#clear' ? 'clear' : 'export')
const route = useRoute()
const { remaining, wait } = useCooldown('rights')
const password = ref('')
const record = ref<number>()
const busy = ref(false)
const ticketFeedback = ref(false)
const note = ref('')
const receipt = ref('')
watch(
  () => route.hash,
  (hash) => {
    if (!props.admin) {
      resetAction()
      if (hash === '#clear') action.value = 'clear'
      else if (action.value === 'clear' || action.value === 'close') action.value = 'export'
    }
  },
)
const reference = computed(() =>
  typeof route.query.ref === 'string' && /^[A-Za-z0-9_-]{1,128}$/.test(route.query.ref)
    ? route.query.ref
    : '',
)
async function lookup() {
  const { data } = await http.post(base + '/lookup', { receipt: receipt.value })
  return stages[data.data.stage as keyof typeof stages]
}
const replies = ref<Record<number, string>>({})
async function load() {
  box.value = (await http.get(base)).data.data
}
async function run(work?: () => Promise<string>) {
  if (busy.value || (!props.admin && remaining.value)) return
  const owner = auth.user?.id
  busy.value = true
  ticketFeedback.value = work === submit || !work
  note.value = ''
  try {
    note.value = work ? await work() : ''
    if (owner && owner === auth.user?.id) await load()
  } catch (e) {
    const failure = toApiError(e)
    if (!props.admin && failure.retryAfter) {
      wait(failure.retryAfter)
      return
    }
    note.value += ' ' + failure.message + ' 请刷新进度后再操作。'
  } finally {
    busy.value = false
  }
}
async function submit() {
  const { data } = await http.post(base + '/tickets', { kind: kind.value, body: body.value })
  body.value = ''
  return '已收到，回执 #' + data.data.id
}
function resetAction() {
  password.value = ''
  record.value = undefined
}
function cancelAction() {
  resetAction()
  action.value = 'export'
}
async function verify() {
  const owner = auth.user?.id
  const op = action.value
  if (
    !window.confirm(
      '确认' + actions[op] + '？' + (op === 'export' ? '请妥善保管下载件。' : '操作无法撤销。'),
    )
  ) {
    password.value = ''
    return ''
  }
  const payload = {
    action: op,
    password: password.value,
    confirm: op,
    id: ['journal', 'condition', 'metric'].includes(op) ? record.value : undefined,
  }
  password.value = ''
  const { data } = await http.post(base + '/actions', payload)
  if (op === 'close') {
    if (owner !== auth.user?.id) return ''
    auth.endSession()
    window.alert(
      '账号已注销，外部清理和复核仍在进行。请保存回执 ' +
        data.data.receipt +
        '，通过法律与帮助中的邮箱查询进度。',
    )
    location.replace('/legal/privacy#contact')
    return ''
  }
  record.value = undefined
  if (op === 'export') return '下载已就绪，十分钟内有效。'
  return op === 'clear'
    ? '记忆已停止引用，后台索引清理进度请到长期记忆页查看。'
    : '已删除选定记录。'
}
async function download() {
  const owner = auth.user?.id
  const { data } = await http.post(
    base + '/download',
    { receipt: box.value?.grant?.receipt },
    { timeout: 600000 },
  )
  if (!data?.data?.complete || !owner || owner !== auth.user?.id) throw new Error()
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([JSON.stringify(data.data)], { type: 'application/json' }))
  a.download = 'lefit-v1.json'
  try {
    a.click()
  } finally {
    URL.revokeObjectURL(a.href)
  }
  return '已生成个人副本，请在私人设备保存。'
}
async function revoke() {
  await http.delete(base + '/export')
  return '已撤销下载。'
}
function handle(id: number, step: string) {
  if (step === 'review' && !confirm('已核对清理计数、处理商、备份及留存台账，确认记录复核？'))
    return
  void run(async () => {
    await http.post(base + '/' + id, {
      action: step,
      reply: step === 'answer' ? replies.value[id] : '',
    })
    delete replies.value[id]
    return '进度已更新。'
  })
}
onMounted(() => run())
</script>
<template>
  <section id="rights" :class="{ personal: !admin }" tabindex="-1">
    <h2>{{ admin ? '工单与注销复核' : '查阅、复制与管理个人数据' }}</h2>
    <template v-if="!admin">
      <p>
        <a href="/legal" target="_blank" rel="noopener">协议与隐私政策</a> ·
        <router-link to="/profile/edit">更正或补充档案</router-link> ·
        <router-link to="/memories">管理记忆</router-link> ·
        <router-link to="/chat">删除会话</router-link> ·
        <router-link to="/checkin">修改或删除饮食</router-link>
      </p>
      <p>
        退出仅结束会话，停用会暂停访问。撤回授权后保留历史。如需其他限制、更正或删除，请提交隐私申请。
      </p>
      <p>
        JSON
        副本含账号、档案、训练计划与实际记录、状态、饮食、手帐、姿态、聊天来源、记忆、授权和工单。图片请在原记录取回，无法访问时可申请协助。
      </p>
      <p>
        分项删除不清除原照片、其他记录或历史对话中的副本。删除伤病记录会影响训练限制，请先核对。清空记忆保留原始记录。
      </p>
      <strong v-if="action === 'close'" class="danger">注销不可撤销，全部会话失效，账号、工单与业务记录一并删除。请先下载需要的资料。已签发的地址和凭证可能短时有效，外部清理、备份到期和依法留存另行复核。</strong>
      <form id="clear" tabindex="-1" @submit.prevent="run(verify)">
        <label>操作
          <select v-model="action" :disabled="busy" aria-label="操作" @change="resetAction">
            <option v-for="(label, key) in actions" :key="key" :value="key">{{ label }}</option>
          </select></label>
        <label v-if="['metric', 'condition', 'journal'].includes(action)">副本中的记录 id <input v-model.number="record" type="number" min="1" required></label>
        <label>当前密码
          <input
            v-model="password"
            :disabled="busy"
            type="password"
            autocomplete="current-password"
            required
          ></label>
        <button
          class="primary"
          :class="{ close: action === 'close' }"
          :disabled="busy || remaining > 0"
        >
          {{ actions[action] }}
        </button>
        <button
          type="button"
          :disabled="busy"
          @click="cancelAction"
        >
          取消
        </button>
      </form>
      <p v-if="box?.grant?.receipt">
        有效至 {{ new Date(box.grant.expires_at).toLocaleString() }}
        <button :disabled="busy || remaining > 0" @click="run(download)">下载 JSON</button>
        <button :disabled="busy || remaining > 0" @click="run(revoke)">撤销下载</button>
      </p>
      <p v-if="remaining" role="status">请求频繁，请在 {{ remaining }} 秒后手动重试。</p>
      <p v-else-if="note && !ticketFeedback" role="status">{{ note }}</p>
      <div id="tickets" tabindex="-1" :class="{ target: route.hash === '#tickets' }">
        <h2>投诉、举报与申请</h2>
        <p>
          仅提交必要说明或内容编号，不自动附加聊天和档案。管理员受理后在此答复。{{
            site?.feedback || '反馈期限尚未公布，请通过法律与帮助联系运营者。'
          }}
        </p>
        <p v-if="reference">
          相关内容编号 {{ reference }}
          <button
            type="button"
            :disabled="
              busy || body.includes(reference) || body.length + reference.length + 6 > 1000
            "
            @click="body = '内容编号 ' + reference + ' ' + body"
          >
            填入编号
          </button>
        </p>
        <form @submit.prevent="run(submit)">
          <select v-model="kind" aria-label="申请类别">
            <option v-for="(name, key) in kinds" :key="key" :value="key">{{ name }}</option>
          </select>
          <textarea
            v-model.trim="body"
            :disabled="busy"
            aria-label="申请说明"
            placeholder="请勿填写密码、证件或病历"
            required
            maxlength="1000"
          />
          <button class="primary" :disabled="busy || !body || remaining > 0">提交工单</button>
        </form>
      </div>
    </template>
    <form v-if="admin" @submit.prevent="run(lookup)">
      <label>注销回执 <input v-model.trim="receipt" required maxlength="36"></label>
      <button :disabled="busy">核实进度</button>
    </form>
    <p v-if="admin" role="status">{{ note }}</p>
    <p v-else-if="remaining">请在 {{ remaining }} 秒后手动重试。</p>
    <p v-else-if="ticketFeedback" role="status">{{ note }}</p>
    <button :disabled="busy || (!admin && remaining > 0)" @click="run()">刷新进度</button>
    <article v-for="t in box?.tickets" :key="t.id">
      <strong>#{{ t.id }} {{ kinds[t.kind] }} · {{ labels[t.state] }}</strong>
      {{ new Date(t.created_at).toLocaleString() }}
      <p>{{ t.body }}</p>
      <p v-if="t.reply">答复 · {{ t.reply }}</p>
      <template v-if="admin">
        <button v-if="t.state === 'received'" :disabled="busy" @click="handle(t.id, 'accept')">
          受理
        </button>
        <template v-else>
          <textarea v-model="replies[t.id]" maxlength="1000" aria-label="答复" />
          <button :disabled="busy || !replies[t.id]?.trim()" @click="handle(t.id, 'answer')">
            答复并办结
          </button>
        </template>
      </template>
    </article>
    <article v-for="j in box?.jobs" :key="j.receipt">
      回执 {{ j.receipt }} · {{ stages[j.stage] }} · 累计执行 {{ j.attempts }} 次
      <p v-if="j.stage !== 'review'">
        下次检查 {{ new Date(j.due).toLocaleString() }} {{ j.last_error }}
      </p>
      <button v-if="j.last_error" :disabled="busy" @click="handle(j.id, 'retry')">重试</button>
      <button v-if="j.stage === 'review'" :disabled="busy" @click="handle(j.id, 'review')">
        记录人工复核
      </button>
    </article>
  </section>
</template>
<style scoped>
section {
  overflow-wrap: anywhere;
  line-height: 1.7;
}
form {
  display: flex;
  align-items: end;
  flex-wrap: wrap;
  gap: 0.65rem;
  margin: 1rem 0;
}
input,
select,
textarea,
button {
  padding: 0.55rem;
  max-width: 100%;
  box-sizing: border-box;
  font: inherit;
}
textarea {
  width: 100%;
  min-height: 5rem;
}
article {
  margin: 1rem 0;
  padding: 0.75rem;
  background: #f3f7fa;
  white-space: pre-wrap;
}
a {
  color: #174ea6;
  text-decoration: underline;
}

.personal {
  margin: 24px auto;
  padding: var(--lf-space);
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  color: var(--lf-muted);
}
.personal h2 {
  color: var(--lf-text);
  font-size: 1.25rem;
  margin-top: 0;
}
.personal a {
  color: var(--lf-action);
  display: inline-block;
  line-height: 44px;
}
.personal:has(.target) {
  padding-bottom: max(var(--lf-space), calc(100dvh - var(--lf-dock) - var(--lf-header) - 510px));
}
.personal #tickets {
  border-top: 1px solid var(--lf-line);
  padding-top: 24px;
  margin-top: 24px;
}
.personal form,
.personal article {
  background: var(--lf-tint);
  border-radius: 16px;
  padding: 16px;
}
.personal label {
  min-width: 0;
  flex: 1 1 210px;
}
.personal :is(input, select, textarea, button) {
  border: 1px solid #bacbb8;
  background: white;
  border-radius: 12px;
  min-height: 44px;
  color: var(--lf-text);
}
.personal input,
.personal label select {
  display: block;
  width: 100%;
  margin-top: 4px;
}
.personal button {
  cursor: pointer;
  padding-inline: 16px;
  color: var(--lf-action);
}
.personal .primary {
  background: var(--lf-pine);
  color: white;
}
.personal .danger {
  display: block;
  padding: 16px;
  background: #fff4ee;
  color: #8d3021;
  border-radius: 14px;
}
.personal .close {
  background: #942e1f;
}
.personal button:disabled {
  opacity: 0.65;
  cursor: default;
}
.personal textarea {
  min-height: 130px;
}
@media (max-width: 640px) {
  .personal label,
  .personal form > select {
    flex-basis: 100%;
  }
  .personal form {
    padding: 12px;
  }
}
</style>
