<script setup lang="ts">
import PasswordField from './PasswordField.vue'
import { User } from '@element-plus/icons-vue'
import { onBeforeUnmount, reactive, ref } from 'vue'

import { loginTarget } from '@/router/guards'
import type { FormInstance, FormRules } from 'element-plus'
import { useRoute, useRouter } from 'vue-router'

import { useCooldown } from '@/composables/useCooldown'
import { toApiError } from '@/api/errors'
import { useAuthStore } from '@/stores/auth'

const request = new AbortController()
onBeforeUnmount(() => request.abort())
const failure = ref('')
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const formRef = ref<FormInstance>()
const { remaining, wait } = useCooldown('login')
const submitting = ref(false)
const form = reactive({
  usernameOrEmail: '',
  password: '',
})
const rules: FormRules = {
  usernameOrEmail: [{ required: true, message: '请输入用户名或邮箱', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}
const fieldErrors = reactive<Record<string, string>>({})

function clearFieldError(field: string): void {
  delete fieldErrors[field]
}

async function handleSubmit(): Promise<void> {
  if (!formRef.value || remaining.value || submitting.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (valid !== true || submitting.value || remaining.value) {
    return
  }

  if (request.signal.aborted) return
  failure.value = ''
  submitting.value = true
  Object.keys(fieldErrors).forEach(clearFieldError)
  try {
    const user = await auth.login(form.usernameOrEmail.trim(), form.password, request.signal)
    if (!request.signal.aborted)
      await router.replace(loginTarget(router, route.query.redirect, user.role))
  } catch (error) {
    if (request.signal.aborted) return
    const apiError = toApiError(error)
    wait(apiError.retryAfter)
    for (const field of apiError.fields) {
      if (field.field in form) {
        fieldErrors[field.field] = field.message
      }
    }
    if (!apiError.retryAfter) failure.value = apiError.message
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-form
    ref="formRef"
    :model="form"
    :rules="rules"
    label-position="top"
    @submit.prevent="handleSubmit"
  >
    <el-form-item prop="usernameOrEmail" :error="fieldErrors.usernameOrEmail">
      <el-input
        v-model="form.usernameOrEmail"
        placeholder="用户名或邮箱"
        aria-label="用户名或邮箱"
        :prefix-icon="User"
        autocomplete="username"
        @input="clearFieldError('usernameOrEmail')"
      />
    </el-form-item>
    <el-form-item prop="password" :error="fieldErrors.password">
      <PasswordField
        v-model="form.password"
        aria-label="密码"
        placeholder="密码"
        autocomplete="current-password"
        @input="clearFieldError('password')"
      />
    </el-form-item>
    <p v-if="failure" role="alert">{{ failure }}</p>
    <p v-if="remaining" role="status">请求过于频繁，请在 {{ remaining }} 秒后再提交。</p>
    <el-button
      :disabled="remaining > 0"
      class="auth-submit"
      type="primary"
      native-type="submit"
      :loading="submitting"
    >
      登录
    </el-button>
  </el-form>
  <div class="auth-switch">
    还没有账号？
    <router-link replace :to="{ name: 'register', query: route.query }">立即注册</router-link>
  </div>
</template>
