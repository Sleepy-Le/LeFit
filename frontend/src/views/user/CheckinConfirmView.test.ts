import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'

import CheckinConfirmView from './CheckinConfirmView.vue'
import { recognizeFood, confirmCheckin, recalculateRecognition } from '@/api/checkin'
import type { RecognitionResult } from '@/types/checkin'
import { mealUpload, requestKey, shanghaiTime } from '@/components/checkin/nutrition'

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { fileId: '11' }, query: {} }),
  useRouter: () => ({ replace: vi.fn() }),
}))
vi.mock('@/api/checkin', () => ({
  recognizeFood: vi.fn(),
  confirmCheckin: vi.fn(),
  recalculateRecognition: vi.fn(),
  ensureSticker: vi.fn(),
}))
vi.mock('@/api/profile', () => ({ getProfile: vi.fn(async () => null) }))
vi.mock('@/components/FileImage.vue', () => ({ default: { template: '<div />' } }))

function sample(n = 100): RecognitionResult {
  const item = {
    item_key: '0',
    name: '米饭',
    category: 'food' as const,
    portion_value: n,
    portion_unit: 'g',
    calories_min: n * 1.2,
    calories_max: n * 1.4,
    protein_g_min: null,
    protein_g_max: null,
    carbs_g_min: null,
    carbs_g_max: null,
    fat_g_min: null,
    fat_g_max: null,
    confidence: null,
    basis: '熟重估算',
    source_type: 'model_estimate' as const,
    source_ref: null,
  }
  return {
    ...item,
    recognition_token: String(n),
    expires_in: 600,
    items: [item],
    total_calories_min: item.calories_min,
    total_calories_max: item.calories_max,
    needs_clarification: false,
    clarification_question: null,
    assumptions: [],
  }
}
async function open(upload: { fileId?: number } = { fileId: 11 }) {
  const wrapper = mount(CheckinConfirmView, { global: { plugins: [ElementPlus], provide: { [mealUpload]: upload } } })
  await flushPromises()
  return wrapper
}
describe('饮食确认', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    vi.mocked(recognizeFood).mockResolvedValue(sample())
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.resetAllMocks()
  })
  it('does not repeat recognition when returning to the same file', async () => {
    const upload = { fileId: 11 }
    const first = await open(upload)
    expect(recognizeFood).toHaveBeenCalledTimes(1)
    first.unmount()
    const again = await open(upload)
    expect(recognizeFood).toHaveBeenCalledTimes(1)
    await again.get('.clarify button').trigger('click')
    expect(recognizeFood).toHaveBeenCalledTimes(2)
    again.unmount()
  })
  it('merges edits and ignores an older response after a newer preview', async () => {
    const wrapper = await open()
    let complete!: (v: RecognitionResult) => void
    vi.mocked(recalculateRecognition)
      .mockReturnValueOnce(
        new Promise((r) => {
          complete = r
        }),
      )
      .mockResolvedValueOnce(sample(150))
    const amount = wrapper.get('.item__row input')
    await amount.setValue('110')
    await amount.setValue('120')
    expect(wrapper.get('.totals button').attributes('disabled')).toBeDefined()
    await vi.advanceTimersByTimeAsync(350)
    await amount.setValue('150')
    await vi.advanceTimersByTimeAsync(350)
    complete(sample(120))
    await flushPromises()
    expect(recalculateRecognition).toHaveBeenCalledTimes(2)
    expect(wrapper.get('.totals').text()).toContain('180–210 kcal')
    expect(wrapper.get('.totals button').attributes('disabled')).toBeDefined()
    await wrapper.get('label input[type="checkbox"]').setValue(true)
    vi.mocked(confirmCheckin).mockRejectedValue(new Error('offline'))
    await wrapper.get('.totals button').trigger('click')
    await flushPromises()
    await wrapper.get('.totals button').trigger('click')
    await flushPromises()
    const calls = vi.mocked(confirmCheckin).mock.calls
    expect(calls[0][0].recognition_token).toBe('150')
    expect(calls[0][0].request_id).toBe(calls[1][0].request_id)
    wrapper.unmount()
  })
  it('blocks renamed dishes, changed units, description changes and expired previews', async () => {
    const w = await open()
    const blocked = () => expect(w.get('.totals button').attributes('disabled')).toBeDefined()
    await vi.advanceTimersByTimeAsync(601000)
    blocked()
    await w.get('.item__header input').setValue('面条')
    blocked()
    expect(w.text()).toContain('重新识别或手动录入')
    await w.get('.item__header input').setValue('米饭')
    await w.findAll('.item__row input')[1].setValue('碗')
    blocked()
    await w.get('.clarify input').setValue('补充')
    await w.findAll('.item__row input')[1].setValue('g')
    await vi.advanceTimersByTimeAsync(400)
    blocked()
    expect(recalculateRecognition).not.toHaveBeenCalled()
    w.unmount()
  })
  it('recovers after an error and resubmits a clarification on the same file', async () => {
    vi.mocked(recognizeFood)
      .mockRejectedValueOnce(new Error())
      .mockResolvedValueOnce({
        ...sample(),
        needs_clarification: true,
        items: [],
        clarification_question: '这是什么？',
      })
    const w = await open()
    expect(w.text()).toContain('重试识别')
    await w.get('.clarify button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('这是什么')
    await w.get('.clarify input').setValue('米饭')
    await w.get('.clarify button').trigger('click')
    await flushPromises()
    expect(recognizeFood).toHaveBeenLastCalledWith(11, '米饭')
    expect(w.text()).toContain('120–140 kcal')
    w.unmount()
  })
  it('uses Shanghai day boundaries and rotates request ids only for changes', () => {
    expect(shanghaiTime('', new Date('2026-12-04T16:01:00Z'))).toBe('2026-12-05T00:01')
    const id = requestKey()
    expect(id({ n: 1 })).toBe(id({ n: 1 }))
    expect(id({ n: 1 })).not.toBe(id({ n: 2 }))
  })
})
