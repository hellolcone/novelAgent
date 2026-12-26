import { computed, ref, shallowRef } from 'vue'
import { defineStore } from 'pinia'
import { agentApi } from '@/api/agent'
import { useSettingsStore } from '@/stores/settings'
import type { AgentRunMode, RunAgentEvent } from '@/types/agent'

export interface AgentStepItem {
  id: string
  step: number
  role: string
  content: string
  status: 'streaming' | 'done' | 'error'
  collapsed: boolean
  startedAt: number
  finishedAt?: number
}

export interface RoleMeta {
  label: string
  badgeType: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  desc: string
}

const ROLE_META_MAP: Record<string, RoleMeta> = {
  planner: { label: '策划 Planner', badgeType: 'primary', desc: '梳理剧情走向与冲突节拍' },
  writer: { label: '执笔 Writer', badgeType: 'success', desc: '撰写章节正文场景与描写' },
  character: { label: '人物 Character', badgeType: 'warning', desc: '校准角色性格与对话口吻' },
  critic: { label: '审校 Critic', badgeType: 'danger', desc: '检查设定前后矛盾与逻辑漏洞' },
  editor: { label: '润色 Editor', badgeType: 'info', desc: '打磨文风节奏与字词质感' },
}

export function getRoleMeta(roleKey: string, customName?: string): RoleMeta {
  const preset = ROLE_META_MAP[roleKey]
  if (preset) {
    return customName ? { ...preset, label: `${customName} (${roleKey})` } : preset
  }
  return {
    label: customName ? `${customName} (${roleKey})` : roleKey || 'Agent',
    badgeType: 'info',
    desc: '自定义协作节点',
  }
}

interface PendingDeltaEntry {
  step: number
  role: string
  text: string
}

let stepIdSeq = 0

