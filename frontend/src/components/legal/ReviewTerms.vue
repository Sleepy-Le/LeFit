<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { http } from '@/api/http'
import { toApiError } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'
import { compatible, loadSite, type Versions } from '@/legal/site'
import ConfirmationFields from './ConfirmationFields.vue'
const props = defineProps<{ pending: Versions }>()
const emit = defineEmits<{ exit: [] }>()
const auth = useAuthStore()
const checked = ref<Versions>({})
const busy = ref(false)
async function confirm() {
  const owner = auth.user?.id
  if (busy.value || !owner) return
  busy.value = true
  try {
    await http.post('/users/me/confirmations', { confirmations: checked.value })
    if (auth.user?.id === owner) delete auth.user.pending_confirmations
  } catch (e) {
    const err = toApiError(e)
    ElMessage.error(err.message)
    if (err.errorKey === 'AUTH_TERMS_CHANGED') {
      checked.value = {}
      await Promise.all([loadSite(), auth.refreshSession()])
    }
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="review lf-panel">
    <h2>继续使用前，请核对以下变化</h2>
    <p>仅列出尚未确认的项目。拒绝将退出，已有数据保留。</p>
    <ConfirmationFields v-model="checked" :pending="props.pending" />
    <el-button
      :loading="busy"
      :disabled="!compatible || Object.keys(checked).length !== Object.keys(pending).length"
      type="primary"
      @click="confirm"
    >
      确认并继续
    </el-button>
    <el-button :disabled="busy" @click="emit('exit')">拒绝并退出</el-button>
    <p><router-link to="/privacy">查看或撤回授权</router-link> · <router-link to="/memories">查看、关闭或删除已有长期记忆</router-link></p>
    <p><a href="/legal#contact" target="_blank" rel="noopener">查看政策、投诉或申请处理数据</a></p>
  </section>
</template>
<style scoped>
.review {
  max-width: 580px;
  margin: auto;
  overflow-wrap: anywhere;
  background: white;
  line-height: 1.6;
}
a {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: var(--lf-action);
  text-decoration: underline;
}
.review :deep(.line :is(label, button)) {display:inline-flex;align-items:center;min-height:44px}
@media(max-width: 480px) {
  .review h2 {font-size:1.25rem; text-wrap:balance; margin:0 0 12px}
  .review > .el-button {width:100%; margin:4px 0}
}
</style>
