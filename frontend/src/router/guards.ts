import type { RouteLocationNormalized, RouteLocationRaw, Router } from 'vue-router'

import type { UserRole } from '@/types/api'

export interface AuthLike {
  isAuthenticated: boolean
  role: UserRole | null
}

export function authGuard(auth: AuthLike) {
  return (to: Pick<RouteLocationNormalized, 'meta' | 'fullPath'>): true | RouteLocationRaw => {
    if (to.meta.guestOnly && auth.isAuthenticated) {
      return auth.role === 'ADMIN' ? { name: 'admin-dashboard' } : { name: 'home' }
    }
    if (to.meta.requiresAuth && !auth.isAuthenticated) {
      return { name: 'login', query: { redirect: to.fullPath } }
    }
    if (to.meta.roles && auth.role && !to.meta.roles.includes(auth.role)) {
      return { name: 'forbidden' }
    }
    return true
  }
}
export function loginTarget(router: Router, redirect: unknown, role: UserRole): string {
  const fallback = role === 'ADMIN' ? '/admin' : '/home'
  if (typeof redirect !== 'string' || !redirect.startsWith('/')) return fallback
  try {
    const path = decodeURIComponent(redirect.split(/[?#]/, 1)[0])
    if (
      path.includes('//') ||
      path.includes('\\') ||
      path.split('/').some((part) => part === '..' || part === '.')
    )
      return fallback
    const target = router.resolve(redirect)
    if (!target.meta.requiresAuth || !target.meta.roles?.includes(role)) return fallback
    const { date, id, fileId, sessionId } = target.params
    if (
      date &&
      (!/^\d{4}-\d{2}-\d{2}$/.test(String(date)) ||
        new Date(String(date)).toISOString().slice(0, 10) !== date)
    )
      return fallback
    if ([id, fileId, sessionId].some((value) => value && !/^[1-9]\d*$/.test(String(value))))
      return fallback
    return target.fullPath
  } catch {
    return fallback
  }
}
