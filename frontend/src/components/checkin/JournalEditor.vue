<script setup lang="ts">
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import ResourceAsk from '@/components/chat/ResourceAsk.vue'
import { computed, ref, watch, onBeforeUnmount, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { polish, saveJournal, type Layer, type Page, type Journal } from '@/api/journal'
import { toApiError } from '@/api/errors'
import type { Checkin } from '@/types/checkin'
import { clamp, dragPosition, mealLayers, newLayer, template } from './journal'
import JournalPhoto from './JournalPhoto.vue'
import PhotoPicker from './PhotoPicker.vue'
import { useCooldown } from '@/composables/useCooldown'
const { remaining, wait } = useCooldown('journal-polish')
import { meals } from './nutrition'

const props = defineProps<{
  date: string
  journal: Journal
  records: Checkin[]
}>()
const emit = defineEmits<{
  dirty: [value: boolean]
  reload: []
  saved: [cover: number | null, mood: string]
}>()
const available = mealLayers(props.records, props.journal.sources)
const pageId = ref(props.journal.page_id)
const page = ref<Page>(JSON.parse(JSON.stringify(props.journal.page)))
const draftOrigin = computed(() =>
  page.value.draft_origin === 'user_corrected' ? 'revised_ai' : page.value.draft_origin,
)
const draftRef = ref('')
const draftCode = computed(() => draftRef.value || 'journal-' + (pageId.value || 'local'))
if (!page.value.version) {
  page.value.draft_origin = 'rule'
  page.value.layers = available.map((l) => ({ ...l }))
  page.value.draft = template(page.value, props.records)
}
const selected = ref('')
const active = computed(() => page.value.layers.find((l) => l.id === selected.value))
const missing = computed(() =>
  available.filter((l) => !page.value.layers.some((p) => p.id === l.id)),
)
const saving = ref(false),
  conflict = ref(false),
  error = ref('')
const busy = ref(false),
  note = ref(''),
  hint = ref('')
let sequence = 0
let alive = true
const past = ref<string[]>([]),
  future = ref<string[]>([])
function serialize() {
  const { body, draft_origin = 'unknown', draft, theme, mood, layers } = page.value
  return JSON.stringify({ body, draft_origin, draft, theme, mood, layers })
}
const saved = ref(serialize())
const dirty = computed(() => serialize() !== saved.value)
watch(dirty, (v) => emit('dirty', v), { flush: 'sync' })
let moved = false
let typing = ''
function snapshotWithReference() {
  return JSON.stringify([serialize(), draftRef.value])
}
function checkpoint(key = '') {
  sequence++
  busy.value = false
  hint.value = ''
  const state = snapshotWithReference()
  if (!key || typing !== key) {
    if (past.value.at(-1) !== state) past.value.push(state)
    if (past.value.length > 80) past.value.shift()
  }
  typing = key
  future.value = []
}
function restore(source: string[], dest: string[]) {
  const state = source.pop()
  if (!state) return
  sequence++
  busy.value = false
  hint.value = ''
  typing = ''
  dest.push(snapshotWithReference())
  const [snapshot, reference] = JSON.parse(state)
  draftRef.value = reference
  Object.assign(page.value, JSON.parse(snapshot))
}
function updateFacts(change: () => void) {
  const automatic = !page.value.draft || page.value.draft === template(page.value, props.records)
  change()
  if (automatic) {
    draftRef.value = ''
    page.value.draft_origin = 'rule'
    page.value.draft = template(page.value, props.records)
  }
}
function write(field: 'draft' | 'body', value: string) {
  checkpoint(field)
  if (field === 'draft') {
    const revised =
      value.trim() && ['ai_generated', 'user_corrected'].includes(page.value.draft_origin ?? '')
    page.value.draft_origin = revised ? 'user_corrected' : 'manual'
    if (!revised) draftRef.value = ''
  }
  page.value[field] = value
  if (field === 'body' && value.trim() && !page.value.draft) {
    page.value.draft_origin = 'rule'
    page.value.draft = template(page.value, props.records)
  }
}
function mood(value: string) {
  checkpoint()
  updateFacts(() => {
    page.value.mood = value
  })
}
function theme(value: Page['theme']) {
  checkpoint()
  page.value.theme = value
}
function add(layer: Layer) {
  if (page.value.layers.length >= 100) {
    ElMessage.warning('每页最多 100 层')
    return
  }
  checkpoint()
  updateFacts(() => {
    page.value.layers.push({ ...layer })
    page.value.layers.forEach((l, i) => (l.z_index = i))
  })
  selected.value = layer.id
}
function life(id: number, style: Layer['style'] = 'pixel') {
  add({ ...newLayer(crypto.randomUUID(), page.value.layers.length, id), style })
}
function text() {
  const layer = newLayer(crypto.randomUUID(), page.value.layers.length, null)
  layer.content = '写点什么'
  add(layer)
}
function label(l: Layer) {
  const record = props.records.find((r) => r.id === l.checkin_id)
  return record ? meals[record.meal] : l.file_id ? '生活照' : '文字'
}
function patch(change: Partial<Layer>, key = '') {
  if (!active.value) return
  checkpoint(key)
  Object.assign(active.value, change)
}
function reorder(where: 'top' | 'bottom' | 'remove') {
  const layer = active.value
  if (!layer) return
  checkpoint()
  const rest = page.value.layers.filter((l) => l.id !== layer.id)
  if (where === 'top') rest.push(layer)
  if (where === 'bottom') rest.unshift(layer)
  if (where === 'remove') selected.value = ''
  rest.forEach((l, i) => (l.z_index = i))
  updateFacts(() => {
    page.value.layers = rest
  })
}
function arrange() {
  checkpoint()
  const count = page.value.layers.length
  const cols = Math.ceil(Math.sqrt(count))
  const rows = Math.ceil(count / cols)
  page.value.layers.forEach((l, i) =>
    Object.assign(l, {
      x: ((i % cols) + 0.5) / cols,
      y: (Math.floor(i / cols) + 0.5) / rows,
      rotation: 0,
      scale: Math.min(1, 3 / cols),
      z_index: i,
    }),
  )
}
const paper = ref<HTMLElement>()

let drag: { px: number; py: number; x: number; y: number; pointer: number } | undefined
function start(e: PointerEvent, l: Layer) {
  if (drag || e.button !== 0) return
  selected.value = l.id
  const el = e.currentTarget as HTMLElement
  el.focus({ preventScroll: true })
  el.setPointerCapture(e.pointerId)
  moved = false
  drag = { px: e.clientX, py: e.clientY, x: l.x, y: l.y, pointer: e.pointerId }
}
function move(e: PointerEvent) {
  if (!drag || drag.pointer !== e.pointerId || !paper.value || !active.value) return
  const rect = paper.value.getBoundingClientRect()
  if (!moved) {
    checkpoint()
    moved = true
  }
  Object.assign(active.value, dragPosition(drag, e, rect))
}
function stopDrag(e: PointerEvent) {
  if (drag?.pointer === e.pointerId) drag = undefined
}
function nudge(dx: number, dy: number) {
  const l = active.value
  if (l) patch({ x: clamp(l.x + dx / 100), y: clamp(l.y + dy / 100) })
}
function keys(e: KeyboardEvent, l: Layer) {
  selected.value = l.id
  if (e.key.startsWith('Arrow')) {
    e.preventDefault()
    patch({
      x: clamp(l.x + (e.key === 'ArrowRight' ? 0.01 : e.key === 'ArrowLeft' ? -0.01 : 0)),
      y: clamp(l.y + (e.key === 'ArrowDown' ? 0.01 : e.key === 'ArrowUp' ? -0.01 : 0)),
    })
  } else if (e.key === 'Delete') reorder('remove')
}
function regenerate() {
  const first = template(page.value, props.records)
  if (!first) {
    hint.value = '先写下文字、选择心情或添加照片。'
    return
  }
  write('draft', page.value.draft === first ? template(page.value, props.records, true) : first)
  page.value.draft_origin = 'rule'
  draftRef.value = ''
}
watch(
  () => canUse('ai'),
  (allowed) => {
    if (!allowed) changeNote('')
  },
)
async function polishDraft() {
  if (!canUse('ai') || busy.value || remaining.value) return
  const seq = ++sequence
  busy.value = true
  hint.value = ''
  try {
    const result = await polish(props.date, page.value.version, note.value)
    if (seq !== sequence) return
    if (result.draft) {
      typing = ''
      write('draft', result.draft)
      typing = ''
      page.value.draft_origin = 'ai_generated'
      draftRef.value = result.reference ?? ''
    } else hint.value = '本次润色未返回文案，已保留草稿。相同内容不会重复调用。'
  } catch (e) {
    if (seq === sequence) wait(toApiError(e).retryAfter)
    if (seq === sequence)
      hint.value =
        toApiError(e).fields?.[0]?.message ||
        (toApiError(e).errorKey === 'AUTH_INVALID_INPUT'
          ? '请先保存生活照、记录饮食或填写自愿提供的短句。'
          : (toApiError(e).message || '暂时无法润色') + '，仍可编辑并保存。')
  } finally {
    if (seq === sequence) busy.value = false
  }
}
function changeNote(value: string) {
  sequence++
  busy.value = false
  note.value = value
  hint.value = ''
}
async function save() {
  if (saving.value || conflict.value) return
  if (page.value.layers.some((l) => !l.file_id && !l.content.trim())) {
    error.value = '文字图层不能为空，请填写内容或移出画布'
    return
  }
  typing = ''
  sequence++
  busy.value = false
  saving.value = true
  error.value = ''
  const snapshot = serialize()
  const payload: Page = { ...JSON.parse(snapshot), version: page.value.version }
  try {
    const { version, page_id } = await saveJournal(props.date, payload)
    if (!alive) return
    pageId.value = page_id
    page.value.version = version
    saved.value = snapshot
    emit(
      'saved',
      payload.layers
        .slice()
        .reverse()
        .find((l) => l.file_id)?.file_id ?? null,
      payload.mood,
    )
  } catch (e) {
    const err = toApiError(e)
    error.value = err.message
    conflict.value = ['JOURNAL_CONFLICT', 'FOOD_CHECKIN_NOT_FOUND', 'FILE_NOT_FOUND'].includes(
      err.errorKey,
    )
  } finally {
    saving.value = false
  }
}
function unload(e: BeforeUnloadEvent) {
  if (dirty.value) {
    e.preventDefault()
    e.returnValue = true
  }
}
onMounted(() => window.addEventListener('beforeunload', unload))
onBeforeUnmount(() => {
  alive = false
  sequence++
  window.removeEventListener('beforeunload', unload)
})
</script>
<template>
  <main id="journal-editor" class="workbench">
    <div class="studio">
      <div class="tools">
        <el-button size="small" :disabled="!past.length" @click="restore(past, future)">
          撤销
        </el-button>
        <el-button size="small" :disabled="!future.length" @click="restore(future, past)">
          重做
        </el-button>
        <span class="status" role="status">{{
          saving
            ? '保存中…'
            : dirty
              ? '未保存'
              : page.version
                ? '已保存 · v' + page.version
                : '新的一页'
        }}</span>
        <el-button
          type="primary"
          :loading="saving"
          :disabled="conflict || (!dirty && (!!page.version || !page.draft))"
          @click="save"
        >
          保存手帐
        </el-button>
      </div>
      <el-alert v-if="error" type="error" :closable="false" :title="error">
        <span v-if="conflict">可先复制文字，本地修改尚未提交。</span>
        <el-button text @click="conflict ? emit('reload') : save()">
          {{ conflict ? '重新加载' : '重试保存' }}
        </el-button>
      </el-alert>
      <div class="sheet" :class="page.theme">
        <header>
          <h2>
            手帐正文
            <svg viewBox="0 0 58 42" aria-hidden="true">
              <path d="M27 38Q16 29 3 35L8 5Q21 0 32 7Q42 0 56 5L51 35Q37 29 27 38ZM27 38L32 7" />
            </svg>
          </h2>
        </header>
        <el-input
          aria-label="手帐正文"
          placeholder="今天有什么想记下的？"
          :model-value="page.body"
          type="textarea"
          :rows="2"
          maxlength="5000"
          show-word-limit
          @update:model-value="write('body', $event)"
          @blur="typing = ''"
        />

        <div class="row choices">
          <label>心情
            <select
              :value="page.mood"
              aria-label="心情"
              @change="mood(($event.target as HTMLSelectElement).value)"
            >
              <option value="">未选择</option>
              <option v-for="m in ['开心', '平静', '期待', '疲惫', '低落']" :key="m">
                {{ m }}
              </option>
            </select></label>
          <label>纸张
            <select
              aria-label="纸张"
              :value="page.theme"
              @change="theme(($event.target as HTMLSelectElement).value as Page['theme'])"
            >
              <option value="linen">米白</option>
              <option value="mint">薄荷</option>
              <option value="sky">晴空</option>
            </select></label>
        </div>

        <div
          ref="paper"
          class="paper"
          :class="{ blank: !page.layers.length }"
          @pointerdown.self="selected = ''"
        >
          <div v-if="!page.layers.length" class="empty">放入照片或文字，拼出今天的一页</div>
          <div
            v-for="l in page.layers"
            :key="l.id"
            class="layer"
            :class="{ chosen: selected === l.id, words: !l.file_id, print: l.style === 'original' }"
            :style="{
              left: l.x * 100 + '%',
              top: l.y * 100 + '%',
              transform:
                'translate(-50%,-50%) scale(' + l.scale + ') rotate(' + l.rotation + 'deg)',
              zIndex: l.z_index,
            }"
            tabindex="0"
            role="button"
            :aria-label="label(l) + '图层 ' + (l.z_index + 1)"
            @focus="selected = l.id"
            @keydown="keys($event, l)"
            @pointerdown="start($event, l)"
            @pointermove="move"
            @pointerup="stopDrag"
            @pointercancel="stopDrag"
            @lostpointercapture="stopDrag"
            @dragstart.prevent
          >
            <JournalPhoto v-if="l.file_id" :layer="l" /><span v-else>{{ l.content }}</span>
          </div>
        </div>
      </div>
      <div class="controls">
        <div class="row">
          <el-button size="small" :disabled="!page.layers.length" @click="arrange">
            自动排版
          </el-button>
          <el-button size="small" @click="text">＋ 文字</el-button>
        </div>
        <div class="row">
          <select v-model="selected" aria-label="选中图层">
            <option value="">选择图层</option>
            <option v-for="(l, i) in page.layers" :key="l.id" :value="l.id">
              {{ i + 1 }} · {{ label(l) }}
            </option>
          </select>
          <template v-if="active">
            <select
              v-if="active.file_id"
              aria-label="贴纸风格"
              :value="active.style"
              @change="
                patch({ style: ($event.target as HTMLSelectElement).value as Layer['style'] })
              "
            >
              <option value="pixel">像素</option>
              <option value="cutout">抠图</option>
              <option value="original">原图</option>
            </select>
            <el-button size="small" @click="reorder('top')">置顶</el-button>
            <el-button size="small" @click="reorder('bottom')">置底</el-button>
            <el-button size="small" type="danger" text @click="reorder('remove')">
              移出画布
            </el-button>
          </template>
        </div>
        <template v-if="active">
          <el-input
            v-if="!active.file_id"
            aria-label="图层文字"
            maxlength="300"
            :model-value="active.content"
            @update:model-value="patch({ content: $event }, selected)"
            @blur="typing = ''"
          />
          <div class="row">
            <span>微调</span>
            <button
              v-for="([x, y], i) in [
                [-1, 0],
                [1, 0],
                [0, -1],
                [0, 1],
              ]"
              :key="i"
              :aria-label="'向' + '左右上下'[i] + '移动'"
              @click="nudge(x, y)"
            >
              {{ '←→↑↓'[i] }}
            </button>
          </div>
          <div class="row sliders">
            <label>缩放 {{ Number(active.scale.toFixed(2)) }}×
              <input
                aria-label="缩放"
                type="range"
                min="0.1"
                max="4"
                step="0.05"
                :value="active.scale"
                @input="
                  patch(
                    { scale: Number(($event.target as HTMLInputElement).value) },
                    selected + 'scale',
                  )
                "
                @change="typing = ''"
              ></label>
            <label>旋转 {{ active.rotation }}°
              <input
                aria-label="旋转"
                type="range"
                min="-360"
                max="360"
                step="5"
                :value="active.rotation"
                @input="
                  patch(
                    { rotation: Number(($event.target as HTMLInputElement).value) },
                    selected + 'rotation',
                  )
                "
                @change="typing = ''"
              ></label>
          </div>
        </template>
        <small>选中后可拖动或用方向键微调。移出画布会保留打卡。</small>
        <div v-if="missing.length" class="row">
          <el-button v-for="l in missing" :key="l.id" size="small" @click="add(l)">
            添加{{ label(l) }}照片
          </el-button>
        </div>
      </div>
    </div>
    <aside>
      <section>
        <h3>生活照</h3>
        <small>拍摄前避开人脸和隐私信息。生活照不计热量。</small>
        <div class="row">
          <PhotoPicker v-if="canUse('photo')" life @uploaded="life" /><router-link
            v-else
            to="/privacy"
          >
            生活照存储授权
          </router-link>
        </div>
      </section>
      <section>
        <div class="row">
          <h4>文案草稿</h4>
          <el-button link type="primary" @click="regenerate">重新生成</el-button>
        </div>
        <small>草稿与正文分开保存，核对后再保存手帐。</small><ContentOrigin v-if="page.draft" :origin="draftOrigin" :code="draftCode" />
        <el-input
          :data-origin="draftOrigin"
          :data-ai-ref="draftCode"
          aria-label="文案草稿"
          placeholder="有记录后自动生成，也可以自己写"
          :model-value="page.draft"
          type="textarea"
          :rows="2"
          maxlength="300"
          @update:model-value="write('draft', $event)"
          @blur="typing = ''"
        />
        <router-link v-if="!canUse('ai')" to="/privacy">润色前查看 AI 授权</router-link>
        <details v-else>
          <summary>AI 润色</summary>
          <small>仅发送已确认的饮食记录数、已保存的生活照张数和下方自愿填写的短句。结果只替换草稿，可撤销。</small>
          <el-input
            aria-label="润色短句"
            :model-value="note"
            placeholder="可选，最多 200 字"
            maxlength="200"
            @update:model-value="changeNote"
          />
          <el-button
            type="primary"
            plain
            size="small"
            :loading="busy"
            :disabled="!!remaining"
            @click="polishDraft"
          >
            润色草稿
          </el-button>
        </details>
        <small role="status">{{ remaining ? '请在 ' + remaining + ' 秒后重试' : hint }}</small>
      </section>

      <div class="row">
        <ResourceAsk
          v-if="pageId && page.version"
          :resource="{ kind: 'journal', id: pageId, version: page.version }"
        />
      </div>
      <slot name="training-summary" />
    </aside>
  </main>
