export interface PresignRequest {
  purpose: 'equipment_image' | 'life_image' | 'food_image' | 'chat_image' | 'knowledge_document'
  filename: string
  size_bytes: number
  content_type: string
}

export interface PresignResult {
  file_id: number
  object_key: string
  endpoint: string
  bucket: string
  access_key_id: string
  access_key_secret: string
  security_token: string
  expiration: string
}

export interface ConfirmResult {
  sticker?: import('./checkin').StickerInfo
  file_id: number
  status: string
  mime_type: string
  size_bytes: number
  width: number
  height: number
}

export interface SignedURLResult {
  url: string
  expires_in: number
}
