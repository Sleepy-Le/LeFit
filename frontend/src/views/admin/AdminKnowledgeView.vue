<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'

import { toApiError } from '@/api/errors'
import {
  deleteKnowledgeDocument,
  listKnowledgeDocuments,
  publishKnowledgeVersion,
  unpublishKnowledgeDocument,
  uploadKnowledgeDocument,
} from '@/api/knowledge'
import type { KnowledgeDocument, KnowledgeDocumentStatus } from '@/types/knowledge'

const router = useRouter()
const loading = ref(false)
const items = ref<KnowledgeDocument[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(20)
const status = ref<KnowledgeDocumentStatus | ''>('')
const keyword = ref('')

const dialogVisible = ref(false)
const uploading = ref(false)
const fileInputKey = ref(0)
const uploadForm = reactive({
  title: '',
  source_name: '',
  tags: '',
  file: null as File | null,
})

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await listKnowledgeDocuments({
      page: page.value,
      size: size.value,
      status: status.value || undefined,
      keyword: keyword.value.trim() || undefined,
    })
    items.value = result.items
    total.value = result.total
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    loading.value = false
  }
}

function search(): void {
  page.value = 1
  void load()
}

function handlePageChange(nextPage: number): void {
  page.value = nextPage
  void load()
}

function openUpload(): void {
  uploadForm.title = ''
  uploadForm.source_name = ''
  uploadForm.tags = ''
  uploadForm.file = null
  fileInputKey.value += 1
  dialogVisible.value = true
}

function onFileChange(event: Event): void {
  const target = event.target as HTMLInputElement
  uploadForm.file = target.files?.[0] ?? null
}

async function submitUpload(): Promise<void> {
  if (!uploadForm.file) {
    ElMessage.warning('请选择 PDF、TXT 或 Markdown 文档')
    return
  }
  if (!uploadForm.title.trim() || !uploadForm.source_name.trim()) {
    ElMessage.warning('请填写标题和来源名称')
    return
  }
  uploading.value = true
  try {
    const document = await uploadKnowledgeDocument({
      title: uploadForm.title.trim(),
      source_name: uploadForm.source_name.trim(),
      tags: uploadForm.tags.trim(),
      file: uploadForm.file,
    })
    ElMessage.success('文档已上传，索引任务已创建')
    dialogVisible.value = false
    await router.push({ name: 'admin-knowledge-detail', params: { id: document.id } })
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    uploading.value = false
  }
}

