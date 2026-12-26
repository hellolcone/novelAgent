import { http } from '@/api/client'
import type {
  CreatePipelinePresetReq,
  ListPipelineNodesResp,
  ListPipelinePresetsResp,
  PipelineNode,
  PipelinePreset,
  UpdatePipelinePresetReq,
  UpsertPipelineNodeReq,
} from '@/types/pipeline'

export const pipelineApi = {
  listNodes(silentError = false): Promise<ListPipelineNodesResp> {
    return http.get<ListPipelineNodesResp>('/api/pipelines/nodes', { silentError })
  },

  upsertNode(data: UpsertPipelineNodeReq): Promise<PipelineNode> {
    return http.post<PipelineNode>('/api/pipelines/nodes', data)
  },

  deleteNode(key: string): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/pipelines/nodes/${encodeURIComponent(key)}`)
  },

  listPresets(silentError = false): Promise<ListPipelinePresetsResp> {
    return http.get<ListPipelinePresetsResp>('/api/pipelines/presets', { silentError })
  },

  createPreset(data: CreatePipelinePresetReq): Promise<PipelinePreset> {
    return http.post<PipelinePreset>('/api/pipelines/presets', data)
  },

  updatePreset(id: number, data: UpdatePipelinePresetReq): Promise<PipelinePreset> {
    return http.put<PipelinePreset>(`/api/pipelines/presets/${id}`, data)
  },

  deletePreset(id: number): Promise<Record<string, never>> {
    return http.delete<Record<string, never>>(`/api/pipelines/presets/${id}`)
  },

  setDefaultPreset(id: number): Promise<PipelinePreset> {
    return http.put<PipelinePreset>(`/api/pipelines/presets/${id}/default`)
  },
}
