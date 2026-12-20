import type { StructuredAgentResult } from './trainingPlan'

export type ChatRole = 'user' | 'assistant'

export type ChatMessageStatus = 'streaming' | 'completed' | 'cancelled' | 'failed'

export type ChatIntent = 'general' | 'training_plan' | 'nutrition' | 'exercise_guide' | 'risk_check'

export interface ChatSession {
  id: number
  title: string
  last_message_preview: string | null
  last_message_at: string | null
  pinned: boolean
  archived: boolean
  created_at: string
  updated_at: string
}

export type Resource =
  | { kind: 'journal'; id: number; version: number }
  | { kind: 'pose' | 'equipment'; id: number }
  | { kind: 'cycle'; id: number; key: string }
export type ChatRecord =
  | 'journal'
  | 'training'
  | 'food'
  | 'pose'
  | 'state'
  | 'cycle'
  | 'memory'
  | 'profile'
  | 'catalog'

export interface ChatEvidence {
  kind: 'adjust' | 'review' | 'context'
  items: { record: ChatRecord; from: string; to: string; summary: string; report_id?: number }[]
  missing: string[]
}

export interface ChatMessage {
  origin?: string
  id: number
  message_id: string
  role: ChatRole
  content: string
  image_file_id?: number | null
  status: ChatMessageStatus
  intent: ChatIntent | null
  error_key: string | null
  evidence?: ChatEvidence | null
  structured?: StructuredAgentResult | null
  plan_id?: number | null
  created_at: string
  completed_at: string | null
  sources?: SourceItem[]
}

export interface MessagePage {
  items: ChatMessage[]
  next_before_id: number | null
  has_more: boolean
}

export interface SessionUpdatePayload {
  title?: string
  pinned?: boolean
  archived?: boolean
}

export interface SourceItem {
  source_type: string
  source_id: string
  doc_id: string | null
  section_path: string | null
  title: string | null
  snippet: string | null
  url: string | null
  score: number | null
}

export interface ChatStreamMeta {
  type: 'meta'
  message_id: string
  session_id: number
  selected_agent: string
  request_id: string
}

export interface ChatStreamProgress {
  type: 'progress'
  stage: string
  message?: string
}

export interface ChatStreamDelta {
  type: 'delta'
  content: string
}

export interface ChatStreamSources {
  type: 'sources'
  items: SourceItem[]
}

export interface ChatStreamResult {
  origin?: string
  type: 'result'
  content: string
  intent: ChatIntent
  needs_clarification: boolean
  clarification_question: string | null
  evidence?: ChatEvidence | null
  structured?: StructuredAgentResult | null
  plan_id?: number | null
}

export interface ChatStreamDone {
  type: 'done'
  message_id: string
  finish_reason: 'completed' | 'cancelled'
  input_tokens: number | null
  output_tokens: number | null
  duration_ms: number | null
}

export interface ChatStreamError {
  type: 'error'
  code: number
  error_key: string
  message: string
  request_id: string
}

export type ChatStreamEvent =
  | ChatStreamMeta
  | ChatStreamProgress
  | ChatStreamDelta
  | ChatStreamSources
  | ChatStreamResult
  | ChatStreamDone
  | ChatStreamError
