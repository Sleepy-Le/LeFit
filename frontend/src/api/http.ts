import axios, { type AxiosError, type InternalAxiosRequestConfig } from 'axios'

import type { ApiEnvelope } from '@/types/api'

import { toApiError } from './errors'

let accessToken: string | null = null
let refreshHandler: (() => Promise<boolean>) | null = null
let generation = 0

interface RetriableConfig extends InternalAxiosRequestConfig {
  _generation?: number
  _retried?: boolean
}

export function setAccessToken(token: string | null): void {
  if (!token || !accessToken) generation++
  accessToken = token
}

export function getAccessToken(): string | null {
  return accessToken
}

export function setRefreshHandler(handler: () => Promise<boolean>): void {
  refreshHandler = handler
}

export const http = axios.create({
  baseURL: '/api/v1',
  withCredentials: true,
  timeout: 15000,
})

http.interceptors.request.use((config) => {
  const request: RetriableConfig = config
  request._generation = generation
  if (accessToken) {
    config.headers.set('Authorization', `Bearer ${accessToken}`)
  }
  return config
})

http.interceptors.response.use(
  (response) => {
    if ((response.config as RetriableConfig)._generation !== generation)
      throw new axios.CanceledError()
    return response
  },
  async (error: AxiosError) => {
    const original = error.config as RetriableConfig | undefined
    if (original && original._generation !== generation) throw new axios.CanceledError()
    if (
      (error.response?.data as Partial<ApiEnvelope<unknown>>)?.error_key === 'AUTH_TERMS_CHANGED' &&
      accessToken &&
      !original?.url?.includes('/auth/') &&
      !original?.url?.endsWith('/confirmations')
    ) {
      // Bring an already open tab to the revision review. Never replay the action.
      await refreshHandler?.()
      return Promise.reject(toApiError(error))
    }
    if (
      !accessToken ||
      !original ||
      original.url?.startsWith('/auth/') ||
      original._retried ||
      error.response?.status !== 401
    ) {
      return Promise.reject(toApiError(error))
    }

    const body = error.response.data as Partial<ApiEnvelope<unknown>>
    if (body?.error_key !== 'AUTH_TOKEN_EXPIRED' && body?.error_key !== 'AUTH_TOKEN_INVALID') {
      return Promise.reject(toApiError(error))
    }
    if (!refreshHandler) {
      return Promise.reject(toApiError(error))
    }

    original._retried = true
    // The store coalesces refreshes per session. Writes require a new user action.
    const refreshed = await refreshHandler()
    if (!refreshed || original._generation !== generation || original.method !== 'get') {
      return Promise.reject(toApiError(error))
    }
    return http.request(original)
  },
)
