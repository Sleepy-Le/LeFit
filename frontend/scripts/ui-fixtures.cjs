const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Shanghai' }).format(new Date())
const versions = { terms: '2026-12-18', privacy: '2026-12-19.25', adult: '2026-12-18' }
const empty = { items: [], total: 0, page: 1, size: 10 }
const facts = {
  from: today,
  to: today,
  nutrition: {
    days: 0,
    entries: 0,
    complete_days: 0,
    partial_days: 0,
    kcal_min: null,
    kcal_max: null,
  },
  training: { days: 0, sessions: 0, effective_sets: 0, completion_pct: null, rpe_count: 0 },
  pose: { days: 0, usable: 0, reports: 0, degraded: 0 },
  survey: {
    days: 0,
    avg_sleep_hours: null,
    sleep_days: 0,
    fatigue_days: 0,
    discomfort_days: 0,
    discomfort_answered_days: 0,
  },
}
const fixtures = {
  '/public/site': {
    operator: 'LeFit 本地测试站点',
    email: 'help@example.invalid',
    icp: '测试备案链接',
    versions,
  },
  ['/daily-state/' + today]: {
    date: today,
    as_of: new Date().toISOString(),
    facts_version: 'local',
    survey: {
      version: 0,
      discomfort: null,
      diet_complete: null,
      equipment_category_ids: null,
      available_minutes: null,
    },
    day: facts,
    recent: facts,
    previous: facts,
    decision: {
      state: 'insufficient',
      missing: ['今日状态'],
      reasons: ['还没有足够的记录来评估今日状态。'],
      allowed_actions: ['complete_info'],
    },
  },
  '/workouts': { items: [], weeks: [], current: null },
  '/cycles': { today, slots: [], cycle: null, history: [], advice: {} },
  '/profile': { profile: null },
  '/food/journal': empty,
  '/food/calendar': empty,
  '/food/checkins': empty,
  '/food/summary': {
    date: today,
    streak_days: 0,
    checkin_count: 0,
    sticker_count: 0,
    non_food_count: 0,
    nutrition_status: 'empty',
    calorie_target_kcal: null,
    calorie_delta_kcal: null,
  },
  '/chat/sessions': empty,
  '/equipment': empty,
  '/equipment-categories': empty,
  '/exercises': { items: [], muscles: [] },
  '/training-plans': empty,
  '/profile/body-metrics': empty,
  '/profile/conditions': empty,
  '/pose/reports': empty,
  '/pose/rule-configs/current': {
    version: 1,
    config: { view: { recommended: 'front' }, rules: {} },
  },
  '/rights': { tickets: [] },
  '/admin/rights': { tickets: [], jobs: [] },
  '/admin/ping': {},
  '/privacy/history': [],
  '/memories': { enabled: false, items: [], consent: 0, today, cleaning: 0 },
}

module.exports = { today, versions, fixtures }
