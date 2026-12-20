import OSS from 'ali-oss'

import type { ApiEnvelope } from '@/types/api'
import type { ConfirmResult, PresignRequest, PresignResult, SignedURLResult } from '@/types/files'

import { http } from './http'

export async function presignFile(payload: PresignRequest): Promise<PresignResult> {
  const response = await http.post<ApiEnvelope<PresignResult>>('/files/presign', payload)
  return response.data.data
}

export async function confirmFile(fileId: number): Promise<ConfirmResult> {
  const response = await http.post<ApiEnvelope<ConfirmResult>>(`/files/${fileId}/confirm`)
  return response.data.data
}

export async function getFileURL(fileId: number, signal?: AbortSignal): Promise<SignedURLResult> {
  const response = await http.get<ApiEnvelope<SignedURLResult>>(`/files/${fileId}/url`, { signal })
  return response.data.data
}

export async function deleteFile(fileId: number): Promise<void> {
  await http.delete(`/files/${fileId}`)
}

export async function uploadToOSS(
  file: File,
  presign: PresignResult,
  onProgress: (percent: number) => void,
  signal?: AbortSignal,
): Promise<void> {
  const client = new OSS({
    endpoint: presign.endpoint,
    bucket: presign.bucket,
    accessKeyId: presign.access_key_id,
    accessKeySecret: presign.access_key_secret,
    stsToken: presign.security_token,
    secure: presign.endpoint.startsWith('https://'),
  })
  signal?.throwIfAborted()
  const cancel = () => client.cancel()
  signal?.addEventListener('abort', cancel)
  try {
    await client.multipartUpload(presign.object_key, file, {
      mime: file.type,
      headers: { 'Content-Type': file.type },
      partSize: 1024 * 1024,
      parallel: 1,
      progress: (percent: number) => onProgress(Math.round(percent * 100)),
    })
  } finally {
    signal?.removeEventListener('abort', cancel)
  }
}
