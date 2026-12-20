export type AccountStatus = 'active' | 'disabled'

export interface AdminUser {
  id: number
  username: string
  email: string
  status: AccountStatus
  created_at: string
}

export interface UpdateUserStatusPayload {
  status: AccountStatus
}