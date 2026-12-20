import type { Versions } from '@/legal/site'
export type UserRole = 'USER' | 'ADMIN'

export interface ApiEnvelope<T> {
  code: number
  error_key: string
  message: string
  data: T
  request_id: string
}

export interface FieldError {
  field: string
  message: string
}

export interface ValidationData {
  fields?: FieldError[]
}

export interface UserInfo {
  pending_confirmations?: Versions
  id: number
  username: string
  email: string
  role: UserRole
}

export interface AuthPayload {
  user: UserInfo
  access_token: string
  expires_in: number
}

export interface LoginRequest {
  usernameOrEmail: string
  password: string
}

export interface RegisterRequest {
  confirmations: Versions
  username: string
  email: string
  password: string
}

export interface RegisterData {
  user: UserInfo
}

export interface AdminPingData {
  pong: boolean
}

export interface Page<T> {
  page: number
  size: number
  total: number
  items: T[]
}