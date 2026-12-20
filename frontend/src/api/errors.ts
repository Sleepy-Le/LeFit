import axios from 'axios'

import type { ApiEnvelope, FieldError, ValidationData } from '@/types/api'

export function retrySeconds(status: number | undefined, value: unknown): number {
  if (status !== 429) return 0
  const seconds = Number(value)
  return Number.isFinite(seconds) && seconds > 0 ? Math.min(86400, Math.ceil(seconds)) : 3
}

export class ApiError extends Error {
  readonly code: number
  readonly errorKey: string
  readonly fields: FieldError[]

  constructor(code: number, errorKey: string, message: string, fields: FieldError[] = [], readonly retryAfter = 0) {
    super(retryAfter ? '请求过于频繁，请在 ' + retryAfter + ' 秒后重试' : message)
    this.name = 'ApiError'
    this.code = code
    this.errorKey = errorKey
    this.fields = fields
  }
}

type ErrorBody = Partial<ApiEnvelope<ValidationData>>

export function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) {
    return error
  }
  if (axios.isAxiosError(error)) {
    const body = error.response?.data as ErrorBody | undefined
    const wait = retrySeconds(error.response?.status, error.response?.headers?.['retry-after'])
    if (wait) return new ApiError(body?.code ?? 4008, body?.error_key ?? 'SYSTEM_RATE_LIMITED', '', [], wait)
    if (body && typeof body.code === 'number') {
      return new ApiError(
        body.code,
        body.error_key ?? '',
        body.message ?? '请求失败',
        body.data?.fields ?? [],
      )
    }
    if (!error.response) {
      return new ApiError(0, 'NETWORK_ERROR', '网络异常，请检查连接后重试')
    }
  }
  return new ApiError(0, 'UNKNOWN_ERROR', '请求失败，请稍后重试')
}