export type KnowledgeDocumentStatus = 'draft' | 'published' | 'unpublished' | 'deleted'
export type KnowledgeVersionStatus =
  | 'pending'
  | 'indexing'
  | 'indexed'
  | 'failed'
  | 'archived'
export type KnowledgeTaskStatus = 'pending' | 'processing' | 'succeeded' | 'failed'

export interface KnowledgeDocument {
  id: number
  doc_id: string
  title: string
  source_name: string
  tags: string | null
  status: KnowledgeDocumentStatus
  current_version: number
  current_version_status: KnowledgeVersionStatus | ''
  published_version: number | null
  created_at: string
  updated_at: string
}

export interface KnowledgeVersion {
  id: number
  version: number
  file_id: number
  status: KnowledgeVersionStatus
  chunk_count: number | null
  published_at: string | null
  created_at: string
  updated_at: string
}

export interface KnowledgeTask {
  id: number
  document_id: number
  doc_version: number
  status: KnowledgeTaskStatus
  attempts: number
  max_attempts: number
  next_attempt_at: string
  last_error: string | null
  created_at: string
  updated_at: string
  finished_at: string | null
}

export interface KnowledgeDocumentDetail extends KnowledgeDocument {
  versions: KnowledgeVersion[]
  tasks: KnowledgeTask[]
}

export interface KnowledgeUploadFields {
  title: string
  source_name: string
  tags: string
  file: File
}