import { http } from './http'
import type { ApiEnvelope } from '@/types/api'
import type { StickerStyle } from '@/types/checkin'

export type Style = StickerStyle | 'original'
export interface Layer {
  id: string
  checkin_id: number | null
  file_id: number | null
  style: Style | ''
  content: string
  x: number
  y: number
  rotation: number
  scale: number
  z_index: number
}
export interface Page {
  version: number
  body: string
  draft_origin?: string
  draft: string
  theme: 'linen' | 'mint' | 'sky'
  mood: string
  layers: Layer[]
}
export interface JournalDay {
  date: string
  cover_file_id: number | null
  mood: string
}
export interface Journal {
  page_id?: number
  page: Page
  sources: { id: number; style: Style }[] | null
}
const path = '/food/journal'
export async function getJournal(date: string, signal?: AbortSignal) {
  return (await http.get<ApiEnvelope<Journal>>(path + '/' + date, { signal })).data.data
}
export async function journalMonth(month: string) {
  return (await http.get<ApiEnvelope<{ items: JournalDay[] }>>(path, { params: { month } })).data
    .data.items
}
export async function saveJournal(date: string, page: Page) {
  return (
    await http.put<ApiEnvelope<{ version: number; page_id: number }>>(path + '/' + date, page)
  ).data.data
}
export async function polish(date: string, version: number, note: string) {
  return (
    await http.post<ApiEnvelope<{ draft: string; reference?: string; reused: boolean }>>(
      path + '/' + date + '/polish',
      { version, note },
    )
  ).data.data
}
