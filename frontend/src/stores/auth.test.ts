import { beforeEach, describe, expect, it, vi } from 'vitest'

import { createPinia, setActivePinia } from 'pinia'

vi.mock('@/api/auth', () => ({
  login: vi.fn(),
  register: vi.fn(),
  refresh: vi.fn(),
  logout: vi.fn(),
}))

import { useChatStream } from '@/composables/useChatStream'
import * as authApi from '@/api/auth'
import type { AuthPayload } from '@/types/api'

import { useAuthStore } from './auth'

const mockedApi = vi.mocked(authApi)

const payload: AuthPayload = {
  user: { id: 1, username: 'alice', email: 'alice@example.com', role: 'USER' },
  access_token: 'access-token-1',
  expires_in: 900,
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.clearAllMocks()
  localStorage.clear()
  sessionStorage.clear()
  useAuthStore().clearSession()
})

describe('auth store', () => {
  it('keeps the access token in memory and never in web storage', async () => {
    mockedApi.login.mockResolvedValue(payload)
    const store = useAuthStore()

    await store.login('alice', 'password123')

    expect(store.isAuthenticated).toBe(true)
    expect(store.role).toBe('USER')
    expect(store.accessToken).toBe('access-token-1')
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })

  it('deduplicates concurrent refresh calls', async () => {
    let resolveRefresh: (value: AuthPayload) => void = () => undefined
    mockedApi.refresh.mockImplementation(
      () =>
        new Promise<AuthPayload>((resolve) => {
          resolveRefresh = resolve
        }),
    )
    const store = useAuthStore()

    const first = store.refreshSession()
    const second = store.refreshSession()
    resolveRefresh(payload)
    await Promise.all([first, second])

    expect(mockedApi.refresh).toHaveBeenCalledTimes(1)
    expect(store.isAuthenticated).toBe(true)
  })

  it('refuses to replay a request after the cookie switched accounts', async () => {
    mockedApi.login.mockResolvedValue(payload)
    mockedApi.refresh.mockResolvedValue({ ...payload, user: { ...payload.user, id: 2 } })
    const store = useAuthStore()
    await store.login('alice', 'password123')
    expect(await store.refreshSession()).toBe(false)
    expect(store.user).toBeNull()
  })

  it('clears the session when bootstrap refresh fails', async () => {
    mockedApi.refresh.mockRejectedValue(new Error('no cookie'))
    const store = useAuthStore()

    await store.bootstrap()

    expect(store.isAuthenticated).toBe(false)
    expect(store.accessToken).toBeNull()
    expect(store.user).toBeNull()
  })

  it('clears the session even when logout request fails', async () => {
    mockedApi.login.mockResolvedValue(payload)
    mockedApi.logout.mockRejectedValue(new Error('network down'))
    const store = useAuthStore()
    await store.login('alice', 'password123')

    await expect(store.logout()).rejects.toThrow('network down')

    expect(store.isAuthenticated).toBe(false)
    expect(store.accessToken).toBeNull()
  })
})
it('restores the authenticated role once on refresh', async () => {
  const store = useAuthStore()
  mockedApi.refresh.mockResolvedValue(payload)
  await store.bootstrap()
  await store.bootstrap()
  expect(store.role).toBe('USER')
  expect(mockedApi.refresh).toHaveBeenCalledTimes(1)
})
it('ignores a late login after the dialog is closed', async () => {
  const controller = new AbortController()
  mockedApi.login.mockResolvedValue(payload)
  const store = useAuthStore()
  const attempt = store.login('alice', 'fixture', controller.signal)
  controller.abort()
  await expect(attempt).rejects.toThrow()
  expect(store.user).toBeNull()
})
it('does not let a stale refresh failure invalidate the next account', async () => {
  const store = useAuthStore()
  let fail!: () => void
  mockedApi.refresh.mockImplementation(
    () =>
      new Promise((_, reject) => {
        fail = reject
      }),
  )
  const first = store.refreshSession()
  store.clearSession('external')
  mockedApi.login.mockResolvedValue(payload)
  await store.login('alice', 'fixture')
  fail()
  expect(await first).toBe(false)
  expect(store.user?.id).toBe(1)
})

it('renews an expired chat session without resending a message', async () => {
  const store = useAuthStore()
  mockedApi.login.mockResolvedValue(payload)
  mockedApi.refresh.mockResolvedValue(payload)
  await store.login('alice', 'fixture')
  const post = vi.fn().mockResolvedValue({
    ok: false,
    status: 401,
    headers: new Headers(),
    json: async () => ({ error_key: 'AUTH_TOKEN_EXPIRED' }),
  })
  vi.stubGlobal('fetch', post)
  try {
    await expect(
      useChatStream().start(1, 'fixture', 'demo', null, { onEvent: vi.fn() }),
    ).rejects.toMatchObject({ errorKey: 'AUTH_TOKEN_EXPIRED' })
    expect(post).toHaveBeenCalledTimes(1)
    expect(mockedApi.refresh).toHaveBeenCalledTimes(1)
  } finally {
    vi.unstubAllGlobals()
  }
})
