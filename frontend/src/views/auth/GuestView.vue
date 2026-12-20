<script setup lang="ts">
import { computed, ref, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UserNavigation from '@/layouts/UserNavigation.vue'
import SiteFooter from '@/components/legal/SiteFooter.vue'
import PreviewJournal from './PreviewJournal.vue'
import AuthDialog from './AuthDialog.vue'

import { useAuthStore } from '@/stores/auth'
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const opened = computed(() => route.name === 'login' || route.name === 'register')
const preview = ref<HTMLElement>()
let trigger: HTMLElement | null
function remember(e: MouseEvent) {
  trigger = (e.target as HTMLElement).closest<HTMLElement>('button, a')
}
function restore() {
  if (opened.value) return
  const target = trigger?.isConnected
    ? trigger
    : preview.value?.querySelector<HTMLElement>('.sign-in')
  target?.focus({ preventScroll: true })
}
watch(opened, async (visible) => {
  if (!visible) {
    await nextTick()
    restore()
  }
})
function clearOnRestore(event: PageTransitionEvent) {
  if (event.persisted && opened.value) location.reload()
}
onMounted(() => window.addEventListener('pageshow', clearOnRestore))
onUnmounted(() => window.removeEventListener('pageshow', clearOnRestore))
</script>
<template>
  <div v-if="!auth.isAuthenticated" ref="preview" class="lf-theme lf-layout guest" :inert="opened" @click.capture="remember">
    <UserNavigation guest />
    <main class="lf-main">
      <div class="welcome">
        <h1>
          欢迎来到 LeFit
          <svg viewBox="0 0 60 48" aria-hidden="true">
            <g stroke="#5a753b" stroke-width="1.3" fill="#b0c88a">
              <path d="M2 46Q28 35 46 14M15 39L20 22M24 33L40 32" fill="none" />
              <path
                d="M34 26Q38 8 57 2Q52 20 34 26ZM17 36Q10 21 23 13Q24 27 17 36ZM29 33Q42 23 53 30Q42 37 29 33Z"
              />
            </g>
          </svg>
        </h1>
        <span>示例预览</span>
      </div>
      <PreviewJournal />
    </main>
    <SiteFooter />
  </div>
  <AuthDialog
    :open="opened"
    :register="route.name === 'register'"
    @close="router.replace('/')"
    @closed="restore"
  />
</template>
<style scoped>
.guest {
  --lf-width: 1440px;
  --lf-gutter: clamp(10px, 1.8vw, 30px);
  color: #102d20;
}
.welcome,
.welcome h1 {
  display: flex;
  align-items: center;
  gap: 0.22em;
}
.welcome {
  justify-content: space-between;
  margin: 0 var(--lf-gutter) clamp(14px, 1.6vw, 24px);
  flex-wrap: wrap;
}
h1 {
  font-size: clamp(1.5rem, 3.75vw, 3.25rem);
  line-height: 1.4;
  margin: 0;
}
h1 svg {
  width: 1.2em;
}
.welcome span {
  border: 1px solid var(--lf-sage);
  border-radius: 0.75em;
  background: #eff4e9;
  color: var(--lf-action);
  font-size: clamp(0.875rem, 1.65vw, 1.5rem);
  padding: 0.12em 0.85em;
}
@media (max-width: 700px) {
  h1 {
    font-size: clamp(1.35rem, 7vw, 1.9rem);
  }
  .welcome {
    margin-inline: 6px;
  }
  .welcome span {
    padding: 0.1em 0.65em;
  }
}
@media (min-width: 701px) and (max-width: 800px) {
  .welcome {
    max-width: 540px;
    margin-inline: auto;
  }
}
</style>
