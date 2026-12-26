<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { MagicStick, Position, Refresh, Setting, VideoPause } from '@element-plus/icons-vue'
import { useAgentRunStore } from '@/stores/agentRun'
import { usePipelineStore } from '@/stores/pipeline'
import { useStudioStore } from '@/stores/studio'
import type { AdoptMode } from '@/stores/studio'
import StepCard from './StepCard.vue'

const props = defineProps<{
  novelId: number
  hasSelection?: boolean
}>()

const emit = defineEmits<{
  (e: 'adopt', text: string, mode: AdoptMode): void
}>()

const router = useRouter()
const agentStore = useAgentRunStore()
const pipelineStore = usePipelineStore()
const studioStore = useStudioStore()

const instruction = ref('')
const selectedPresetId = ref<number | undefined>(undefined)
const streamContainerRef = ref<HTMLElement | null>(null)
let scrollRafId: number | null = null

function selectMode(mode: 'pipeline' | 'supervisor'): void {
  agentStore.mode = mode
  handleManualConfigChange()
}

function handleManualConfigChange(): void {
  selectedPresetId.value = undefined
}

const availableRoleOptions = computed(() =>
  pipelineStore.nodes.map((n) => ({
    key: n.key,
    label: `${n.name} (${n.key})`,
  })),
)

function handleSelectPreset(presetId: number | undefined): void {
  if (!presetId) return
  const preset = pipelineStore.presets.find((p) => p.id === presetId)
  if (!preset) return
  agentStore.mode = preset.mode
  agentStore.selectedRoleKeys = [...preset.node_keys]
  ElMessage.success(`已切换为「${preset.name}」`)
}

const ORCHESTRATION_MODES = [
  { value: 'pipeline', label: '流水线 Pipeline' },
  { value: 'supervisor', label: '动态路由 Supervisor' },
] as const

const promptTemplates = [
  '按本章细纲顺承上文续写约 1500 字正文，注意场景五感细节与人物语气',
  '先为本章设计 3 个递进冲突节拍与章末钩子，再展开执笔第一幕',
  '审校当前章节是否存在人物性格违和或世界观设定漏洞，并给出润色版本',
]

function applyTemplate(tpl: string): void {
  instruction.value = tpl
}

async function handleRun(): Promise<void> {
  if (!instruction.value.trim()) {
    ElMessage.warning('请输入创作指令')
    return
  }
  await agentStore.startRun({
    novelId: props.novelId,
    chapterId: studioStore.activeChapterId ?? undefined,
    instruction: instruction.value,
  })
}

function handlePromptKeydown(e: Event | KeyboardEvent): void {
  if ('key' in e && (e.metaKey || e.ctrlKey) && e.key === 'Enter') {
    e.preventDefault()
    void handleRun()
  }
}

async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制到剪贴板')
  } catch {
    ElMessage.error('复制失败，请手动框选复制')
  }
}

function scheduleAutoScroll(): void {
  if (scrollRafId !== null) return
  scrollRafId = requestAnimationFrame(() => {
    scrollRafId = null
    const el = streamContainerRef.value
    if (!el) return
    const distanceToBottom = el.scrollHeight - el.scrollTop - el.clientHeight
    if (distanceToBottom < 64) {
      el.scrollTop = el.scrollHeight
    }
  })
}

watch(
  () => agentStore.streamTick,
  () => {
    if (!agentStore.isRunning) return
    scheduleAutoScroll()
  },
)

watch(
  () => props.novelId,
  (nextId, prevId) => {
    if (prevId !== undefined && nextId !== prevId) {
      agentStore.resetSession()
      instruction.value = ''
      selectedPresetId.value = undefined
    }
  },
)

onMounted(() => {
  void pipelineStore.fetchAll(false, true).catch(() => null)
})

onBeforeUnmount(() => {
  if (scrollRafId !== null) {
    cancelAnimationFrame(scrollRafId)
    scrollRafId = null
  }
  agentStore.stopRun()
})
</script>

