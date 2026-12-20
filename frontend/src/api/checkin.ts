import { http } from './http'

import type { ApiEnvelope } from '@/types/api'
import type {
  CalendarDay,
  Checkin,
  ConfirmCheckinRequest,
  CorrectionItem,
  DailySummary,
  EntryRequest,
  LayoutItem,
  RecognitionResult,
} from '@/types/checkin'
import type { StickerInfo, StickerStyle } from '@/types/checkin'

export async function recognizeFood(fileId: number, question = ''): Promise<RecognitionResult> {
  const response = await http.post<ApiEnvelope<RecognitionResult>>(
    '/food/recognitions',
    {
      file_id: fileId,
      question,
    },
    { timeout: 60000 },
  )
  return response.data.data
}

export async function recalculateRecognition(
  recognitionToken: string,
  items: CorrectionItem[],
  revision?: number,
): Promise<RecognitionResult> {
  const response = await http.post<ApiEnvelope<RecognitionResult>>(
    '/food/recognitions/recalculate',
    {
      recognition_token: recognitionToken,
      revision,
      items,
    },
  )
  return response.data.data
}

export async function confirmCheckin(payload: ConfirmCheckinRequest): Promise<Checkin> {
  const response = await http.post<ApiEnvelope<{ checkin: Checkin }>>('/food/checkins', payload)
  return response.data.data.checkin
}

export async function listCheckins(date: string): Promise<Checkin[]> {
  const response = await http.get<ApiEnvelope<{ items: Checkin[] }>>('/food/checkins', {
    params: { date },
  })
  return response.data.data.items
}

export async function getCheckin(id: number): Promise<Checkin> {
  const response = await http.get<ApiEnvelope<{ checkin: Checkin }>>(`/food/checkins/${id}`)
  return response.data.data.checkin
}

export async function saveLayout(id: number, items: LayoutItem[]): Promise<Checkin> {
  const response = await http.put<ApiEnvelope<{ checkin: Checkin }>>(
    `/food/checkins/${id}/layout`,
    { items },
  )
  return response.data.data.checkin
}

export async function getDailySummary(date: string, signal?: AbortSignal): Promise<DailySummary> {
  const response = await http.get<ApiEnvelope<DailySummary>>('/food/summary', {
    signal,
    params: { date },
  })
  return response.data.data
}

export async function getCalendar(month: string): Promise<CalendarDay[]> {
  const response = await http.get<ApiEnvelope<{ items: CalendarDay[] }>>('/food/calendar', {
    params: { month },
  })
  return response.data.data.items
}

export async function ensureSticker(
  originalFileId: number,
  style: StickerStyle,
): Promise<StickerInfo> {
  const response = await http.post<ApiEnvelope<{ sticker: StickerInfo }>>('/food/stickers', {
    original_file_id: originalFileId,
    sticker_style: style,
  })
  return response.data.data.sticker
}

export async function getSticker(id: number): Promise<StickerInfo> {
  const response = await http.get<ApiEnvelope<{ sticker: StickerInfo }>>(`/food/stickers/${id}`)
  return response.data.data.sticker
}

export async function retrySticker(id: number): Promise<StickerInfo> {
  const response = await http.post<ApiEnvelope<{ sticker: StickerInfo }>>(
    `/food/stickers/${id}/retry`,
  )
  return response.data.data.sticker
}
export async function saveEntry(payload: EntryRequest, id?: number): Promise<Checkin> {
  type Result = ApiEnvelope<{ checkin: Checkin }>
  const res = id
    ? await http.put<Result>(`/food/checkins/${id}`, payload)
    : await http.post<Result>('/food/checkins/manual', payload)
  return res.data.data.checkin
}

export async function deleteCheckin(id: number): Promise<void> {
  await http.delete(`/food/checkins/${id}`)
}
