import { http } from '@/api/client'

export interface LlmConfigResp {
  preset: string
  base_url: string
  has_api_key: boolean
  api_key_masked: string
  chat_model: string
  embedding_model: string
  embedding_dimension: number
  temperature: number
  top_p: number
  max_tokens: number
  updated_at: number
}

export interface UpsertLlmConfigReq {
  preset?: string
  base_url: string
  api_key?: string
  clear_api_key?: boolean
  chat_model: string
  embedding_model?: string
  embedding_dimension?: number
  temperature?: number
  top_p?: number
  max_tokens?: number
}

export interface TestLlmConfigReq {
  base_url?: string
  api_key?: string
  chat_model?: string
}

export interface TestLlmConfigResp {
  ok: boolean
  message: string
  latency_ms: number
}

export const settingsApi = {
  getLlmConfig(silentError = false): Promise<LlmConfigResp> {
    return http.get<LlmConfigResp>('/api/settings/llm', { silentError })
  },

  upsertLlmConfig(data: UpsertLlmConfigReq): Promise<LlmConfigResp> {
    return http.put<LlmConfigResp>('/api/settings/llm', data)
  },

  testLlmConfig(data: TestLlmConfigReq): Promise<TestLlmConfigResp> {
    return http.post<TestLlmConfigResp>('/api/settings/llm/test', data)
  },
}
