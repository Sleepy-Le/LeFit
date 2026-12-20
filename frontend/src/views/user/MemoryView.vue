<script setup lang="ts">
import { usePermission } from '@/api/privacy'
import { computed, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '@/stores/auth'
import { toApiError } from '@/api/errors'
import {
  loadMemories,
  updateMemories,
  sources,
  states,
  type Page,
  type Memory,
  type Source,
  type Change,
} from '@/api/memories'

const auth = useAuthStore()
const can = usePermission()
const limited = computed(() => !can('health', 'ai', 'memory'))
const page = ref<Page>(),
  busy = ref(false),
  error = ref('')
const source = ref<Source>('preference'),
  day = ref(''),
  text = ref('')
const editing = ref<Memory>(),
  draft = ref('')
const manual = (s: Source) => s === 'preference' || s === 'feedback'
const writing = computed(() => manual(source.value))
let serial = 0
let timer: number | undefined
let token = ''
watch([source, day, text], () => {
  token = ''
})
function reset() {
  window.clearTimeout(timer)
  serial++
  busy.value = false
  page.value = undefined
  editing.value = undefined
  day.value = text.value = draft.value = error.value = token = ''
}
function sync(event: StorageEvent) {
  if (event.key !== 'lefit-privacy-change') return
  reset()
  void run()
}
window.addEventListener('storage', sync)
onUnmounted(() => {
  window.removeEventListener('storage', sync)
  reset()
})
watch(
  () => auth.user?.id,
  (id) => {
    reset()
    if (id !== undefined) void run()
  },
  { immediate: true },
)

async function run(cmd?: Change, background = false) {
  if (
    busy.value ||
    !auth.user ||
    (cmd && cmd.action !== 'delete' && (limited.value || !page.value?.enabled))
  )
    return
  window.clearTimeout(timer)
  const turn = ++serial
  if (!background) busy.value = true
  error.value = ''
  try {
    const data =
      cmd && page.value ? await updateMemories(page.value.consent, cmd) : await loadMemories()
    if (turn !== serial) return
    if (
      editing.value &&
      !data.items.some((i) => i.id === editing.value?.id && i.version === editing.value?.version)
    ) {
      editing.value = undefined
      draft.value = ''
    }
    if (!data.enabled) text.value = token = ''
    page.value = data
    day.value ||= data.today
    if (cmd) {
      editing.value = undefined
      draft.value = ''
      if (cmd.action === 'save' || !data.enabled || cmd.action === 'clear') text.value = token = ''
      ElMessage.success(cmd.action === 'save' ? '已保存，可在下方查看处理状态' : '已更新')
    }
    if (
      data.cleaning ||
      data.items.some((i) => i.state === 'pending' || i.state === 'running' || i.state === 'retry')
    ) {
      timer = window.setTimeout(() => run(undefined, true), 4000)
    }
  } catch (e) {
    if (turn === serial) error.value = toApiError(e).message
  } finally {
    if (turn === serial) busy.value = false
  }
}
function save() {
  const cmd: Change = { action: 'save', date: day.value, source: source.value }
  if (writing.value) {
    token ||= crypto.randomUUID()
    cmd.text = text.value.trim()
    cmd.token = token
  }
  void run(cmd)
}
function remove(item?: Memory) {
  if (!item) {
    location.assign('/privacy#clear')
    return
  }
  if (window.confirm('确认删除这条记忆？原始记录与聊天保留。')) {
    void run({ action: 'delete', id: item.id, version: item.version })
  }
}
function edit(item: Memory) {
  editing.value = item
  draft.value = item.content ?? ''
}
function commit() {
  if (editing.value)
    void run({
      action: 'edit',
      id: editing.value.id,
      version: editing.value.version,
      text: draft.value.trim(),
    })
}
</script>

<template>
  <section class="memory" :aria-busy="busy">
    <header class="row">
      <div>
        <h1>长期记忆</h1>
        <p>只保存你选中的内容，方便日后在 AI 助手中回顾。</p>
      </div>
      <el-button :disabled="busy" @click="run()">刷新状态</el-button>
    </header>
    <div v-if="error" role="alert" class="row warning">
      {{ error }}<el-button @click="run()">重新加载</el-button>
    </div>
    <p v-if="busy && !page" role="status">正在加载记忆…</p>
    <template v-if="page">
      <div class="authorization">
        <div class="row">
          <h2>{{ page.enabled ? '已开启' : '已关闭' }} · 仅自己可见</h2>
          <router-link to="/privacy">在分项授权中开启或撤回</router-link>
        </div>
        <p>
          开启后，所选时段的统计会随原始记录更新。保存的摘要、短句及检索主题会发送给外部向量服务，用于匹配相关片段。不会自动读取照片、视频、日记全文、聊天全文或伤病原文。
        </p>
        <p>
          关闭后停止新增和检索，保留列表并清理索引，重新开启会重建索引。删除或清空立即停止引用，已发送的聊天内容仍保留，请在聊天中单独管理。
        </p>
      </div>
      <div class="columns">
        <div>
          <form v-if="page.enabled && !limited" class="panel" @submit.prevent="save">
            <h2>添加记忆</h2>
            <label>来源<select v-model="source">
              <option v-for="(name, key) in sources" :key="key" :value="key">{{ name }}</option>
            </select></label>
            <label>{{ source === 'week' ? '截止日期（含当天及前六天）' : '记录日期'
            }}<input v-model="day" type="date" required :max="page.today"></label>
            <template v-if="writing">
              <label>本人陈述<input
                v-model="text"
                maxlength="120"
                required
                placeholder="例如，最近加班没空去健身房"
              ></label>
              <p>最多 120 字。请勿填写链接、病历或身份信息。</p>
            </template>
            <p v-else>
              仅汇总已完成训练、饮食覆盖、动作提示和本人填报的疲劳或没空天数。纠正统计请先修改原记录。
            </p>
            <el-button
              native-type="submit"
              type="primary"
              :disabled="busy || !day || (writing && !text.trim())"
            >
              保存记忆
            </el-button>
          </form>
          <aside class="panel">
            <h2>如何回顾</h2>
            <p>
              在 AI
              助手问「最近总说没空的原因有哪些」，可查看已索引的历史片段。「上周训练几组」会查询实际记录。
            </p>
            <router-link to="/chat">打开 AI 助手 →</router-link>
          </aside>
        </div>
        <section class="panel list">
          <div class="row">
            <h2>已保存 · {{ page.items.length }} / 200</h2>
            <el-button type="danger" text :disabled="busy || !page.items.length" @click="remove()">
              清空全部
            </el-button>
          </div>
          <p v-if="page.cleaning" role="status">
            还有 {{ page.cleaning }} 条已删除记忆等待清理索引
          </p>
          <el-empty v-if="!page.items.length" description="暂无记忆，开启后可选择保存的内容" />
          <article v-for="m in page.items" :key="m.id">
            <div class="row">
              <strong>{{ sources[m.source] }} · {{ manual(m.source) ? '本人陈述' : '记录统计' }}</strong>
              <el-tag
                :type="m.state === 'ready' ? 'success' : m.state === 'failed' ? 'danger' : 'info'"
              >
                {{ states[m.state] }}
              </el-tag>
            </div>
            <p class="date">
              {{ m.date_from
              }}<template v-if="m.date_to !== m.date_from"> 至 {{ m.date_to }}</template> · #{{
                m.id
              }}
              v{{ m.version }}
            </p>
            <form v-if="!limited && editing?.id === m.id && page.enabled" @submit.prevent="commit">
              <label>纠正内容<input v-model="draft" maxlength="120" required></label>
              <el-button native-type="submit" :disabled="busy || !draft.trim()" type="primary">
                确认纠正
              </el-button>
              <el-button @click="editing = undefined">取消</el-button>
            </form>
            <p v-else class="content">
              {{ m.content || (m.dirty ? '来源已更新，旧摘要已失效' : '暂无可汇总记录') }}
            </p>
            <details>
              <summary>查看来源</summary>
              <p>来源编号 {{ m.source_id }} · 授权版本 {{ m.consent }}</p>
              <p v-if="m.cycle_versions">最近的周期训练版本 {{ m.cycle_versions }}</p>
              <p v-if="manual(m.source)">由本人在长期记忆页填写。</p>
              <p v-else>
                按上海日期汇总。到<router-link to="/home">首页</router-link>核对问卷，或更正<router-link to="/workout">训练</router-link>、<router-link
                  :to="'/checkin/' + m.date_to"
                >
                  饮食记录
                </router-link>。原记录变更后会自动更新。
              </p>
            </details>
            <div class="actions">
              <el-button
                v-if="!limited && page.enabled && manual(m.source)"
                link
                type="primary"
                :disabled="busy"
                @click="edit(m)"
              >
                纠正
              </el-button>
              <el-button
                v-if="!limited && page.enabled"
                link
                type="primary"
                :disabled="busy"
                @click="run({ action: 'rebuild', id: m.id, version: m.version })"
              >
                重新生成
              </el-button>
              <el-button link type="danger" :disabled="busy" @click="remove(m)">删除</el-button>
            </div>
          </article>
        </section>
      </div>
    </template>
  </section>
