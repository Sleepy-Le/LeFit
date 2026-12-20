import { createApp, watch, nextTick } from 'vue'

import ElementPlus from 'element-plus'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import 'element-plus/dist/index.css'

import { createPinia } from 'pinia'

import App from './App.vue'
import { loadSite } from './legal/site'
import { ElMessage } from 'element-plus'
import router from './router'
import { useAuthStore } from './stores/auth'
import './assets/main.css'

async function bootstrap(): Promise<void> {
  const app = createApp(App)
  const pinia = createPinia()
  app.use(pinia)

  const auth = useAuthStore(pinia)
  // Unmount the private tree and its leave guards before replacing the route.
  watch(
    () => auth.user,
    async (user, previous) => {
      if (user || !previous || auth.ended === 'closed') return
      const current = router.currentRoute.value
      const reason = auth.ended
      await nextTick()
      if (auth.user || !current.meta.requiresAuth) return
      ElMessage.closeAll()
      if (reason === 'expired') {
        await router.replace({ name: 'login', query: { redirect: current.fullPath } })
        ElMessage.warning('登录已失效，请重新登录')
      } else {
        await router.replace({ name: 'guest' })
        if (reason === 'external') ElMessage.info('其他标签页已结束会话')
      }
    },
  )
  window.addEventListener('storage', (event) => {
    if (event.key === 'lefit-end' && event.newValue) auth.clearSession('external')
  })
  window.addEventListener('pageshow', (event) => {
    if (event.persisted && auth.user) {
      auth.clearSession('closed')
      location.reload()
    }
  })
  void loadSite()
  // Opening a public document in another tab must not rotate the user's cookie.
  if (!/^\/legal(?:\/|$)/.test(location.pathname)) await auth.bootstrap()

  app.use(router)
  app.use(ElementPlus, { locale: zhCn })
  app.mount('#app')
}

void bootstrap()
