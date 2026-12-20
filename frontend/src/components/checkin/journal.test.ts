import { permission } from '@/api/privacy'
import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi, afterEach } from 'vitest'
import { dragPosition, shift, monthDays, newLayer, template, mealLayers } from './journal'
import { polish, saveJournal, type Page } from '@/api/journal'
import { getFileURL } from '@/api/files'
import { ensureSticker, getSticker, retrySticker } from '@/api/checkin'
import type { Checkin, DailySummary, StickerInfo } from '@/types/checkin'
import FileImage from '@/components/FileImage.vue'
import JournalPhoto from './JournalPhoto.vue'
import JournalEditor from './JournalEditor.vue'

vi.mock('@/api/journal', () => ({ polish: vi.fn(), saveJournal: vi.fn() }))
vi.mock('@/api/checkin', () => ({
  ensureSticker: vi.fn(),
  getSticker: vi.fn(),
  retrySticker: vi.fn(),
}))
vi.mock('@/api/files', () => ({ getFileURL: vi.fn() }))
afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
})
function blank(): Page {
  return { version: 0, body: '', draft: '', mood: '', theme: 'linen', layers: [] }
}
it('shows a retained original without requesting a sticker before photo consent', async () => {
  const w = mount(JournalPhoto, {
    props: { layer: newLayer('l', 1, 7) },
    global: { stubs: { FileImage: true } },
  })
  await flushPromises()
  expect(ensureSticker).not.toHaveBeenCalled()
  expect(w.getComponent(FileImage).props('fileId')).toBe(7)
  w.unmount()
})
it('uses Shanghai calendar labels through month, leap and year boundaries', () => {
  expect(shift('2026-12-31', 1)).toBe('2027-01-01')
  expect(shift('2026-03-01', -1)).toBe('2026-02-28')
  expect(monthDays('2024-02').at(-1)).toBe('2024-02-29')
  expect(shift('2026-12-01', -6)).toBe('2026-11-25')
})
it('groups old stickers and preserves relative arrangement across meals', () => {
  const item = {
    id: 1,
    position_x: 0.2,
    position_y: 0.7,
    rotation: 15,
    scale: 1,
    z_index: 3,
    sticker_file_id: 4,
  }
  const first = {
    id: 2,
    original_file_id: 3,
    items: [item, item, { ...item, id: 3, position_x: 0.6, sticker_file_id: 5 }],
  } as Checkin
  const layers = mealLayers(
    [first, { ...first, id: 6, items: [first.items[0]] }],
    [
      { id: 3, style: 'original' },
      { id: 4, style: 'cutout' },
      { id: 5, style: 'pixel' },
    ],
  )
  expect(layers.map((l) => l.x)).toEqual([0.1, 0.3, 0.6])
  expect(layers[0]).toMatchObject({ style: 'cutout', rotation: 15, y: 0.7 })
  expect(mealLayers([first], [])).toEqual([])
  expect(template(blank(), [])).toBe('')
  expect(template({ ...blank(), body: '休息' }, [])).toContain('文字')
})
it('renews an expired signed URL once and clears the previous private image', async () => {
  vi.mocked(getFileURL)
    .mockResolvedValueOnce({ url: 'expired', expires_in: 1 })
    .mockResolvedValueOnce({ url: 'new', expires_in: 60 })
  const w = mount(FileImage, { props: { fileId: 7 } })
  await flushPromises()
  await w.get('img').trigger('error')
  await flushPromises()
  expect(w.get('img').attributes('src')).toBe('new')
  await w.get('img').trigger('error')
  expect(w.find('img').exists()).toBe(false)
  expect(getFileURL).toHaveBeenCalledTimes(2)
  await w.setProps({ fileId: null })
  expect(w.text()).toContain('暂无图片')
  w.unmount()
})
const sticker = (status: StickerInfo['status']): StickerInfo => ({
  status,
  file_id: 8,
  original_file_id: 7,
  sticker_style: 'pixel',
  style_version: 'v1',
  error_key: '',
})
it('previews original, retries failure, replaces when ready and cancels polling on leave', async () => {
  vi.useFakeTimers()
  vi.mocked(ensureSticker).mockResolvedValue(sticker('pending'))
  vi.mocked(getSticker)
    .mockResolvedValueOnce(sticker('failed'))
    .mockResolvedValueOnce(sticker('ready'))
  vi.mocked(retrySticker).mockResolvedValue(sticker('pending'))
  const w = mount(JournalPhoto, {
    props: { layer: newLayer('l', 1, 7) },
    global: { provide: { [permission]: () => true }, stubs: { FileImage: true } },
  })
  const image = () => w.getComponent(FileImage).props('fileId')
  await vi.advanceTimersByTimeAsync(2001)
  expect(image()).toBe(7)
  await w.get('button').trigger('click')
  await vi.advanceTimersByTimeAsync(2001)
  expect(image()).toBe(8)
  expect(retrySticker).toHaveBeenCalledWith(8)
  await w.setProps({ layer: { ...newLayer('l', 1, 7), style: 'cutout' } })
  await vi.advanceTimersByTimeAsync(1)
  expect(image()).toBe(7)
  w.unmount()
  await vi.advanceTimersByTimeAsync(5000)
  expect(getSticker).toHaveBeenCalledTimes(2)
})
function editor() {
  const w = mount(JournalEditor, {
    props: {
      date: '2026-12-01',
      records: [],
      journal: { page: blank(), sources: null },
      summary: {} as DailySummary,
    },
    global: {
      provide: { [permission]: () => true },
      stubs: {
        RouterLink: true,
        ResourceAsk: true,
        PhotoPicker: true,
        DailySummaryCard: true,
        ElButton: { template: '<button><slot/></button>' },
        ElAlert: true,
        ElInput: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template:
            '<textarea :value="modelValue" @input="$emit(\'update:modelValue\',$event.target.value)" />',
        },
      },
    },
  })
  const click = (label: string) =>
    w
      .findAll('button')
      .find((b) => b.text() === label)!
      .trigger('click')
  const field = (name: string) => w.get<HTMLTextAreaElement>('[aria-label="' + name + '"]')
  return { w, click, field }
}
it('ignores a late response after typing and never sends the body', async () => {
  let finish!: (result: { draft: string; reused: boolean }) => void
  vi.mocked(polish).mockReturnValue(new Promise((r) => (finish = r)))
  const { w, click, field } = editor()
  await field('手帐正文').setValue('私人文字')
  await field('润色短句').setValue('允许分享的短句')
  await click('润色草稿')
  expect(polish).toHaveBeenCalledWith('2026-12-01', 0, '允许分享的短句')
  await field('手帐正文').setValue('继续写')
  await field('文案草稿').setValue('我自己的版本')
  finish({ draft: '迟到', reused: false })
  await flushPromises()
  expect(field('文案草稿').element.value).toBe('我自己的版本')
  expect(field('手帐正文').element.value).toBe('继续写')
  w.unmount()
})
it('retains the immediate template after a timeout and saves the undone snapshot', async () => {
  vi.mocked(polish).mockRejectedValue(Error('timeout'))
  vi.mocked(saveJournal).mockResolvedValue({ version: 1, page_id: 5 })
  const { w, click, field } = editor()
  await field('手帐正文').setValue('休息')
  await click('润色草稿')
  await flushPromises()
  expect(w.text()).toContain('仍可编辑')
  await click('＋ 文字')
  await click('撤销')
  await click('保存手帐')
  expect(saveJournal).toHaveBeenCalledWith(
    '2026-12-01',
    expect.objectContaining({ layers: [], body: '休息', draft: '给今天留下一段文字。' }),
  )
  w.unmount()
})

