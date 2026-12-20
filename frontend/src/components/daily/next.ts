import type { Calendar } from '@/api/cycles'
import type { Overview } from '@/types/workout'

export function nextAction(profile: boolean, workouts: Overview, week: Calendar, pause: boolean) {
  const current = workouts.current
  const slot = week.slots.find((x) => x.scheduled === week.today)
  const done = workouts.items.find((x) => x.training_date === week.today && x.status === 'finished')
  if (pause || week.paused) return ['先核对身体状态', '查看状态依据', '#status']
  if (current)
    return [
      current.title,
      current.status === 'paused' ? '恢复训练' : '继续训练',
      '/workout/' + current.id,
    ]
  if (slot && week.advice[slot.id]) return ['今天的训练有调整建议', '核对差异', '/cycles']
  if (done) return ['今天已完成训练', '查看训练记录', '/workout/' + done.id]
  if (!profile) return ['从你的训练目标开始', '填写必要资料', '/profile/edit']
  if (!week.cycle && !workouts.latest_plan_id) return ['还没有采纳计划', '向 AI 咨询计划', '/chat']
  if (!week.cycle) return ['已有计划，选好训练日', '安排训练周历', '/cycles']
  if (slot?.state === 'pending') return [slot.focus || '今天有训练安排', '查看今日安排', '/cycles']
  if (week.today < week.cycle.start_date) return ['周期还未开始', '查看训练周历', '/cycles']
  if (week.today > week.cycle.end_date) return ['周期已结束', '查看周期复盘', '/cycles']
  return [
    slot?.state === 'skipped' ? '今天已跳过训练' : '今天是休息日',
    '记录今天的生活',
    '/checkin',
  ]
}
