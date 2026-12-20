<script setup lang="ts">
import { onMounted, ref } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'

import { listUsers, updateUserStatus } from '@/api/admin'
import { toApiError } from '@/api/errors'
import type { AccountStatus, AdminUser } from '@/types/admin'

const loading = ref(false)
const users = ref<AdminUser[]>([])
const total = ref(0)
const page = ref(1)
const size = ref(20)
const status = ref<AccountStatus | ''>('')
const keyword = ref('')

async function load(): Promise<void> {
  loading.value = true
  try {
    const result = await listUsers({
      page: page.value,
      size: size.value,
      status: status.value || undefined,
      keyword: keyword.value.trim() || undefined,
    })
    users.value = result.items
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

async function toggleStatus(user: AdminUser): Promise<void> {
  const nextStatus: AccountStatus = user.status === 'active' ? 'disabled' : 'active'
  const actionLabel = nextStatus === 'disabled' ? '禁用' : '启用'
  try {
    await ElMessageBox.confirm(
      `确定要${actionLabel}用户“${user.username}”吗？${nextStatus === 'disabled' ? '该用户现有登录会立即失效。' : ''}`,
      `${actionLabel}用户`,
      { type: 'warning' },
    )
  } catch {
    return
  }
  try {
    const updated = await updateUserStatus(user.id, nextStatus)
    const index = users.value.findIndex((item) => item.id === user.id)
    if (index >= 0) {
      users.value[index] = updated
    }
    ElMessage.success(`已${actionLabel}用户“${user.username}”`)
  } catch (error) {
    ElMessage.error(toApiError(error).message)
  }
}

function formatDate(value: string): string {
  return new Date(value).toLocaleString('zh-CN')
}

onMounted(load)
</script>

<template>
  <section class="page admin-users">
    <header class="admin-header">
      <div>
        <h1>用户管理</h1>
        <p>查看普通用户账号状态，并启用或禁用账号。</p>
        <p>核实未成年人误用后，请禁用账号并停止相关处理。另行核查在途任务和已存数据，通过公开联系邮箱处理纠正请求。</p>
      </div>
    </header>

    <div class="filters">
      <el-input
        v-model="keyword"
        placeholder="搜索用户名或邮箱"
        clearable
        class="filter-keyword"
        @keyup.enter="search"
        @clear="search"
      />
      <el-select v-model="status" placeholder="全部状态" clearable class="filter-status" @change="search">
        <el-option label="正常" value="active" />
        <el-option label="已禁用" value="disabled" />
      </el-select>
      <el-button type="primary" @click="search">查询</el-button>
    </div>

    <el-table v-loading="loading" :data="users" class="user-table">
      <el-table-column prop="id" label="ID" width="90" />
      <el-table-column prop="username" label="用户名" min-width="140" />
      <el-table-column prop="email" label="邮箱" min-width="200" />
      <el-table-column label="状态" width="110">
        <template #default="{ row }">
          <el-tag :type="row.status === 'active' ? 'success' : 'danger'" size="small">
            {{ row.status === 'active' ? '正常' : '已禁用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="注册时间" width="180">
        <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <el-button
            text
            :type="row.status === 'active' ? 'danger' : 'success'"
            @click="toggleStatus(row)"
          >
            {{ row.status === 'active' ? '禁用' : '启用' }}
          </el-button>
        </template>
      </el-table-column>
      <template #empty>
        <el-empty description="没有符合条件的用户" />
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
.admin-users {
  max-width: 1080px;
}

.admin-header p {
  margin: 0;
}

.filters {
  display: flex;
  gap: 12px;
  margin: 20px 0 16px;
  flex-wrap: wrap;
}

.filter-keyword {
  width: 260px;
}

.filter-status {
  width: 150px;
}

.user-table {
  background: #fff;
  border-radius: 12px;
}

.pagination {
  justify-content: center;
  margin-top: 20px;
}
</style>