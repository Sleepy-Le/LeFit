import type { Actual, Workout, WorkoutSummary } from '@/types/workout'

export function volume(kg: number | null) {
  return kg == null ? '—' : kg.toLocaleString('zh-CN', { maximumFractionDigits: 2 }) + ' kg'
}
export function elapsed(seconds: number) {
  return Math.floor(seconds / 60) + ' 分 ' + String(seconds % 60).padStart(2, '0') + ' 秒'
}
export function totals(w: WorkoutSummary) {
  return [
    w.planned_sets ? '目标 ' + w.planned_sets + ' 组' : '无计划',
    '完成 ' + w.completed_sets + ' 组',
    '跳过 ' + w.skipped_sets + ' 组',
    '有效 ' + w.effective_sets + ' 组',
    elapsed(w.elapsed_seconds),
    '容量 ' + volume(w.volume_kg),
  ].join(' · ')
}
export function record(a: Actual) {
  if (a.status === 'pending') return '未完成'
  if (a.status === 'skipped') return '已跳过'
  return [
    a.warmup ? '热身' : '',
    a.bodyweight ? '徒手' : a.weight_kg == null ? '未填重量' : volume(a.weight_kg),
    a.reps ? a.reps + ' 次' : '',
    a.duration_seconds ? a.duration_seconds + ' 秒' : '',
    a.rpe ? 'RPE ' + a.rpe : '',
  ]
    .filter(Boolean)
    .join(' · ')
}
export function clock(w: Workout, now: number) {
  const at = w.paused_at ? Date.parse(w.paused_at) : now
  return {
    seconds: Math.max(0, Math.floor((at - Date.parse(w.started_at) - w.paused_ms) / 1000)),
    rest: w.rest_until ? Math.max(0, Math.ceil((Date.parse(w.rest_until) - at) / 1000)) : 0,
  }
}