async function publish(item: KnowledgeDocument): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `发布版本 v${item.current_version} 后，用户端检索将使用该版本。确定发布吗？`,
      '发布知识文档',
      { type: 'warning' },
    )
  } catch {
    return
  }
  try {
    await publishKnowledgeVersion(item.id, item.current_version)
    ElMessage.success('已发布当前版本')
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function unpublish(item: KnowledgeDocument): Promise<void> {
  try {
    await ElMessageBox.confirm(`下架后“${item.title}”将不再被检索，确定下架吗？`, '下架知识文档', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await unpublishKnowledgeDocument(item.id)
    ElMessage.success('已下架')
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function remove(item: KnowledgeDocument): Promise<void> {
  try {
    await ElMessageBox.confirm(`删除“${item.title}”后不可恢复，确定删除吗？`, '删除知识文档', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await deleteKnowledgeDocument(item.id)
    ElMessage.success('已删除')
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

function canPublish(item: KnowledgeDocument): boolean {
  return (
    item.current_version_status === 'indexed' && item.published_version !== item.current_version
  )
}

function docStatusLabel(value: KnowledgeDocumentStatus): string {
  switch (value) {
    case 'draft':
      return '草稿'
    case 'published':
      return '已发布'
    case 'unpublished':
      return '已下架'
    default:
      return '已删除'
  }
}

function docStatusType(value: KnowledgeDocumentStatus): 'success' | 'info' | 'warning' | 'danger' {
  if (value === 'published') return 'success'
  if (value === 'unpublished') return 'warning'
  if (value === 'deleted') return 'danger'
  return 'info'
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

function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN')
}

onMounted(load)
</script>

<template>
  <section class="page admin-knowledge">
    <header class="admin-header">
      <div>
        <h1>知识库管理</h1>
        <p>上传资料、查看索引状态，发布后才会进入检索。</p>
      </div>
      <el-button type="primary" @click="openUpload">上传文档</el-button>
    </header>

    <div class="filters">
      <el-input
        v-model="keyword"
        placeholder="搜索标题或来源"
        clearable
        class="filter-keyword"
        @keyup.enter="search"
      />
      <el-select v-model="status" placeholder="全部状态" clearable class="filter-status" @change="search">
        <el-option label="草稿" value="draft" />
        <el-option label="已发布" value="published" />
        <el-option label="已下架" value="unpublished" />
      </el-select>
      <el-button type="primary" @click="search">查询</el-button>
    </div>

    <el-table v-loading="loading" :data="items" class="knowledge-table">
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column prop="title" label="标题" min-width="180" />
      <el-table-column prop="source_name" label="来源" min-width="140" />
      <el-table-column label="文档状态" width="100">
        <template #default="{ row }">
          <el-tag :type="docStatusType(row.status)" size="small">
            {{ docStatusLabel(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="当前版本" width="150">
        <template #default="{ row }">
          <span>v{{ row.current_version }}</span>
          <el-tag
            v-if="row.current_version_status"
            :type="versionStatusType(row.current_version_status)"
            size="small"
            class="version-tag"
          >
            {{ versionStatusLabel(row.current_version_status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="已发布版本" width="110">
        <template #default="{ row }">
          {{ row.published_version ? `v${row.published_version}` : '-' }}
        </template>
      </el-table-column>
      <el-table-column label="更新时间" width="170">
        <template #default="{ row }">{{ formatDate(row.updated_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="280" fixed="right">
        <template #default="{ row }">
          <el-button
            text
            type="primary"
            @click="router.push({ name: 'admin-knowledge-detail', params: { id: row.id } })"
          >
            详情
          </el-button>
          <el-button
            text
            type="success"
            :disabled="!canPublish(row)"
            @click="publish(row)"
          >
            发布当前版本
          </el-button>
          <el-button
            text
            type="warning"
            :disabled="!row.published_version"
            @click="unpublish(row)"
          >
            下架
          </el-button>
          <el-button text type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <el-empty description="还没有知识文档" />
      </template>
    </el-table>

    <el-pagination
      v-if="total > size"
      :current-page="page"
      :page-size="size"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="handlePageChange"
    />

    <el-dialog v-model="dialogVisible" title="上传知识文档" width="520px">
      <el-form label-width="86px">
        <el-form-item label="标题" required>
          <el-input v-model="uploadForm.title" maxlength="255" placeholder="例如：深蹲动作指南" />
        </el-form-item>
        <el-form-item label="来源名称" required>
          <el-input v-model="uploadForm.source_name" maxlength="512" placeholder="例如：squat.pdf" />
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="uploadForm.tags" maxlength="512" placeholder="逗号分隔，例如：腿部,力量" />
        </el-form-item>
        <el-form-item label="文档" required>
          <input
            :key="fileInputKey"
            type="file"
            accept=".pdf,.txt,.md,.markdown"
            @change="onFileChange"
          >
          <p class="file-hint">支持 PDF、TXT、Markdown，最大 20 MB。</p>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="uploading" @click="submitUpload">上传</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.admin-knowledge {
  max-width: 1240px;
}

.admin-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.admin-header p {
  margin: 0;
}

.filters {
  display: flex;
  gap: 12px;
  margin: 20px 0 16px;
}

.filter-keyword {
  width: 240px;
}

.filter-status {
  width: 140px;
}

.knowledge-table {
  background: #fff;
  border-radius: 12px;
}

.version-tag {
  margin-left: 6px;
}

.pagination {
  justify-content: center;
  margin-top: 20px;
}

.file-hint {
  margin: 6px 0 0;
  color: #909399;
  font-size: 12px;
}
</style>