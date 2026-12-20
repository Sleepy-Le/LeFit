<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'

import { ElMessage } from 'element-plus'
import type { UploadFile } from 'element-plus'
import { useRoute, useRouter } from 'vue-router'

import {
  catalog,
  createEquipment,
  getAdminEquipment,
  listAdminCategories,
  updateEquipment,
  updateEquipmentStatus,
} from '@/api/equipment'
import { toApiError } from '@/api/errors'
import { confirmFile, deleteFile, presignFile, uploadToOSS } from '@/api/files'
import FileImage from '@/components/FileImage.vue'
import type { Catalog, EquipmentCategory, EquipmentPayload } from '@/types/equipment'
import type { PresignResult } from '@/types/files'

const MAX_IMAGE_BYTES = 8 * 1024 * 1024

const route = useRoute()
const router = useRouter()
const loading = ref(true)
const submitting = ref(false)
const uploading = ref(false)
const uploadProgress = ref(0)
const uploadError = ref('')
const pendingUpload = ref<{ file: File; presign: PresignResult; step?: number } | null>(null)
const categories = ref<EquipmentCategory[]>([])
const imageFileId = ref<number | null>(null)
const initialImageFileId = ref<number | null>(null)

const editingId = computed(() => {
  const raw = route.params.id
  return typeof raw === 'string' && raw !== '' ? Number(raw) : null
})

const index = ref<Catalog>({ items: [], muscles: [] })
const loadError = ref('')
const form = reactive({
  aliases: '',
  muscles: [] as string[],
  exercises: [] as number[],
  preparation: '',
  source: '',
  stepImages: [] as (number | null)[],
  category_id: undefined as number | undefined,
  name: '',
  summary: '',
  stepsText: '',
  musclesText: '',
  mistakesText: '',
  precautionsText: '',
})

function linesToArray(value: string): string[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
}

function buildPayload(): EquipmentPayload {
  return {
    category_id: form.category_id as number,
    name: form.name.trim(),
    summary: form.summary.trim(),
    image_file_id: imageFileId.value,
    guide: {
      aliases: linesToArray(form.aliases),
      muscles: form.muscles,
      preparation: linesToArray(form.preparation),
      source: form.source.trim(),
      step_images: linesToArray(form.stepsText).map((_, i) => form.stepImages[i] ?? null),
    },
    exercise_ids: form.exercises,
    save_as_draft: true,
    usage_steps: linesToArray(form.stepsText),
    target_muscles: linesToArray(form.musclesText),
    common_mistakes: linesToArray(form.mistakesText),
    precautions: linesToArray(form.precautionsText),
  }
}

async function load(): Promise<void> {
  loading.value = true
  try {
    loadError.value = ''
    categories.value = await listAdminCategories()
    index.value = await catalog(true)
    if (editingId.value !== null) {
      const equipment = await getAdminEquipment(editingId.value)
      form.category_id = equipment.category_id
      form.aliases = equipment.guide.aliases?.join('\n') ?? ''
      form.muscles = equipment.guide.muscles ?? []
      form.exercises = equipment.exercises.map((x) => x.id)
      form.preparation = equipment.guide.preparation?.join('\n') ?? ''
      form.source = equipment.guide.source ?? ''
      form.stepImages = equipment.guide.step_images ?? []
      form.name = equipment.name
      form.summary = equipment.summary
      form.stepsText = equipment.usage_steps.join('\n')
      form.musclesText = equipment.target_muscles.join('\n')
      form.mistakesText = equipment.common_mistakes.join('\n')
      form.precautionsText = equipment.precautions.join('\n')
      imageFileId.value = equipment.image_file_id
      initialImageFileId.value = equipment.image_file_id
    } else if (categories.value.length > 0) {
      form.category_id = categories.value[0].id
    }
  } catch (error) {
    loadError.value = toApiError(error).message
  } finally {
    loading.value = false
  }
}

function handleFileChange(file: UploadFile) {
  return handleStep(file)
}
async function handleStep(file: UploadFile, step?: number): Promise<void> {
  const raw = file.raw
  if (!raw) {
    return
  }
  if (!['image/jpeg', 'image/png'].includes(raw.type)) {
    ElMessage.warning('仅支持 JPEG 或 PNG 图片')
    return
  }
  if (raw.size > MAX_IMAGE_BYTES) {
    ElMessage.warning('图片不能超过 8MB')
    return
  }
  pendingUpload.value = null
  uploadError.value = ''
  await startUpload(raw, undefined, step)
}

