import type { Journal, Layer, Page } from '@/api/journal'
import type { Checkin } from '@/types/checkin'

// Work on calendar labels. UTC arithmetic here avoids browser DST transitions.
export function shift(date: string, days: number) {
  const d = new Date(date + 'T00:00:00Z')
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}
export function monthDays(month: string) {
  const first = month + '-01'
  const start = new Date(first + 'T00:00:00Z')
  const length = new Date(Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + 1, 0)).getUTCDate()
  return Array.from({ length }, (_, i) => shift(first, i))
}

export function newLayer(id: string, z: number, file: number | null): Layer {
  return {
    id,
    file_id: file,
    checkin_id: null,
    style: file ? 'pixel' : '',
    content: '',
    x: 0.25 + (z % 3) * 0.25,
    y: 0.3 + (Math.floor(z / 3) % 3) * 0.2,
    rotation: 0,
    scale: 1,
    z_index: z,
  }
}

// Keep the first item per sticker, matching the original single-meal canvas.
// Each meal occupies its own cell with its local relative coordinates intact.
export function mealLayers(records: Checkin[], sources: Journal['sources']): Layer[] {
  const styles = new Map(sources?.map((s) => [s.id, s.style]))
  const photos = records.filter((r) => r.original_file_id && styles.has(r.original_file_id))
  const cols = Math.ceil(Math.sqrt(photos.length))
  const rows = Math.ceil(photos.length / cols)
  const layers: Layer[] = []
  photos.forEach((meal, index) => {
    const groups = new Set<number>()
    for (const item of meal.items) {
      const key = item.sticker_file_id ?? 0
      if (groups.has(key)) continue
      groups.add(key)
      const l = newLayer('meal-' + meal.id + '-' + item.id, item.z_index, meal.original_file_id)
      l.checkin_id = meal.id
      l.x = ((index % cols) + item.position_x) / cols
      l.y = (Math.floor(index / cols) + item.position_y) / rows
      l.scale = item.scale / Math.max(cols, rows)
      l.rotation = item.rotation
      l.style = styles.get(key) ?? 'pixel'
      layers.push(l)
    }
  })
  return layers.sort((a, b) => a.z_index - b.z_index).map((l, i) => ({ ...l, z_index: i }))
}

export function template(page: Page, records: Checkin[], alternate = false) {
  const food = records.filter((r) => r.items.some((i) => i.category === 'food')).length
  const photos = page.layers.filter((l) => l.file_id && !l.checkin_id).length
  const parts = [
    food && food + ' 条饮食记录',
    photos && photos + ' 张生活照',
    page.mood && '心情' + page.mood,
  ].filter(Boolean)
  if (parts.length) return (alternate ? '这一页收下了' : '今天记下了') + parts.join('，') + '。'
  if (page.body.trim() || page.layers.some((l) => l.content.trim()))
    return alternate ? '把这几句话，留给以后的自己。' : '给今天留下一段文字。'
  if (records.length) return alternate ? '这一页，留给今天的照片。' : '记下今天的照片。'
  return ''
}

export const clamp = (v: number) => Math.max(0, Math.min(1, v))
// Saved positions are fractions of the canvas, independent of screen and sticker size.
export function dragPosition(
  start: { px: number; py: number; x: number; y: number },
  event: Pick<PointerEvent, 'clientX' | 'clientY'>,
  rect: Pick<DOMRect, 'width' | 'height'>,
) {
  return {
    x: clamp(start.x + (event.clientX - start.px) / rect.width),
    y: clamp(start.y + (event.clientY - start.py) / rect.height),
  }
}
