import { onBeforeUnmount, onMounted } from 'vue'

export function useUnsavedWarning(dirty: () => boolean) {
  function warn(e: BeforeUnloadEvent) {
    if (!dirty()) return
    e.preventDefault()
    e.returnValue = true
  }
  onMounted(() => window.addEventListener('beforeunload', warn))
  onBeforeUnmount(() => window.removeEventListener('beforeunload', warn))
}
