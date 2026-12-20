<script setup lang="ts">
import { useCooldown } from '@/composables/useCooldown'
const { remaining, wait } = useCooldown('recognition')
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import RiskNotice from '@/components/legal/RiskNotice.vue'
import { usePermission } from '@/api/privacy'
import { computed, inject, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { ElMessage } from 'element-plus'

import { confirmCheckin, ensureSticker, recalculateRecognition, recognizeFood } from '@/api/checkin'
import { toApiError } from '@/api/errors'
import { getProfile } from '@/api/profile'
import EntryDialog from '@/components/checkin/EntryDialog.vue'
import {
  mealUpload,
  meals,
  shanghaiTime,
  nutritionText,
  requestKey,
} from '@/components/checkin/nutrition'
import type { Checkin } from '@/types/checkin'
import FileImage from '@/components/FileImage.vue'
import type {
  ConfirmItem,
  CorrectionItem,
  MealType,
  RecognitionItem,
  RecognitionResult,
  StickerStyle,
} from '@/types/checkin'

interface EditableItem extends RecognitionItem {
  portionInput: string
}

const canUse = usePermission()
const upload = inject(mealUpload)
const route = useRoute()
const router = useRouter()

const fileId = computed(() => Number(route.params.fileId))
const date = computed(() => {
  const raw = Array.isArray(route.query.date) ? route.query.date[0] : route.query.date
  return raw || ''
})
const loading = ref(true)
const submitting = ref(false)
const error = ref('')
const recognition = ref<RecognitionResult | null>(null)
const items = ref<EditableItem[]>([])
const style = ref<StickerStyle>('pixel')
const stickerStatus = ref('')
const meal = ref<MealType>('lunch')
const occurredAt = ref(shanghaiTime(date.value))
const manual = ref(false)
const description = ref('')
let recognizedDescription = ''
const calculating = ref(false)
const styling = ref(false)
const preview = ref<RecognitionResult>()
const problem = ref(''),
  saveError = ref('')
let revision = 0,
  epoch = 0
let timer: ReturnType<typeof setTimeout>, expiry: ReturnType<typeof setTimeout>
const key = requestKey()
const reviewed = ref(false)
const uncertain = computed(() =>
  preview.value?.items.some(
    (i) => i.category === 'food' && (i.confidence == null || i.confidence < 0.7),
  ),
)
watch(preview, () => {
  reviewed.value = false
})
const canConfirm = computed(
  () =>
    !!preview.value &&
    (!uncertain.value || reviewed.value) &&
    !preview.value.needs_clarification &&
    items.value.length > 0 &&
    !loading.value &&
    !calculating.value &&
    !styling.value &&
    !submitting.value &&
    !!occurredAt.value,
)
const stickerFileId = computed(
  () => items.value.find((item) => item.sticker_file_id)?.sticker_file_id ?? null,
)
const previewFileId = computed(() =>
  stickerStatus.value === 'ready' ? stickerFileId.value : fileId.value,
)

function toEditable(item: RecognitionItem): EditableItem {
  return {
    ...item,
    portionInput: item.portion_value === null ? '' : String(item.portion_value),
  }
}

function invalidate() {
  clearTimeout(timer)
  clearTimeout(expiry)
  revision++
  preview.value = undefined
  calculating.value = false
  problem.value = ''
  saveError.value = ''
}
function expired() {
  invalidate()
  problem.value = '预览已过期，请重新识别或手动录入。'
}
function publish(result: RecognitionResult) {
  clearTimeout(expiry)
  preview.value = result
  expiry = setTimeout(expired, Math.max(0, result.expires_in * 1000))
}
async function load() {
  if (remaining.value || submitting.value || loading.value) return
  const seq = ++epoch
  invalidate()
  loading.value = true
  error.value = ''
  styling.value = false
  const hints = items.value.flatMap((item, n) => {
    const old = recognition.value?.items[n]
    if (
      !old ||
      (old.name === item.name &&
        old.category === item.category &&
        old.portion_unit === item.portion_unit)
    )
      return []
    return [
      `第${n + 1}项更正为${item.name}，${item.category === 'food' ? '食物' : '非食物'} ${item.portionInput}${item.portion_unit ?? ''}`,
    ]
  })
  const question = [description.value.trim(), ...hints].filter(Boolean).join('。')
  try {
    if (question.length > 2000) {
      error.value = '补充描述和更正内容合计不能超过 2000 字'
      return
    }
    const [result, profile] = await Promise.all([
      recognizeFood(fileId.value, question),
      canUse('health') ? getProfile().catch(() => null) : null,
    ])
    if (seq !== epoch) return
    recognizedDescription = description.value
    recognition.value = result
    items.value = result.items.map(toEditable)
    style.value = profile?.profile?.sticker_style ?? 'pixel'
    stickerStatus.value = result.items.find((i) => i.sticker_status)?.sticker_status ?? ''
    if (!result.needs_clarification && result.items.length) publish(result)
    else if (!result.needs_clarification) error.value = '未能识别，请补充描述或手动录入'
  } catch (e) {
    if (seq === epoch) wait(toApiError(e).retryAfter)
    if (seq === epoch) error.value = toApiError(e).fields[0]?.message || toApiError(e).message
  } finally {
    if (seq === epoch) loading.value = false
  }
}
watch(
  description,
  () => {
    epoch++
    loading.value = false
    styling.value = false
    invalidate()
    problem.value = '描述已更改，请重新识别'
  },
  { flush: 'sync' },
)
watch(
  fileId,
  () => {
    items.value = []
    recognition.value = null
    description.value = ''
    epoch++
    invalidate()
    loading.value = false
    error.value = ''
    if (upload && upload.fileId === fileId.value) {
      delete upload.fileId
      void load()
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  epoch++
  invalidate()
})
async function changeStyle(next: StickerStyle): Promise<void> {
  if (next === style.value) {
    return
  }
  const seq = epoch
  styling.value = true
  try {
    const sticker = await ensureSticker(fileId.value, next)
    if (seq !== epoch) return
    style.value = next
    stickerStatus.value = sticker.status
    items.value = items.value.map((item) => ({
      ...item,
      sticker_file_id: sticker.file_id,
      sticker_status: sticker.status,
    }))
  } catch (caught) {
    if (seq === epoch) ElMessage.error(toApiError(caught).message)
  } finally {
    if (seq === epoch) styling.value = false
  }
}

function corrections(): CorrectionItem[] {
  return items.value.map((i) => ({
    item_key: i.item_key,
    name: i.name.trim(),
    category: i.category,
    portion_value: i.portionInput.trim() ? Number(i.portionInput) : null,
    portion_unit: i.portion_unit,
  }))
}
function toggle(item: EditableItem) {
  item.category = item.category === 'food' ? 'non_food' : 'food'
  schedule()
}
function schedule() {
  invalidate()
  const base = recognition.value
  if (!base || base.needs_clarification || loading.value || error.value) return
  if (description.value !== recognizedDescription) {
    problem.value = '描述已更改，请重新识别'
    return
  }
  const edits = corrections()
  for (const [n, i] of edits.entries()) {
    const old = base.items[n]
    if (!i.name) {
      problem.value = '请填写名称'
      return
    }
    if (
      i.category === 'food' &&
      (i.name !== old.name || i.portion_unit !== old.portion_unit || old.category === 'non_food')
    ) {
      problem.value = '食物或单位已更改，请重新识别或手动录入营养。'
      return
    }
    if (
      i.category === 'food' &&
      (!i.portion_value || !Number.isFinite(i.portion_value) || i.portion_value <= 0)
    ) {
      problem.value = '请输入大于零的份量'
      return
    }
  }
  const seq = revision
  calculating.value = true
  timer = setTimeout(async () => {
    try {
      const result = await recalculateRecognition(base.recognition_token, edits, seq)
      if (seq === revision) publish(result)
    } catch (e) {
      if (seq === revision) {
        const err = toApiError(e)
        problem.value = err.fields[0]?.message || err.message
      }
    } finally {
      if (seq === revision) calculating.value = false
    }
  }, 320)
}
async function saved(checkin: Checkin) {
  manual.value = false
  ElMessage.success('打卡已保存')
  await router.replace({
    name: 'checkin',
    params: { date: checkin.checkin_date },
    query: { section: 'food' },
  })
}
async function submit(): Promise<void> {
  if (!preview.value || !canConfirm.value) {
    return
  }
  submitting.value = true
  try {
    saveError.value = ''
    const recalculated = preview.value
    const confirmItems: ConfirmItem[] = recalculated.items.map((item, index) => ({
      item_key: item.item_key,
      name: item.name,
      category: item.category,
      portion_value: item.portion_value,
      portion_unit: item.portion_unit,
      sticker_file_id: stickerFileId.value ?? item.sticker_file_id ?? null,
      position_x: 0.3 + (index % 3) * 0.2,
      position_y: 0.18 + Math.floor(index / 3) * 0.11,
      scale: 1,
      rotation: 0,
      z_index: index,
    }))
    const body = {
      meal: meal.value,
      occurred_at: occurredAt.value + ':00+08:00',
      reviewed: reviewed.value,
      recognition_token: recalculated.recognition_token,
      items: confirmItems,
    }
    const token = epoch
    const result = await confirmCheckin({ ...body, request_id: key(body) })
    if (token === epoch) await saved(result)
  } catch (e) {
    const err = toApiError(e)
    if (err.errorKey === 'FOOD_RECOGNITION_EXPIRED') expired()
    else saveError.value = err.fields[0]?.message || err.message
  } finally {
    submitting.value = false
  }
}

function cancel(): void {
  if (date.value) {
    router.push({ name: 'checkin', params: { date: date.value }, query: { section: 'food' } })
    return
  }
  router.push({ name: 'checkin', query: { section: 'food' } })
}
</script>

<template>
  <section class="page confirm-page">
    <header class="confirm-header">
      <div>
        <h1>确认饮食打卡</h1>
        <p>请核对餐次、份量和估算值，确认后才会入账。</p>
      </div>
      <div>
        <el-button :disabled="submitting" @click="manual = true">手动录入</el-button><el-button :disabled="submitting" @click="cancel">取消</el-button>
      </div>
    </header>

    <EntryDialog v-if="manual" :date="date" @close="manual = false" @saved="saved" />
    <div class="clarify">
      <p v-if="remaining" role="status">请在 {{ remaining }} 秒后重试识别</p>
      <el-alert
        v-if="recognition?.needs_clarification"
        type="warning"
        :title="recognition.clarification_question || '请补充图片信息'"
        :closable="false"
        show-icon
      />
      <div class="form-row">
        <el-input
          v-model="description"
          :disabled="submitting"
          aria-label="补充描述"
          maxlength="2000"
          placeholder="补充食物名称、份量或做法"
          @keyup.enter="!loading && load()"
        />
        <el-button :loading="loading" :disabled="submitting || !!remaining" @click="load">
          {{ error ? '重试识别' : recognition ? '重新识别' : '开始识别' }}
        </el-button>
      </div>
    </div>
    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />
    <el-skeleton v-if="loading" :rows="6" animated />

    <template v-else-if="recognition && !error">
      <ContentOrigin origin="ai_estimate" :code="'vision-' + (recognition.reference || fileId)" />
      <div
        class="confirm-grid"
        data-origin="ai_estimate"
        :data-ai-ref="'vision-' + (recognition.reference || fileId)"
      >
        <el-card shadow="never" class="preview-card">
          <h2>预览</h2>
          <div class="preview-card__image">
            <FileImage :file-id="previewFileId" alt="打卡预览" />
          </div>
          <p v-if="stickerStatus === 'pending'" class="preview-card__hint">
            贴纸生成中，可用原图先确认打卡。
          </p>
          <p
            v-else-if="stickerStatus === 'failed'"
            class="preview-card__hint preview-card__hint--error"
          >
            贴纸生成失败，将回退显示原图。
          </p>
          <div class="style-switch">
            <span>贴纸风格</span>
            <el-radio-group
              :disabled="styling || submitting"
              :model-value="style"
              size="small"
              @update:model-value="changeStyle"
            >
              <el-radio-button value="pixel">像素</el-radio-button>
              <el-radio-button value="cutout">抠图</el-radio-button>
            </el-radio-group>
          </div>
        </el-card>

        <el-card shadow="never" class="form-card">
          <div class="form-row">
            <label>餐次</label>
            <el-select v-model="meal" :disabled="submitting" size="small">
              <el-option v-for="(label, k) in meals" :key="k" :value="k" :label="label" />
            </el-select>
          </div>
          <div class="form-row">
            <label>发生时间</label>
            <el-input
              v-model="occurredAt"
              :disabled="submitting"
              type="datetime-local"
              size="small"
            />
          </div>

          <el-alert v-if="problem" type="warning" :title="problem" :closable="false" />
          <el-button v-if="problem && !recognition.needs_clarification" text @click="schedule">
            重试预览
          </el-button>
          <div class="items">
            <div v-for="(item, index) in items" :key="item.item_key" class="item">
              <div class="item__header">
                <el-input
                  v-model="item.name"
                  aria-label="名称"
                  :disabled="submitting"
                  size="small"
                  maxlength="100"
                  @input="schedule"
                />
                <el-button
                  size="small"
                  :disabled="submitting"
                  :title="item.category === 'food' ? '改为非食物' : '改为食物并重新识别'"
                  @click="toggle(item)"
                >
                  {{ item.category === 'food' ? '食物' : '非食物' }}
                </el-button>
              </div>
              <div v-if="item.category === 'food'" class="item__row">
                <label>份量</label>
                <el-input
                  v-model="item.portionInput"
                  aria-label="份量"
                  inputmode="decimal"
                  :disabled="submitting"
                  @input="schedule"
                />
                <el-input
                  v-model="item.portion_unit"
                  aria-label="单位"
                  maxlength="32"
                  :disabled="submitting"
                  @input="schedule"
                />
              </div>
              <template v-if="preview?.items[index]">
                <p>
                  {{
                    item.category === 'food'
                      ? nutritionText(preview.items[index])
                      : '非食物，不计营养'
                  }}
                </p>
                <p v-if="item.category === 'food'" class="item__basis">
                  {{ preview.items[index].basis || '图片估算，未提供详细依据' }}
                  <span v-if="preview.items[index].confidence != null">
                    · 置信度 {{ Math.round(Number(preview.items[index].confidence) * 100) }}%</span>
                </p>
              </template>
            </div>
          </div>
          <div
            v-if="
              preview && recognition.assumptions?.length && items.some((i) => i.category === 'food')
            "
            class="assumptions"
          >
            <strong>估算假设</strong>
            <ul>
              <li v-for="(assumption, index) in recognition.assumptions" :key="index">
                {{ assumption }}
              </li>
            </ul>
          </div>

          <el-alert v-if="saveError" :title="saveError" type="error" :closable="false" />
          <RiskNotice kind="result" />
          <label v-if="uncertain" class="review"><input
            v-model="reviewed"
            type="checkbox"
          >识别把握较低或未知，我已核对食物、份量和营养估算</label>
          <div class="totals" aria-live="polite">
            <span v-if="calculating">正在重算营养区间…</span>
            <strong v-else-if="preview">{{
              items.some((i) => i.category === 'food')
                ? '合计 · ' + nutritionText(preview)
                : '仅保存生活照，不计营养'
            }}</strong>
            <el-button type="primary" :loading="submitting" :disabled="!canConfirm" @click="submit">
              确认打卡
            </el-button>
          </div>
        </el-card>
      </div>
    </template>
  </section>
</template>

<style scoped>
.clarify .form-row {
  margin: 10px 0 0;
}
.totals {
  line-height: 1.7;
  flex-wrap: wrap;
}
.item__row .el-input:last-child {
  max-width: 100px;
}
.confirm-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.confirm-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.confirm-header h1 {
  margin: 0;
}

.confirm-header p {
  margin: 4px 0 0;
  color: var(--lf-muted);
  font-size: 13px;
}

.confirm-grid {
  display: grid;
  grid-template-columns: minmax(260px, 0.8fr) minmax(360px, 1.2fr);
  gap: 16px;
  align-items: start;
}

.preview-card h2 {
  margin: 0 0 12px;
}

.preview-card__image {
  aspect-ratio: 4/3;
  overflow: hidden;
  border-radius: 10px;
  background: #f5f7fa;
}

.preview-card__hint {
  margin: 8px 0 0;
  color: #e6a23c;
  font-size: 12px;
}

.preview-card__hint--error {
  color: #f56c6c;
}

.style-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 12px;
  font-size: 13px;
}

.form-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
}

