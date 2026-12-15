import { apiClient } from './client'

export interface PoolDashboardAccess {
  group_id: number
  group_name: string
  allow_body: boolean
}

export interface PoolDashboardGrant {
  user_id: number
  email: string
  username?: string
  allow_body: boolean
}

export interface PoolDashboardTraceRequest {
  request_id: string
  include_body?: boolean
}

export const poolDashboardAPI = {
  async access(): Promise<PoolDashboardAccess[]> {
    const { data } = await apiClient.get<PoolDashboardAccess[]>('/user/pool-dashboard/access')
    return data
  },
  async usage(groupId: number, fresh = false): Promise<Record<string, unknown>> {
    const { data } = await apiClient.get<Record<string, unknown>>(`/user/pool-dashboard/${groupId}/usage`, {
      params: fresh ? { fresh: 1 } : undefined
    })
    return data
  },
  async trace(groupId: number, input: PoolDashboardTraceRequest): Promise<Record<string, unknown>> {
    const { data } = await apiClient.post<Record<string, unknown>>(`/user/pool-dashboard/${groupId}/trace`, input)
    return data
  },
  async grants(groupId: number): Promise<{ users: PoolDashboardGrant[] }> {
    const { data } = await apiClient.get<{ users: PoolDashboardGrant[] }>(`/admin/groups/${groupId}/pool-dashboard-grants`)
    return data
  },
  async saveGrants(groupId: number, userIds: number[], bodyUserIds: number[]): Promise<void> {
    await apiClient.put(`/admin/groups/${groupId}/pool-dashboard-grants`, {
      user_ids: userIds,
      allow_body_user_ids: bodyUserIds
    })
  }
}
