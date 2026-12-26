export type AgentRunMode = 'pipeline' | 'supervisor'

export interface RunAgentBody {
  chapter_id?: number
  mode?: AgentRunMode
  role_keys?: string[]
  instruction: string
  session_id?: number
}

export type AgentEventType = 'run_start' | 'step_start' | 'delta' | 'step_end' | 'run_end' | 'error'

export interface RunAgentEvent {
  type: AgentEventType
  run_id: number
  role: string
  step: number
  delta: string
  message: string
}

export type MemoryKind = 'summary' | 'event' | 'setting' | string

export interface MemoryItem {
  id: number
  kind: MemoryKind
  content: string
  score: number
  chapter_id: number
}

export interface SearchMemoryBody {
  query: string
  top_k?: number
}

export interface SearchMemoryResp {
  items: MemoryItem[]
  embedding_mismatch?: boolean
  novel_embedding_model?: string
  novel_embedding_dim?: number
  current_embedding_model?: string
  current_embedding_dim?: number
}

export interface RebuildNovelMemoryResp {
  queued_chapters: number
  embedding_model: string
  embedding_dim: number
}

export type EntityType =
  'foreshadow' | 'character_state' | 'relation' | 'timeline' | 'item' | 'location'

export type ForeshadowStatus = 'open' | 'hinted' | 'resolved' | 'abandoned'

export interface Entity {
  id: number
  novel_id: number
  type: EntityType | string
  name: string
  data_json: string
}

export interface ListEntitiesParams {
  type?: EntityType | ''
}

export interface ListEntitiesResp {
  entities: Entity[]
}

export interface CreateEntityBody {
  type: EntityType
  name: string
  data_json: string
}

export interface UpdateEntityBody {
  name: string
  data_json: string
}

export type NovelSettingField =
  'synopsis' | 'world_setting' | 'style_guide' | 'character_profile' | 'character_speaking_style'

export interface AssistNovelSettingBody {
  field: NovelSettingField
  title?: string
  genre?: string
  synopsis?: string
  world_setting?: string
  style_guide?: string
  character_name?: string
  character_tier?: string
  character_profile?: string
  character_speaking_style?: string
}

export interface AssistNovelSettingResp {
  content: string
}