.form-row label,
.item__row label {
  width: 64px;
  color: #606266;
  font-size: 13px;
}

.items {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-top: 12px;
}

.item {
  padding: 10px;
  border: 1px solid #ebeef5;
  border-radius: 8px;
}

.item__header .el-button {
  flex-shrink: 0;
  min-width: 4.6rem;
}
.totals button {
  scroll-margin-bottom: calc(var(--lf-dock) + 18px);
}
.item__header {
  display: flex;
  gap: 8px;
}

.item__row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
}

.item__meta {
  display: flex;
  gap: 12px;
  margin-top: 8px;
  color: var(--lf-muted);
  font-size: 12px;
}

.item__basis {
  margin: 4px 0 0;
  color: var(--lf-muted);
  font-size: 12px;
}

.assumptions {
  margin-top: 12px;
  color: #606266;
  font-size: 13px;
}

.assumptions ul {
  margin: 4px 0 0;
  padding-left: 18px;
}

.totals {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
}
@media (max-width: 760px) {
  .confirm-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .confirm-header,
  .form-row,
  .item__row,
  .item__meta,
  .totals,
  .style-switch {
    flex-wrap: wrap;
  }
}

.confirm-page {
  max-width: 1120px;
}
.confirm-page :deep(.el-button),
.confirm-page :deep(.el-select__wrapper),
.confirm-page :deep(.el-input__wrapper),
.confirm-page :deep(.el-radio-button__inner) {
  min-height: 44px;
  font-size: 1rem;
}
.confirm-page :deep(.el-radio-button__inner) {
  display: grid;
  place-items: center;
}
.preview-card__image :deep(img) {
  object-fit: contain;
}
.preview-card__image,
.item {
  background: #fbf8f0;
  border-radius: 16px;
}
.review {
  display: flex;
  gap: 10px;
  align-items: center;
  background: var(--lf-tint);
  color: var(--lf-pine);
  padding: 12px;
  border-radius: 14px;
  cursor: pointer;
}
.review input {
  width: 22px;
  height: 22px;
  flex-shrink: 0;
  accent-color: var(--lf-pine);
}
.form-row .el-input,
.form-row .el-select,
.item__row .el-input {
  flex: 1;
  min-width: 0;
}
.form-row,
.item__row {
  flex-wrap: nowrap;
}
.form-row label,
.item__row label {
  width: auto;
  flex-shrink: 0;
}
@media (max-width: 600px) {
  .confirm-page {
    gap: 12px;
  }
  .confirm-page :deep(.el-card__body) {
    padding: 14px;
  }
  .form-card .form-row {
    display: grid;
    gap: 4px;
  }
  .preview-card__image {
    aspect-ratio: 2/1;
  }
  .item__row .el-input:last-child {
    max-width: 74px;
  }
  .totals button {
    width: 100%;
  }
  .clarify .form-row {
    display: grid;
    gap: 8px;
  }
}
</style>
