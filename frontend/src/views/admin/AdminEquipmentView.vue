<script setup lang="ts">
import { onMounted, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'

import {
  deleteEquipment,
  listAdminCategories,
  listAdminEquipment,
  updateEquipmentStatus,
} from '@/api/equipment'
import { toApiError } from '@/api/errors'
import type {
  EquipmentCategory,
  EquipmentDetail,
  EquipmentStatus,
} from '@/types/equipment'

const router = useRouter()
const loading = ref(false)
const items = ref<EquipmentDetail[]>([])
const categories = ref<EquipmentCategory[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(20)
const status = ref<EquipmentStatus | ''>('')
const categoryId = ref<number | undefined>()

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await listAdminEquipment({
      status: status.value || undefined,
      category_id: categoryId.value,
      page: page.value,
      size: size.value,
    })
    items.value = result.items
    total.value = result.total
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    loading.value = false
  }
}

async function loadCategories(): Promise<void> {
  try {
    categories.value = await listAdminCategories()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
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

async function toggleStatus(item: EquipmentDetail): Promise<void> {
  const nextStatus: EquipmentStatus = item.status === 'published' ? 'draft' : 'published'
  const actionLabel = nextStatus === 'published' ? '发布' : '下架'
  if (nextStatus === 'draft') {
    try {
      await ElMessageBox.confirm(
        `下架会删除“${item.name}”的独立封面图，重新发布时需要重新上传图片。确定下架吗？`,
        '下架器械',
        { type: 'warning' },
      )
    } catch {
      return
    }
  }
  try {
    const updated = await updateEquipmentStatus(item.id, nextStatus)
    const index = items.value.findIndex((row) => row.id === item.id)
    if (index >= 0) {
      items.value[index] = updated
    }
    ElMessage.success(`已${actionLabel}“${item.name}”`)
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

async function removeEquipment(item: EquipmentDetail): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `删除后“${item.name}”的独立封面图也会同步删除，且无法恢复。确定删除吗？`,
      '删除器械',
      { type: 'warning', confirmButtonText: '删除', confirmButtonClass: 'el-button--danger' },
    )
  } catch {
    return
  }
  try {
    await deleteEquipment(item.id)
    items.value = items.value.filter((row) => row.id !== item.id)
    total.value = Math.max(0, total.value - 1)
    ElMessage.success(`已删除“${item.name}”`)
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN')
}

onMounted(async () => {
  await Promise.all([loadCategories(), load()])
})
</script>

<template>
  <section class="page admin-equipment">
    <header class="admin-header">
      <div>
        <h1>器械管理</h1>
        <p>维护器械资料、图片、指导内容与发布状态。</p>
      </div>
      <div class="header-actions">
        <el-button @click="router.push({name:'admin-exercises'})">标准动作</el-button>
        <el-button @click="router.push({ name: 'admin-equipment-categories' })">分类管理</el-button>
        <el-button type="primary" @click="router.push({ name: 'admin-equipment-new' })">
          新建器械
        </el-button>
      </div>
    </header>

    <div class="filters">
      <el-select v-model="status" placeholder="全部状态" clearable class="filter-status" @change="search">
        <el-option label="草稿" value="draft" />
        <el-option label="已发布" value="published" />
      </el-select>
      <el-select
        v-model="categoryId"
        placeholder="全部分类"
        clearable
        class="filter-category"
        @change="search"
      >
        <el-option
          v-for="category in categories"
          :key="category.id"
          :label="category.name"
          :value="category.id"
        />
      </el-select>
      <el-button type="primary" @click="search">查询</el-button>
    </div>

    <el-table v-loading="loading" :data="items" class="equipment-table">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" min-width="160" />
      <el-table-column prop="category_name" label="分类" width="130" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === 'published' ? 'success' : 'info'" size="small">
            {{ row.status === 'published' ? '已发布' : '草稿' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="更新时间" width="180">
        <template #default="{ row }">{{ formatDate(row.updated_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="270" fixed="right">
        <template #default="{ row }">
          <el-button
            text
            type="primary"
            @click="router.push({ name: 'admin-equipment-edit', params: { id: row.id } })"
          >
            编辑
          </el-button>
          <el-button
            text
            :type="row.status === 'published' ? 'warning' : 'success'"
            @click="toggleStatus(row)"
          >
            {{ row.status === 'published' ? '下架' : '发布' }}
          </el-button>
          <el-button text type="danger" @click="removeEquipment(row)">删除</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <el-empty description="还没有器械资料" />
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
  </section>
</template>

<style scoped>
.admin-equipment {
  max-width: 1120px;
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

.header-actions {
  display: flex;
  gap: 10px;
}

.filters {
  display: flex;
  gap: 12px;
  margin: 20px 0 16px;
}

.filter-status {
  width: 140px;
}

.filter-category {
  width: 180px;
}

.equipment-table {
  background: #fff;
  border-radius: 12px;
}

.pagination {
  justify-content: center;
  margin-top: 20px;
}
</style>