import { getCurrentInstance, onBeforeUnmount, ref } from 'vue'
import type { PoseRuleEntry } from '@/types/pose'

const key = 'lefit.pose.speechMuted'
const priority = { high: 3, medium: 2, low: 1 }
const delay = { high: 0, medium: 300, low: 600 }
const cooldown = { high: 4000, medium: 6000, low: 8000 }

export function useSpeechFeedback() {
  const supported = ref(Boolean(window.speechSynthesis && window.SpeechSynthesisUtterance))
  const muted = ref(false)
  try {
    muted.value = localStorage.getItem(key) === '1'
  } catch {
    /* private browsing */
  }
  const last = new Map<string, number>()
  let current = ''
  let since = 0
  let lastRank = 0
  let lastAt = -Infinity
  let instant = ''
  let until = 0

  function cancel() {
    current = instant = ''
    window.speechSynthesis?.cancel()
  }

  // Continuous observations already passed the published rule's frame/time gate.
  // One-shot depth/window events remain on screen long enough to read.
  function feedback(
    rules: Record<string, PoseRuleEntry>,
    active: string[],
    events: string[],
    now: number,
  ) {
    const best = (codes: string[]) =>
      codes
        .filter((code) => rules[code])
        .sort((a, b) => priority[rules[b].severity] - priority[rules[a].severity])[0] || ''
    const event = best(events)
    if (now >= until) instant = ''
    if (event && (!instant || best([event, instant]) === event)) {
      instant = event
      until = now + 2200
    }
    const code = best([...active, instant])
    if (code !== current) {
      current = code
      since = now
    }
    if (!code) return ''
    const { severity, message } = rules[code]
    const rank = priority[severity]
    if (
      supported.value &&
      !muted.value &&
      (code === instant || now - since >= delay[severity]) &&
      now - (last.get(code) ?? -Infinity) >= cooldown[severity] &&
      (rank > lastRank || now - lastAt >= 2500)
    ) {
      last.set(code, now)
      lastAt = now
      lastRank = rank
      try {
        window.speechSynthesis.cancel()
        const voice = new SpeechSynthesisUtterance(message)
        voice.lang = 'zh-CN'
        voice.onerror = (e) => {
          if (!['canceled', 'interrupted'].includes(e.error)) supported.value = false
        }
        window.speechSynthesis.speak(voice)
      } catch {
        supported.value = false
      }
    }
    return message
  }

  function toggleMute() {
    muted.value = !muted.value
    if (muted.value) cancel()
    try {
      localStorage.setItem(key, muted.value ? '1' : '0')
    } catch {
      /* session only */
    }
  }
  if (getCurrentInstance()) onBeforeUnmount(cancel)
  return { muted, supported, feedback, cancel, toggleMute }
}
