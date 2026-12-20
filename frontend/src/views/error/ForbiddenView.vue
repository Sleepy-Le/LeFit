<script setup lang="ts">
import { useRouter } from 'vue-router'

import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const router = useRouter()

function goHome(): void {
  void router.replace(auth.role === 'ADMIN' ? '/admin' : '/home')
}
</script>

<template>
  <div class="auth-page lf-theme lf-error">
    <el-result icon="warning" title="403" sub-title="你没有权限访问该页面">
      <template #extra>
        <el-button type="primary" @click="goHome">返回首页</el-button>
      </template>
    </el-result>
  </div>
</template>
