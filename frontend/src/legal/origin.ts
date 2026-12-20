const names = new Map([
  ['ai_generated', 'AI 生成'],
  ['ai_estimate', 'AI 估算'],
  ['rule', '规则统计或提示'],
  ['manual', '手动录入'],
  ['user_corrected', '用户修订'],
  ['revised_ai', 'AI 辅助 · 用户修订'],
])

export function originLabel(origin = '') {
  return names.get(origin) ?? '来源未知'
}

// Keep only the selection and opaque references. Never include surrounding context.
export function markedContent(text: string, origin: string, reference: string) {
  return { origin, reference, text: '【LeFit · ' + originLabel(origin) + ' · ' + reference + '】\n' + text }
}

export function copyMarked(event: ClipboardEvent) {
  const field = event.target
  if (field instanceof HTMLTextAreaElement || field instanceof HTMLInputElement) {
    const { aiRef, origin } = field.closest<HTMLElement>('[data-ai-ref]')?.dataset ?? {}
    const start = field.selectionStart
    const end = field.selectionEnd
    if (event.clipboardData && aiRef && origin && originLabel(origin).includes('AI') &&
        start !== null && end !== null && end > start) {
      event.clipboardData.setData('text/plain', markedContent(field.value.slice(start, end), origin, aiRef).text)
      event.preventDefault()
    }
    return
  }
  const selection = window.getSelection()
  if (!event.clipboardData || !selection?.rangeCount || selection.isCollapsed) return
  const range = selection.getRangeAt(0)
  const marks = new Set<string>()
  document.querySelectorAll<HTMLElement>('[data-ai-ref]').forEach(el => {
    const { aiRef, origin } = el.dataset
    if (aiRef && origin && originLabel(origin).includes('AI') && range.intersectsNode(el)) {
      marks.add(markedContent('', origin, aiRef).text)
    }
  })
  if (!marks.size) return
  event.clipboardData.setData('text/plain', [...marks].join('') + selection.toString())
  event.preventDefault()
}
