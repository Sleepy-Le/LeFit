<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

import LeFitLogo from './LeFitLogo.vue'
import { validHomeDate } from '@/components/daily/home'
const props = defineProps<{ guest?: boolean }>()
defineEmits<{ logout: [] }>()
const route = useRoute()
const auth = useAuthStore()
const training = [
  ['/workout', '今日训练'],
  ['/cycles', '训练周历'],
  ['/pose', '姿态教练'],
  ['/equipment', '器械库'],
]
const account = [
  ['/profile', '训练档案'],
  ['/privacy', '隐私与安全 · 分项授权'],
  ['/memories', '长期记忆'],
  ['/privacy#rights', '个人数据管理'],
  ['/privacy#tickets', '投诉与申请'],
  ['/legal', '法律与帮助'],
]
const inGroup = (links: string[][]) =>
  links.some(([path]) => route.path === path || route.path.startsWith(path + '/'))
const section = computed(() => {
  if (route.name === 'checkin-confirm') return 'food'
  if (route.name === 'checkin') return route.query.section === 'food' ? 'food' : 'journal'
  return ''
})
function destination(key: string) {
  if (route.name === 'checkin') return { path: route.path, query: { ...route.query, section: key } }
  if (route.name === 'home' && validHomeDate(route.query.date))
    return { path: '/checkin/' + route.query.date, query: { section: key } }
  return { path: '/checkin', query: { section: key } }
}
type Menu = 'training' | 'account'
const open = ref<Menu>()
const root = ref<HTMLElement>()
function close() {
  open.value = undefined
}
function focusGroup(event: FocusEvent) {
  if (
    open.value &&
    !(event.target as Element).closest('.group')?.querySelector('[aria-expanded=true]')
  )
    close()
}
function dismiss(event: Event) {
  if (!root.value?.contains(event.target as Node)) close()
}
function escape() {
  if (open.value) root.value?.querySelector<HTMLButtonElement>('[aria-expanded="true"]')?.focus()
  close()
}
watch(() => route.fullPath, close)
onMounted(() => {
  document.addEventListener('pointerdown', dismiss)
  document.addEventListener('focusin', dismiss)
})
onUnmounted(() => {
  document.removeEventListener('pointerdown', dismiss)
  document.removeEventListener('focusin', dismiss)
})
</script>
<template>
  <header ref="root" class="masthead" @keydown.esc="escape" @focusin="focusGroup">
    <div class="bar">
      <router-link :to="guest ? '/' : '/home'" aria-label="LeFit 今日" @click="close">
        <LeFitLogo />
      </router-link>
      <router-link
        v-if="!guest"
        class="tab assistant compact"
        :class="{ active: route.name === 'chat' }"
        to="/chat"
        @click="close"
      >
        AI 助手
      </router-link>
      <nav aria-label="工作区">
        <router-link
          class="tab"
          :class="{ active: guest }"
          :to="guest ? '/' : '/home'"
          @click="close"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M3 10 12 2l9 8v11h-6v-7H9v7H3Z" /></svg>今日
        </router-link>
        <div class="group">
          <button
            type="button"
            class="tab"
            :class="{ active: inGroup(training) }"
            :aria-expanded="guest ? undefined : open === 'training'"
            aria-controls="training-links"
            @click="
              props.guest
                ? $router.push('/workout')
                : (open = open === 'training' ? undefined : 'training')
            "
          >
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <rect x="4" y="5" width="4" height="14" rx="1.5" />
              <rect x="16" y="5" width="4" height="14" rx="1.5" />
              <path d="M8 12h8M1 10v4m22-4v4M1 12h3m16 0h3" /></svg>训练
          </button>
          <div v-show="open === 'training'" id="training-links" class="popover">
            <router-link v-for="[path, label] in training" :key="path" :to="path" @click="close">
              {{ label }}
            </router-link>
          </div>
        </div>
        <router-link
          v-for="(label, key) in { food: '饮食', journal: '手帐' }"
          :key="key"
          v-slot="{ href, navigate }"
          custom
          :to="destination(key)"
        >
          <a
            class="tab"
            :href="href"
            :aria-current="section === key ? 'page' : undefined"
            @click="navigate"
          >
            <svg v-if="key === 'food'" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M2 11h20a10 10 0 0 1-20 0ZM8 21h8M10 8l5-6m0 6 5-6" />
            </svg>
            <svg v-else viewBox="0 0 24 24" aria-hidden="true">
              <rect x="4" y="2" width="16" height="20" rx="3" />
              <path d="M8 7h8m-8 4h6m-6 4h3" /></svg>{{ label }}
          </a>
        </router-link>
        <router-link
          class="tab assistant"
          :class="{ active: route.name === 'chat' }"
          to="/chat"
          @click="close"
        >
          AI 助手
        </router-link>
        <div class="group personal" :class="{ 'guest-personal': guest }">
          <button
            type="button"
            class="tab"
            :class="{ active: inGroup(account) }"
            aria-label="我的"
            :aria-expanded="guest ? undefined : open === 'account'"
            aria-controls="account-links"
            @click="
              guest ? $router.push('/profile') : (open = open === 'account' ? undefined : 'account')
            "
          >
            <span class="initial">{{ Array.from(auth.user?.username || '我')[0] }}</span>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="12" cy="7" r="5" />
              <path d="M3 22c0-10 18-10 18 0" /></svg><span class="compact">我的</span>
          </button>
          <div v-show="open === 'account'" id="account-links" class="popover">
            <strong>{{ auth.user?.username }}</strong>
            <router-link
              v-for="[path, label] in account" :key="path" :to="path"
              :active-class="path.startsWith('/privacy') && path !== '/privacy' + (['#rights','#tickets'].includes(route.hash) ? route.hash : '') ? 'inactive' : 'router-link-active'" @click="close"
            >
              {{ label }}
            </router-link>
            <button @click="$emit('logout')">退出登录</button>
          </div>
        </div>
      </nav>
      <router-link v-if="guest" class="sign-in" to="/login">登录</router-link>
    </div>
  </header>
