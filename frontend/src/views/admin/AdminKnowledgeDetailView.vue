<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'
import { useRoute, useRouter } from 'vue-router'

import { toApiError } from '@/api/errors'
import {
  addKnowledgeVersion,
  deleteKnowledgeDocument,
  getKnowledgeDocument,
  publishKnowledgeVersion,
  retryKnowledgeTask,
  unpublishKnowledgeDocument,
} from '@/api/knowledge'
import type {
  KnowledgeDocumentDetail,
  KnowledgeTask,
  KnowledgeVersion,
} from '@/types/knowledge'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const uploading = ref(false)
const document = ref<KnowledgeDocumentDetail | null>(null)
const newFile = ref<File | null>(null)
const fileInputKey = ref(0)
let timer: ReturnType<typeof setInterval> | null = null

const documentId = computed(() => Number(route.params.id))

const hasPendingIndex = computed(() => {
  if (!document.value) return false
  return (
    document.value.versions.some((version) => ['pending', 'indexing'].includes(version.status)) ||
    document.value.tasks.some((task) => ['pending', 'processing'].includes(task.status))
  )
})

async function load(silent = false): Promise<void> {
  if (!silent) loading.value = true
  try {
    document.value = await getKnowledgeDocument(documentId.value)
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    loading.value = false
  }
}

function onFileChange(event: Event): void {
  const target = event.target as HTMLInputElement
  newFile.value = target.files?.[0] ?? null
}

async function uploadVersion(): Promise<void> {
  const file = newFile.value
  if (!file) {
    ElMessage.warning('请选择新版本文件')
    return
  }
  uploading.value = true
  try {
    document.value = await addKnowledgeVersion(documentId.value, file)
    newFile.value = null
    fileInputKey.value += 1
    ElMessage.success('新版本已上传，索引任务已创建')
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    uploading.value = false
  }
}

