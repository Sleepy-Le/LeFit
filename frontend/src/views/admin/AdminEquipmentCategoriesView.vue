<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'
import { useRouter } from 'vue-router'

import {
  createCategory,
  deleteCategory,
  listAdminCategories,
  updateCategory,
} from '@/api/equipment'
import { toApiError } from '@/api/errors'
import type { EquipmentCategory } from '@/types/equipment'

const router = useRouter()
const loading = ref(false)
const submitting = ref(false)
const categories = ref<EquipmentCategory[]>([])
const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const form = reactive({ name: '', sort_order: 0 })

async function load(): Promise<void> {
  loading.value = true
  try {
    categories.value = await listAdminCategories()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    loading.value = false
  }
}

function openCreate(): void {
  editingId.value = null
  form.name = ''
  form.sort_order = 0
  dialogVisible.value = true
}

function openEdit(category: EquipmentCategory): void {
  editingId.value = category.id
  form.name = category.name
  form.sort_order = category.sort_order
  dialogVisible.value = true
}

async function submit(): Promise<void> {
  if (!form.name.trim()) {
    ElMessage.warning('请填写分类名称')
    return
  }
  if (submitting.value) {
    return
  }
  submitting.value = true
  try {
    const payload = { name: form.name.trim(), sort_order: form.sort_order }
    if (editingId.value === null) {
      await createCategory(payload)
      ElMessage.success('分类已创建')
    } else {
      await updateCategory(editingId.value, payload)
      ElMessage.success('分类已更新')
    }
    dialogVisible.value = false
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  } finally {
    submitting.value = false
  }
}

async function remove(category: EquipmentCategory): Promise<void> {
  try {
    await ElMessageBox.confirm(`确定删除分类“${category.name}”吗？`, '删除分类', {
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await deleteCategory(category.id)
    ElMessage.success('分类已删除')
    await load()
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

onMounted(load)
</script>

<template>
  <section class="page admin-categories">
    <header class="admin-header">
      <div>
        <h1>器械分类</h1>
        <p>分类下仍有器械时不能删除；删除后需重新创建。</p>
      </div>
      <div class="header-actions">
        <el-button @click="router.push({ name: 'admin-equipment' })">返回器械管理</el-button>
        <el-button type="primary" @click="openCreate">新建分类</el-button>
      </div>
    </header>

    <el-table v-loading="loading" :data="categories" class="category-table">
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="name" label="名称" min-width="180" />
      <el-table-column prop="sort_order" label="排序" width="100" />
      <el-table-column prop="equipment_count" label="器械数" width="100" />
      <el-table-column label="操作" width="160" fixed="right">
        <template #default="{ row }">
          <el-button text type="primary" @click="openEdit(row)">编辑</el-button>
          <el-button text type="danger" @click="remove(row)">删除</el-button>
        </template>
      </el-table-column>
      <template #empty>
        <el-empty description="还没有器械分类" />
      </template>
    </el-table>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? '新建分类' : '编辑分类'"
      width="420px"
    >
      <el-form label-position="top">
        <el-form-item label="分类名称" required>
          <el-input v-model="form.name" maxlength="64" placeholder="例如：自由重量" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort_order" :min="0" :max="100000" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.admin-categories {
  max-width: 900px;
}

.admin-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.admin-header p {
  margin: 0;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.category-table {
  background: #fff;
  border-radius: 12px;
}
</style>