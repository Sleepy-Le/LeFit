export type PoseAction = 'squat' | 'pushup' | 'plank'
export type PoseView = 'front' | 'side' | 'top'
export type PoseSeverity = 'low' | 'medium' | 'high'
export type PoseRuleDirection = 'below' | 'above'

export interface PoseLandmark {
  x: number
  y: number
  z: number
  visibility?: number
}

export interface PoseFrame {
  landmarks: PoseLandmark[]
  worldLandmarks: PoseLandmark[]
  timestampMs: number
}

export interface PoseSetupConfig {
  visibility_min: number
  hold_seconds: number
  frame_margin: number
}

export interface PoseCountingConfig {
  up_angle: number
  down_angle: number
  consecutive_frames: number
}

export interface PoseHoldConfig {
  angle_deviation_deg: number
  stability_window_seconds: number
  instability_std: number
  start_hold_seconds: number
  pause_after_seconds: number
  evaluate_every_seconds: number
}

export interface PoseRuleEntry {
  severity: PoseSeverity
  message: string
  frames?: number
  seconds?: number
  threshold_ratio?: number
  threshold_deg?: number
  min_angle_exclusive?: number
  max_angle_inclusive?: number
  direction?: PoseRuleDirection
  window_seconds?: number
  threshold_std?: number
  evaluate_every_seconds?: number
  unsupported_views?: PoseView[]
}

export interface PoseRuleConfigPayload {
  schema_version: number
  action_type: PoseAction
  display_name: string
  view: {
    recommended: PoseView
    hint: string
  }
  setup: PoseSetupConfig
  counting?: PoseCountingConfig
  depth_threshold_angle?: number
  abandon_after_ms?: number
  hold?: PoseHoldConfig
  rules: Record<string, PoseRuleEntry>
}

export interface PoseRepEvent {
  rep_index: number
  min_angle: number
  duration_ms: number
  hit_high: boolean
  issue_codes: string[]
}

export interface PoseIssueEvent {
  code: string
  severity: PoseSeverity
  started_at_ms: number
  duration_frames: number
  rep_index: number | null
}

export interface PoseEngineFrameResult {
  reps: PoseRepEvent[]
  issues: PoseIssueEvent[]
  abandoned: number
  valid_delta_ms: number
  phase: 'up' | 'down' | 'waiting' | 'holding' | 'idle'
  count: number
  active_issue_codes: string[]
}
export interface PoseRuleConfigView {
  id: number
  action_type: PoseAction
  version: string
  status: 'draft' | 'published' | 'archived'
  published_at: string | null
  created_by: number | null
  created_at: string
  config: PoseRuleConfigPayload
}

export interface PoseLink {
  workout_id?: number
  move_id?: number
}

export interface CreatePoseSessionRequest extends PoseLink {
  action_type: PoseAction
  view_angle: PoseView
  planned_duration_ms?: number
}

export interface PoseSession extends PoseLink {
  last_seq: number
  report_id?: number
  id: number
  action_type: PoseAction
  view_angle: PoseView
  rule_version: string
  started_at: string
  ended_at: string | null
  status: 'active' | 'finished' | 'expired'
  total_reps: number
  valid_duration_ms: number
  planned_duration_ms: number | null
  quality_score: number | null
  data_status: 'complete' | 'degraded'
  rule_config: PoseRuleConfigPayload
}

export interface PoseRepInput {
  rep_index: number
  min_angle: number
  duration_ms: number
  hit_high: boolean
  issue_codes: string[]
}

export interface PoseIssueInput {
  code: string
  severity: PoseSeverity
  started_at_ms: number
  duration_frames: number
  rep_index: number | null
}

export interface ReportEventsRequest {
  seq: number
  set_index: number
  reps: PoseRepInput[]
  issues: PoseIssueInput[]
  valid_duration_ms: number
  abandoned: number
}

export interface ReportEventsResponse {
  accepted: boolean
  duplicate: boolean
  seq: number
  last_seq: number
}

export interface ScoreBreakdown {
  valid_rep_rate?: number
  depth_rate?: number
  valid_duration_rate?: number
  posture_issue_count: number
  posture_score: number
}

export interface ReportSet {
  valid_reps: number
  set_index: number
  reps: number
  min_angle: number | null
  duration_ms: number
}

export interface ReportIssue {
  code: string
  severity: PoseSeverity
  count: number
  ratio: number
  avg_duration_frames: number
}

export interface PoseComment {
  summary: string
  main_issues: string[]
  suggestions: string[]
  next_session_advice: string
}

export interface PoseReport extends PoseLink {
  gap_reason?: string
  valid_reps: number
  rep_events?: Array<PoseRepEvent & { set_index: number }>
  issue_events?: Array<PoseIssueEvent & { set_index: number }>
  trend?: Array<{ started_at: string; valid_reps: number; valid_duration_ms: number }>
  id: number
  session_id: number
  action_type: PoseAction
  view_angle: PoseView
  rule_version: string
  started_at: string
  ended_at: string
  duration_ms: number
  total_reps: number
  valid_duration_ms: number
  planned_duration_ms: number | null
  abandoned_count: number
  quality_score: number | null
  score_breakdown: ScoreBreakdown | null
  sets: ReportSet[]
  issues: ReportIssue[]
  data_status: 'complete' | 'degraded'
  ai_comment: PoseComment | null
  model_name: string | null
  created_at: string
}

export interface PoseReportSummary {
  id: number
  session_id: number
  action_type: PoseAction
  view_angle: PoseView
  rule_version: string
  started_at: string
  ended_at: string
  quality_score: number | null
  data_status: 'complete' | 'degraded'
  created_at: string
}

export interface PoseSessionSummary {
  id: number
  action_type: PoseAction
  view_angle: PoseView
  rule_version: string
  started_at: string
  ended_at: string | null
  status: 'active' | 'finished' | 'expired'
  total_reps: number
  valid_duration_ms: number
  quality_score: number | null
  data_status: 'complete' | 'degraded'
}
