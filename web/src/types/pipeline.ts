import type { AgentRunMode } from '@/types/agent'

export interface PipelineNode {
  id: number
  key: string
  name: string
  en_name: string
  short_desc: string
  system_prompt: string
  model: string
  builtin: boolean
  sort_order: number
}

export interface ListPipelineNodesResp {
  nodes: PipelineNode[]
}

export interface UpsertPipelineNodeReq {
  key: string
  name: string
  en_name?: string
  short_desc?: string
  system_prompt: string
  model?: string
  sort_order?: number
}

export interface PipelinePreset {
  id: number
  preset_key: string
  name: string
  description: string
  mode: AgentRunMode
  node_keys: string[]
  builtin: boolean
  is_default: boolean
  sort_order: number
}

export interface ListPipelinePresetsResp {
  presets: PipelinePreset[]
}

export interface CreatePipelinePresetReq {
  name: string
  description?: string
  mode: AgentRunMode
  node_keys: string[]
}

export interface UpdatePipelinePresetReq {
  name: string
  description?: string
  mode: AgentRunMode
  node_keys: string[]
}