</template>
<style scoped>
.workbench {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(286px, 32%);
  gap: 18px;
  align-items: start;
}
.studio,
aside,
section,
.workbench {
  min-width: 0;
}
section,
.controls {
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  padding: 16px;
  margin-bottom: 14px;
}
.tools,
.row,
label {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.tools {
  margin-bottom: 12px;
}
.status {
  margin-left: auto;
  color: var(--lf-muted);
  font-size: 0.84rem;
}
.row {
  margin: 8px 0;
}
.choices {
  justify-content: space-between;
  margin: 6px 0;
}
.row :deep(.el-button),
.tools :deep(.el-button) {
  margin: 0;
}
.workbench :deep(.el-button--small) {
  min-height: 44px;
  font-size: 0.91rem;
  height: auto;
}
h3,
h4 {
  margin: 0;
  font-size: 1.1rem;
}
h4 {
  margin-right: auto;
}
small {
  display: block;
  line-height: 1.65;
  color: var(--lf-muted);
  font-size: 0.86rem;
}
label,
select {
  font: inherit;
  font-size: 0.93rem;
}
select,
.row button:not(.el-button) {
  padding: 6px 9px;
  border: 1px solid #cad4c2;
  border-radius: 12px;
  background: #ffffffcb;
  color: var(--lf-pine);
  min-height: 44px;
  min-width: 44px;
  max-width: 100%;
  cursor: pointer;
}
.row button:not(.el-button) {
  font-size: 1.1rem;
}
.sliders label {
  flex: 1 1 160px;
}
input[type='range'] {
  width: 100%;
  height: 44px;
  accent-color: var(--lf-pine);
  margin: 0;
}
details summary,
aside a {
  display: block;
  min-height: 44px;
  padding: 10px 0;
  font-size: 0.94rem;
  color: var(--lf-action);
  cursor: pointer;
}
details summary {
  display: list-item;
}
details .el-input {
  margin: 8px 0;
}
aside :deep(.el-textarea__inner),
aside :deep(.el-input__wrapper) {
  min-height: 44px;
  line-height: 1.7;
}
.sheet {
  background: repeating-linear-gradient(150deg, #b9936807 0 1px, transparent 1px 4px),
    linear-gradient(125deg, #f7efe3, #fff8ef 42%, #f0e3d4);
  border: 1px solid #e6d8c6;
  border-radius: 22px;
  color: var(--lf-text);
  padding: clamp(14px, 2vw, 30px);
  box-shadow: 0 5px 12px #69432009;
}
.sheet.sky {
  background: linear-gradient(130deg, #f4f9ff, #e0eff9);
}
.sheet.mint {
  background: linear-gradient(130deg, #f5fff8, #e2f0df);
}
h2 {
  margin: 0 0 10px;
  display: flex;
  align-items: center;
  gap: 12px;
  font:
    700 clamp(1.65rem, 2.35vw, 2.2rem) / 1.35 SimSun,
    serif;
  letter-spacing: 0.05em;
}
svg {
  width: 1.05em;
  stroke: #547239;
  fill: none;
  stroke-width: 2;
}
.sheet :deep(.el-textarea__inner) {
  background: repeating-linear-gradient(
    transparent 0 calc(2em - 1px),
    #a28a623d calc(2em - 1px) 2em
  );
  padding: 0 4px 1.4em;
  box-shadow: none;
  border-radius: 0;
  font:
    clamp(1.05rem, 1.35vw, 1.25rem) / 2 SimSun,
    serif;
  color: #2a3028;
  resize: vertical;
}
.sheet :deep(.el-textarea__inner:focus) {
  outline: 2px solid var(--lf-sage);
  outline-offset: 3px;
}
.sheet :deep(.el-textarea__inner::placeholder) {
  color: #766955;
}
.sheet :deep(.el-input__count) {
  background: transparent;
  color: #62573f;
}
.paper {
  position: relative;
  aspect-ratio: 1.35;
  isolation: isolate;
  overflow: hidden;
  container-type: inline-size;
}
.paper.blank {
  aspect-ratio: auto;
  min-height: 6rem;
  display: grid;
  place-items: center;
  border: 1px dashed #cfc3a9;
  border-radius: 15px;
}
.empty {
  font-size: 0.9rem;
  color: #706044;
  text-align: center;
  padding: 10px;
}
.layer {
  width: 26%;
  aspect-ratio: 1;
  position: absolute;
  cursor: grab;
  touch-action: none;
  user-select: none;
  border-radius: 6px;
}
.layer:active {
  cursor: grabbing;
}
.layer.chosen,
.layer:focus-visible {
  outline: 2px dashed var(--lf-action);
  outline-offset: 3px;
}
.layer :deep(.file-image) {
  background: transparent;
  pointer-events: none;
}
.layer :deep(img) {
  object-fit: contain;
  filter: drop-shadow(0 2px 3px #42342526);
}
.print {
  padding: 1cqw 1cqw 2cqw;
  background: #fffdf7;
  border-radius: 1px;
  box-shadow: 0 1cqw 2cqw #64390e38;
}
.print :deep(img) {
  object-fit: cover;
  filter: none;
}
.print::after {
  content: '';
  position: absolute;
  top: -1.2cqw;
  left: 32%;
  width: 36%;
  height: 3cqw;
  background: #a5b484a8;
}
.words {
  aspect-ratio: auto;
  width: max-content;
  max-width: 70%;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  background: #fff1b8;
  padding: 1cqw 2cqw;
  font:
    3.6cqw/1.5 KaiTi,
    serif;
  box-shadow: 0 3px 5px #42342512;
}
.controls {
  margin-top: 14px;
  padding: 6px 14px 12px;
}
@media (max-width: 1199px) and (min-width: 1024px), (max-width: 749px) {
  .workbench {
    grid-template-columns: minmax(0, 1fr);
    gap: 0;
  }
}
@media (max-width: 550px) {
  .tools {
    gap: 6px;
  }
  .tools .el-button {
    padding: 6px 10px;
  }
  .status {
    font-size: 0.8rem;
  }
  .choices {
    gap: 4px;
  }
  .choices label {
    gap: 4px;
  }
  .choices select {
    padding-inline: 5px;
  }
  .sheet {
    padding: 14px;
  }
  .row {
    gap: 6px;
  }
}
</style>