it('maps movement relative to the grab point at both canvas sizes', () => {
  const start = { px: 33, py: 42, x: 0.25, y: 0.5 }
  for (const width of [300, 600]) {
    const height = width / 1.35
    expect(
      dragPosition(start, { clientX: 33 + width / 4, clientY: 42 - height / 4 }, { width, height }),
    ).toEqual({ x: 0.5, y: 0.25 })
    expect(dragPosition(start, { clientX: -900, clientY: 900 }, { width, height })).toEqual({
      x: 0,
      y: 1,
    })
  }
})
it('undoes an immediate manual edit separately from AI and restores its reference', async () => {
  vi.mocked(polish).mockResolvedValue({
    draft: '润色文字',
    reference: 'journal-test',
    reused: false,
  })
  const { w, click, field } = editor()
  await field('手帐正文').setValue('本人正文')
  const draft = field('文案草稿')
  const original = draft.element.value
  await click('润色草稿')
  await flushPromises()
  await draft.setValue('编辑文字')
  expect(draft.attributes('data-origin')).toBe('revised_ai')
  await click('撤销')
  expect(draft.element.value).toBe('润色文字')
  expect(draft.attributes('data-ai-ref')).toBe('journal-test')
  await click('撤销')
  expect(draft.element.value).toBe(original)
  expect(field('手帐正文').element.value).toBe('本人正文')
  w.unmount()
})
