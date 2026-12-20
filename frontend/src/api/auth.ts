import axios from 'axios'

import type {
  AdminPingData,
  ApiEnvelope,
  AuthPayload,
  LoginRequest,
  RegisterData,
  RegisterRequest,
  UserInfo,
} from '@/types/api'

import { http } from './http'

const raw = axios.create({
  baseURL: '/api/v1',
  withCredentials: true,
  timeout: 15000,
})

export async function login(payload: LoginRequest, signal?: AbortSignal): Promise<AuthPayload> {
  const response = await http.post<ApiEnvelope<AuthPayload>>('/auth/login', payload, { signal })
  return response.data.data
}

export async function register(payload: RegisterRequest, signal?: AbortSignal): Promise<UserInfo> {
  const response = await http.post<ApiEnvelope<RegisterData>>('/auth/register', payload, { signal })
  return response.data.data.user
}

export async function refresh(): Promise<AuthPayload> {
  const response = await raw.post<ApiEnvelope<AuthPayload>>('/auth/refresh')
  return response.data.data
}

export async function logout(): Promise<void> {
  await http.post('/auth/logout')
}

export async function adminPing(): Promise<AdminPingData> {
  const response = await http.get<ApiEnvelope<AdminPingData>>('/admin/ping')
  return response.data.data
}
