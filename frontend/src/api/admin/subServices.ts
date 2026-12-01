/**
 * Admin Sub Services API endpoints
 * 子服务（预置服务，如 photnt）的分组指定与 Key 运营接口
 */

import { apiClient } from '../client'

export interface SubService {
  id: string
  display_name: string
  description?: string
  group_id: number | null
  key_name: string
  enabled: boolean
  sort_order: number
  updated_at: string
}

export interface SubServiceKeyItem {
  id: number
  user_id: number
  user_email: string
  key: string
  name: string
  group_id: number | null
  group_name?: string
  status: string
  created_at: string
  last_used_at: string | null
}

export interface SubServiceKeyList {
  items: SubServiceKeyItem[]
  total: number
  page: number
  page_size: number
}

export interface UpdateSubServicePayload {
  group_id?: number
  enabled?: boolean
}

export async function listSubServices(): Promise<SubService[]> {
  const { data } = await apiClient.get<SubService[]>('/admin/sub-services')
  return data
}

export async function updateSubService(id: string, payload: UpdateSubServicePayload): Promise<SubService> {
  const { data } = await apiClient.put<SubService>(`/admin/sub-services/${encodeURIComponent(id)}`, payload)
  return data
}

export async function listSubServiceKeys(
  id: string,
  params?: { status?: string; page?: number; page_size?: number },
): Promise<SubServiceKeyList> {
  const { data } = await apiClient.get<SubServiceKeyList>(
    `/admin/sub-services/${encodeURIComponent(id)}/keys`,
    { params },
  )
  return data
}

export async function migrateSubServiceKeys(id: string, groupId: number): Promise<{ affected: number }> {
  const { data } = await apiClient.post<{ affected: number }>(
    `/admin/sub-services/${encodeURIComponent(id)}/migrate`,
    { group_id: groupId },
  )
  return data
}
