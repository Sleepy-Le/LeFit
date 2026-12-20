<script setup lang="ts">
import { ref, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { Close } from '@element-plus/icons-vue'
import LeFitLogo from '@/layouts/LeFitLogo.vue'
import LoginView from './LoginView.vue'
import RegisterView from './RegisterView.vue'

const props = defineProps<{ open: boolean; register: boolean }>()
defineEmits<{ close: []; closed: [] }>()
const body = ref<HTMLElement>()
const height = ref('')
const top = ref('')
function viewport() {
  const view = window.visualViewport
  if (!view) return
  height.value = view.height + 'px'
  top.value = view.offsetTop + 'px'
  if (props.open && body.value?.contains(document.activeElement))
    document.activeElement?.scrollIntoView({ block: 'nearest' })
}
onMounted(() => {
  viewport()
  window.visualViewport?.addEventListener('resize', viewport)
  window.visualViewport?.addEventListener('scroll', viewport)
})
onUnmounted(() => {
  window.visualViewport?.removeEventListener('resize', viewport)
  window.visualViewport?.removeEventListener('scroll', viewport)
})
watch(
  () => props.register,
  async () => {
    await nextTick()
    if (!props.open || !body.value) return
    body.value.scrollTop = 0
    body.value.querySelector('input')?.focus({ preventScroll: true })
  },
)
</script>
<template>
  <el-dialog
    :model-value="open"
    :before-close="() => $emit('close')"
    :show-close="false"
    :title="register ? '创建账号' : '欢迎回来'"
    destroy-on-close
    align-center
    modal-class="auth-overlay lf-theme"
    class="auth-card"
    width="420px"
    @closed="$emit('closed')"
  >
    <template #header>
      <LeFitLogo />
      <button aria-label="关闭" class="dismiss" type="button" @click="$emit('close')">
        <el-icon><Close /></el-icon>
      </button>
    </template>
    <div ref="body" class="auth-body" :class="{ signup: register }">
      <h2>{{ register ? '创建账号' : '欢迎回来' }}</h2>
      <template v-if="open">
        <RegisterView v-if="register" />
        <LoginView v-else />
      </template>
    </div>
  </el-dialog>
</template>
<style scoped>
:global(.auth-overlay.el-overlay) {
  background: rgba(255, 244, 229, 0.4);
  backdrop-filter: blur(2.4px);
  transition-duration: 250ms;
}
:global(.auth-overlay .el-overlay-dialog) {
  padding: max(12px, env(safe-area-inset-top)) max(16px, env(safe-area-inset-right))
    max(12px, env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
  top: v-bind(top);
  height: v-bind(height);
  bottom: auto;
}
:global(.el-dialog.auth-card) {
  max-height: 100%;
  max-width: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: #fffcf8;
  border-radius: 28px;
  padding: 0;
  box-shadow: 0 10px 38px #623b163d;
  --el-color-primary: #214c22;
  --el-text-color-regular: #24362a;
  --el-text-color-placeholder: #59615b;
  --el-color-danger: #a73425;
}
:global(.auth-card .el-dialog__header) {
  padding: 18px 12px 0;
  display: flex;
  justify-content: center;
}
:global(.auth-card .el-dialog__body) {
  display: flex;
  min-height: 0;
}
.dismiss {
  background: none;
  border: none;
  cursor: pointer;
  color: #0f2e20;
  font-size: 24px;
  position: absolute;
  right: 12px;
  top: 12px;
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
}
.auth-body {
  overflow: auto;
  overscroll-behavior: contain;
  width: 100%;
  padding: 0 clamp(18px, 5vw, 28px) 20px;
  color: #192f24;
}
h2 {
  -webkit-text-stroke: 0.022em;
  text-align: center;
  margin: 8px 0 22px;
  font:
    700 clamp(2.2rem, 8vw, 2.8rem) / 1.4 'Songti SC',
    SimSun,
    serif;
  color: #102f22;
}
.auth-body :deep(.el-form-item) {
  margin-bottom: 18px;
}
.auth-body :deep(.el-input__wrapper) {
  border-radius: 18px;
  min-height: 50px;
  padding: 0 12px 0 16px;
  background: #fffdf9;
  --el-input-border-color: #8ca47c;
}
.auth-body :deep(.el-input) {
  font-size: 1.06rem;
}
.auth-body :deep(.el-input__prefix) {
  color: #172e22;
  font-size: 1.3em;
}
.auth-body :deep(.el-input__inner:focus) {
  outline: none;
}
.auth-body :deep(.el-input__wrapper.is-focus) {
  box-shadow: inset 0 0 0 2px #38632c;
}
.auth-body :deep(.el-form-item__error) {
  position: static;
  line-height: 1.4;
  font-size: 0.875rem;
}
.auth-body :deep(.auth-submit) {
  width: 100%;
  min-height: 50px;
  font-size: 1.35rem;
  font-weight: 700;
  margin-top: 8px;
}
.auth-body :deep(.auth-switch) {
  margin-top: 14px;
  text-align: center;
  font-size: 1.05rem;
}
.auth-body :deep(.auth-switch a),
.auth-body :deep(.draft button),
.auth-body :deep(.confirmations :is(label, button, a)) {
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  color: #315d25;
}
.auth-body :deep(.auth-switch a) {
  font-weight: 700;
}
.auth-body :deep([role='alert']) {
  color: #983420;
  line-height: 1.6;
}
.signup h2 {
  font-size: 1.85rem;
  margin: 2px 0 12px;
}
.signup :deep(.el-form-item) {
  margin-bottom: 10px;
}
.signup :deep(.el-input__wrapper) {
  min-height: 44px;
}
.signup :deep(.line) {
  margin: 0;
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
}
.signup :deep(.confirmations) {
  line-height: 1.45;
  margin: 4px 0;
}
.signup :deep(.confirmations input) {
  accent-color: #25482d;
}
.signup :deep(.confirmations label) {
  color: #192f24;
}
.signup :deep(.draft) {
  margin: 0;
}
.signup :deep(.auth-switch) {
  margin-top: 4px;
}
@media (max-height: 500px) {
  :global(.auth-card .el-dialog__header) {
    padding-top: 2px;
  }
  .dismiss {
    top: 2px;
  }
}
@media (prefers-reduced-motion: reduce) {
  :global(.auth-overlay.el-overlay) {
    transition: none;
    animation: none;
  }
}
.signup :deep(.confirmations p a) {
  display: inline;
  padding: 0;
  white-space: nowrap;
}
.signup :deep(.draft button) {
  padding: 0 2px;
}
.signup :deep(.confirmations p) {
  margin: 3px 0;
}
.signup {
  padding-bottom: 8px;
}
@media (max-height: 820px) {
  :global(.auth-card:has(.signup) .el-dialog__header) {
    padding-top: 4px;
  }
  .signup h2 {
    margin: 0 0 6px;
  }
  .signup :deep(.el-form-item) {
    margin-bottom: 7px;
  }
}
</style>
