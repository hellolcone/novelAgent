import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { pipelineApi } from '@/api/pipeline'
import { useAgentRunStore } from '@/stores/agentRun'
import { useSettingsStore } from '@/stores/settings'
import type {
  CreatePipelinePresetReq,
  PipelineNode,
  PipelinePreset,
  UpdatePipelinePresetReq,
  UpsertPipelineNodeReq,
} from '@/types/pipeline'

const LEGACY_LOCAL_KEYS = [
  'na-pipeline-custom-stages-v1',
  'na-pipeline-notes-v1',
  'na-pipeline-presets-v1',
] as const

function clearLegacyLocalPipelineStorage(): void {
  for (const key of LEGACY_LOCAL_KEYS) {
    try {
      localStorage.removeItem(key)
    } catch {
      // ignore storage errors
    }
  }
}

function sortNodes(list: PipelineNode[]): PipelineNode[] {
  return [...list].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
}

function sortPresets(list: PipelinePreset[]): PipelinePreset[] {
  return [...list].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)
}

export const usePipelineStore = defineStore('pipeline', () => {
  clearLegacyLocalPipelineStorage()

  const nodes = ref<PipelineNode[]>([])
  const presets = ref<PipelinePreset[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let inFlightFetch: Promise<void> | null = null

  const defaultPreset = computed<PipelinePreset | null>(
    () => presets.value.find((p) => p.is_default) ?? null,
  )

  function isBuiltinNodeKey(key: string): boolean {
    const trimmed = key.trim()
    return nodes.value.some((n) => n.builtin && n.key === trimmed)
  }

  function getNodeName(key: string): string {
    return nodes.value.find((n) => n.key === key)?.name ?? key
  }

  function syncDefaultToAgentStore(preset: PipelinePreset | null): void {
    if (!preset) return
    const settingsStore = useSettingsStore()
    const agentStore = useAgentRunStore()
    settingsStore.settings.agent.defaultMode = preset.mode
    settingsStore.settings.agent.defaultRoleKeys = [...preset.node_keys]
    if (!agentStore.isRunning) {
      agentStore.mode = preset.mode
      agentStore.selectedRoleKeys = [...preset.node_keys]
    }
  }

  async function fetchAll(force = false, silentError = false): Promise<void> {
    if (loaded.value && !force) return
    if (inFlightFetch && !force) return inFlightFetch

    let task: Promise<void> | null = null
    task = (async () => {
      loading.value = true
      try {
        const [nodesResp, presetsResp] = await Promise.all([
          pipelineApi.listNodes(silentError),
          pipelineApi.listPresets(silentError),
        ])
        nodes.value = sortNodes(nodesResp.nodes ?? [])
        presets.value = sortPresets(presetsResp.presets ?? [])
        loaded.value = true
        if (defaultPreset.value) {
          syncDefaultToAgentStore(defaultPreset.value)
        }
      } finally {
        loading.value = false
        if (inFlightFetch === task) {
          inFlightFetch = null
        }
      }
    })()

    inFlightFetch = task
    return task
  }

  async function upsertNode(payload: UpsertPipelineNodeReq): Promise<PipelineNode> {
    const saved = await pipelineApi.upsertNode(payload)
    const idx = nodes.value.findIndex((n) => n.key === saved.key)
    if (idx !== -1) {
      const next = [...nodes.value]
      next[idx] = saved
      nodes.value = sortNodes(next)
    } else {
      nodes.value = sortNodes([...nodes.value, saved])
    }
    return saved
  }

  async function deleteNode(key: string): Promise<void> {
    await pipelineApi.deleteNode(key)
    nodes.value = nodes.value.filter((n) => n.key !== key)
  }

  async function createPreset(payload: CreatePipelinePresetReq): Promise<PipelinePreset> {
    const created = await pipelineApi.createPreset(payload)
    presets.value = sortPresets([...presets.value, created])
    return created
  }

  async function updatePreset(
    id: number,
    payload: UpdatePipelinePresetReq,
  ): Promise<PipelinePreset> {
    const updated = await pipelineApi.updatePreset(id, payload)
    const idx = presets.value.findIndex(
      (p) => p.id === id || (updated.preset_key && p.preset_key === updated.preset_key),
    )
    if (idx !== -1) {
      const next = [...presets.value]
      next[idx] = updated
      presets.value = sortPresets(next)
    } else {
      presets.value = sortPresets([...presets.value, updated])
    }
    if (updated.is_default) {
      syncDefaultToAgentStore(updated)
    }
    return updated
  }

  async function deletePreset(id: number): Promise<void> {
    await pipelineApi.deletePreset(id)
    presets.value = presets.value.filter((p) => p.id !== id)
  }

  async function setDefaultPreset(id: number): Promise<PipelinePreset> {
    const updated = await pipelineApi.setDefaultPreset(id)
    const next = presets.value.map((p) => {
      if (p.id === id || (updated.preset_key && p.preset_key === updated.preset_key)) {
        return updated
      }
      return p.is_default ? { ...p, is_default: false } : p
    })
    presets.value = sortPresets(next)
    syncDefaultToAgentStore(updated)
    return updated
  }

  function reset(): void {
    nodes.value = []
    presets.value = []
    loaded.value = false
    loading.value = false
    inFlightFetch = null
  }

  return {
    nodes,
    presets,
    loading,
    loaded,
    defaultPreset,
    isBuiltinNodeKey,
    getNodeName,
    fetchAll,
    upsertNode,
    deleteNode,
    createPreset,
    updatePreset,
    deletePreset,
    setDefaultPreset,
    reset,
  }
})
