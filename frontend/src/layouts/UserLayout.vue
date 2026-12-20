<script setup lang="ts">
import { mealUpload } from '@/components/checkin/nutrition'
import UserNavigation from './UserNavigation.vue'
import SiteFooter from '@/components/legal/SiteFooter.vue'
import ReviewTerms from '@/components/legal/ReviewTerms.vue'
import { watch, ref, provide, computed, onUnmounted } from 'vue'
import { permission, status, noticeVersion, type Status, type Purpose } from '@/api/privacy'
import { useRouter } from 'vue-router'

import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const router = useRouter()
const state = ref<Status>()
const failed = ref(false)
const can = (...uses: Purpose[]) =>
  !auth.user?.pending_confirmations &&
  uses.every((p) => state.value?.allowed[p] === true && !state.value?.unavailable?.includes(p))
provide(permission, can)
const training = ref(false)
provide('workoutMode', (value:boolean) => { training.value = value })
const upload: { fileId?: number } = {}
provide(mealUpload, upload)
watch([() => auth.user?.id, () => auth.user?.pending_confirmations], () => {
  delete upload.fileId
})
const requiresHealth = computed(() =>
  [
    'profile',
    'profile-edit',
    'cycles',
    'workout',
    'pose-home',
    'pose-session',
    'pose-report',
  ].includes(String(router.currentRoute.value.name)),
)
const needsPhoto = computed(() => router.currentRoute.value.name === 'checkin-confirm')
const blocked = computed(
  () => (router.currentRoute.value.name === 'home' && !state.value) ||
    (requiresHealth.value && !can('health')) || (needsPhoto.value && !can('photo', 'vision')),
)
let seq = 0
async function refresh() {
  const id = ++seq
  const owner = auth.user?.id
  failed.value = false
  state.value = undefined
  if (!owner || auth.user?.pending_confirmations) return
  try {
    const next = await status()
    if (next.version !== noticeVersion) throw new Error()
    if (seq === id && auth.user?.id === owner) {
      state.value = next
      if (!needsPhoto.value || !can('photo', 'vision')) delete upload.fileId
    }
  } catch {
    if (seq === id) {
      delete upload.fileId
      state.value = undefined
      failed.value = true
    }
  }
}
watch(
  [
    () => auth.user?.id,
    () => router.currentRoute.value.name,
    () => auth.user?.pending_confirmations,
  ],
  () => {
    void refresh()
  },
  { immediate: true },
)
function sync(e: StorageEvent) {
  if (e.key === 'lefit-privacy-change') {
    delete upload.fileId
    void refresh()
  }
}
window.addEventListener('storage', sync)
onUnmounted(() => window.removeEventListener('storage', sync))

async function handleLogout(): Promise<void> {
  await auth.logout().catch(() => window.alert('已清除本地会话，服务器退出未确认。'))
}
</script>

<template>
  <div class="lf-theme lf-layout" :class="{ 'home-layout': $route.name === 'home', immersive: training || $route.meta.immersive, training }">
    <UserNavigation v-if="!training && !$route.meta.immersive" @logout="handleLogout" />
    <div class="lf-main">
      <ReviewTerms
        v-if="auth.user?.pending_confirmations"
        :key="auth.user.id"
        :pending="auth.user.pending_confirmations"
        @exit="handleLogout"
      />
      <section
        v-if="blocked && !auth.user?.pending_confirmations"
        class="lf-panel permission"
        aria-live="polite"
      >
        <p v-if="failed" role="alert">
          无法读取授权或版本已更新。<button @click="refresh">重试</button>
          <router-link to="/privacy">查看分项授权</router-link>
          <template v-if="$route.name === 'home'">
            <router-link to="/checkin?section=journal">文字手帐</router-link>
            <router-link to="/checkin?section=food">手动记饮食</router-link>
          </template>
        </p>
        <template v-else-if="state && needsPhoto">
          <h1>餐照识别尚未开启</h1>
          <p>识别餐照需要照片存储与云端图片识别两项授权，也可以手动记录。</p>
          <router-link to="/privacy">查看分项授权</router-link>
          <router-link to="/checkin?section=food">手动记饮食</router-link>
        </template>
        <template v-else-if="state">
          <h1>健康与训练记录尚未开启</h1>
          <p v-if="$route.name === 'workout'">训练记录已停止读取和提交。授权变化不会自动结束或放弃训练。</p>
          <p>填写档案、伤病、每日状态或开始训练前，请先了解用途并单独选择。</p>
          <router-link to="/privacy">查看分项授权</router-link>
          <router-link to="/equipment">跳过，浏览器械</router-link>
          <router-link to="/checkin?section=food">手动记饮食</router-link>
        </template>
        <p v-else>正在读取授权…</p>
      </section>
      <router-view
        v-else-if="
          auth.user &&
            (!auth.user.pending_confirmations ||
              ['memories', 'privacy'].includes(String($route.name)))
        "
        :key="auth.user.id + ':' + ($route.params.id ?? '')"
        v-bind="$route.name === 'home' ? { healthUnavailable: state?.unavailable?.includes('health') } : {}"
      />
    </div>
    <SiteFooter v-if="$route.name === 'home' && !$route.meta.immersive" />
  </div>
</template>

<style scoped>
.training {
  background: var(--lf-training-bg);
  --lf-width: 1480px;
  --lf-gutter: clamp(12px, 2vw, 32px);
}
.training .lf-main {padding-block:calc(12px + env(safe-area-inset-top)) calc(24px + env(safe-area-inset-bottom))}
.home-layout {
  --lf-width: 1440px;
  --lf-gutter: clamp(10px, 1.8vw, 30px);
}
.permission {
  max-width: 42rem;
  margin: clamp(12px, 6vh, 80px) auto;
}
.permission h1 {
  font-size: var(--lf-title);
  margin-top: 0;
}
.permission a,
.permission button {
  display: inline-flex;
  min-height: 44px;
  align-items: center;
  color: var(--lf-action);
  text-decoration: underline;
  text-underline-offset: 4px;
  margin-right: 18px;
}
</style>
