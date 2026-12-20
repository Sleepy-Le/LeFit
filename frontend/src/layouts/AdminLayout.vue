<script setup lang="ts">
import { computed } from 'vue'

import { useRoute } from 'vue-router'

import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const route = useRoute()
const activeMenu = computed(() => {
  if (route.path.startsWith('/admin/users')) {
    return '/admin/users'
  }
  if (route.path.startsWith('/admin/equipment')) {
    return '/admin/equipment'
  }
  if (route.path.startsWith('/admin/knowledge')) {
    return '/admin/knowledge'
  }
  if (route.path.startsWith('/admin/pose-rules')) {
    return '/admin/pose-rules'
  }
  return '/admin'
})

async function handleLogout(): Promise<void> {
  await auth.logout().catch(() => window.alert('已清除本地会话，服务器退出未确认。'))
}
</script>

<template>
  <el-container class="admin-layout">
    <el-aside width="220px" class="admin-layout__aside">
      <div class="brand">LeFit 管理端</div>
      <el-menu :default-active="activeMenu" router>
        <el-menu-item index="/admin">仪表盘</el-menu-item>
        <el-menu-item index="/admin/users">用户管理</el-menu-item>
        <el-menu-item index="/admin/equipment">器械管理</el-menu-item>
        <el-menu-item index="/admin/knowledge">知识库</el-menu-item>
        <el-menu-item index="/admin/pose-rules">姿态规则</el-menu-item>
      </el-menu>
    </el-aside>
    <el-container>
      <el-header class="admin-layout__header">
        <span class="user-name">{{ auth.user?.username }}</span>
        <el-button text type="primary" @click="handleLogout">退出登录</el-button>
      </el-header>
      <el-main class="layout__main">
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>
<style scoped>
@media (max-width: 680px) {
  .admin-layout:has(#rights) { flex-direction: column; }
  .admin-layout:has(#rights) .admin-layout__aside { width: 100%; padding: 8px; }
  .admin-layout:has(#rights) .el-menu { display: flex; flex-wrap: wrap; }
  .admin-layout:has(#rights) .el-menu-item { height: 40px; padding: 0 10px; }
  .admin-layout:has(#rights) .admin-layout__header { flex-wrap: wrap; height: auto; padding: 10px; overflow-wrap: anywhere; }
}
</style>
