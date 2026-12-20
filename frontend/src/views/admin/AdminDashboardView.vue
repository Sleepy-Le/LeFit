<script setup lang="ts">
import RightsPanel from "@/components/legal/RightsPanel.vue"
import { onMounted, ref } from 'vue'

import { adminPing } from '@/api/auth'
import { toApiError } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const pingState = ref<'loading' | 'ok' | 'error'>('loading')
const pingMessage = ref('')

onMounted(async () => {
  try {
    await adminPing()
    pingState.value = 'ok'
  } catch (error) {
    pingState.value = 'error'
    pingMessage.value = toApiError(error).message
  }
})
</script>

<template>
  <section class="page">
    <h1>管理端仪表盘</h1><RightsPanel admin />
    <p>当前管理员：{{ auth.user?.username }}（{{ auth.user?.email }}）。</p>
    <el-tag type="warning">当前角色：管理员</el-tag>
    <el-alert
      v-if="pingState === 'ok'"
      class="ping"
      type="success"
      :closable="false"
      title="管理员接口连通：GET /api/v1/admin/ping"
    />
    <el-alert
      v-else-if="pingState === 'error'"
      class="ping"
      type="error"
      :closable="false"
      :title="`管理员接口不可用：${pingMessage}`"
    />
    <el-alert
      v-else
      class="ping"
      type="info"
      :closable="false"
      title="正在验证管理员接口..."
    />
  </section>
</template>

<style scoped>
.ping {
  margin-top: 16px;
}
</style>