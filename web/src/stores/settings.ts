import { watch } from 'vue'
import { defineStore } from 'pinia'
import { useStorage } from '@vueuse/core'
import type { AgentRunMode } from '@/types/agent'

export interface LlmSettings {
  preset: string
  baseUrl: string
  chatModel: string
  embeddingModel: string
  embeddingDimension: number
  temperature: number
  topP: number
  maxTokens: number
}

export interface AgentSettings {
  defaultMode: AgentRunMode
  defaultRoleKeys: string[]
  memoryTopK: number
}

export interface WritingSettings {
  warnUnsaved: boolean
  saveSummaryOnSave: boolean
  saveChunksOnSave: boolean
}

export interface UiSettings {
  /** Multiplier applied on top of the fluid root font size */
  scale: number
}

export interface AppSettings {
  llm: LlmSettings
  agent: AgentSettings
  writing: WritingSettings
  ui: UiSettings
}

export interface LlmPreset {
  key: string
  label: string
  baseUrl: string
  chatModel: string
  embeddingModel: string
  embeddingDimension: number
}

export const LLM_PRESETS: LlmPreset[] = [
  {
    key: 'openai',
    label: 'OpenAI（官方）',
    baseUrl: 'https://api.openai.com/v1',
    chatModel: 'gpt-4o',
    embeddingModel: 'text-embedding-3-small',
    embeddingDimension: 1536,
  },
  {
    key: 'deepseek',
    label: 'DeepSeek',
    baseUrl: 'https://api.deepseek.com/v1',
    chatModel: 'deepseek-chat',
    embeddingModel: '',
    embeddingDimension: 1536,
  },
  {
    key: 'qwen',
    label: '通义千问（DashScope 兼容模式）',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    chatModel: 'qwen-plus',
    embeddingModel: 'text-embedding-v3',
    embeddingDimension: 1024,
  },
  {
    key: 'volcengine',
    label: '火山方舟（豆包 / DeepSeek）',
    baseUrl: 'https://ark.cn-beijing.volces.com/api/v3',
    chatModel: '',
    embeddingModel: '',
    embeddingDimension: 1536,
  },
  {
    key: 'custom',
    label: '自定义（任意 OpenAI 兼容服务）',
    baseUrl: '',
    chatModel: '',
    embeddingModel: '',
    embeddingDimension: 1536,
  },
]

export const DEFAULT_SETTINGS: AppSettings = {
  llm: {
    preset: 'openai',
    baseUrl: 'https://api.openai.com/v1',
    chatModel: '',
    embeddingModel: 'text-embedding-3-small',
    embeddingDimension: 1536,
    temperature: 0.8,
    topP: 0.95,
    maxTokens: 4096,
  },
  agent: {
    defaultMode: 'pipeline',
    defaultRoleKeys: [],
    memoryTopK: 5,
  },
  writing: {
    warnUnsaved: true,
    saveSummaryOnSave: false,
    saveChunksOnSave: true,
  },
  ui: {
    scale: 1,
  },
}

function cloneDefaults(): AppSettings {
  return JSON.parse(JSON.stringify(DEFAULT_SETTINGS)) as AppSettings
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function clampScale(raw: unknown): number {
  const num = Number(raw)
  if (!Number.isFinite(num)) return 1
  return Math.min(1.5, Math.max(0.75, num))
}

function mergeSettings(stored: unknown, defaults: AppSettings): AppSettings {
  if (!isRecord(stored)) return cloneDefaults()
  const storedLlm = isRecord(stored.llm) ? { ...stored.llm } : {}
  // 清理历史版本可能残留的明文 apiKey / stream 字段
  delete storedLlm.apiKey
  delete storedLlm.stream

  const storedAgent = isRecord(stored.agent) ? stored.agent : {}
  const storedWriting = isRecord(stored.writing) ? stored.writing : {}
  const storedUi = isRecord(stored.ui) ? stored.ui : {}

  return {
    llm: { ...defaults.llm, ...(storedLlm as Partial<LlmSettings>) },
    agent: {
      ...defaults.agent,
      ...(storedAgent as Partial<AgentSettings>),
      defaultRoleKeys: Array.isArray(storedAgent.defaultRoleKeys)
        ? storedAgent.defaultRoleKeys.filter((k): k is string => typeof k === 'string')
        : [...defaults.agent.defaultRoleKeys],
    },
    writing: { ...defaults.writing, ...(storedWriting as Partial<WritingSettings>) },
    ui: {
      ...defaults.ui,
      scale: clampScale(storedUi.scale ?? defaults.ui.scale),
    },
  }
}

export const useSettingsStore = defineStore('settings', () => {
  const settings = useStorage<AppSettings>('na-settings-v1', cloneDefaults(), localStorage, {
    mergeDefaults: mergeSettings,
  })

  watch(
    () => settings.value.ui.scale,
    (scale) => {
      document.documentElement.style.setProperty('--na-ui-scale', String(clampScale(scale)))
    },
    { immediate: true },
  )

  function resetAll(): void {
    settings.value = cloneDefaults()
  }

  /** Settings snapshot for export (never includes API keys). */
  function exportSnapshot(): AppSettings {
    return JSON.parse(JSON.stringify(settings.value)) as AppSettings
  }

  return {
    settings,
    resetAll,
    exportSnapshot,
  }
})
