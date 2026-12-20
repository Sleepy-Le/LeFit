<script setup lang="ts">
import DailySummaryCard from '@/components/checkin/DailySummaryCard.vue'
import ContentOrigin from '@/components/legal/ContentOrigin.vue'
import { usePermission } from '@/api/privacy'
const canUse = usePermission()
import RiskNotice from '@/components/legal/RiskNotice.vue'
import WorkoutSummary from '@/components/workout/WorkoutSummary.vue'
import { computed, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteUpdate, onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'

import { ElMessage, ElMessageBox } from 'element-plus'

import {
  deleteCheckin,
  getCalendar,
  getDailySummary,
  listCheckins,
  saveLayout,
} from '@/api/checkin'
import { toApiError } from '@/api/errors'
import PhotoPicker from '@/components/checkin/PhotoPicker.vue'
import EntryDialog from '@/components/checkin/EntryDialog.vue'
import { mealUpload, meals as mealLabels, nutritionText } from '@/components/checkin/nutrition'
import JournalEditor from '@/components/checkin/JournalEditor.vue'
import JournalCalendar from '@/components/checkin/JournalCalendar.vue'
import { shift } from '@/components/checkin/journal'
import { getJournal, journalMonth, type Journal, type JournalDay } from '@/api/journal'
import StickerCanvas from '@/components/checkin/StickerCanvas.vue'
import FileImage from '@/components/FileImage.vue'
import type { CalendarDay, Checkin, DailySummary, LayoutItem } from '@/types/checkin'

const route = useRoute()
const router = useRouter()

const loading = ref(true)
const journal = ref<Journal>()
const journals = ref<JournalDay[]>([])
const dirty = ref(false)
function proceed() {
  return !dirty.value || window.confirm('手帐尚未保存，确定放弃本地修改？')
}
onBeforeRouteLeave((to) => to.name === 'login' || proceed())
onBeforeRouteUpdate((to) => (to.params.date || shanghaiToday()) === selectedDate.value || proceed())
function reload() {
  if (proceed()) void load()
}
function go(date: string, browsing = false) {
  if (date === selectedDate.value && !browsing) expanded.value = false
  router.push({
    name: 'checkin',
    params: { date },
    query: { section: browsing ? 'journal' : route.query.section },
    hash: browsing ? '#journal-calendar' : '',
  })
}
function pageSaved(cover: number | null, mood: string) {
  journals.value = [
    ...journals.value.filter((d) => d.date !== selectedDate.value),
    { date: selectedDate.value, cover_file_id: cover, mood },
  ]
}
const editing = ref<Checkin>()
const showEntry = ref(false)
let loadSeq = 0
const error = ref('')
const checkins = ref<Checkin[]>([])
const summary = ref<DailySummary | null>(null)
const calendar = ref<CalendarDay[]>([])
const savingId = ref<number | null>(null)
const originalCheckin = ref<Checkin | null>(null)

function shanghaiToday(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
}

const selectedDate = computed(() => {
  const raw = Array.isArray(route.params.date) ? route.params.date[0] : route.params.date
  return raw || shanghaiToday()
})
const month = computed(() => selectedDate.value.slice(0, 7))

async function load(): Promise<void> {
  const seq = ++loadSeq
  loading.value = true
  error.value = ''
  try {
    dirty.value = false
    originalCheckin.value = null
    showEntry.value = false
    const prev = shift(selectedDate.value, -6).slice(0, 7)
    const [items, daySummary, days, previous, book, entries] = await Promise.all([
      listCheckins(selectedDate.value),
      getDailySummary(selectedDate.value),
      getCalendar(month.value),
      prev !== month.value ? getCalendar(prev) : [],
      getJournal(selectedDate.value),
      journalMonth(month.value),
    ])
    if (seq !== loadSeq) return
    checkins.value = items
    summary.value = daySummary
    calendar.value = [...previous, ...days]
    journal.value = book
    journals.value = entries
  } catch (caught) {
    if (seq === loadSeq) error.value = toApiError(caught).message
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

function openEntry(record?: Checkin) {
  if (dirty.value) {
    ElMessage.warning('请先保存手帐，再编辑饮食记录')
    return
  }
  editing.value = record
  showEntry.value = true
}
async function saved(record: Checkin) {
  showEntry.value = false
  ElMessage.success('已保存')
  if (record.checkin_date === selectedDate.value) await load()
  else
    await router.push({
      name: 'checkin',
      params: { date: record.checkin_date },
      query: { section: 'food' },
    })
}
async function remove(record: Checkin) {
  if (dirty.value) {
    ElMessage.warning('请先保存手帐，再删除饮食记录')
    return
  }
  try {
    await ElMessageBox.confirm('删除后将同步更新营养汇总，无法撤销。', '删除这条打卡？', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await deleteCheckin(record.id)
    await load()
  } catch (e) {
    ElMessage.error(toApiError(e).message)
  }
}
function shiftDay(days: number): void {
  go(shift(selectedDate.value, days))
}

const upload = inject(mealUpload)
async function uploaded(fileId: number) {
  if (!canUse('photo', 'vision')) return
  if (upload) upload.fileId = fileId
  const failure = await router.push({
    name: 'checkin-confirm',
    params: { fileId },
    query: { date: selectedDate.value },
  })
  if (failure && upload) delete upload.fileId
}

async function saveCheckinLayout(checkin: Checkin, items: LayoutItem[]): Promise<void> {
  savingId.value = checkin.id
  try {
    const updated = await saveLayout(checkin.id, items)
    const index = checkins.value.findIndex((item) => item.id === checkin.id)
    if (index >= 0) {
      checkins.value[index] = updated
    }
    ElMessage.success('排版已保存')
  } catch (caught) {
    ElMessage.error(toApiError(caught).message)
  } finally {
    savingId.value = null
  }
}

function formatTime(value: string): string {
  return new Date(value).toLocaleTimeString('zh-CN', {
    timeZone: 'Asia/Shanghai',
    hour: '2-digit',
    minute: '2-digit',
  })
}

const foodFirst = computed(() => route.query.section === 'food')
const expanded = ref(route.hash === '#journal-calendar')
watch(
  () => route.fullPath,
  () => {
    expanded.value = route.hash === '#journal-calendar'
  },
)
onBeforeUnmount(() => {
  loadSeq++
})
const foodTitle = ref<HTMLElement>()
watch(
  [() => route.query.section, loading, foodTitle, () => route.hash],
  ([section, busy]) => {
    if (busy || error.value) return
    if (route.hash === '#journal-calendar') {
      document.getElementById('journal-calendar')?.scrollIntoView({ block: 'start' })
    } else if (section === 'journal' || section === 'food') window.scrollTo(0, 0)
  },
  { flush: 'post' },
)
watch(selectedDate, load)
onMounted(load)
</script>

<template>
  <section class="page checkin-page" :class="{ 'food-first': foodFirst }">
    <header class="day-heading">
      <div>
        <h1>{{ foodFirst ? '每日饮食' : '每日手帐' }}</h1>
        <small>仅自己可见 · 上海时间</small>
      </div>
      <div class="date-nav">
        <el-button text @click="shiftDay(-1)">← 前一天</el-button>
        <strong>{{ selectedDate }}</strong>
        <el-button text type="primary" @click="go(shanghaiToday())">今天</el-button>
        <el-button text @click="shiftDay(1)">后一天 →</el-button>
      </div>
    </header>
    <EntryDialog
      v-if="showEntry"
      :date="selectedDate"
      :record="editing"
      @close="showEntry = false"
      @saved="saved"
    />
    <el-button v-if="error" @click="load">重试加载</el-button>
    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />

    <el-skeleton v-if="loading" :rows="6" animated />

    <template v-else-if="!error">
      <div v-if="journal && summary" class="journal">
        <button
          class="toggle"
          aria-controls="journal-calendar"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          {{ expanded ? '收起月历 ︿' : '展开月历 · 往日手帐 ﹀' }}
        </button>
        <JournalCalendar
          id="journal-calendar"
          :class="{ expanded }"
          :date="selectedDate"
          :journals="journals"
          :nutrition="calendar"
          @go="go"
        />
        <JournalEditor
          :key="selectedDate"
          :date="selectedDate"
          :journal="journal"
          :records="checkins"
          @dirty="dirty = $event"
          @reload="reload"
          @saved="pageSaved"
        >
          <template #training-summary>
            <WorkoutSummary v-if="canUse('health')" :date="selectedDate" />
          </template>
        </JournalEditor>
      </div>
      <section class="food">
        <div class="food-intro">
          <header class="checkin-header">
            <div class="food-heading">
              <h2 id="food-records" ref="foodTitle" class="records">
                饮食打卡 · {{ checkins.length }} 条
              </h2>
              <el-button type="primary" @click="openEntry()">手动录入</el-button>
            </div>
            <h3>食物照识别</h3>
            <RiskNotice kind="photo" />
            <div class="checkin-header__actions">
              <PhotoPicker
                v-if="canUse('photo', 'vision')"
                :key="selectedDate"
                @uploaded="uploaded"
              />
              <router-link v-else to="/privacy">餐照上传与识别授权 →</router-link>
            </div>
          </header>
          <div class="overview">
            <DailySummaryCard v-if="summary" :summary="summary" />
            <router-link
              v-if="canUse('health')"
              :to="{ name: 'home', query: { date: selectedDate }, hash: '#status' }"
            >
              在每日状态中确认全天饮食 →
            </router-link>
            <router-link v-else to="/privacy">全天确认需健康授权，可继续手动记饮食 →</router-link>
          </div>
        </div>
        <p v-if="checkins.length === 0" class="no-food">当日还没有饮食打卡</p>

        <div v-else class="checkin-list">
          <el-card
            v-for="checkin in checkins"
            :key="checkin.id"
            shadow="never"
            class="checkin-card"
          >
            <div class="checkin-card__header">
              <div>
                <h2>
                  {{ mealLabels[checkin.meal] }}
                  <span>{{ formatTime(checkin.occurred_at) }}</span>
                </h2>
                <p
                  v-if="
                    checkin.items.some(
                      (i) =>
                        i.category === 'food' && (i.calories_min == null || i.calories_max == null),
                    )
                  "
                >
                  热量不完整
                </p>
                <p v-else-if="checkin.items.some((i) => i.category === 'food')">
                  {{ checkin.total_calories_min }}–{{ checkin.total_calories_max }} kcal
                </p>
              </div>
              <div class="checkin-card__actions">
                <el-tag
                  v-if="checkin.items.some((item) => item.category === 'non_food')"
                  size="small"
                >
                  含非食物贴纸
                </el-tag>
                <el-button text size="small" @click="openEntry(checkin)"> 更正 </el-button>
                <el-button text type="danger" size="small" @click="remove(checkin)">删除</el-button>
                <el-button
                  v-if="checkin.original_file_id"
                  text
                  size="small"
                  @click="originalCheckin = checkin"
                >
                  查看原图
                </el-button>
              </div>
            </div>

            <ContentOrigin
              v-if="
                checkin.items.some(
                  (i) => i.source === 'recognition' || i.source === 'user_corrected',
                )
              "
              :origin="
                checkin.items.some((i) => i.source === 'recognition') ? 'ai_estimate' : 'revised_ai'
              "
              :code="'food-' + checkin.id"
            />
            <div
              v-for="item in checkin.items"
              :key="item.id"
              class="detail"
              :data-ai-ref="'food-' + checkin.id"
              :data-origin="
                item.source === 'recognition'
                  ? 'ai_estimate'
                  : item.source === 'user_corrected'
                    ? 'revised_ai'
                    : item.source
              "
            >
              <strong>{{ item.name }} {{ item.portion_value }}{{ item.portion_unit }}</strong> ·
              {{
                item.source === 'manual'
                  ? '手动录入'
                  : item.source === 'user_corrected'
                    ? '用户更正'
                    : item.source === 'recognition'
                      ? 'AI 估算'
                      : '来源未知'
              }}
              <div>{{ item.category === 'food' ? nutritionText(item) : '生活照，不计营养' }}</div>
            </div>
            <div v-if="checkin.original_file_id" class="checkin-card__thumbs">
              <div
                v-for="item in checkin.items.filter((entry) => entry.sticker_file_id)"
                :key="item.id"
                class="checkin-card__thumb"
              >
                <FileImage :file-id="item.sticker_file_id" :alt="item.name" />
                <span>{{ item.name }}</span>
              </div>
              <FileImage
                v-if="!checkin.items.some((entry) => entry.sticker_file_id)"
                :file-id="checkin.original_file_id"
                alt="打卡原图"
                class="checkin-card__original"
              />
            </div>

            <StickerCanvas
              v-if="checkin.items.some((i) => i.sticker_file_id)"
              :checkin="checkin"
              :saving="savingId === checkin.id"
              @save="saveCheckinLayout(checkin, $event)"
            />
          </el-card>
        </div>
      </section>
      <el-dialog
        :model-value="originalCheckin !== null"
        title="打卡原图"
        width="520px"
        class="day-dialog"
        @close="originalCheckin = null"
      >
        <div v-if="originalCheckin" class="original-dialog">
          <FileImage :file-id="originalCheckin.original_file_id" alt="打卡原图" />
        </div>
      </el-dialog>
    </template>
  </section>
</template>

<style scoped>
.detail {
  margin-top: 12px;
  font-size: 13px;
  color: #606266;
  line-height: 1.8;
  overflow-wrap: anywhere;
}
.checkin-card__actions {
  flex-wrap: wrap;
  justify-content: flex-end;
}
.checkin-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.day-heading,
.date-nav,
.food-heading,
.checkin-header__actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.day-heading h1 {
  margin: 0;
  color: var(--lf-pine);
  font-size: var(--lf-title);
}
.day-heading small {
  color: var(--lf-muted);
}
.date-nav {
  padding: 4px;
  background: white;
  border: 1px solid var(--lf-line);
  border-radius: 24px;
}
.date-nav .el-button {
  margin: 0;
  padding: 0 12px;
}
.journal,
.food-intro {
  display: grid;
  grid-template-columns: minmax(318px, 26%) minmax(0, 1fr);
  gap: 20px;
  align-items: start;
}
.toggle {
  display: none;
}
.food {
  display: grid;
  gap: 16px;
  padding-top: 22px;
  border-top: 1px solid var(--lf-line);
  min-width: 0;
}
.food-first .food {
  order: -1;
  padding: 0;
  border: 0;
}
.food-first .day-heading {
  order: -2;
}
.food-first .journal {
  border-top: 1px solid var(--lf-line);
  padding-top: 20px;
}
.food-intro {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: stretch;
}
.checkin-header,
.overview {
  border: 1px solid var(--lf-line);
  border-radius: var(--lf-radius);
  padding: clamp(14px, 2vw, 24px);
  background: #fff;
}
.overview {
  background: linear-gradient(130deg, #edf4e9, #fffaf2);
}
.overview :deep(.summary) {
  background: transparent;
  border: 0;
}
.overview :deep(.el-card__body) {
  padding: 0;
}
.food-heading h2 {
  font-size: 1.18rem;
  margin: 0;
}
.checkin-header h3 {
  margin: 14px 0 0;
  font-size: 1rem;
}
.checkin-header__actions {
  justify-content: flex-start;
}
.food a,
.toggle {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: var(--lf-action);
  font-weight: 600;
}
.no-food {
  text-align: center;
  padding: 22px;
  border: 1px dashed #cbd5c4;
  border-radius: 16px;
}
.checkin-list {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 410px), 1fr));
  gap: 16px;
}
.checkin-card__header {
  flex-wrap: wrap;
}
.checkin-card__actions .el-button {
  min-height: 44px;
  margin: 0;
}
.checkin-card__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.checkin-card__header h2 {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin: 0;
}

.checkin-card__header h2 span {
  font-size: 12px;
  color: #909399;
  font-weight: normal;
}

.checkin-card__header p {
  margin: 4px 0 0;
  color: #606266;
  font-size: 13px;
}

.checkin-card__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.original-dialog {
  aspect-ratio: 4 / 3;
  overflow: hidden;
  border-radius: 8px;
}

.checkin-card__thumbs {
  display: flex;
  gap: 10px;
  margin: 12px 0;
  overflow-x: auto;
}

.checkin-card__thumb {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 72px;
  flex: 0 0 auto;
  font-size: 12px;
  text-align: center;
}

.checkin-card__thumb :deep(.file-image) {
  width: 72px;
  height: 72px;
  border-radius: 8px;
}

.checkin-card__original {
  width: 72px;
  height: 72px;
  border-radius: 8px;
  object-fit: cover;
}

.original-dialog :deep(img) {
  object-fit: contain;
}
@media (max-width: 1023px) {
  .journal,
  .food-intro {
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
  }
  #journal-calendar:not(.expanded) {
    display: none;
  }
  .toggle {
    width: 100%;
    justify-content: center;
    border-radius: 14px;
    background: var(--lf-tint);
    border: 0;
    cursor: pointer;
    font: inherit;
  }
}
@media (min-width: 1024px) {
  .toggle {
    display: none;
  }
}
@media (max-width: 720px) {
  .checkin-page, .journal {
    gap: 8px;
  }
  .day-heading {
    display: grid;
    grid-template-columns: 100%;
  }
  .day-heading > div:first-child {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 4px;
  }
  .day-heading h1 {
    font-size: 1.38rem;
  }
  .date-nav {
    font-size: 0.93rem;
    gap: 0;
    padding: 0;
  }
  .date-nav .el-button {
    padding: 0 5px;
    min-width: 44px;
    font-size: 0.83rem;
  }
  .food-heading h2 {
    font-size: 1.05rem;
  }
}
</style>