export const useAgentRunStore = defineStore('agentRun', () => {
  const settingsStore = useSettingsStore()
  const mode = ref<AgentRunMode>(settingsStore.settings.agent.defaultMode)
  const selectedRoleKeys = ref<string[]>([...settingsStore.settings.agent.defaultRoleKeys])
  const sessionId = ref<number>(0)

  const isRunning = ref(false)
  const currentRunId = ref<number>(0)
  const steps = shallowRef<AgentStepItem[]>([])
  const streamTick = ref(0)
  const errorMessage = ref<string>('')
  const statusHint = ref<string>('')

  let abortController: AbortController | null = null
  const pendingDeltas = new Map<string, PendingDeltaEntry>()
  let flushRafId: number | null = null

  const latestAdoptableStep = computed<AgentStepItem | null>(() => {
    const valid = steps.value.filter((s) => s.content.trim().length > 0)
    if (valid.length === 0) return null

    const preferredEditor = [...valid].reverse().find((s) => s.role === 'editor')
    if (preferredEditor) return preferredEditor

    const preferredWriter = [...valid].reverse().find((s) => s.role === 'writer')
    if (preferredWriter) return preferredWriter

    return valid[valid.length - 1] ?? null
  })

  function cancelPendingFlush(): void {
    if (flushRafId !== null) {
      cancelAnimationFrame(flushRafId)
      flushRafId = null
    }
  }

  function createStepItem(stepNum: number, roleKey: string): AgentStepItem {
    return {
      id: `step-${++stepIdSeq}-${stepNum}-${roleKey}`,
      step: stepNum,
      role: roleKey || 'writer',
      content: '',
      status: 'streaming',
      collapsed: false,
      startedAt: Date.now(),
    }
  }

  function ensureStepInList(
    list: AgentStepItem[],
    stepNum: number,
    roleKey: string,
  ): { list: AgentStepItem[]; index: number } {
    const existingIdx = list.findIndex((s) => s.step === stepNum && s.role === roleKey)
    if (existingIdx !== -1) {
      return { list, index: existingIdx }
    }

    // Auto-collapse finished non-final thinking steps to keep the stream view clean
    const next = list.map((prev) => {
      if (
        prev.status === 'done' &&
        !prev.collapsed &&
        (prev.role === 'planner' || prev.role === 'critic')
      ) {
        return { ...prev, collapsed: true }
      }
      return prev
    })

    next.push(createStepItem(stepNum, roleKey))
    return { list: next, index: next.length - 1 }
  }

  function flushPendingDeltas(): void {
    cancelPendingFlush()
    if (pendingDeltas.size === 0) return

    let next = steps.value.slice()
    for (const entry of pendingDeltas.values()) {
      let targetIdx = next.findIndex((s) => s.step === entry.step && s.role === entry.role)
      if (targetIdx === -1) {
        if (next.length > 0 && !entry.step && !entry.role) {
          targetIdx = next.length - 1
        } else {
          const ensured = ensureStepInList(next, entry.step || 1, entry.role || 'writer')
          next = ensured.list
          targetIdx = ensured.index
        }
      }
      const prev = next[targetIdx]
      if (prev) {
        next[targetIdx] = { ...prev, content: prev.content + entry.text }
      }
    }

    pendingDeltas.clear()
    steps.value = next
    streamTick.value++
  }

  function scheduleDeltaFlush(): void {
    if (flushRafId !== null) return
    if (typeof requestAnimationFrame === 'function') {
      flushRafId = requestAnimationFrame(() => {
        flushRafId = null
        flushPendingDeltas()
      })
    } else {
      flushPendingDeltas()
    }
  }

  function finishStreamingSteps(terminalStatus: 'done' | 'error'): void {
    const now = Date.now()
    let changed = false
    const next = steps.value.map((s) => {
      if (s.status === 'streaming') {
        changed = true
        return { ...s, status: terminalStatus, finishedAt: now }
      }
      return s
    })
    if (changed) {
      steps.value = next
      streamTick.value++
    }
  }

  function handleStreamEvent(evt: RunAgentEvent): void {
    if (evt.run_id) {
      currentRunId.value = evt.run_id
    }

    switch (evt.type) {
      case 'run_start': {
        statusHint.value = evt.message || '多节点协作流已启动...'
        break
      }
      case 'step_start': {
        flushPendingDeltas()
        const stepNum = evt.step || steps.value.length + 1
        const roleKey = evt.role || 'writer'
        const { list, index } = ensureStepInList(steps.value.slice(), stepNum, roleKey)
        const target = list[index]
        if (target) {
          list[index] = { ...target, status: 'streaming', collapsed: false }
          statusHint.value = `${getRoleMeta(target.role).label} 正在处理...`
        }
        steps.value = list
        streamTick.value++
        break
      }
      case 'delta': {
        if (!evt.delta) break
        const key = `${evt.step}:${evt.role}`
        const existing = pendingDeltas.get(key)
        if (existing) {
          existing.text += evt.delta
        } else {
          pendingDeltas.set(key, {
            step: evt.step,
            role: evt.role,
            text: evt.delta,
          })
        }
        scheduleDeltaFlush()
        break
      }
      case 'step_end': {
        flushPendingDeltas()
        const list = steps.value.slice()
        let idx = list.findIndex((s) => s.step === evt.step && s.role === evt.role)
        if (idx === -1) idx = list.length - 1
        const target = list[idx]
        if (target) {
          list[idx] = {
            ...target,
            status: 'done',
            finishedAt: Date.now(),
            content: evt.message && !target.content ? evt.message : target.content,
          }
          steps.value = list
          streamTick.value++
        }
        break
      }
      case 'run_end': {
        flushPendingDeltas()
        finishStreamingSteps('done')
        statusHint.value = evt.message || '协作生成已完成'
        break
      }
      case 'error': {
        flushPendingDeltas()
        const msg = evt.message || evt.delta || 'Agent 运行过程中发生错误'
        errorMessage.value = msg
        statusHint.value = ''
        finishStreamingSteps('error')
        break
      }
    }
  }

  async function startRun(params: {
    novelId: number
    chapterId?: number
    instruction: string
  }): Promise<void> {
    if (isRunning.value) return
    const prompt = params.instruction.trim()
    if (!prompt) return

    cancelPendingFlush()
    pendingDeltas.clear()
    errorMessage.value = ''
    statusHint.value = '正在连接网关 SSE 流...'
    steps.value = []
    isRunning.value = true
    abortController = new AbortController()

    try {
      await agentApi.runStream({
        novelId: params.novelId,
        body: {
          chapter_id: params.chapterId || undefined,
          mode: mode.value,
          role_keys: selectedRoleKeys.value.length > 0 ? selectedRoleKeys.value : undefined,
          instruction: prompt,
          session_id: sessionId.value || undefined,
        },
        signal: abortController.signal,
        onEvent: handleStreamEvent,
      })
    } catch (err: unknown) {
      flushPendingDeltas()
      if (err instanceof DOMException && err.name === 'AbortError') {
        statusHint.value = '已手动停止生成'
        finishStreamingSteps('done')
      } else {
        errorMessage.value = err instanceof Error ? err.message : 'Agent 请求失败'
        statusHint.value = ''
      }
    } finally {
      flushPendingDeltas()
      // 确保异常退出或流提前 EOF（未收到 run_end）时，不会有步骤永久卡死在 streaming 状态
      const terminalStatus = errorMessage.value ? 'error' : 'done'
      finishStreamingSteps(terminalStatus)
      isRunning.value = false
      abortController = null
    }
  }

  function stopRun(): void {
    abortController?.abort()
  }

  function resetSession(): void {
    stopRun()
    cancelPendingFlush()
    pendingDeltas.clear()
    sessionId.value = 0
    currentRunId.value = 0
    steps.value = []
    errorMessage.value = ''
    statusHint.value = ''
  }

  function toggleStepCollapse(stepId: string): void {
    steps.value = steps.value.map((s) => (s.id === stepId ? { ...s, collapsed: !s.collapsed } : s))
  }

  return {
    mode,
    selectedRoleKeys,
    sessionId,
    isRunning,
    currentRunId,
    steps,
    streamTick,
    errorMessage,
    statusHint,
    latestAdoptableStep,
    startRun,
    stopRun,
    resetSession,
    toggleStepCollapse,
  }
})
