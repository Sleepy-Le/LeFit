import { computed, ref } from 'vue'

import { defineStore } from 'pinia'

import type { Versions } from '@/legal/site'
import * as authApi from '@/api/auth'
import { setAccessToken, setRefreshHandler } from '@/api/http'
import type { AuthPayload, UserInfo, UserRole } from '@/types/api'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<UserInfo | null>(null)
  const accessToken = ref<string | null>(null)
  const role = computed<UserRole | null>(() => user.value?.role ?? null)
  const isAuthenticated = computed(() => accessToken.value !== null && user.value !== null)

  let refreshInFlight: Promise<boolean> | null = null
  let generation = 0
  const ended = ref<'expired' | 'logout' | 'external' | 'closed'>('expired')
  let bootstrapped = false

  function applySession(payload: AuthPayload): void {
    accessToken.value = payload.access_token
    user.value = payload.user
    setAccessToken(payload.access_token)
  }

  function endSession(reason: 'closed' | 'logout' = 'closed') {
    clearSession(reason)
    try {
      localStorage.setItem('lefit-end', String(Date.now()))
      localStorage.removeItem('lefit-end')
    } catch {
      /* Storage may be disabled. */
    }
  }

  function clearSession(reason: typeof ended.value = 'expired'): void {
    generation++
    ended.value = reason
    refreshInFlight = null
    if (user.value) {
      try {
        sessionStorage.removeItem('lefit.register')
        localStorage.removeItem('lefit.pose.speechMuted')
        localStorage.removeItem('lefit-privacy-change')
      } catch {
        /* No persistent state when storage is disabled. */
      }
    }
    accessToken.value = null
    user.value = null
    setAccessToken(null)
  }

  async function login(
    usernameOrEmail: string,
    password: string,
    signal?: AbortSignal,
  ): Promise<UserInfo> {
    const start = generation
    const payload = await authApi.login({ usernameOrEmail, password }, signal)
    if (start !== generation || signal?.aborted) throw new Error('登录已取消')
    generation++
    refreshInFlight = null
    applySession(payload)
    return payload.user
  }

  async function register(
    username: string,
    email: string,
    password: string,
    confirmations: Versions,
    signal?: AbortSignal,
  ): Promise<UserInfo> {
    return authApi.register({ username, email, password, confirmations }, signal)
  }

  async function refreshSession(): Promise<boolean> {
    if (refreshInFlight) {
      return refreshInFlight
    }
    const start = generation
    refreshInFlight = (async () => {
      try {
        const owner = user.value?.id
        const payload = await authApi.refresh()
        // Never replay a pending request under a different account's cookie.
        if (start !== generation || owner !== user.value?.id) return false
        if (owner !== undefined && payload.user.id !== owner) {
          clearSession()
          return false
        }
        applySession(payload)
        return true
      } catch {
        if (start === generation) clearSession()
        return false
      } finally {
        if (start === generation) refreshInFlight = null
      }
    })()
    return refreshInFlight
  }

  async function bootstrap(): Promise<void> {
    if (bootstrapped) {
      return
    }
    bootstrapped = true
    await refreshSession()
  }

  async function logout(): Promise<void> {
    const start = generation
    try {
      await authApi.logout()
    } finally {
      if (start === generation) endSession('logout')
    }
  }

  setRefreshHandler(refreshSession)

  return {
    user,
    accessToken,
    role,
    ended,
    isAuthenticated,
    login,
    register,
    refreshSession,
    bootstrap,
    logout,
    endSession,
    clearSession,
  }
})
