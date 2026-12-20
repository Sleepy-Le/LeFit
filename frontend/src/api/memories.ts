import { http } from './http'
import type { ApiEnvelope } from '@/types/api'

export const sources = {
  preference: '训练偏好',
  feedback: '训练反馈',
  day: '单日摘要',
  week: '七日摘要',
}
export const states = {
  pending: '等待处理',
  running: '处理中',
  retry: '稍后自动重试',
  failed: '处理失败，每小时重试',
  ready: '可检索',
  clean: '索引已清理',
}
export type Source = keyof typeof sources
export type Memory = {
  id: number
  source: Source
  source_id: string
  consent: number
  date_from: string
  date_to: string
  content?: string
  cycle_versions?: string
  version: number
  dirty: boolean
  state: keyof typeof states
  attempts: number
}
export type Page = {
  consent: number
  enabled: boolean
  today: string
  items: Memory[]
  cleaning: number
}
export type Change =
  | { action: 'enable' | 'disable' | 'clear' }
  | { action: 'save'; source: Source; date: string; text?: string; token?: string }
  | { action: 'edit' | 'delete' | 'rebuild'; id: number; version: number; text?: string }

export async function loadMemories() {
  return (await http.get<ApiEnvelope<Page>>('/memories')).data.data
}
export async function updateMemories(consent: number, cmd: Change) {
  return (await http.post<ApiEnvelope<Page>>('/memories', { ...cmd, consent })).data.data
}
