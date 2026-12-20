import { describe, expect, it } from 'vitest'

import { createMemoryHistory, createRouter } from 'vue-router'
import { authGuard, loginTarget } from './guards'
import type { AuthLike } from './guards'

function target(meta: Record<string, unknown>, fullPath = '/home') {
  return { meta, fullPath }
}

const anonymous: AuthLike = { isAuthenticated: false, role: null }
const user: AuthLike = { isAuthenticated: true, role: 'USER' }
const admin: AuthLike = { isAuthenticated: true, role: 'ADMIN' }

describe('authGuard', () => {
  it('redirects anonymous visitors to login with the target path', () => {
    const to = target({ requiresAuth: true, roles: ['USER'] })

    expect(authGuard(anonymous)(to)).toEqual({
      name: 'login',
      query: { redirect: '/home' },
    })
  })

  it('sends authenticated users away from guest pages', () => {
    expect(authGuard(user)(target({ guestOnly: true }, '/login'))).toEqual({ name: 'home' })
    expect(authGuard(admin)(target({ guestOnly: true }, '/login'))).toEqual({
      name: 'admin-dashboard',
    })
  })

  it('blocks a USER from admin routes', () => {
    expect(authGuard(user)(target({ requiresAuth: true, roles: ['ADMIN'] }, '/admin'))).toEqual({
      name: 'forbidden',
    })
  })

  it('allows an ADMIN into admin routes', () => {
    expect(authGuard(admin)(target({ requiresAuth: true, roles: ['ADMIN'] }, '/admin'))).toBe(true)
  })

  it('allows authenticated access to matching role routes', () => {
    expect(authGuard(user)(target({ requiresAuth: true, roles: ['USER'] }))).toBe(true)
  })
})
describe('guest routes and return targets', () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/checkin/:date?', component: {}, meta: { requiresAuth: true, roles: ['USER'] } },
      { path: '/admin/users', component: {}, meta: { requiresAuth: true, roles: ['ADMIN'] } },
      { path: '/:rest(.*)*', component: {} },
    ],
  })
  it('waits for the resolved role at the public entrance', () => {
    const root = target({ guestOnly: true }, '/')
    expect(authGuard(anonymous)(root)).toBe(true)
    expect(authGuard(user)(root)).toEqual({ name: 'home' })
    expect(authGuard(admin)(root)).toEqual({ name: 'admin-dashboard' })
  })
  it('preserves the full authorized destination through the guard', () => {
    const deep = '/checkin/2026-12-15?section=journal&tab=1#journal-editor'
    expect(authGuard(anonymous)(target({ requiresAuth: true }, deep))).toEqual({
      name: 'login',
      query: { redirect: deep },
    })
    expect(loginTarget(router, deep, 'USER')).toBe(deep)
    expect(loginTarget(router, deep, 'ADMIN')).toBe('/admin')
    expect(loginTarget(router, '/admin/users', 'ADMIN')).toBe('/admin/users')
  })
  it.each([
    'https://example.invalid',
    '//example.invalid',
    '/%2fexample.invalid',
    '/checkin/%5c',
    '/checkin/%ZZ',
    '/checkin/..',
    '/checkin/2026-02-30',
    '/checkin/not-a-date',
    '/admin/users',
    '/register',
    '/login?redirect=/login',
    '/',
    '/missing',
  ])('discards %s', (path) => {
    expect(loginTarget(router, path, 'USER')).toBe('/home')
  })
})
