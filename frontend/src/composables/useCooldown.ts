import { onScopeDispose, ref } from 'vue'

// Keep auth cooldowns across dialog switches even when tab storage is unavailable.
const deadlines = new Map<string, number>()

// Persist only the deadline, never credentials or request contents.
export function useCooldown(scope: string) {
  const key = 'lefit.wait.' + scope
  const remaining = ref(0)
  let until = 0
  let timer: number | undefined

  function tick() {
    remaining.value = Math.max(0, Math.ceil((until - Date.now()) / 1000))
    if (!remaining.value) window.clearInterval(timer)
  }

  function wait(seconds: number) {
    if (!seconds) return
    until = Date.now() + seconds * 1000
    deadlines.set(key, until)
    try {
      sessionStorage.setItem(key, String(until))
    } catch {
      /* restricted storage */
    }
    window.clearInterval(timer)
    tick()
    timer = window.setInterval(tick, 500)
  }

  let saved = deadlines.get(key) ?? 0
  try {
    saved = Math.max(saved, Number(sessionStorage.getItem(key)) || 0)
  } catch {
    /* restricted storage */
  }
  const now = Date.now()
  if (saved > now && saved <= now + 86400000) wait((saved - now) / 1000)
  onScopeDispose(() => window.clearInterval(timer))
  return { remaining, wait }
}
