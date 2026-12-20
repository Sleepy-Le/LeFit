import type { ApiEnvelope, Page } from '@/types/api'
import type { AccountStatus, AdminUser } from '@/types/admin'

import { http } from './http'

export async function listUsers(params: {
  page?: number
  size?: number
  status?: AccountStatus
  keyword?: string
}): Promise<Page<AdminUser>> {
  const response = await http.get<ApiEnvelope<Page<AdminUser>>>('/admin/users', { params })
  return response.data.data
}

export async function updateUserStatus(
  id: number,
  status: AccountStatus,
): Promise<AdminUser> {
  const response = await http.put<ApiEnvelope<{ user: AdminUser }>>(`/admin/users/${id}/status`, {
    status,
  })
  return response.data.data.user
}