</template>
<style scoped>
.masthead {
  position: sticky;
  top: 0;
  z-index: 100;
  padding-top: env(safe-area-inset-top);
  background: var(--lf-surface);
  border-bottom: 1px solid var(--lf-line);
}
.bar {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  max-width: var(--lf-width);
  margin: auto;
  padding-inline: var(--lf-left) var(--lf-right);
  min-height: var(--lf-header);
}
.bar :deep(.wordmark) {
  font-size: min(2rem, 4vw);
}
@media (max-width: 1023.98px) {
  .bar :deep(.wordmark) {
    font-size: min(1.625rem, 11vw);
  }
}
.sign-in {
  white-space: nowrap;
  justify-self: end;
  display: grid;
  place-items: center;
  min-height: 44px;
  padding: 0.22em min(1.6em, 7vw);
  border-radius: 99px;
  background: #153b20;
  color: white;
  font-size: clamp(1.125rem, 1.8vw, 1.65rem);
  font-weight: bold;
}
@media (min-width: 1024px) {
  .guest-personal {
    display: none;
  }
}
nav {
  display: flex;
  align-items: center;
  gap: clamp(20px, 4vw, 68px);
}
.group {
  position: relative;
}
button {
  border: 0;
  background: none;
  font: inherit;
  cursor: pointer;
  color: inherit;
  padding: 0;
}
.tab {
  position: relative;
  display: flex;
  justify-content: center;
  align-items: center;
  font-size: clamp(1.125rem, 1.45vw, 1.375rem);
  min-height: var(--lf-header);
  min-width: 60px;
  -webkit-tap-highlight-color: rgb(137 167 123 / 18%);
}
.masthead .tab:focus-visible {
  outline-offset: -4px;
  border-radius: 12px;
}
.tab:is([aria-current], .active, [aria-expanded='true']) {
  color: var(--lf-action);
  font-weight: 700;
}
.tab:is([aria-current], .active)::after {
  content: '';
  position: absolute;
  inset: auto 0 6px;
  height: 4px;
  border-radius: 4px;
  background: #598746;
}
.tab svg,
.compact {
  display: none;
}
.initial {
  line-height: 1;
  background: #e3ecdb;
  color: var(--lf-pine);
  display: grid;
  place-items: center;
  border-radius: 50%;
  width: 44px;
  height: 44px;
  font-weight: 700;
}
.popover {
  position: absolute;
  top: calc(100% + 6px);
  left: -18px;
  background: var(--lf-surface);
  padding: 8px;
  border: 1px solid var(--lf-line);
  box-shadow: var(--lf-shadow);
  border-radius: var(--lf-radius);
  width: 13rem;
  max-width: calc(100vw - var(--lf-left) - var(--lf-right));
  max-height: calc(100dvh - var(--lf-header) - 24px - env(safe-area-inset-top));
  overflow: auto;
}
.popover > * {
  display: flex;
  align-items: center;
  width: 100%;
  padding: 8px 12px;
  min-height: 46px;
  border-radius: 12px;
  overflow-wrap: anywhere;
}
.popover strong {
  border-bottom: 1px solid var(--lf-line);
  border-radius: 0;
}
.popover .router-link-active,
.popover :is(a, button):hover {
  background: var(--lf-tint);
  color: var(--lf-action);
}
.personal .popover {
  left: auto;
  right: 0;
  width: 15rem;
}
@media (min-width: 1024px) {
  .bar {
    display: grid;
    grid-template-columns: minmax(max-content, 1fr) auto minmax(max-content, 1fr);
    column-gap: 2vw;
  }
  .personal {
    position: absolute;
    right: var(--lf-right);
  }
  .tab:hover {
    color: var(--lf-action);
  }
}
@media (max-width: 1023.98px) {
  nav {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 0;
    position: fixed;
    inset: auto 0 0;
    padding: 0 var(--lf-right) env(safe-area-inset-bottom) var(--lf-left);
    background: var(--lf-surface);
    border-top: 1px solid var(--lf-line);
  }
  nav .assistant {
    display: none;
  }
  .tab {
    min-height: var(--lf-tabs);
    min-width: 0;
    flex-direction: column;
    gap: 3px;
    font-size: var(--lf-small);
    width: 100%;
  }
  .tab::after,
  .initial {
    display: none;
  }
  .compact {
    display: flex;
  }
  .tab svg {
    display: block;
    width: 25px;
    stroke: currentColor;
    stroke-width: 1.7;
    fill: none;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .tab:is(.active, [aria-current]) svg {
    stroke-width: 2.2;
  }
  .tab:is([href='/home'][aria-current], [href='/'].active) svg {
    fill: currentColor;
  }
  .assistant {
    width: auto;
    min-height: 44px;
    color: var(--lf-pine);
    font-weight: 600;
    font-size: 1rem;
  }
  .assistant.active {
    text-decoration: underline;
    text-underline-offset: 6px;
  }
  .popover {
    position: fixed;
    top: auto;
    bottom: calc(var(--lf-dock) + 8px);
    left: var(--lf-left);
    max-height: calc(100dvh - var(--lf-header) - var(--lf-dock) - 18px - env(safe-area-inset-top));
    z-index: 1;
  }
  .personal .popover {
    right: var(--lf-right);
  }
}
</style>
