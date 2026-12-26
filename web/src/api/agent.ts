import { http } from '@/api/client'
import { streamAgentRun } from '@/api/sse'
import type { StreamAgentOptions } from '@/api/sse'
import type {
  AssistNovelSettingBody,
  AssistNovelSettingResp,
  CreateEntityBody,
  Entity,
  ListEntitiesParams,
  ListEntitiesResp,
  RebuildNovelMemoryResp,
  SearchMemoryBody,
  SearchMemoryResp,
  UpdateEntityBody,
} from '@/types/agent'

export const agentApi = {
  runStream(options: StreamAgentOptions): Promise<void> {
    return streamAgentRun(options)
  },

  searchMemory(novelId: number, data: SearchMemoryBody): Promise<SearchMemoryResp> {
    return http.post<SearchMemoryResp>(`/api/novels/${novelId}/memory/search`, data)
  },

  rebuildNovelMemory(novelId: number): Promise<RebuildNovelMemoryResp> {
    return http.post<RebuildNovelMemoryResp>(`/api/novels/${novelId}/memory/rebuild`)
  },

  listEntities(novelId: number, params?: ListEntitiesParams): Promise<ListEntitiesResp> {
    return http.get<ListEntitiesResp>(`/api/novels/${novelId}/memory/entities`, {
      params: params?.type ? { type: params.type } : undefined,
    })
  },

  createEntity(novelId: number, data: CreateEntityBody): Promise<Entity> {
    return http.post<Entity>(`/api/novels/${novelId}/memory/entities`, data)
  },

  updateEntity(novelId: number, entityId: number, data: UpdateEntityBody): Promise<Entity> {
    return http.put<Entity>(`/api/novels/${novelId}/memory/entities/${entityId}`, data)
  },

  deleteEntity(novelId: number, entityId: number): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/novels/${novelId}/memory/entities/${entityId}`)
  },

  assistSetting(data: AssistNovelSettingBody): Promise<AssistNovelSettingResp> {
    return http.post<AssistNovelSettingResp>('/api/agent/assist-setting', data, {
      timeout: 75000,
    })
  },
}
