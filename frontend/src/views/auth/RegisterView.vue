<script setup lang="ts">
import PasswordField from './PasswordField.vue'
import { User, Message } from '@element-plus/icons-vue'
import { onBeforeUnmount, reactive, ref, watch } from 'vue'
import ConfirmationFields from '@/components/legal/ConfirmationFields.vue'
import { compatible, kinds, revisions, loadSite, type Versions } from '@/legal/site'

import { ElMessage } from 'element-plus'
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
const { remaining, wait } = useCooldown('register')
const submitting = ref(false)
const form = reactive({
  username: '',
  email: '',
  password: '',
  confirmPassword: '',
})
const checked = ref<Versions>({})
const draftKey = 'lefit.register'
function clearDraft() {
  try {
    sessionStorage.removeItem(draftKey)
  } catch {
    /* private mode */
  }
}
try {
  const saved = JSON.parse(sessionStorage.getItem(draftKey) || 'null')
  if (
    typeof saved?.username === 'string' &&
    typeof saved.email === 'string' &&
    Number.isFinite(saved.time) &&
    saved.time <= Date.now() &&
    Date.now() - saved.time < 1800000
  ) {
    form.username = saved.username
    form.email = saved.email
  } else clearDraft()
} catch {
  clearDraft()
}
watch(
  () => [form.username, form.email],
  ([username, email]) => {
    try {
      if (username || email)
        sessionStorage.setItem(draftKey, JSON.stringify({ username, email, time: Date.now() }))
      else clearDraft()
    } catch {
      /* storage unavailable, keep in memory */
    }
  },
)
function reset() {
  failure.value = ''
  Object.keys(fieldErrors).forEach(clearFieldError)
  form.username = form.email = form.password = form.confirmPassword = ''
  checked.value = {}
  clearDraft()
  formRef.value?.clearValidate()
}
const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { min: 3, max: 32, message: '用户名长度需在 3 到 32 个字符之间', trigger: 'blur' },
  ],
  email: [
    { required: true, message: '请输入邮箱', trigger: 'blur' },
    { type: 'email', message: '请输入有效的邮箱地址', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    {
      validator: (_, value: string, done) => {
        if (Array.from(value || '').length < 8) done(new Error('密码至少需要 8 个字符'))
        else if (new TextEncoder().encode(value).length > 72)
          done(new Error('密码不能超过 72 个 UTF-8 字节'))
        else done()
      },
      trigger: 'blur',
    },
  ],
  confirmPassword: [
    { required: true, message: '请再次输入密码', trigger: 'blur' },
    {
      validator: (_rule: unknown, value: string, callback: (error?: Error) => void) => {
        if (value !== form.password) {
          callback(new Error('两次输入的密码不一致'))
          return
        }
        callback()
      },
      trigger: 'blur',
    },
  ],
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
  if (
    valid !== true ||
    submitting.value ||
    !compatible.value ||
    kinds.some((k) => checked.value[k] !== revisions[k])
  ) {
    return
  }

  if (request.signal.aborted) return
  failure.value = ''
  submitting.value = true
  Object.keys(fieldErrors).forEach(clearFieldError)
  try {
    await auth.register(
      form.username.trim(),
      form.email.trim(),
      form.password,
      checked.value,
      request.signal,
    )
    if (request.signal.aborted) return
    clearDraft()
    ElMessage.success('注册成功，请登录')
    await router.replace({ name: 'login', query: route.query })
  } catch (error) {
    if (request.signal.aborted) return
    const apiError = toApiError(error)
    wait(apiError.retryAfter)
    if (apiError.errorKey === 'AUTH_TERMS_CHANGED') {
      checked.value = {}
      await loadSite()
    }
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
    <el-form-item prop="username" :error="fieldErrors.username">
      <el-input
        v-model="form.username"
        placeholder="用户名（3 到 32 个字符）"
        aria-label="用户名"
        :prefix-icon="User"
        autocomplete="username"
        @input="clearFieldError('username')"
      />
    </el-form-item>
    <el-form-item prop="email" :error="fieldErrors.email">
      <el-input
        v-model="form.email"
        placeholder="邮箱"
        aria-label="邮箱"
        :prefix-icon="Message"
        maxlength="191"
        autocomplete="email"
        @input="clearFieldError('email')"
      />
    </el-form-item>
    <el-form-item prop="password" :error="fieldErrors.password">
      <PasswordField
        v-model="form.password"
        aria-label="密码"
        placeholder="密码（至少 8 个字符）"
        autocomplete="new-password"
        @input="clearFieldError('password')"
      />
    </el-form-item>
    <el-form-item prop="confirmPassword">
      <PasswordField
        v-model="form.confirmPassword"
        aria-label="确认密码"
        placeholder="再次输入密码"
        autocomplete="new-password"
      />
    </el-form-item>
    <ConfirmationFields v-model="checked" />
    <p class="draft">
      本页暂存用户名和邮箱 30 分钟。刷新后须重填密码并重新确认。<button
        type="button"
        :disabled="submitting"
        @click="reset"
      >
        清除草稿
      </button>
    </p>
    <p v-if="failure" role="alert">{{ failure }}</p>
    <p v-if="remaining" role="status">请求过于频繁，请在 {{ remaining }} 秒后再提交。</p>
    <el-button
      :disabled="remaining > 0 || !compatible || kinds.some((k) => checked[k] !== revisions[k])"
      class="auth-submit"
      type="primary"
      native-type="submit"
      :loading="submitting"
    >
      注册
    </el-button>
  </el-form>
  <div class="auth-switch">
    已有账号？
    <router-link replace :to="{ name: 'login', query: route.query }">返回登录</router-link>
  </div>
</template>
<style scoped>
.draft {
  font-size: 13px;
  line-height: 1.6;
  color: #47556a;
}
.draft button {
  border: 0;
  background: none;
  color: #174ea6;
  cursor: pointer;
  text-decoration: underline;
}
</style>
