import type { ApiEnvelope, Page } from '@/types/api'
import type {
  KnowledgeDocument,
  KnowledgeDocumentDetail,
  KnowledgeDocumentStatus,
  KnowledgeTask,
  KnowledgeUploadFields,
} from '@/types/knowledge'

import { http } from './http'

export async function listKnowledgeDocuments(params: {
  page?: number
  size?: number
  status?: KnowledgeDocumentStatus
  keyword?: string
}): Promise<Page<KnowledgeDocument>> {
  const response = await http.get<ApiEnvelope<Page<KnowledgeDocument>>>(
    '/admin/knowledge/documents',
    { params },
  )
  return response.data.data
}

export async function getKnowledgeDocument(id: number): Promise<KnowledgeDocumentDetail> {
  const response = await http.get<ApiEnvelope<{ document: KnowledgeDocumentDetail }>>(
    `/admin/knowledge/documents/${id}`,
  )
  return response.data.data.document
}

export async function uploadKnowledgeDocument(
  fields: KnowledgeUploadFields,
): Promise<KnowledgeDocumentDetail> {
  const form = new FormData()
  form.append('title', fields.title)
  form.append('source_name', fields.source_name)
  form.append('tags', fields.tags)
  form.append('file', fields.file)
  const response = await http.post<ApiEnvelope<{ document: KnowledgeDocumentDetail }>>(
    '/admin/knowledge/documents',
    form,
  )
  return response.data.data.document
}

export async function addKnowledgeVersion(
  documentId: number,
  file: File,
): Promise<KnowledgeDocumentDetail> {
  const form = new FormData()
  form.append('file', file)
  const response = await http.post<ApiEnvelope<{ document: KnowledgeDocumentDetail }>>(
    `/admin/knowledge/documents/${documentId}/versions`,
    form,
  )
  return response.data.data.document
}

export async function publishKnowledgeVersion(
  documentId: number,
  version: number,
): Promise<KnowledgeDocumentDetail> {
  const response = await http.post<ApiEnvelope<{ document: KnowledgeDocumentDetail }>>(
    `/admin/knowledge/documents/${documentId}/versions/${version}/publish`,
    {},
  )
  return response.data.data.document
}

export async function unpublishKnowledgeDocument(
  documentId: number,
): Promise<KnowledgeDocumentDetail> {
  const response = await http.post<ApiEnvelope<{ document: KnowledgeDocumentDetail }>>(
    `/admin/knowledge/documents/${documentId}/unpublish`,
    {},
  )
  return response.data.data.document
}

export async function deleteKnowledgeDocument(documentId: number): Promise<void> {
  await http.delete<ApiEnvelope<null>>(`/admin/knowledge/documents/${documentId}`)
}

export async function listKnowledgeTasks(params: {
  page?: number
  size?: number
  document_id?: number
  status?: string
}): Promise<Page<KnowledgeTask>> {
  const response = await http.get<ApiEnvelope<Page<KnowledgeTask>>>('/admin/knowledge/tasks', {
    params,
  })
  return response.data.data
}

export async function retryKnowledgeTask(taskId: number): Promise<KnowledgeTask> {
  const response = await http.post<ApiEnvelope<{ task: KnowledgeTask }>>(
    `/admin/knowledge/tasks/${taskId}/retry`,
    {},
  )
  return response.data.data.task
}