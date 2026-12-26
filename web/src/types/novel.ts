export interface Novel {
  id: number
  title: string
  genre: string
  synopsis: string
  world_setting: string
  style_guide: string
  embedding_model?: string
  embedding_dim?: number
  created_at: number
  updated_at: number
}

export interface NovelBody {
  title: string
  genre?: string
  synopsis?: string
  world_setting?: string
  style_guide?: string
}

export interface ListNovelsParams {
  page?: number
  page_size?: number
}

export interface ListNovelsResp {
  novels: Novel[]
  total: number
}

export interface Chapter {
  id: number
  novel_id: number
  seq: number
  title: string
  outline: string
  content: string
  summary: string
  word_count: number
  updated_at: number
}

export interface CreateChapterBody {
  seq: number
  title: string
  outline?: string
  content?: string
}

export interface UpdateChapterBody {
  title: string
  outline?: string
  content?: string
  save_summary?: boolean
  save_chunks?: boolean
}

export interface ListChaptersResp {
  chapters: Chapter[]
}

export type CharacterTier = 'protagonist' | 'core' | 'antagonist' | 'supporting'

export interface Character {
  id: number
  novel_id: number
  name: string
  tier?: CharacterTier | string
  profile: string
  speaking_style: string
  state_json: string
}

export interface CharacterBody {
  name: string
  tier?: CharacterTier | string
  profile?: string
  speaking_style?: string
}

export interface ExtractMemoryResp {
  summary?: string
  updated_entities?: number
  new_foreshadows?: number
}

export interface ListCharactersResp {
  characters: Character[]
}
