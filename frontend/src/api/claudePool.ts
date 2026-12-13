/**
 * Claude 号池（子服务）用户侧接口。
 *
 * 浏览器只访问本站后台，上游取数与凭据全部在服务端完成。
 */

import { apiClient } from './client'

export type ClaudePoolStatus = 'active' | 'paused' | 'unavailable'

export interface ClaudePoolWindow {
  kind: string
  utilization: number
  resets_at: string
}

export interface ClaudePoolItem {
  name: string
  status: ClaudePoolStatus | string
  observed_at: string
  usage_windows: ClaudePoolWindow[]
}

export interface ClaudePoolSnapshot {
  served_at: string
  fetched_at: string
  synced_at: string
  stale: boolean
  cache_age_seconds: number
  poll_seconds: number
  items: ClaudePoolItem[]
}

export interface ClaudePoolAccess {
  visible: boolean
}

/** 当前用户能否看到号池入口。 */
export async function fetchClaudePoolAccess(): Promise<ClaudePoolAccess> {
  const { data } = await apiClient.get<ClaudePoolAccess>('/claude-pool/access')
  return data
}

/** 拉取号池快照；force=true 时绕过服务端缓存（服务端仍有限流保护）。 */
export async function fetchClaudePoolSnapshot(force = false): Promise<ClaudePoolSnapshot> {
  const { data } = await apiClient.get<ClaudePoolSnapshot>('/claude-pool', {
    params: force ? { refresh: 1 } : undefined,
  })
  return data
}
