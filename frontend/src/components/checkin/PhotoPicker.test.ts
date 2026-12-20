import { mount, flushPromises } from '@vue/test-utils'
import { it, expect, vi, afterEach } from 'vitest'
import PhotoPicker from './PhotoPicker.vue'
import { presignFile, uploadToOSS, confirmFile } from '@/api/files'

vi.mock('@/api/cleanImage', () => ({ cleanImage: async (file: File) => file }))
vi.mock('@/api/files', () => ({ presignFile: vi.fn(), uploadToOSS: vi.fn(), confirmFile: vi.fn() }))
function open(getUserMedia: () => Promise<unknown>) {
  vi.stubGlobal('navigator', { mediaDevices: { getUserMedia } })
  return mount(PhotoPicker, {
    global: {
      stubs: {
        ElDialog: { template: '<div><slot/><slot name="footer"/></div>' },
        ElButton: { template: '<button><slot/></button>' },
        ElAlert: { props: ['title'], template: '<span>{{ title }}</span>' },
      },
    },
  })
}
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})
it('stops a stream granted after cancel without uploading', async () => {
  let grant!: (s: unknown) => void
  const stop = vi.fn()
  const w = open(
    () =>
      new Promise((r) => {
        grant = r
      }),
  )
  await w.get('button').trigger('click')
  await w.findAll('button')[2].trigger('click')
  grant({ getTracks: () => [{ stop }] })
  await flushPromises()
  expect(stop).toHaveBeenCalledOnce()
  expect(presignFile).not.toHaveBeenCalled()
  w.unmount()
})
it('supports local file fallback after denial and waits for explicit upload', async () => {
  const revokeObjectURL = vi.fn()
  vi.stubGlobal('URL', { createObjectURL: () => 'blob:test', revokeObjectURL })
  const w = open(async () => {
    throw Error('denied')
  })
  await w.get('button').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('未授权')
  const input = w.get('input')
  Object.defineProperty(input.element, 'files', {
    value: [new File(['image'], 'photo.jpg', { type: 'image/jpeg' })],
  })
  await input.trigger('change')
  expect(presignFile).not.toHaveBeenCalled()
  vi.mocked(presignFile).mockResolvedValue({ file_id: 23 } as Awaited<
    ReturnType<typeof presignFile>
  >)
  vi.mocked(confirmFile).mockResolvedValue({ file_id: 23 } as Awaited<
    ReturnType<typeof confirmFile>
  >)
  await w
    .findAll('button')
    .find((b) => b.text() === '确认上传')!
    .trigger('click')
  await flushPromises()
  expect(uploadToOSS).toHaveBeenCalledOnce()
  expect(confirmFile).toHaveBeenCalledWith(23)
  expect(w.emitted('uploaded')).toEqual([[23]])
  expect(revokeObjectURL).toHaveBeenCalled()
  w.unmount()
})
