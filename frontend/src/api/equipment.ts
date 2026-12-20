import type { ApiEnvelope, Page } from '@/types/api'
import type {
  Alternatives,
  Catalog,
  ExerciseForm,
  Limits,
  CategoryPayload,
  EquipmentCard,
  EquipmentCategory,
  EquipmentDetail,
  EquipmentPayload,
  EquipmentStatus,
} from '@/types/equipment'

import { http } from './http'

export async function listCategories(): Promise<EquipmentCategory[]> {
  const response =
    await http.get<ApiEnvelope<{ items: EquipmentCategory[] }>>('/equipment-categories')
  return response.data.data.items
}

export async function listEquipment(params: {
  query?: string
  muscle?: string
  category_id?: number
  page?: number
  size?: number
}): Promise<Page<EquipmentCard>> {
  const response = await http.get<ApiEnvelope<Page<EquipmentCard>>>('/equipment', { params })
  return response.data.data
}

export async function getEquipment(id: number): Promise<EquipmentDetail> {
  const response = await http.get<ApiEnvelope<{ equipment: EquipmentDetail }>>(`/equipment/${id}`)
  return response.data.data.equipment
}

export async function listAdminCategories(): Promise<EquipmentCategory[]> {
  const response = await http.get<ApiEnvelope<{ items: EquipmentCategory[] }>>(
    '/admin/equipment-categories',
  )
  return response.data.data.items
}

export async function createCategory(payload: CategoryPayload): Promise<EquipmentCategory> {
  const response = await http.post<ApiEnvelope<{ category: EquipmentCategory }>>(
    '/admin/equipment-categories',
    payload,
  )
  return response.data.data.category
}

export async function updateCategory(
  id: number,
  payload: CategoryPayload,
): Promise<EquipmentCategory> {
  const response = await http.put<ApiEnvelope<{ category: EquipmentCategory }>>(
    `/admin/equipment-categories/${id}`,
    payload,
  )
  return response.data.data.category
}

export async function deleteCategory(id: number): Promise<void> {
  await http.delete(`/admin/equipment-categories/${id}`)
}

export async function listAdminEquipment(params: {
  status?: EquipmentStatus
  category_id?: number
  page?: number
  size?: number
}): Promise<Page<EquipmentDetail>> {
  const response = await http.get<ApiEnvelope<Page<EquipmentDetail>>>('/admin/equipment', {
    params,
  })
  return response.data.data
}

export async function getAdminEquipment(id: number): Promise<EquipmentDetail> {
  const response = await http.get<ApiEnvelope<{ equipment: EquipmentDetail }>>(
    `/admin/equipment/${id}`,
  )
  return response.data.data.equipment
}

export async function createEquipment(payload: EquipmentPayload): Promise<EquipmentDetail> {
  const response = await http.post<ApiEnvelope<{ equipment: EquipmentDetail }>>(
    '/admin/equipment',
    payload,
  )
  return response.data.data.equipment
}

export async function updateEquipment(
  id: number,
  payload: EquipmentPayload,
): Promise<EquipmentDetail> {
  const response = await http.put<ApiEnvelope<{ equipment: EquipmentDetail }>>(
    `/admin/equipment/${id}`,
    payload,
  )
  return response.data.data.equipment
}

export async function updateEquipmentStatus(
  id: number,
  status: EquipmentStatus,
): Promise<EquipmentDetail> {
  const response = await http.put<ApiEnvelope<{ equipment: EquipmentDetail }>>(
    `/admin/equipment/${id}/status`,
    { status },
  )
  return response.data.data.equipment
}

export async function deleteEquipment(id: number): Promise<void> {
  await http.delete(`/admin/equipment/${id}`)
}
export async function catalog(admin = false): Promise<Catalog> {
  return (await http.get<ApiEnvelope<Catalog>>(admin ? '/admin/exercises' : '/exercises')).data.data
}
export async function saveExercise(form: ExerciseForm, id?: number) {
  if (id) await http.put('/admin/exercises/' + id, form)
  else await http.post('/admin/exercises', form)
}
export async function alternatives(id: number, limits: Limits): Promise<Alternatives> {
  return (await http.post<ApiEnvelope<Alternatives>>('/exercises/' + id + '/alternatives', limits))
    .data.data
}