async function startUpload(raw: File, presign?: PresignResult, step?: number): Promise<void> {
  if (uploading.value) {
    return
  }
  uploading.value = true
  uploadError.value = ''
  try {
    const current =
      presign ??
      (await presignFile({
        purpose: 'equipment_image',
        filename: raw.name,
        size_bytes: raw.size,
        content_type: raw.type,
      }))
    pendingUpload.value = { file: raw, presign: current, step }
    uploadProgress.value = 0
    await uploadToOSS(raw, current, (percent) => {
      uploadProgress.value = percent
    })
    const confirmed = await confirmFile(current.file_id)
    if (step === undefined) imageFileId.value = confirmed.file_id
    else form.stepImages[step] = confirmed.file_id
    pendingUpload.value = null
    uploadProgress.value = 100
    ElMessage.success('图片已上传')
  } catch (error) {
    uploadError.value = toApiError(error).message
    ElMessage.error(uploadError.value)
  } finally {
    uploading.value = false
  }
}

function retryUpload(): void {
  const pending = pendingUpload.value
  if (!pending) {
    return
  }
  void startUpload(pending.file, pending.presign, pending.step)
}

async function submit(publish: boolean): Promise<void> {
  if (submitting.value || uploading.value) {
    return
  }
  if (!form.category_id) {
    ElMessage.warning('请选择器械分类')
    return
  }
  if (!form.name.trim() || !form.summary.trim()) {
    ElMessage.warning('请填写器械名称和简要介绍')
    return
  }
  submitting.value = true
  try {
    const payload = buildPayload()
    const saved =
      editingId.value === null
        ? await createEquipment(payload)
        : await updateEquipment(editingId.value, payload)
    if (editingId.value === null && publish)
      await router.replace({ name: 'admin-equipment-edit', params: { id: saved.id } })
    if (publish) {
      await updateEquipmentStatus(saved.id, 'published')
    }
    if (initialImageFileId.value && initialImageFileId.value !== imageFileId.value) {
      try {
        await deleteFile(initialImageFileId.value)
      } catch {
        ElMessage.warning('旧图片清理失败，可稍后重试')
      }
    }
    initialImageFileId.value = imageFileId.value
    ElMessage.success(publish ? '器械已保存并发布' : '器械已保存为草稿')
    await router.push({ name: 'admin-equipment' })
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    submitting.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="page equipment-edit">
    <header class="equipment-edit__header">
      <div>
        <h1>{{ editingId === null ? '新建器械' : '编辑器械' }}</h1>
        <p>保存为草稿后可在列表中发布；发布后用户端立即可见。</p>
      </div>
      <el-button @click="router.push({ name: 'admin-equipment' })">返回列表</el-button>
    </header>

    <el-skeleton v-if="loading" :rows="8" animated />

    <el-result v-else-if="loadError" :title="loadError">
      <template #extra><el-button @click="load">重试</el-button></template>
    </el-result>
    <template v-else>
      <el-alert
        v-if="categories.length === 0"
        type="warning"
        :closable="false"
        show-icon
        title="还没有器械分类"
      >
        <router-link :to="{ name: 'admin-equipment-categories' }">先去创建分类</router-link>
        后再新建器械。
      </el-alert>

      <el-form v-else label-position="top" class="equipment-form" @submit.prevent="submit(false)">
        <div class="form-grid">
          <el-form-item label="分类" required>
            <el-select v-model="form.category_id" placeholder="选择分类">
              <el-option
                v-for="category in categories"
                :key="category.id"
                :label="category.name"
                :value="category.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="名称" required>
            <el-input v-model="form.name" maxlength="100" placeholder="例如：史密斯机" />
          </el-form-item>
        </div>

        <el-form-item label="简要介绍" required>
          <el-input
            v-model="form.summary"
            type="textarea"
            :rows="2"
            maxlength="255"
            show-word-limit
            placeholder="一句话说明器械用途"
          />
        </el-form-item>

        <div class="form-grid">
          <el-form-item label="器械别名（每行一条）">
            <el-input v-model="form.aliases" type="textarea" />
          </el-form-item>
          <el-form-item label="标准肌群">
            <el-select v-model="form.muscles" multiple>
              <el-option
                v-for="m in index.muscles"
                :key="m.code"
                :label="m.name"
                :value="m.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="关联标准动作">
            <el-select v-model="form.exercises" multiple filterable>
              <el-option
                v-for="x in index.items"
                :key="x.id"
                :label="x.name + (x.status === 'draft' ? '（草稿）' : '')"
                :value="x.id"
              />
            </el-select>
            <router-link v-if="!index.items.length" to="/admin/exercises">
              先创建标准动作
            </router-link>
          </el-form-item>
          <el-form-item label="使用准备及调节要点（每行一条）">
            <el-input v-model="form.preparation" type="textarea" />
          </el-form-item>
        </div>
        <el-form-item label="资料来源">
          <el-input
            v-model="form.source"
            maxlength="500"
            placeholder="填写资料标题、版本或公开链接，核实后再发布"
          />
        </el-form-item>
        <el-form-item label="封面图片">
          <div class="image-field">
            <div class="image-preview">
              <FileImage :file-id="imageFileId" :alt="form.name || '器械图片'" />
            </div>
            <div class="image-actions">
              <el-upload
                :auto-upload="false"
                :show-file-list="false"
                accept="image/jpeg,image/png"
                :on-change="handleFileChange"
              >
                <el-button :loading="uploading">
                  {{ imageFileId ? '更换图片' : '上传图片' }}
                </el-button>
              </el-upload>
              <el-button v-if="imageFileId" text type="danger" @click="imageFileId = null">
                移除图片
              </el-button>
              <el-progress
                v-if="uploading || uploadError"
                :percentage="uploadProgress"
                :status="uploadError ? 'exception' : ''"
                class="image-progress"
              />
              <el-button v-if="uploadError" size="small" @click="retryUpload"> 重试上传 </el-button>
              <p class="image-hint">支持 JPEG/PNG，单文件不超过 8MB。</p>
            </div>
          </div>
        </el-form-item>

        <div class="form-grid">
          <el-form-item label="使用步骤（每行一条）">
            <el-input v-model="form.stepsText" type="textarea" :rows="5" />
          </el-form-item>
          <el-form-item label="目标肌群（每行一条）">
            <el-input v-model="form.musclesText" type="textarea" :rows="5" />
          </el-form-item>
          <el-form-item label="常见错误（每行一条）">
            <el-input v-model="form.mistakesText" type="textarea" :rows="5" />
          </el-form-item>
          <el-form-item label="注意事项（每行一条）">
            <el-input v-model="form.precautionsText" type="textarea" :rows="5" />
          </el-form-item>
        </div>

        <el-form-item
          v-for="(step, i) in linesToArray(form.stepsText)"
          :key="i"
          :label="'步骤图 ' + (i + 1) + ' · ' + step"
        >
          <div v-if="form.stepImages[i]" class="image-preview">
            <FileImage :file-id="form.stepImages[i]" :alt="step" />
          </div>
          <el-upload
            :auto-upload="false"
            :show-file-list="false"
            accept="image/jpeg,image/png"
            :disabled="uploading"
            :on-change="(file: UploadFile) => handleStep(file, i)"
          >
            <el-button :disabled="uploading">上传步骤图</el-button>
          </el-upload>
          <el-button v-if="form.stepImages[i]" text @click="form.stepImages[i] = null">
            移除
          </el-button>
        </el-form-item>
        <p>步骤图按序号对应，调整文字顺序后请核对。保存草稿会立即下架已发布的资料。</p>
        <div class="equipment-form__actions">
          <el-button :loading="submitting" @click="submit(false)">保存草稿</el-button>
          <el-button type="primary" :loading="submitting" @click="submit(true)">
            保存并发布
          </el-button>
        </div>
      </el-form>
    </template>
  </section>
</template>

<style scoped>
.equipment-edit {
  max-width: 960px;
}

.equipment-edit__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.equipment-edit__header p {
  margin: 0;
}

.equipment-form {
  padding: 24px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 14px;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
  gap: 0 20px;
}

.image-field {
  display: flex;
  gap: 20px;
  align-items: flex-start;
}

.image-preview {
  width: 180px;
  height: 130px;
  overflow: hidden;
  border: 1px solid #ebeef5;
  border-radius: 10px;
}

.image-actions {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
}

.image-hint {
  margin: 0;
  color: #909399;
  font-size: 12px;
}

.image-progress {
  width: 220px;
}

.equipment-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 8px;
}
</style>