<template>
  <div class="h-full flex flex-col overflow-hidden">
    <!-- Top Orchestration Config Bar -->
    <div
      class="p-3 border-0 border-b border-solid border-[var(--na-border)]/70 bg-[var(--na-bg-subtle)]/55 flex flex-col gap-2.5 shrink-0"
    >
      <div class="flex flex-wrap items-center justify-between gap-2 min-w-0">
        <div
          class="inline-flex items-center gap-0.5 bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)]/80 p-0.5 rounded-xl min-w-0"
          role="radiogroup"
          aria-label="编排模式"
        >
          <button
            v-for="modeItem in ORCHESTRATION_MODES"
            :key="modeItem.value"
            type="button"
            role="radio"
            :aria-checked="agentStore.mode === modeItem.value"
            :disabled="agentStore.isRunning"
            class="h-7 px-2.5 rounded-lg border-0 text-xs cursor-pointer whitespace-nowrap transition-all disabled:opacity-60 disabled:cursor-not-allowed"
            :class="
              agentStore.mode === modeItem.value
                ? 'bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-semibold shadow-xs'
                : 'bg-transparent text-[var(--na-text-secondary)] hover:text-[var(--na-text-primary)]'
            "
            @click="selectMode(modeItem.value)"
          >
            {{ modeItem.label }}
          </button>
        </div>

        <div class="flex items-center gap-1 shrink-0">
          <el-tooltip content="重置短期会话上下文" placement="top">
            <button
              type="button"
              :disabled="agentStore.isRunning"
              class="h-7 px-2 rounded-lg border-0 bg-transparent text-xs text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-elevated)] hover:text-[var(--na-text-primary)] cursor-pointer flex items-center gap-1 whitespace-nowrap transition-colors disabled:opacity-50"
              @click="agentStore.resetSession"
            >
              <el-icon :size="13"><Refresh /></el-icon>
              <span>新会话</span>
            </button>
          </el-tooltip>
          <el-tooltip content="管理创作管道、节点与 Prompt" placement="top">
            <button
              type="button"
              class="w-7 h-7 rounded-lg border-0 bg-transparent text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-elevated)] hover:text-[var(--na-text-primary)] cursor-pointer flex items-center justify-center transition-colors"
              aria-label="管理创作管道"
              @click="router.push('/workspace/pipelines')"
            >
              <el-icon :size="14"><Setting /></el-icon>
            </button>
          </el-tooltip>
        </div>
      </div>

      <el-select
        v-model="selectedPresetId"
        size="small"
        clearable
        :disabled="agentStore.isRunning"
        placeholder="快捷管道方案（如：极速日更流 / 精修高潮流）"
        class="w-full"
        @change="handleSelectPreset"
      >
        <el-option
          v-for="p in pipelineStore.presets"
          :key="p.id"
          :label="`${p.name} · ${p.node_keys.map((k) => pipelineStore.getNodeName(k)).join(' → ')}`"
          :value="p.id"
        />
      </el-select>

      <el-select
        v-model="agentStore.selectedRoleKeys"
        multiple
        collapse-tags
        collapse-tags-tooltip
        clearable
        size="small"
        :disabled="agentStore.isRunning"
        placeholder="执行节点（留空使用后端默认编排链）"
        class="w-full"
        @change="handleManualConfigChange"
      >
        <el-option
          v-for="opt in availableRoleOptions"
          :key="opt.key"
          :label="opt.label"
          :value="opt.key"
        />
      </el-select>
    </div>

    <!-- Center Multi-Role Stream Timeline -->
    <div
      ref="streamContainerRef"
      class="flex-1 min-h-0 overflow-y-auto na-scroller p-3 flex flex-col gap-3"
      style="overscroll-behavior: contain"
    >
      <!-- Empty Welcome Guide -->
      <div
        v-if="agentStore.steps.length === 0 && !agentStore.errorMessage && !agentStore.isRunning"
        class="py-8 px-3 flex flex-col gap-3 text-xs"
      >
        <div class="flex items-center gap-2 font-semibold text-sm text-[var(--na-text-primary)]">
          <el-icon class="text-[var(--na-brand)]"><MagicStick /></el-icon>
          <span>多节点协同写作副驾</span>
        </div>
        <p class="m-0 muted-text leading-relaxed">
          将自动结合当前小说设定、关联章节（{{
            studioStore.activeChapter ? `第 ${studioStore.activeChapter.seq} 章` : '未选章节'
          }}）与三层记忆召回进行流式推演。可点击下方快捷指令开始：
        </p>
        <div class="flex flex-col gap-2 mt-1">
          <button
            v-for="tpl in promptTemplates"
            :key="tpl"
            type="button"
            class="text-left p-3 rounded-xl bg-[var(--na-bg-subtle)] hover:bg-[var(--na-brand-soft)] border border-solid border-[var(--na-border)] hover:border-[var(--na-brand)] text-xs text-[var(--na-text-secondary)] cursor-pointer transition-colors leading-relaxed"
            @click="applyTemplate(tpl)"
          >
            {{ tpl }}
          </button>
        </div>
      </div>

      <!-- Status Hint -->
      <div
        v-if="agentStore.statusHint"
        class="px-3 py-2 rounded-xl bg-[var(--na-brand-soft)] text-[var(--na-brand)] text-xs flex items-center justify-between"
      >
        <span>{{ agentStore.statusHint }}</span>
        <span v-if="agentStore.currentRunId" class="opacity-70"
          >#Run {{ agentStore.currentRunId }}</span
        >
      </div>

      <!-- Error Alert -->
      <el-alert
        v-if="agentStore.errorMessage"
        :title="agentStore.errorMessage"
        type="error"
        show-icon
        :closable="false"
      />

      <!-- Role Step Cards -->
      <StepCard
        v-for="stepItem in agentStore.steps"
        :key="stepItem.id"
        v-memo="[stepItem, hasSelection]"
        :step="stepItem"
        :has-selection="hasSelection"
        @toggle="agentStore.toggleStepCollapse"
        @copy="copyText"
        @adopt="(text, mode) => emit('adopt', text, mode)"
      />
    </div>

    <!-- Bottom Instruction Composer -->
    <div
      class="p-3 border-0 border-t border-solid border-[var(--na-border)]/70 bg-[var(--na-bg-elevated)] flex flex-col gap-2 shrink-0"
    >
      <el-input
        v-model="instruction"
        type="textarea"
        :rows="3"
        resize="none"
        placeholder="输入本章推演、续写、对话打磨或审校指令（⌘/Ctrl + Enter 发送）..."
        :disabled="agentStore.isRunning"
        @keydown="handlePromptKeydown"
      />

      <div class="flex items-center justify-between gap-2">
        <span class="text-[11px] muted-text truncate">
          {{
            studioStore.activeChapter
              ? `绑定章节：#${studioStore.activeChapter.seq} ${studioStore.activeChapter.title}`
              : '未绑定具体章节（全局推演）'
          }}
        </span>

        <el-button
          v-if="agentStore.isRunning"
          type="danger"
          size="small"
          :icon="VideoPause"
          @click="agentStore.stopRun"
        >
          停止生成
        </el-button>
        <el-button v-else type="primary" size="small" :icon="Position" @click="handleRun">
          启动协作
        </el-button>
      </div>
    </div>
  </div>
</template>