</template>

<style scoped>
.memory {
  max-width: 1120px;
  margin: auto;
  color: var(--lf-text);
  font-size: 14px;
  line-height: 1.65;
}
.row,
.actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}
h1,
h2,
p {
  margin: 0;
}
h1 {
  font-size: 26px;
}
h2 {
  font-size: 17px;
}
p {
  color: var(--lf-muted);
  margin: 6px 0;
  overflow-wrap: anywhere;
}
.authorization,
.panel,
.warning {
  margin-top: 18px;
  border-radius: var(--lf-radius);
  padding: clamp(14px, 2vw, 24px);
  background: #fff;
  border: 1px solid #e1e7f0;
}
.authorization {
  background: var(--lf-tint);
  border-color: var(--lf-line);
}
.warning {
  background: #fff4e4;
  color: #803b10;
}
.columns {
  display: grid;
  grid-template-columns: 340px minmax(0, 1fr);
  gap: 20px;
  align-items: start;
}
label {
  display: block;
  margin: 14px 0 8px;
  font-weight: 500;
}
input,
select {
  display: block;
  box-sizing: border-box;
  background: white;
  width: 100%;
  font: inherit;
  color: inherit;
  margin-top: 5px;
  padding: 8px 10px;
  border-radius: 7px;
  border: 1px solid #bdc9da;
}
form .el-button {
  margin-top: 12px;
}
article {
  border-top: 1px solid #e7edf4;
  margin-top: 16px;
  padding-top: 18px;
}
.date {
  font-size: 13px;
}
.content {
  color: #203452;
  font-size: 16px;
  margin: 10px 0;
}
summary,
a {
  color: var(--lf-action);
  cursor: pointer;
}
.actions {
  justify-content: flex-end;
  gap: 4px;
}
@media (max-width: 860px) {
  .columns {
    grid-template-columns: minmax(0, 1fr);
  }
  .row,
  .actions {
    flex-wrap: wrap;
  }
}
input,
select,
summary,
.actions .el-button,
.memory a {
  min-height: 44px;
  font-size: 1rem;
}
summary,
.memory a {
  line-height: 44px;
  display: inline-block;
}
@media (max-width: 860px) {
  .list {
    grid-row: 1;
  }
  .columns {
    gap: 0;
  }
}
</style>