async function publish(version: KnowledgeVersion): Promise<void> {
  try {
    await ElMessageBox.confirm(`发布 v${version.version} 后，旧版本将从检索中移除。确定发布吗？`, '发布版本', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    document.value = await publishKnowledgeVersion(documentId.value, version.version)
    ElMessage.success(`已发布 v${version.version}`)
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function unpublish(): Promise<void> {
  if (!document.value) return
  try {
    await ElMessageBox.confirm('下架后该文档将不再被检索，确定下架吗？', '下架文档', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    document.value = await unpublishKnowledgeDocument(documentId.value)
    ElMessage.success('已下架')
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function removeDocument(): Promise<void> {
  if (!document.value) return
  try {
    await ElMessageBox.confirm('删除后不可恢复，确定删除该文档吗？', '删除文档', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await deleteKnowledgeDocument(documentId.value)
    ElMessage.success('已删除')
    await router.replace({ name: 'admin-knowledge' })
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function retry(task: KnowledgeTask): Promise<void> {
  try {
    await retryKnowledgeTask(task.id)
    ElMessage.success('已重新入队')
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

function canPublish(version: KnowledgeVersion): boolean {
  return (
    version.status === 'indexed' &&
    document.value?.published_version !== version.version &&
    document.value?.status !== 'deleted'
  )
}

function versionStatusLabel(value: string): string {
  switch (value) {
    case 'indexed':
      return '已索引'
    case 'indexing':
      return '索引中'
    case 'failed':
      return '索引失败'
    case 'archived':
      return '已归档'
    case 'pending':
      return '待索引'
    default:
      return '未知'
  }
}

function versionStatusType(value: string): 'success' | 'info' | 'warning' | 'danger' {
  if (value === 'indexed') return 'success'
  if (value === 'failed') return 'danger'
  if (value === 'indexing') return 'warning'
  return 'info'
}

function taskStatusLabel(value: string): string {
  switch (value) {
    case 'succeeded':
      return '成功'
    case 'processing':
      return '处理中'
    case 'failed':
      return '失败'
    default:
      return '等待中'
  }
}

function taskStatusType(value: string): 'success' | 'info' | 'warning' | 'danger' {
  if (value === 'succeeded') return 'success'
  if (value === 'failed') return 'danger'
  if (value === 'processing') return 'warning'
  return 'info'
}

function formatDate(value: string | null): string {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

onMounted(async () => {
  await load()
  timer = setInterval(() => {
    if (hasPendingIndex.value) {
      void load(true)
    }
  }, 3000)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <section v-loading="loading" class="page admin-knowledge-detail">
    <header class="detail-header">
      <div>
        <el-button text type="primary" @click="router.push({ name: 'admin-knowledge' })">
          返回知识库
        </el-button>
        <h1>{{ document?.title || '知识文档' }}</h1>
        <p v-if="document">
          {{ document.source_name }} · 当前 v{{ document.current_version }} ·
          <el-tag
            v-if="document.current_version_status"
            :type="versionStatusType(document.current_version_status)"
            size="small"
          >
            {{ versionStatusLabel(document.current_version_status) }}
          </el-tag>
        </p>
      </div>
      <div v-if="document" class="header-actions">
        <el-button :disabled="!document.published_version" type="warning" @click="unpublish">
          下架
        </el-button>
        <el-button type="danger" @click="removeDocument">删除</el-button>
      </div>
    </header>

    <template v-if="document">
      <el-descriptions :column="3" border class="detail-block">
        <el-descriptions-item label="文档 ID">{{ document.doc_id }}</el-descriptions-item>
        <el-descriptions-item label="文档状态">{{ document.status }}</el-descriptions-item>
        <el-descriptions-item label="已发布版本">
          {{ document.published_version ? `v${document.published_version}` : '-' }}
        </el-descriptions-item>
        <el-descriptions-item label="标签">{{ document.tags || '-' }}</el-descriptions-item>
        <el-descriptions-item label="创建时间">
          {{ formatDate(document.created_at) }}
        </el-descriptions-item>
        <el-descriptions-item label="更新时间">
          {{ formatDate(document.updated_at) }}
        </el-descriptions-item>
      </el-descriptions>

      <section class="detail-block">
        <h2>版本</h2>
        <el-table :data="document.versions">
          <el-table-column prop="version" label="版本" width="80">
            <template #default="{ row }">v{{ row.version }}</template>
          </el-table-column>
          <el-table-column label="索引状态" width="110">
            <template #default="{ row }">
              <el-tag :type="versionStatusType(row.status)" size="small">
                {{ versionStatusLabel(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="分块数" width="90">
            <template #default="{ row }">{{ row.chunk_count ?? '-' }}</template>
          </el-table-column>
          <el-table-column label="发布时间" min-width="170">
            <template #default="{ row }">{{ formatDate(row.published_at) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="120">
            <template #default="{ row }">
              <el-button text type="success" :disabled="!canPublish(row)" @click="publish(row)">
                发布
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="version-upload">
          <input
            :key="fileInputKey"
            type="file"
            accept=".pdf,.txt,.md,.markdown"
            @change="onFileChange"
          >
          <el-button type="primary" :loading="uploading" @click="uploadVersion">
            上传新版本
          </el-button>
        </div>
      </section>

      <section class="detail-block">
        <h2>索引任务</h2>
        <el-table :data="document.tasks">
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column label="版本" width="80">
            <template #default="{ row }">v{{ row.doc_version }}</template>
          </el-table-column>
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="taskStatusType(row.status)" size="small">
                {{ taskStatusLabel(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="尝试" width="90">
            <template #default="{ row }">{{ row.attempts }}/{{ row.max_attempts }}</template>
          </el-table-column>
          <el-table-column prop="last_error" label="最后错误" min-width="220" show-overflow-tooltip />
          <el-table-column label="下次尝试" width="170">
            <template #default="{ row }">{{ formatDate(row.next_attempt_at) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="100">
            <template #default="{ row }">
              <el-button text type="primary" :disabled="row.status !== 'failed'" @click="retry(row)">
                重试
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </template>
  </section>
</template>

<style scoped>
.admin-knowledge-detail {
  max-width: 1200px;
}

.detail-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.detail-header h1 {
  margin: 8px 0 4px;
}

.detail-header p {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  color: #606266;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.detail-block {
  margin-top: 20px;
}

.detail-block h2 {
  margin: 0 0 12px;
  font-size: 17px;
}

.version-upload {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 12px;
}
</style>