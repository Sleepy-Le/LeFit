import { inject, type InjectionKey } from 'vue'
import { http } from './http'
import type { ApiEnvelope } from '@/types/api'

export const noticeVersion = '2026-12-18.22'
export const titles = {
  health: '健康档案、伤病与训练记录',
  ai: '个性化 AI 与手帐润色',
  photo: '私有照片存储与贴纸',
  vision: '云端图片识别',
  memory: '长期记忆与向量检索',
}
export type Purpose = keyof typeof titles
export type Status = { unavailable?: Purpose[]; version: string; revision: number; allowed: Record<Purpose, boolean> }
export type Decision = 'grant' | 'deny' | 'withdraw'
export type Entry = { id: number; version: string; purpose: Purpose; action: Decision; decided_at: string }
export const permission: InjectionKey<(...uses: Purpose[]) => boolean> = Symbol('permission')
export const usePermission = () => inject(permission, () => false)
export async function status() {
  return (await http.get<ApiEnvelope<Status>>('/privacy')).data.data
}
export async function history() {
  return (await http.get<ApiEnvelope<Entry[]>>('/privacy/history')).data.data
}
export async function decide(state: Status, purpose: Purpose, action: Decision) {
  return (await http.post<ApiEnvelope<Status>>('/privacy', {
    version: noticeVersion, revision: state.revision, purpose, action,
  })).data.data
}
