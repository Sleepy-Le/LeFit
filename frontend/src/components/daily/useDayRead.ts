import { onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import { toApiError } from '@/api/errors'

// Date and permission changes invalidate both successes and failures, independently per card.
export function useDayRead<T>(
  date: Ref<string | undefined>,
  read: (day: string, signal: AbortSignal) => Promise<T>,
) {
  const value = shallowRef<T>()
  const error = ref('')
  let controller: AbortController | undefined
  async function load() {
    controller?.abort()
    const day = date.value
    value.value = undefined
    error.value = ''
    if (!day) return
    controller = new AbortController()
    const { signal } = controller
    try {
      const result = await read(day, signal)
      if (!signal.aborted && date.value === day) value.value = result
    } catch (e) {
      if (!signal.aborted && date.value === day) error.value = toApiError(e).message
    }
  }
  watch(date, load, { immediate: true })
  onBeforeUnmount(() => controller?.abort())
  return { value, error, load }
}
